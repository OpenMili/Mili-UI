package routing

import (
	"cmp"
	"slices"
	"strconv"

	"github.com/openmili/openmili-vpn/internal/model"
)

// A rule can follow an existing subscription / node default on upgraded panels.
// New lists are flat: named rules first, then the two defaults, then direct.
const (
	SubscriptionDefault = 1
	NodeDefault         = 2
)

func Ordered(rules []model.RoutingRule) []model.RoutingRule {
	ordered := slices.Clone(rules)
	slices.SortStableFunc(ordered, func(a, b model.RoutingRule) int {
		return cmp.Or(cmp.Compare(a.Priority, b.Priority), cmp.Compare(a.ID, b.ID))
	})
	return ordered
}

// Walk is the execution order shared by the compiler and the route tester.
// Each implicit binding is evaluated once, even when a group has no rules.
func Walk(rules []model.RoutingRule, visit func(model.RoutingRule) bool, fallback func(int) bool) {
	next := SubscriptionDefault
	defaults := func(through int) bool {
		for next <= through && next <= NodeDefault {
			if fallback(next) {
				return true
			}
			next++
		}
		return false
	}
	for _, r := range Ordered(rules) {
		if defaults(r.AfterDefaults) || (r.Enabled && visit(r)) {
			return
		}
	}
	defaults(NodeDefault)
}

func MatchesNode(rule model.RoutingRule, node model.ProxyNode) bool {
	switch rule.Tier {
	case "node":
		return slices.Contains(rule.TargetIds, node.ID)
	case "port":
		return slices.Contains(rule.TargetIds, strconv.Itoa(node.Port))
	}
	return false
}
