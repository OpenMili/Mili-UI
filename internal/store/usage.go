package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/openmili/openmili-vpn/internal/model"
)

// ApplyTraffic uses the stored counters as the base, leaving configuration fields untouched.
func (s *Store) ApplyTraffic(nodes, subscriptions map[string][2]int64, ruleHits map[string]int64) error {
	var b UsageBucket
	b.Minute = time.Now().Unix() / 60
	for _, v := range nodes {
		b.Up += v[0]
		b.Down += v[1]
	}
	return s.RecordTraffic(nodes, subscriptions, ruleHits, b)
}
func (s *Store) RecordTraffic(nodes, subscriptions map[string][2]int64, ruleHits map[string]int64, b UsageBucket) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := addUsage(tx, "nodes", nodes); err != nil {
		return err
	}
	if err := addUsage(tx, "subscriptions", subscriptions); err != nil {
		return err
	}
	if err := writeBucket(tx, b); err != nil {
		return err
	}
	// Only exact, unambiguous rule IDs may receive hits. Never infer identity from an outbound substring.
	for id, count := range ruleHits {
		if id == "" || count <= 0 {
			continue
		}
		if _, err := tx.Exec(`UPDATE routing_rules SET payload=json_set(payload,'$.hitCount',COALESCE(json_extract(payload,'$.hitCount'),0)+?) WHERE id=?`, count, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func addUsage(tx *sql.Tx, table string, values map[string][2]int64) error {
	const gibibyte = 1 << 30
	sql := `UPDATE ` + table + ` SET payload=json_set(payload,
		'$.usedUpGB', COALESCE(json_extract(payload,'$.usedUpGB'),0)+?,
		'$.usedDownGB', COALESCE(json_extract(payload,'$.usedDownGB'),0)+?) WHERE id=?`
	for id, delta := range values {
		if _, err := tx.Exec(sql, float64(delta[0])/gibibyte, float64(delta[1])/gibibyte, id); err != nil {
			return err
		}
	}
	return nil
}

// MutateNode applies a field-level operation to the latest row inside a transaction.
func (s *Store) MutateNode(id string, mutate func(*model.ProxyNode) bool) (model.ProxyNode, bool, error) {
	nodes, changed, err := s.MutateNodes([]string{id}, mutate)
	if err != nil {
		return model.ProxyNode{}, false, err
	}
	return nodes[0], changed, nil
}

// MutateNodes keeps a batch atomic and preserves live traffic counters and credentials.
func (s *Store) MutateNodes(ids []string, mutate func(*model.ProxyNode) bool) ([]model.ProxyNode, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback()
	nodes := make([]model.ProxyNode, 0, len(ids))
	changed := false
	for _, id := range ids {
		node, err := getJSONRow[model.ProxyNode](tx, `SELECT payload FROM nodes WHERE id=?`, id)
		if err != nil {
			return nil, false, err
		}
		dirty := mutate(&node)
		nodes = append(nodes, node)
		if !dirty {
			continue
		}
		data, err := json.Marshal(node)
		if err != nil {
			return nil, false, err
		}
		result, err := tx.Exec(`UPDATE nodes SET payload=? WHERE id=?`, string(data), id)
		if err != nil {
			return nil, false, err
		}
		if count, err := result.RowsAffected(); err != nil || count != 1 {
			return nil, false, errors.Join(err, ErrNotFound)
		}
		changed = true
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	return nodes, changed, nil
}
