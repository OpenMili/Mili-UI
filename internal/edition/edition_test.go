package edition

import (
	"os/exec"
	"slices"
	"testing"
	"time"
)

func TestCoreProfile(t *testing.T) {
	t.Setenv("GOMEMLIMIT", "")
	t.Setenv("GOGC", "65")
	t.Setenv("GOMAXPROCS", "")
	cmd := exec.Command("sing-box", "version")
	ConfigureCore(cmd)
	if !slices.Contains(cmd.Environ(), "GOGC=65") || slices.Contains(cmd.Environ(), "GOGC=50") {
		t.Fatal("lost operator settings")
	}
	if Lite {
		if PushInterval() != 5*time.Second || !slices.Contains(cmd.Env, "GOMEMLIMIT=80MiB") || !slices.Contains(cmd.Env, "GOMAXPROCS=1") {
			t.Fatal("missing core limits")
		}
	} else if cmd.Env != nil || PushInterval() != 2*time.Second {
		t.Fatal("unexpected full profile override")
	}
}
