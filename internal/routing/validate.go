package routing

import (
	"errors"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/openmili/openmili-vpn/internal/model"
)

var setName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.@!-]{0,127}$`)
var domainName = regexp.MustCompile(`^[\pL\pN_][\pL\pN_.-]*$`)

func portNumber(v string) (string, bool) {
	n, err := strconv.ParseUint(v, 10, 16)
	return strconv.FormatUint(n, 10), err == nil && n != 0
}

// A pasted website URL represents a hostname, never a path or credentials.
func domainSuffix(v string) string {
	if strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://") {
		u, e := url.Parse(v)
		if e != nil || u.User != nil {
			return ""
		}
		v = u.Hostname()
	}
	v = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(v, "*."), "."), ".")
	if len(v) > 253 || !domainName.MatchString(v) || strings.Contains(v, "..") {
		return ""
	}
	if _, err := netip.ParseAddr(v); err == nil {
		return ""
	}
	return v
}

func Normalize(r *model.RoutingRule) error {
	r.Name = strings.TrimSpace(r.Name)
	r.OutboundTag = strings.TrimSpace(r.OutboundTag)
	if err := SetExits(r); err != nil {
		return err
	}
	if r.Name == "" || len(r.Name) > 512 || r.OutboundTag == "" {
		return errors.New("invalid rule name or outbound")
	}
	targets := make([]string, 0, len(r.TargetIds))
	seen := map[string]bool{}
	switch r.Tier {
	case "global":
		if len(r.TargetIds) != 0 {
			return errors.New("invalid global scope")
		}
	case "node", "subscription", "port":
		for _, item := range r.TargetIds {
			id := strings.TrimSpace(item)
			if r.Tier == "port" {
				port, ok := portNumber(id)
				if !ok {
					return errors.New("invalid inbound port")
				}
				id = port
			}
			if id == "" {
				return errors.New("invalid rule target")
			}
			if !seen[id] {
				targets = append(targets, id)
				seen[id] = true
			}
		}
		// Existing clients can create unbound node and subscription rules and bind later.
		if r.Tier == "port" && len(targets) == 0 {
			return errors.New("missing inbound port")
		}
	default:
		return errors.New("invalid rule scope")
	}
	r.TargetIds = targets
	if r.MatchType == "final" {
		r.MatchValues = []string{"*"}
		return nil
	}
	values := make([]string, 0, len(r.MatchValues))
	seen = map[string]bool{}
	for _, item := range r.MatchValues {
		v := strings.TrimSpace(item)
		switch r.MatchType {
		case "domain_suffix":
			v = domainSuffix(strings.ToLower(v))
			if v == "" {
				return errors.New("invalid website")
			}
		case "ip_cidr":
			if addr, err := netip.ParseAddr(v); err == nil && addr.Zone() == "" {
				v = netip.PrefixFrom(addr, addr.BitLen()).String()
			}
			prefix, err := netip.ParsePrefix(v)
			if err != nil {
				return errors.New("invalid IP or CIDR")
			}
			v = prefix.Masked().String()
		case "port":
			p, ok := portNumber(v)
			if !ok {
				return errors.New("invalid destination port")
			}
			v = p
		case "geosite", "geoip":
			if !setName.MatchString(v) {
				return errors.New("invalid rule set")
			}
		default:
			return errors.New("invalid destination type")
		}
		if !seen[v] {
			values = append(values, v)
			seen[v] = true
		}
	}
	if len(values) == 0 {
		return errors.New("missing match value")
	}
	r.MatchValues = values
	return nil
}
