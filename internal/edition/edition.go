// Package edition keeps the Linux release profile in the binary. Reusing the
// same data directory does not silently change editions on restart or upgrade.
package edition

import (
	"os"
	"os/exec"
	"runtime"
	"runtime/debug"
	"time"
)

func Apply() {
	if !Lite {
		return
	}
	if os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(40 << 20)
	}
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(50)
	}
	if os.Getenv("GOMAXPROCS") == "" {
		runtime.GOMAXPROCS(1)
	}
}

// The core is a separate Go process. An operator's runtime overrides win.
func ConfigureCore(cmd *exec.Cmd) {
	if !Lite {
		return
	}
	cmd.Env = cmd.Environ()
	for _, kv := range [][2]string{{"GOMEMLIMIT", "80MiB"}, {"GOGC", "50"}, {"GOMAXPROCS", "1"}} {
		if os.Getenv(kv[0]) == "" {
			cmd.Env = append(cmd.Env, kv[0]+"="+kv[1])
		}
	}
}

func PushInterval() time.Duration {
	if Lite {
		return 5 * time.Second
	}
	return 2 * time.Second
}
