package psiphon

import (
	"github.com/openmili/openmili-vpn/internal/model"
)

func ValidateCountry(node *model.AuxiliaryFreeNode, label, code string) {
	node.ExitCountry = label
	node.CountryCode = code
	if node.LocalSocksAddr == "" {
		node.LocalSocksAddr = "127.0.0.1:19210"
	}
}
