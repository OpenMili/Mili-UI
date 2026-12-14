package riseup

import "github.com/openmili/openmili-vpn/internal/model"

func PrepareRiseupBridge(node *model.AuxiliaryFreeNode) {
	if node.LocalSocksAddr == "" {
		node.LocalSocksAddr = "127.0.0.1:19230"
	}
}
