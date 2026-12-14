package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/openmili/openmili-vpn/internal/model"
)

var (
	ErrSubscriptionConflict = errors.New("subscription identity already exists")
	ErrSubscriptionName     = errors.New("subscription name already exists")
	ErrSubscriptionBinding  = errors.New("invalid or unavailable subscription line or rule")
	ErrLastLine             = errors.New("cannot remove the last enabled line")
)

// Resolve references against the same snapshot that will be written.
func subscriptionLines(tx *sql.Tx, ids []string, requireEnabled bool) (map[string]bool, error) {
	rows, err := tx.Query(`SELECT id, COALESCE(json_extract(payload,'$.enabled'),0) FROM nodes`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	live := map[string]bool{}
	for rows.Next() {
		var id string
		var enabled bool
		if err := rows.Scan(&id, &enabled); err != nil {
			return nil, err
		}
		live[id] = enabled
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	hasEnabled := false
	for _, id := range ids {
		enabled, exists := live[id]
		if id == "" || seen[id] || !exists {
			return nil, ErrSubscriptionBinding
		}
		seen[id] = true
		hasEnabled = hasEnabled || enabled
	}
	if requireEnabled && !hasEnabled {
		return nil, ErrSubscriptionBinding
	}
	return live, nil
}

// InsertSubscriptions creates copies of one configuration. Existing rows are never upserted.
// Route membership, order and identities commit together even for a single creation.
func (s *Store) InsertSubscriptions(items []model.Subscription) error {
	if len(items) == 0 {
		return ErrSubscriptionBinding
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	base := items[0]
	if _, err = subscriptionLines(tx, base.NodeIds, len(items) > 1); err != nil {
		return err
	}
	var pos int
	if err = tx.QueryRow(`SELECT COALESCE(MAX(sort_order),0) FROM subscriptions`).Scan(&pos); err != nil {
		return err
	}
	existing, err := listJSONRows[model.Subscription](tx, `SELECT payload FROM subscriptions`)
	if err != nil {
		return err
	}
	names, ids, tokens := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, v := range existing {
		names[strings.TrimSpace(v.Name)], ids[v.ID], tokens[v.Token] = true, true, true
	}
	targets := make([]string, 0, len(items))
	for _, item := range items {
		if !slices.Equal(item.NodeIds, base.NodeIds) || !slices.Equal(item.RuleIds, base.RuleIds) {
			return ErrSubscriptionBinding
		}
		if item.ID == "" || item.Token == "" || ids[item.ID] || tokens[item.Token] {
			return ErrSubscriptionConflict
		}
		if len(items) > 1 && names[item.Name] {
			return ErrSubscriptionName
		}
		names[item.Name], ids[item.ID], tokens[item.Token] = true, true, true
		pos++
		raw, e := json.Marshal(item)
		if e != nil {
			return e
		}
		if _, e = tx.Exec(`INSERT INTO subscriptions(id,sort_order,payload) VALUES(?,?,?)`, item.ID, pos, string(raw)); e != nil {
			return e
		}
		targets = append(targets, item.ID)
	}
	seen := map[string]bool{}
	for _, id := range base.RuleIds {
		if seen[id] {
			return ErrSubscriptionBinding
		}
		seen[id] = true
		rule, e := getJSONRow[model.RoutingRule](tx, `SELECT payload FROM routing_rules WHERE id=?`, id)
		if errors.Is(e, ErrNotFound) {
			return ErrSubscriptionBinding
		}
		if e != nil {
			return e
		}
		if rule.Tier != "subscription" {
			return ErrSubscriptionBinding
		}
		raw, e := json.Marshal(append(rule.TargetIds, targets...))
		if e != nil {
			return e
		}
		if _, e = tx.Exec(`UPDATE routing_rules SET payload=json_set(payload,'$.targetIds',json(?)) WHERE id=?`, string(raw), id); e != nil {
			return e
		}
	}
	return tx.Commit()
}

// ChangeSubscriptionNodes keeps the other settings and current usage of every account.
func (s *Store) ChangeSubscriptionNodes(ids, nodeIDs []string, action string) ([]model.Subscription, bool, error) {
	if len(ids) == 0 || len(nodeIDs) == 0 || (action != "attach" && action != "detach") {
		return nil, false, ErrSubscriptionBinding
	}
	chosen := map[string]bool{}
	for _, id := range nodeIDs {
		chosen[id] = true
	}
	return s.mutateSubscriptions(ids, func(tx *sql.Tx) (subscriptionUpdate, error) {
		live, err := subscriptionLines(tx, nodeIDs, false)
		if err != nil {
			return nil, err
		}
		if action == "attach" {
			for _, id := range nodeIDs {
				if !live[id] {
					return nil, ErrSubscriptionBinding
				}
			}
		}
		return func(item *model.Subscription) (bool, error) {
			prev := len(item.NodeIds)
			if action == "attach" {
				for _, id := range nodeIDs {
					if !slices.Contains(item.NodeIds, id) {
						item.NodeIds = append(item.NodeIds, id)
					}
				}
			} else {
				item.NodeIds = slices.DeleteFunc(item.NodeIds, func(id string) bool { return chosen[id] })
				if len(item.NodeIds) != prev && !slices.ContainsFunc(item.NodeIds, func(id string) bool { return live[id] }) {
					return false, ErrLastLine
				}
			}
			return len(item.NodeIds) != prev, nil
		}, nil
	})
}
