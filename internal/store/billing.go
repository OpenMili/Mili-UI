package store

import (
	"database/sql"
	"github.com/openmili/openmili-vpn/internal/model"
	"time"
)

// The panel's own aggregate proxy traffic is independent of per-user counters.
// Store UTC minute buckets. Billing periods can be recomputed for a changed day or timezone.
type UsageBucket struct {
	Minute int64 `json:"minute"`
	Up     int64 `json:"up"`
	Down   int64 `json:"down"`
}

func (s *Store) PeriodUsage(settings model.PanelSettings, now time.Time) (float64, float64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	t := settings.LocalTime(now)
	start, e := time.ParseInLocation(time.DateOnly, settings.PeriodStart(t), t.Location())
	if e != nil {
		return 0, 0, e
	}
	var up, down float64
	e = s.db.QueryRow(`SELECT total(up_bytes),total(down_bytes) FROM traffic_history WHERE minute BETWEEN ? AND ?`, start.Unix()/60, now.Unix()/60).Scan(&up, &down)
	return up / (1 << 30), down / (1 << 30), e
}
func (s *Store) History(now time.Time, hours int) ([]UsageBucket, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	end := now.Unix() / 60
	step := int64(1)
	if hours > 1 {
		step = 15
	}
	if hours > 24 {
		step = 60
	}
	rows, err := s.db.Query(`SELECT minute/?*?,sum(up_bytes),sum(down_bytes) FROM traffic_history WHERE minute BETWEEN ? AND ? GROUP BY minute/? ORDER BY 1`, step, step, end-int64(hours*60)+1, end, step)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UsageBucket{}
	for rows.Next() {
		var b UsageBucket
		if err := rows.Scan(&b.Minute, &b.Up, &b.Down); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
func writeBucket(tx *sql.Tx, b UsageBucket) error {
	if b.Up < 0 || b.Down < 0 || b.Up+b.Down == 0 {
		return nil
	}
	if _, err := tx.Exec(`INSERT INTO traffic_history VALUES(?,?,?) ON CONFLICT(minute) DO UPDATE SET up_bytes=up_bytes+excluded.up_bytes,down_bytes=down_bytes+excluded.down_bytes`, b.Minute, b.Up, b.Down); err != nil {
		return err
	}
	_, err := tx.Exec(`DELETE FROM traffic_history WHERE minute<?`, b.Minute-62*1440)
	return err
}
