package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/openmili/openmili-vpn/internal/model"
	"github.com/openmili/openmili-vpn/internal/routing"
)

var (
	ErrRouteSelection = errors.New("invalid rule selection")
	ErrRouteOutbound  = errors.New("outbound unavailable")
	ErrRouteBinding   = errors.New("rule source unavailable")
)

type RouteBatch struct {
	Action       string              `json:"action"`
	IDs          []string            `json:"ids"`
	Rules        []model.RoutingRule `json:"rules"`
	OutboundTag  string              `json:"outboundTag"`
	OutboundTags []string            `json:"outboundTags"`
	Confirm      bool                `json:"confirm"`
}

type RouteBatchResult struct {
	Rules   []model.RoutingRule `json:"rules"`
	Changed int                 `json:"changed"`
	Skipped int                 `json:"skipped"`
	Apply   bool                `json:"-"`
}

// Scope and conditions determine whether a preset already exists. Do not
// overwrite an existing rule's name, chosen outbound, counters or enabled state.
func routeMatchKey(rule model.RoutingRule) string {
	ids := append([]string{}, rule.TargetIds...)
	slices.Sort(ids)
	values := slices.Clone(rule.MatchValues)
	for i, v := range values {
		values[i] = strings.ToLower(strings.TrimSpace(v))
	}
	slices.Sort(values)
	key, _ := json.Marshal([]any{rule.Tier, slices.Compact(ids), rule.MatchType, slices.Compact(values)})
	return string(key)
}

func checkRouteSources(tx *sql.Tx, rule model.RoutingRule) error {
	if rule.Tier != "node" && rule.Tier != "subscription" {
		return nil
	}
	if len(rule.TargetIds) == 0 {
		return ErrRouteBinding
	}
	query := `SELECT COUNT(*) FROM nodes WHERE id IN (SELECT value FROM json_each(?))`
	if rule.Tier == "subscription" {
		query = `SELECT COUNT(*) FROM subscriptions WHERE id IN (SELECT value FROM json_each(?))`
	}
	var n int
	if err := tx.QueryRow(query, string(mustMarshal(rule.TargetIds))).Scan(&n); err != nil {
		return err
	}
	if n != len(rule.TargetIds) {
		return ErrRouteBinding
	}
	return nil
}

// Delete only references to the selected rules, not the other bindings on a node.
func unlinkRoutes(tx *sql.Tx, ids []string) error {
	raw := string(mustMarshal(ids))
	for _, table := range []string{"nodes", "subscriptions"} {
		_, err := tx.Exec(`UPDATE `+table+` SET payload=json_set(payload,'$.ruleIds',
  (SELECT json_group_array(value) FROM json_each(payload,'$.ruleIds') WHERE value NOT IN (SELECT value FROM json_each(?))))
  WHERE EXISTS (SELECT 1 FROM json_each(payload,'$.ruleIds') WHERE value IN (SELECT value FROM json_each(?)))`, raw, raw)
		if err != nil {
			return err
		}
	}
	return nil
}

// Read the rules and apply one user decision under the same lock and transaction.
// A stale ID, invalid source or failed write must not leave a partially applied batch.
func (s *Store) ApplyRouteBatch(input RouteBatch, available map[string]string) (RouteBatchResult, error) {
	var result RouteBatchResult
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	rules, err := listJSONRows[model.RoutingRule](tx, `SELECT payload FROM routing_rules ORDER BY priority,id`)
	if err != nil {
		return result, err
	}
	if input.Action == "create" {
		seen := make(map[string]bool, len(rules))
		for _, r := range rules {
			seen[routeMatchKey(r)] = true
		}
		for _, rule := range input.Rules {
			if rule.ID == "" || routing.Normalize(&rule) != nil {
				return result, ErrRouteSelection
			}
			key := routeMatchKey(rule)
			if seen[key] {
				result.Skipped++
				continue
			}
			if !routing.ExitsAvailable(rule, available) {
				return result, ErrRouteOutbound
			}
			if err := checkRouteSources(tx, rule); err != nil {
				return result, err
			}
			rule.Priority, rule.AfterDefaults, rule.HitCount = 1, 0, 0
			if len(rules) > 0 {
				last := rules[len(rules)-1]
				rule.Priority, rule.AfterDefaults = last.Priority+1, last.AfterDefaults
			}
			if _, err = tx.Exec(`INSERT INTO routing_rules(id,priority,payload) VALUES(?,?,?)`, rule.ID, rule.Priority, string(mustMarshal(rule))); err != nil {
				return result, err
			}
			seen[key] = true
			rules = append(rules, rule)
			result.Changed++
			result.Apply = result.Apply || rule.Enabled
		}
	} else {
		selected := make(map[string]bool, len(input.IDs))
		for _, id := range input.IDs {
			if id == "" || selected[id] {
				return result, ErrRouteSelection
			}
			selected[id] = true
		}
		remaining := rules[:0]
		for _, rule := range rules {
			if !selected[rule.ID] {
				remaining = append(remaining, rule)
				continue
			}
			delete(selected, rule.ID)
			old := rule
			switch input.Action {
			case "delete":
				if !input.Confirm {
					return result, ErrRouteSelection
				}
				if _, err = tx.Exec(`DELETE FROM routing_rules WHERE id=?`, rule.ID); err != nil {
					return result, err
				}
				result.Apply = result.Apply || rule.Enabled
				result.Changed++
				continue
			case "enable", "disable":
				rule.Enabled = input.Action == "enable"
			case "outbound":
				rule.OutboundTag, rule.OutboundTags = input.OutboundTag, input.OutboundTags
			default:
				return result, ErrRouteSelection
			}
			if rule.Enabled != old.Enabled || rule.OutboundTag != old.OutboundTag || !slices.Equal(rule.OutboundTags, old.OutboundTags) {
				if (rule.Enabled || input.Action == "outbound") && !routing.ExitsAvailable(rule, available) {
					return result, ErrRouteOutbound
				}
				if rule.Enabled && !old.Enabled {
					if routing.Normalize(&rule) != nil {
						return result, ErrRouteSelection
					}
					if err := checkRouteSources(tx, rule); err != nil {
						return result, err
					}
				}
				if _, err = tx.Exec(`UPDATE routing_rules SET payload=? WHERE id=?`, string(mustMarshal(rule)), rule.ID); err != nil {
					return result, err
				}
				result.Apply = result.Apply || old.Enabled || rule.Enabled
				result.Changed++
			}
			remaining = append(remaining, rule)
		}
		if len(selected) != 0 {
			return result, ErrNotFound
		}
		if input.Action == "delete" {
			if err = unlinkRoutes(tx, input.IDs); err != nil {
				return result, err
			}
		}
		rules = remaining
	}
	result.Rules = rules
	return result, tx.Commit()
}
