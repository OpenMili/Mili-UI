package peer

import (
	"crypto/subtle"
	"time"

	"github.com/openmili/openmili-vpn/internal/model"
)

type MeshStatus struct {
	Enabled   bool   `json:"enabled"`
	Hostname  string `json:"hostname"`
	CoreVer   string `json:"coreVersion"`
	Nodes     int    `json:"nodes"`
	Timestamp string `json:"timestamp"`
}

func ValidateMeshToken(settings model.PanelSettings, presented string) bool {
	if !settings.PrivateMeshEnabled || settings.PrivateMeshToken == "" || presented == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(settings.PrivateMeshToken), []byte(presented)) == 1
}

func BuildMeshStatus(settings model.PanelSettings, host model.HostStatus, nodeCount int) MeshStatus {
	return MeshStatus{
		Enabled:   settings.PrivateMeshEnabled,
		Hostname:  host.Hostname,
		CoreVer:   host.CoreVersion,
		Nodes:     nodeCount,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}
}
