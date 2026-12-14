package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRetryDetectsInstalledBinary(t *testing.T) {
	source := testSingBox(t)
	st := runtimeStore(t)
	path := filepath.Join(t.TempDir(), filepath.Base(source))
	mgr := NewManager(st, path, loopbackPort(t))
	t.Cleanup(mgr.Stop)
	if err := mgr.Retry(); err != nil || mgr.ApplyStatus() != "dry-run" || mgr.hasBinary() {
		t.Fatal("expected a missing binary", err)
	}
	contents, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, contents, 0700); err != nil {
		t.Fatal(err)
	}
	if err = mgr.Retry(); err != nil {
		t.Fatal(err)
	}
	h := mgr.CollectHostStatus()
	if !h.CoreBinaryFound || !h.CoreRunning || h.CoreApplyStatus != "applied" {
		t.Fatal("retry did not discover the new core")
	}
}
