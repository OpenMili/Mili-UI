package model

import (
	"testing"
	"time"
)

func TestCatchUpAndPreservePause(t *testing.T) {
	cfg := PanelSettings{Timezone: "America/Los_Angeles"}
	now := cfg.LocalTime(time.Date(2026, 3, 21, 13, 0, 0, 0, time.UTC))
	date := "2026-03-07"
	s := Subscription{Enabled: true, Name: "test", UsedDownGB: 10, QuotaPerCycleGB: 8, CyclePolicy: CycleResetPolicy{IntervalDays: 7, CurrentCycle: 1, Enabled: true, NextResetAt: &date, ResetTrafficOnCycle: true}}
	s.Evaluate("unidirectional", now)
	if !s.Enabled || s.CyclePolicy.CurrentCycle != 4 || *s.CyclePolicy.NextResetAt != "2026-03-28" || s.UsedDownGB != 0 {
		t.Fatalf("bad catchup %+v", s)
	}
	s.Enabled = false
	s.Evaluate("unidirectional", now.AddDate(0, 0, 7))
	if s.Enabled || s.PauseReason != "" {
		t.Fatal("manual pause lost")
	}
	s.Enabled = true
	s.UsedDownGB = 4
	s.Evaluate("bidirectional", now)
	if s.Enabled || s.PauseReason != "quota" {
		t.Fatal("over quota not suspended")
	}
	s.Evaluate("bidirectional", now.AddDate(0, 0, 14))
	if !s.Enabled || s.PauseReason != "" {
		t.Fatal("quota reset did not restore access")
	}
}
func TestFinalExpiryIsNotReset(t *testing.T) {
	d := "2030-03-02"
	now := time.Date(2030, 3, 2, 0, 0, 0, 0, time.UTC)
	s := Subscription{Enabled: true, CyclePolicy: CycleResetPolicy{Enabled: true, NextResetAt: &d, IntervalDays: 30, CurrentCycle: 1, MaxCycles: 1}}
	s.Evaluate("", now)
	if s.Enabled || s.PauseReason != "expired" {
		t.Fatal("last cycle not enforced")
	}
	if e := s.Extend(1, now); e != nil {
		t.Fatal(e)
	}
	s.Evaluate("", now)
	if !s.Enabled || s.ExpiresAt != "2030-03-02" {
		t.Fatal(s)
	}
	s.Evaluate("", now.AddDate(0, 0, 1))
	if s.Enabled {
		t.Fatal("inclusive expiry boundary")
	}
}
