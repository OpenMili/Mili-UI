package api

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/openmili/openmili-vpn/internal/model"
)

func TestSubscriptionIntervalEditKeepsCountersAndRecalculatesDates(t *testing.T) {
	st, h := testHandlerWithNode(t)
	cfg, err := st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	now := cfg.LocalTime(time.Now())
	due := now.AddDate(0, 0, 5).Format(time.DateOnly)
	s := model.Subscription{ID: "policy", Name: "policy", Token: "cycle-test", NodeIds: []string{"node-1"}, Enabled: true, UsedUpGB: 2.5, UsedDownGB: 3.75, QuotaPerCycleGB: 20, CyclePolicy: model.CycleResetPolicy{Enabled: true, IntervalDays: 10, CurrentCycle: 3, MaxCycles: 6, NextResetAt: &due, ResetTrafficOnCycle: true}}
	if err = st.SaveSubscription(s); err != nil {
		t.Fatal(err)
	}
	put := func(code int) {
		t.Helper()
		res := requestConfig(t, h, "PUT", "/api/v1/subscriptions/"+s.ID, s, code)
		if code == 200 {
			if err := json.Unmarshal(res.Body.Bytes(), &s); err != nil {
				t.Fatal(err)
			}
		}
	}
	s.CyclePolicy.CurrentCycle = 1
	s.CyclePolicy.NextResetAt = nil
	s.CyclePolicy.MaxCycles = 2
	put(400)
	s.CyclePolicy.MaxCycles = 5
	put(200)
	if s.CyclePolicy.CurrentCycle != 3 || s.CyclePolicy.NextResetAt == nil || *s.CyclePolicy.NextResetAt != due {
		t.Fatal("ordinary edit changed the active schedule")
	}
	s.CyclePolicy.IntervalDays = 7
	s.CyclePolicy.MaxCycles = 1
	put(200)
	check := func(days int) {
		t.Helper()
		policy := s.CyclePolicy
		if policy.CurrentCycle != 1 || policy.NextResetAt == nil || *policy.NextResetAt != now.AddDate(0, 0, days).Format(time.DateOnly) || s.UsedUpGB != 2.5 || s.UsedDownGB != 3.75 || !s.Enabled {
			t.Fatalf("bad cycle or counters: %+v", policy)
		}
	}
	check(7)
	s.CyclePolicy.Enabled = false
	put(200)
	if s.CyclePolicy.NextResetAt != nil {
		t.Fatal("disabled cycle retained a scheduled reset")
	}
	s.CyclePolicy.Enabled = true
	s.CyclePolicy.IntervalDays = 14
	s.CyclePolicy.NextResetAt = &due
	put(200)
	check(14)
}
