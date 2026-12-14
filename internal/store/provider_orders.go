package store

import (
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/openmili/openmili-vpn/internal/model"
	"github.com/openmili/openmili-vpn/internal/providers"
)

var ErrProviderOrderConflict = errors.New("provider event conflicts with the known order")

func (s *Store) ListProviderOrders() ([]model.ProviderOrder, error) {
	return listTable[model.ProviderOrder](s, `SELECT payload FROM provider_orders ORDER BY rowid DESC`)
}

func (s *Store) GetProviderOrder(id string) (model.ProviderOrder, error) {
	return getByID[model.ProviderOrder](s, "provider_orders", id)
}

func (s *Store) SavePendingOrder(order model.ProviderOrder) (model.ProviderOrder, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	payload, err := json.Marshal(order)
	if err != nil {
		return order, err
	}
	result, err := s.db.Exec(`INSERT INTO provider_orders(id, payload) VALUES(?, ?) ON CONFLICT(id) DO NOTHING`, order.ID, string(payload))
	if err != nil {
		return order, err
	}
	inserted, err := result.RowsAffected()
	if err != nil || inserted > 0 {
		return order, err
	}
	existing, err := getJSONRow[model.ProviderOrder](s.db, `SELECT payload FROM provider_orders WHERE id = ?`, order.ID)
	if err == nil && (existing.Offer.SkuID != order.Offer.SkuID || existing.ParentOrderID != order.ParentOrderID || existing.BindNodeID != order.BindNodeID) {
		return existing, ErrProviderOrderConflict
	}
	return existing, err
}

func (s *Store) HasProviderEvent(id string) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var exists bool
	err := s.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM webhook_events WHERE id = ?)`, id).Scan(&exists)
	return exists, err
}

func (s *Store) RecordProviderEvent(ev model.PartnerWebhookEvent) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return insertProviderEvent(s.db, ev)
}

func (s *Store) ListProviderLedger() ([]model.PartnerWebhookEvent, error) {
	return listTable[model.PartnerWebhookEvent](s, `SELECT payload FROM webhook_events WHERE json_extract(payload, '$.partnerId') IS NOT NULL ORDER BY occurred_at DESC, id DESC`)
}

func insertProviderEvent(db interface {
	Exec(string, ...any) (sql.Result, error)
}, ev model.PartnerWebhookEvent) (bool, error) {
	data, err := json.Marshal(ev)
	if err != nil {
		return false, err
	}
	result, err := db.Exec(`INSERT INTO webhook_events(id, occurred_at, payload) VALUES(?, ?, ?) ON CONFLICT(id) DO NOTHING`, ev.ID, ev.OccurredAt, string(data))
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count == 1, err
}

// ApplyProviderEvent commits the verified event, order and routing inventory together.
func (s *Store) ApplyProviderEvent(ev model.PartnerWebhookEvent, allocations []providers.Allocation) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	order, err := getJSONRow[model.ProviderOrder](tx, `SELECT payload FROM provider_orders WHERE id = ?`, ev.OrderID)
	if err != nil {
		return false, err
	}
	if order.Offer.SkuID != ev.SkuID {
		return false, ErrProviderOrderConflict
	}
	inserted, err := insertProviderEvent(tx, ev)
	if err != nil || !inserted {
		return false, err
	}
	if ev.Event == "usage.settled" || ev.OccurredAt < order.LastEventAt || order.Status == "refunded" {
		return false, tx.Commit()
	}
	target := order
	if order.ParentOrderID != "" {
		target, err = getJSONRow[model.ProviderOrder](tx, `SELECT payload FROM provider_orders WHERE id = ?`, order.ParentOrderID)
		if err != nil {
			return false, err
		}
		if target.Status == "refunded" || ev.OccurredAt < target.LastEventAt {
			return false, tx.Commit()
		}
	}
	if ev.IsRefund() {
		// A refund of a renewal cancels that checkout without revoking the original term.
		if order.ParentOrderID != "" {
			order.Status, order.LastEventAt = "refunded", ev.OccurredAt
			if err := saveProviderOrderTx(tx, order); err != nil {
				return false, err
			}
			return false, tx.Commit()
		}
		if err := refundAllocations(tx, target.ID); err != nil {
			return false, err
		}
		target.Status = "refunded"
	} else {
		if len(allocations) == 0 {
			return false, ErrProviderOrderConflict
		}
		if err := replaceProviderAllocations(tx, target, allocations, target.Status == "pending"); err != nil {
			return false, err
		}
		target.Status = "active"
	}
	target.LastEventAt = ev.OccurredAt
	if err := saveProviderOrderTx(tx, target); err != nil {
		return false, err
	}
	if order.ParentOrderID != "" {
		order.Status, order.LastEventAt = target.Status, target.LastEventAt
		if err := saveProviderOrderTx(tx, order); err != nil {
			return false, err
		}
	}
	return true, tx.Commit()
}

func (s *Store) RefreshProviderAllocations(orderID string, allocations []providers.Allocation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	order, err := getJSONRow[model.ProviderOrder](tx, `SELECT payload FROM provider_orders WHERE id = ?`, orderID)
	if err != nil {
		return err
	}
	if order.Status != "active" || len(allocations) == 0 {
		return ErrProviderOrderConflict
	}
	if err := replaceProviderAllocations(tx, order, allocations, false); err != nil {
		return err
	}
	return tx.Commit()
}

func saveProviderOrderTx(tx *sql.Tx, order model.ProviderOrder) error {
	payload, err := json.Marshal(order)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`UPDATE provider_orders SET payload = ? WHERE id = ?`, string(payload), order.ID)
	return err
}

func refundAllocations(tx *sql.Tx, orderID string) error {
	if _, err := tx.Exec(`DELETE FROM outbounds WHERE json_extract(payload, '$.providerOrderId') = ?`, orderID); err != nil {
		return err
	}
	_, err := tx.Exec(`UPDATE provisioned_proxies SET payload = json_set(payload, '$.status', 'refunded') WHERE json_extract(payload, '$.orderId') = ?`, orderID)
	return err
}

func replaceProviderAllocations(tx *sql.Tx, order model.ProviderOrder, allocations []providers.Allocation, bind bool) error {
	if _, err := tx.Exec(`DELETE FROM outbounds WHERE json_extract(payload, '$.providerOrderId') = ?`, order.ID); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE provisioned_proxies SET payload = json_set(payload, '$.status', 'unavailable') WHERE json_extract(payload, '$.orderId') = ?`, order.ID); err != nil {
		return err
	}
	for i, allocation := range allocations {
		proxy, outbound := providers.ProvisionAllocation(order, allocation)
		a, err := json.Marshal(proxy)
		if err != nil {
			return err
		}
		b, err := json.Marshal(outbound)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO provisioned_proxies(id,payload) VALUES(?,?) ON CONFLICT(id) DO UPDATE SET payload=excluded.payload`, proxy.ID, string(a)); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO outbounds(id,sort_order,payload) VALUES(?,(SELECT COALESCE(MAX(sort_order),0)+1 FROM outbounds),?)`, outbound.ID, string(b)); err != nil {
			return err
		}
		if bind && i == 0 && order.BindNodeID != "" {
			if _, err := tx.Exec(`UPDATE nodes SET payload=json_set(payload,'$.outboundTag',?) WHERE id=?`, outbound.Tag, order.BindNodeID); err != nil {
				return err
			}
		}
	}
	return nil
}
