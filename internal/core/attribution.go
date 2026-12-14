package core

import (
	"strings"

	"github.com/openmili/openmili-vpn/internal/inbound"
	"github.com/openmili/openmili-vpn/internal/model"
	"github.com/openmili/openmili-vpn/internal/routing"
)

// Only accept named identities carried by a single predicate, never an outbound label.
func identity(description string) (string, string, string) {
	left, _, _ := strings.Cut(description, " => ")
	user, tag := "", ""
	// The HTTP alias and canonical name refer to the same subscriber only if they round-trip.
	if _, rest, ok := strings.Cut(left, "auth_user=[sub:"); ok {
		id, _, _ := strings.Cut(rest, " ")
		pair := "auth_user=[sub:" + id + " " + inbound.SubscriptionLogin("http", id) + "]"
		left = strings.Replace(left, pair, "auth_user=sub:"+id, 1)
	}
	var fields []string
	for _, f := range strings.Fields(left) {
		switch {
		case strings.HasPrefix(f, "auth_user=sub:"):
			user = strings.TrimPrefix(f, "auth_user=sub:")
		case strings.HasPrefix(f, "inbound="):
			tag = strings.TrimPrefix(f, "inbound=")
		default:
			fields = append(fields, f)
		}
	}
	return user, tag, strings.Join(fields, " ")
}
func matchSignature(r model.RoutingRule) string {
	typ, values := r.MatchType, r.MatchValues
	if len(values) == 0 {
		return ""
	}
	if typ == "geoip" || typ == "geosite" {
		typ = "rule_set"
		values = make([]string, len(r.MatchValues))
		for i, v := range r.MatchValues {
			values[i] = r.MatchType + "-" + v
		}
	}
	if len(values) == 1 {
		return typ + "=" + values[0]
	}
	if len(values) > 3 && (typ == "ip_cidr" || typ == "domain_suffix") {
		return typ + "=[" + strings.Join(values[:3], " ") + "...]"
	}
	return typ + "=[" + strings.Join(values, " ") + "]"
}

type matchKey struct{ scope, subject, matcher, destination string }

func counterIndex(rules []model.RoutingRule, nodes map[string]model.ProxyNode) map[matchKey]string {
	tags := map[string]string{}
	for tag, n := range nodes {
		tags[n.ID] = tag
	}
	out := map[matchKey]string{}
	for _, r := range rules {
		if !r.Enabled {
			continue
		}
		sig := matchSignature(r)
		if sig == "" {
			continue
		}
		ids := r.TargetIds
		if r.Tier == "port" {
			var nodeIDs []string
			for _, n := range nodes {
				if routing.MatchesNode(r, n) {
					nodeIDs = append(nodeIDs, n.ID)
				}
			}
			ids = nodeIDs
			r.Tier = "node"
		}
		if r.Tier == "global" {
			ids = []string{""}
		}
		for _, id := range ids {
			if r.Tier == "node" {
				id = tags[id]
				if id == "" {
					continue
				}
			}
			k := matchKey{r.Tier, id, sig, r.OutboundTag}
			if _, exists := out[k]; exists {
				out[k] = ""
			} else {
				out[k] = r.ID
			}
		}
	}
	return out
}
