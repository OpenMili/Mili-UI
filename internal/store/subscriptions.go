package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/openmili/openmili-vpn/internal/model"
	"slices"
)

// MutateSubscriptions reads current counters inside the same transaction as the update.
// A nil selection is reserved for the scheduler. An empty non-nil selection changes nothing.
func (s *Store) MutateSubscriptions(ids []string, update subscriptionUpdate) ([]model.Subscription, bool, error) {
	return s.mutateSubscriptions(ids, func(*sql.Tx) (subscriptionUpdate, error) { return update, nil })
}

type subscriptionUpdate func(*model.Subscription) (bool, error)

func (s *Store) mutateSubscriptions(ids []string, prepare func(*sql.Tx) (subscriptionUpdate, error)) ([]model.Subscription, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback()
	update, err := prepare(tx)
	if err != nil {
		return nil, false, err
	}
	var items []model.Subscription
	if ids == nil {
		items, err = listJSONRows[model.Subscription](tx, `SELECT payload FROM subscriptions ORDER BY sort_order,id`)
		if err != nil {
			return nil, false, err
		}
	} else {
		seen := map[string]bool{}
		for _, id := range ids {
			if id == "" || seen[id] {
				return nil, false, errors.New("invalid or duplicate subscription")
			}
			seen[id] = true
			item, e := getJSONRow[model.Subscription](tx, `SELECT payload FROM subscriptions WHERE id=?`, id)
			if e != nil {
				return nil, false, e
			}
			items = append(items, item)
		}
	}
	changed := false
	for i := range items {
		previous := slices.Clone(items[i].NodeIds)
		dirty, e := update(&items[i])
		if e != nil {
			return nil, false, e
		}
		if !dirty {
			continue
		}
		data, e := json.Marshal(items[i])
		if e != nil {
			return nil, false, e
		}
		if _, e = tx.Exec(`UPDATE subscriptions SET payload=? WHERE id=?`, string(data), items[i].ID); e != nil {
			return nil, false, e
		}
		if !slices.Equal(previous, items[i].NodeIds) {
			if err := pauseDetached(tx, previous, items[i].NodeIds); err != nil {
				return nil, false, err
			}
		}
		changed = true
	}
	return items, changed, tx.Commit()
}

// A listener that relied on subscription credentials must not become anonymous
// when its last binding is removed. Keep the pause and the unlink atomic.
func pauseDetached(tx *sql.Tx, previous, remaining []string) error {
	for _, id := range previous {
		if slices.Contains(remaining, id) {
			continue
		}
		_, e := tx.Exec(`UPDATE nodes SET payload=json_set(payload,'$.enabled',json('false'),'$.pauseReason','')
   WHERE id=? AND json_extract(payload,'$.protocol') IN ('http','socks5')
   AND COALESCE(json_extract(payload,'$.credentials.authEnabled'),0)=0
   AND NOT EXISTS(SELECT 1 FROM subscriptions s, json_each(s.payload,'$.nodeIds') n WHERE n.value=?)`, id, id)
		if e != nil {
			return e
		}
	}
	return nil
}
func (s *Store) DeleteSubscription(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, e := s.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	item, e := getJSONRow[model.Subscription](tx, `SELECT payload FROM subscriptions WHERE id=?`, id)
	if e != nil {
		return e
	}
	if _, e = tx.Exec(`DELETE FROM subscriptions WHERE id=?`, id); e != nil {
		return e
	}
	if e = pauseDetached(tx, item.NodeIds, nil); e != nil {
		return e
	}
	return tx.Commit()
}
