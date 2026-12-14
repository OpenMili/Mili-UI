package core

import (
	"fmt"
	"time"

	"github.com/openmili/openmili-vpn/internal/model"
)

func EvaluateNodeCycle(node *model.ProxyNode, billingMode string, now time.Time) (bool, string) {
	before := *node
	manual := !node.Enabled && node.PauseReason == ""
	reset, final := node.CyclePolicy.Advance(now)
	if reset {
		node.UsedUpGB, node.UsedDownGB = 0, 0
	}
	if final {
		node.CyclePolicy.Enabled = false
		node.PauseReason = ""
		node.Enabled = false
	} else if !manual {
		node.Enabled = true
		node.PauseReason = ""
		if node.QuotaPerCycleGB > 0 && model.Billed(node.UsedUpGB, node.UsedDownGB, billingMode) >= node.QuotaPerCycleGB {
			node.Enabled = false
			node.PauseReason = "quota"
		}
	}
	if before.Enabled == node.Enabled && before.CyclePolicy == node.CyclePolicy && before.PauseReason == node.PauseReason {
		return false, ""
	}
	return true, fmt.Sprintf("node %s: cycle %d, enabled=%t, reason=%s", node.Tag, node.CyclePolicy.CurrentCycle, node.Enabled, node.PauseReason)
}
func BilledTrafficGB(upGB, downGB float64, mode string) float64 {
	return model.Billed(upGB, downGB, mode)
}
