package routing

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/openmili/openmili-vpn/internal/model"
)

// Rules with the same members share one runtime-only URL test group. The
// server derives its name so a submitted tag cannot redirect other rules.
const AutoPrefix = "om-route-auto-"

func SetExits(r *model.RoutingRule) error {
	if len(r.OutboundTags) == 0 {
		return nil
	}
	if len(r.OutboundTags) < 2 || len(r.OutboundTags) > 64 {
		return errors.New("choose 2-64 distinct outbounds")
	}
	seen := map[string]bool{"": true, "direct": true, "block": true}
	for _, tag := range r.OutboundTags {
		if seen[tag] || tag != strings.TrimSpace(tag) || strings.HasPrefix(tag, AutoPrefix) {
			return errors.New("invalid group member")
		}
		seen[tag] = true
	}
	tags := slices.Clone(r.OutboundTags)
	slices.Sort(tags)
	encoded, _ := json.Marshal(tags)
	sum := sha256.Sum256(encoded)
	r.OutboundTag = fmt.Sprintf("%s%x", AutoPrefix, sum[:10])
	return nil
}

// The editor requires all choices to exist when a group is saved. An already
// saved group can continue with remaining members after an outbound is removed.
func ActiveExits(r model.RoutingRule, types map[string]string) []string {
	tag := r.OutboundTag
	if len(r.OutboundTags) == 0 || SetExits(&r) != nil || tag != r.OutboundTag || types[tag] != "" {
		return nil
	}
	var members []string
	for _, id := range r.OutboundTags {
		if kind := types[id]; kind != "" && kind != "urltest" && kind != "selector" {
			members = append(members, id)
		}
	}
	return members
}
func ExitsAvailable(r model.RoutingRule, types map[string]string) bool {
	if len(r.OutboundTags) == 0 {
		return types[r.OutboundTag] != ""
	}
	return len(ActiveExits(r, types)) == len(r.OutboundTags)
}
