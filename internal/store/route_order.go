package store

import (
	"cmp"
	"database/sql"
	"errors"
	"slices"

	"github.com/openmili/openmili-vpn/internal/model"
	"github.com/openmili/openmili-vpn/internal/routing"
)

const orderedRoutes = "ordered-v1"

func defaultRoute() model.RoutingRule {
	return model.RoutingRule{ID: "rule-global-ads", Name: "Block Ads", Enabled: true, Priority: 1, Tier: "global", TargetIds: []string{}, MatchType: "domain_suffix", MatchValues: []string{"doubleclick.net", "googleadservices.com", "googlesyndication.com", "adservice.google.com"}, OutboundTag: "block"}
}

// Preserve the order in which earlier versions actually evaluated rules, including
// the two optional binding defaults. Do not introduce a boundary on new installs.
func convertLegacyOrder(tx *sql.Tx, rules []model.RoutingRule) error {
	if len(rules) == 0 {
		return nil
	}
	var hasSub, hasNode bool
	err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM subscriptions WHERE coalesce(json_extract(payload,'$.overrideOutboundTag'),'') != ''),
 EXISTS(SELECT 1 FROM nodes WHERE coalesce(json_extract(payload,'$.outboundTag'),'') NOT IN ('','direct'))`).Scan(&hasSub, &hasNode)
	if err != nil {
		return err
	}
	rank := map[string]int{"subscription": 0, "node": 1, "global": 2}
	slices.SortStableFunc(rules, func(a, b model.RoutingRule) int {
		return cmp.Or(cmp.Compare(rank[a.Tier], rank[b.Tier]), cmp.Compare(a.Priority, b.Priority), cmp.Compare(a.ID, b.ID))
	})
	for i := range rules {
		r := &rules[i]
		r.Priority = i + 1
		r.AfterDefaults = 0
		if hasSub && rank[r.Tier] > 0 {
			r.AfterDefaults = routing.SubscriptionDefault
		}
		if hasNode && r.Tier == "global" {
			r.AfterDefaults = routing.NodeDefault
		}
		if r.ID == "rule-global-ads" && r.Name == "Block Ads (P3)" {
			r.Name = "Block Ads"
		}
	}
	return nil
}
func (s *Store) migrateRouteOrder() error {
	if v, e := s.getMeta("route_order"); e == nil && v == orderedRoutes {
		return nil
	} else if e != nil && !errors.Is(e, sql.ErrNoRows) {
		return e
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Claim the migration inside the write transaction so simultaneous CLI startup is safe.
	result, err := tx.Exec(`INSERT OR IGNORE INTO meta(key,value) VALUES('route_order',?)`, orderedRoutes)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil || n == 0 {
		return err
	}
	rules, err := listJSONRows[model.RoutingRule](tx, `SELECT payload FROM routing_rules ORDER BY priority,id`)
	if err != nil {
		return err
	}
	if err = convertLegacyOrder(tx, rules); err != nil {
		return err
	}
	for _, r := range rules {
		if _, err = tx.Exec(`UPDATE routing_rules SET priority=?,payload=json_set(payload,'$.priority',?,'$.afterDefaults',?,'$.name',?) WHERE id=?`, r.Priority, r.Priority, r.AfterDefaults, r.Name, r.ID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Reset only the routing list and its reverse links. Preset definitions, rule
// sets, node and subscription defaults and credentials are independent settings.
func (s *Store) ResetRoutingRules() ([]model.RoutingRule, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	for _, stmt := range []string{`DELETE FROM routing_rules`,
		`UPDATE nodes SET payload=json_set(payload,'$.ruleIds',json('[]')) WHERE json_array_length(payload,'$.ruleIds')>0`,
		`UPDATE subscriptions SET payload=json_set(payload,'$.ruleIds',json('[]')) WHERE json_array_length(payload,'$.ruleIds')>0`} {
		if _, err = tx.Exec(stmt); err != nil {
			return nil, err
		}
	}
	rule := defaultRoute()
	if _, err = tx.Exec(`INSERT INTO routing_rules(id,priority,payload) VALUES(?,?,?)`, rule.ID, rule.Priority, string(mustMarshal(rule))); err != nil {
		return nil, err
	}
	return []model.RoutingRule{rule}, tx.Commit()
}
