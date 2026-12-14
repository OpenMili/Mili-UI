package store

import (
	"github.com/openmili/openmili-vpn/internal/model"
	"testing"
)

func TestLastBindingNeverOpensAnonymousListener(t *testing.T) {
	st, _, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for _, id := range []string{"http", "socks5", "protected"} {
		proto := id
		if id == "protected" {
			proto = "http"
		}
		if err = st.SaveNode(model.ProxyNode{ID: id, Protocol: proto, Enabled: true, Credentials: model.NodeCredentials{AuthEnabled: id == "protected"}}); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"a", "b"} {
		if err = st.SaveSubscription(model.Subscription{ID: id, NodeIds: []string{"http", "socks5", "protected"}}); err != nil {
			t.Fatal(err)
		}
	}
	if err = st.DeleteSubscription("a"); err != nil {
		t.Fatal(err)
	}
	n, _ := st.GetNode("http")
	if !n.Enabled {
		t.Fatal("second account still attached")
	}
	_, _, err = st.MutateSubscriptions([]string{"b"}, func(s *model.Subscription) (bool, error) { s.NodeIds = []string{"http", "protected"}; return true, nil })
	if err != nil {
		t.Fatal(err)
	}
	n, _ = st.GetNode("socks5")
	if n.Enabled {
		t.Fatal("last binding removed from SOCKS")
	}
	if err = st.DeleteSubscription("b"); err != nil {
		t.Fatal(err)
	}
	n, _ = st.GetNode("http")
	if n.Enabled {
		t.Fatal("last user deleted from HTTP")
	}
	n, _ = st.GetNode("protected")
	if !n.Enabled {
		t.Fatal("standalone credentials should be preserved")
	}
}
