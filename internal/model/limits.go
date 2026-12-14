package model

import (
	"errors"
	"math"
	"strings"
	"time"
	_ "time/tzdata"
)

func ValidateSubscriptionTemplates(items []SubscriptionTemplate) error {
	if len(items) > 32 {
		return errors.New("too many templates")
	}
	names := map[string]bool{}
	for i := range items {
		v := &items[i]
		v.Name = strings.TrimSpace(v.Name)
		v.Group = strings.TrimSpace(v.Group)
		if v.Name == "" || names[v.Name] || len([]rune(v.Name)) > 48 || len([]rune(v.Group)) > 48 || strings.ContainsAny(v.Name+v.Group, "\r\n\x00") || v.Quota < 0 || v.Days < 0 || v.Days > 36500 || v.CycleDays < 0 || v.CycleDays > 3650 || v.MaxCycles < 0 || v.MaxCycles > 10000 || len(v.NodeIds) < 1 || len(v.NodeIds) > 1000 {
			return errors.New("invalid or duplicate subscription template")
		}
		names[v.Name] = true
		seen := map[string]bool{}
		for _, id := range v.NodeIds {
			if id == "" || seen[id] || len(id) > 256 {
				return errors.New("invalid template line")
			}
			seen[id] = true
		}
	}
	return nil
}

func (s PanelSettings) LocalTime(t time.Time) time.Time {
	if s.Timezone != "" {
		if loc, e := time.LoadLocation(s.Timezone); e == nil {
			return t.In(loc)
		}
	}
	return t
}
func (s PanelSettings) PeriodStart(now time.Time) string {
	t := s.LocalTime(now)
	day := max(1, min(s.BillingResetDay, 28))
	d := time.Date(t.Year(), t.Month(), day, 0, 0, 0, 0, t.Location())
	if t.Before(d) {
		d = d.AddDate(0, -1, 0)
	}
	return d.Format(time.DateOnly)
}

// Compare unrounded traffic. Round only for display.
func Billed(up, down float64, mode string) float64 {
	n := math.Max(up, down)
	if mode == "bidirectional" {
		n *= 2
	}
	return n
}
func (s PanelSettings) Protect(up, down float64) bool {
	return s.AutoSuspendOnQuota && s.MonthlyQuotaGB > 0 && Billed(up, down, s.BillingMode) >= s.MonthlyQuotaGB*0.98
}
func (c *CycleResetPolicy) Prepare(now time.Time) error {
	if !c.Enabled {
		return nil
	}
	if c.IntervalDays < 1 || c.IntervalDays > 3650 || c.MaxCycles < 0 || c.MaxCycles > 10000 || c.CurrentCycle < 0 || c.CurrentCycle > 10000000 {
		return errors.New("invalid reset interval or cycle count")
	}
	if c.CurrentCycle == 0 {
		c.CurrentCycle = 1
	}
	if c.NextResetAt == nil || *c.NextResetAt == "" {
		v := now.AddDate(0, 0, c.IntervalDays).Format(time.DateOnly)
		c.NextResetAt = &v
	}
	if _, err := time.Parse(time.DateOnly, *c.NextResetAt); err != nil {
		return errors.New("invalid next reset date")
	}
	return nil
}

// Preserve calendar dates across downtime and daylight-saving changes.
func (c *CycleResetPolicy) Advance(now time.Time) (reset, final bool) {
	if !c.Enabled || c.NextResetAt == nil || *c.NextResetAt == "" {
		return false, false
	}
	due, err := time.Parse(time.DateOnly, *c.NextResetAt)
	if err != nil {
		return false, true
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	if today.Before(due) {
		return false, false
	}
	days := max(1, min(c.IntervalDays, 3650))
	steps := int((today.Unix()-due.Unix())/86400)/days + 1
	c.CurrentCycle = max(1, c.CurrentCycle)
	if c.MaxCycles > 0 && steps > c.MaxCycles-c.CurrentCycle {
		return false, true
	}
	c.CurrentCycle += steps
	next := due.AddDate(0, 0, steps*days).Format(time.DateOnly)
	c.NextResetAt = &next
	return c.ResetTrafficOnCycle, false
}
func (s *Subscription) Validate(now time.Time) error {
	s.Name = strings.TrimSpace(s.Name)
	s.Group = strings.TrimSpace(s.Group)
	if s.Name == "" || len([]rune(s.Name)) > 128 || len([]rune(s.Group)) > 48 || strings.ContainsAny(s.Name+s.Group, "\r\n\x00") || s.QuotaPerCycleGB < 0 {
		return errors.New("invalid name, group or quota")
	}
	if s.ExpiresAt != "" {
		if _, err := time.Parse(time.DateOnly, s.ExpiresAt); err != nil {
			return errors.New("invalid expiry date")
		}
	}
	return s.CyclePolicy.Prepare(now)
}

// Disabled without an automatic reason means manually suspended.
func (s *Subscription) Evaluate(mode string, now time.Time) bool {
	before := *s
	manual := !s.Enabled && s.PauseReason == ""
	reset, end := s.CyclePolicy.Advance(now)
	if reset {
		s.UsedUpGB, s.UsedDownGB = 0, 0
	}
	switch {
	case manual:
		s.PauseReason = ""
	case end || (s.ExpiresAt != "" && now.Format(time.DateOnly) > s.ExpiresAt):
		s.PauseReason = "expired"
	case s.QuotaPerCycleGB > 0 && Billed(s.UsedUpGB, s.UsedDownGB, mode) >= s.QuotaPerCycleGB:
		s.PauseReason = "quota"
	default:
		s.PauseReason = ""
	}
	s.Enabled = !manual && s.PauseReason == ""
	return before.Enabled != s.Enabled || before.PauseReason != s.PauseReason || before.CyclePolicy != s.CyclePolicy || reset
}

// Deadline is exclusive. The date printed on the subscription is inclusive.
func (s Subscription) Deadline(loc *time.Location) time.Time {
	var end time.Time
	if d, e := time.ParseInLocation(time.DateOnly, s.ExpiresAt, loc); e == nil {
		end = d.AddDate(0, 0, 1)
	}
	c := s.CyclePolicy
	if c.Enabled && c.NextResetAt != nil && c.MaxCycles > 0 {
		if d, e := time.ParseInLocation(time.DateOnly, *c.NextResetAt, loc); e == nil {
			d = d.AddDate(0, 0, max(0, min(10000, c.MaxCycles-max(1, c.CurrentCycle)))*max(1, min(3650, c.IntervalDays)))
			if end.IsZero() || d.Before(end) {
				end = d
			}
		}
	}
	return end
}
func (s *Subscription) Extend(days int, now time.Time) error {
	if days < 1 || days > 3650 {
		return errors.New("renewal must be 1–3650 days")
	}
	base := s.Deadline(now.Location())
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	if base.IsZero() {
		return errors.New("set an expiry date before extending an unlimited subscription")
	}
	if base.Before(today) {
		base = today
	}
	until := base.AddDate(0, 0, days-1)
	if until.Year() > 9999 {
		return errors.New("expiry outside supported range")
	}
	s.ExpiresAt = until.Format(time.DateOnly)
	// The explicit end date now includes any previously remaining cycles.
	if s.CyclePolicy.Enabled && s.CyclePolicy.MaxCycles > 0 {
		s.CyclePolicy.MaxCycles = 0
	}
	return nil
}
