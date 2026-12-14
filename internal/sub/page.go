package sub

import (
	_ "embed"
	"fmt"
	"github.com/openmili/openmili-vpn/internal/model"
	"html/template"
	"math"
	"net/http"
	"time"
)

// The page has no third-party resources and does not bake the request host, token or node secrets into HTML.
//
//go:embed page.html
var subscriberHTML string

var subscriberPage = template.Must(template.New("share").Parse(subscriberHTML))

func ServePage(w http.ResponseWriter, item model.Subscription, nodes []model.ProxyNode, settings model.PanelSettings, now time.Time) {
	used := model.Billed(item.UsedUpGB, item.UsedDownGB, settings.BillingMode)
	quota := item.QuotaPerCycleGB
	d := struct {
		Name, Balance, Usage, Until, Reset string
		Limited                            bool
		Percent                            float64
		Count                              int
	}{Name: item.Name, Usage: fmt.Sprintf("%.2f GB", used)}
	enabled := map[string]bool{}
	for _, n := range nodes {
		enabled[n.ID] = n.Enabled
	}
	for _, id := range item.NodeIds {
		if enabled[id] {
			d.Count++
		}
	}
	if quota > 0 {
		d.Limited = true
		d.Balance = fmt.Sprintf("%.2f GB", math.Max(0, quota-used))
		d.Percent = math.Min(100, 100*used/quota)
		d.Usage += fmt.Sprintf(" / %.2f GB", quota)
	}
	end := item.Deadline(now.Location())
	if !end.IsZero() {
		d.Until = end.AddDate(0, 0, -1).Format(time.DateOnly)
	}
	c := item.CyclePolicy
	if c.Enabled && c.ResetTrafficOnCycle && c.NextResetAt != nil && (end.IsZero() || *c.NextResetAt < end.Format(time.DateOnly)) {
		d.Reset = *c.NextResetAt
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	_ = subscriberPage.Execute(w, d)
}
