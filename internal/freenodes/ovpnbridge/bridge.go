package ovpnbridge

import "errors"

var ErrIsolatedBridgeUnavailable = errors.New("VPNGate requires an isolated OpenVPN bridge")

// TunnelBridge is the boundary for VPNGate's isolated transport. This build
// has no isolated transport, so it must not open a SOCKS listener on the host.
type TunnelBridge struct{}

func NewTunnelBridge(_ string) *TunnelBridge { return &TunnelBridge{} }

func (*TunnelBridge) StartBridge(_, _, _, _ string) (int, error) {
	return 0, ErrIsolatedBridgeUnavailable
}

func (*TunnelBridge) StopBridge(_ string) {}
func (*TunnelBridge) StopAll()            {}
