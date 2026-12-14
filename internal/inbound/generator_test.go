package inbound

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"github.com/openmili/openmili-vpn/internal/model"
)

func TestShareURIEncodesUserInfo(t *testing.T) {
	credentials := model.NodeCredentials{AuthEnabled: true, Username: "example:subscriber", Password: "p@ss:word"}
	for _, protocol := range []string{"http", "socks5"} {
		uri, err := url.Parse(BuildShareURI("2001:db8::1", protocol, 1080, "Demo", credentials))
		if err != nil || uri.User == nil {
			t.Fatalf("parse %s share URI: %v", protocol, err)
		}
		password, ok := uri.User.Password()
		if !ok || uri.User.Username() != credentials.Username || password != credentials.Password {
			t.Fatalf("%s share URI did not round-trip user info", protocol)
		}
	}
}

func TestVMessShareURIIncludesWebSocketPath(t *testing.T) {
	uri := BuildShareURI("example.test", "vmess", 443, "Demo", model.NodeCredentials{UUID: GenerateUUIDv4()})
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(uri, "vmess://"))
	if err != nil {
		t.Fatal(err)
	}
	var profile struct{ Path string }
	if err := json.Unmarshal(raw, &profile); err != nil || profile.Path != VMessWebSocketPath {
		t.Fatalf("VMess share URI path = %q, err = %v", profile.Path, err)
	}
}
