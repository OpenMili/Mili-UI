package store

import (
	"github.com/openmili/openmili-vpn/internal/model"
	"testing"
	"time"
)

func TestTrafficPeriodAndRuleIsolation(t *testing.T) {
	st, _, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	if e = st.SaveNode(model.ProxyNode{ID: "node-1", Port: 24443, Enabled: true}); e != nil {
		t.Fatal(e)
	}
	s := model.PanelSettings{Timezone: "Asia/Shanghai", BillingResetDay: 5, AutoSuspendOnQuota: true, MonthlyQuotaGB: 100}
	now := time.Date(2026, 12, 4, 16, 0, 0, 0, time.UTC)
	if s.PeriodStart(now) != "2026-12-05" || s.PeriodStart(now.Add(-time.Minute)) != "2026-11-05" {
		t.Fatal("wrong time zone or period")
	}
	for _, id := range []string{"one", "two"} {
		if err := st.SaveRoutingRule(model.RoutingRule{ID: id, OutboundTag: "same", Enabled: true, Tier: "global"}); err != nil {
			t.Fatal(err)
		}
	}
	if e = st.RecordTraffic(nil, nil, nil, UsageBucket{Minute: now.Unix()/60 - 1, Down: 15 << 30}); e != nil {
		t.Fatal(e)
	}
	if e = st.RecordTraffic(map[string][2]int64{"node-1": {0, 98 << 30}}, nil, map[string]int64{"one": 1, "one => same": 1}, UsageBucket{Minute: now.Unix() / 60, Down: 98 << 30}); e != nil {
		t.Fatal(e)
	}
	if e = st.DeleteNode("node-1"); e != nil {
		t.Fatal(e)
	}
	up, down, e := st.PeriodUsage(s, now)
	if e != nil || up != 0 || down != 98 || !s.Protect(up, down) || s.Protect(0, 97.999999) {
		t.Fatal(up, down, e)
	}
	_, v, e := st.PeriodUsage(s, now.AddDate(0, 1, 0))
	if e != nil || v != 0 {
		t.Fatal("previous period leaked")
	}
	rules, _ := st.ListRoutingRules()
	for _, r := range rules {
		if r.ID == "one" && r.HitCount != 1 || r.ID == "two" && r.HitCount != 0 {
			t.Fatal("incorrectly attributed hit", r)
		}
	}
	rows, e := st.History(now, 24)
	if e != nil || len(rows) != 2 {
		t.Fatal(e, rows)
	}
	backup, e := st.ExportBackupJSON()
	if e != nil {
		t.Fatal(e)
	}
	copy, _, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer copy.Close()
	if e = copy.ImportBackupJSON(backup); e != nil {
		t.Fatal(e)
	}
	_, down, e = copy.PeriodUsage(s, now)
	if e != nil || down != 98 {
		t.Fatal(down, e)
	}
}
