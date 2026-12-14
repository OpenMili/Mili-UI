package maintenance

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const menuPath = "/usr/local/bin/mili"
const menuSignature = "# Mili-UI management menu"
const legacyMenuSignature = "# OpenMili-VPN management menu"

func Register(config, dataDir, service string) error {
	if service != "systemd" && service != "openrc" && service != "standalone" {
		return errors.New("unknown service manager")
	}
	install, err := currentInstallation(config, dataDir)
	if err != nil {
		return err
	}
	install.Service = service
	path := filepath.Join(filepath.Dir(install.Config), markerFile)
	temp, err := os.CreateTemp(filepath.Dir(path), ".mili-install-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	writeErr := json.NewEncoder(temp).Encode(install)
	if err := errors.Join(writeErr, temp.Close()); err != nil {
		return err
	}
	return os.Rename(temp.Name(), path)
}

func Load(config, dataDir string) (*Installation, error) {
	want, err := currentInstallation(config, dataDir)
	if err != nil {
		return nil, err
	}
	marker := filepath.Join(filepath.Dir(want.Config), markerFile)
	if !trustedPath(marker, false) {
		return nil, ErrUnmanaged
	}
	raw, err := os.ReadFile(marker)
	if err != nil {
		return nil, ErrUnmanaged
	}
	var install Installation
	if err := json.Unmarshal(raw, &install); err != nil ||
		install.Config != want.Config || install.Binary != want.Binary || install.DataDir != want.DataDir {
		return nil, ErrUnmanaged
	}
	switch install.Service {
	case "systemd", "openrc", "standalone":
		return &install, nil
	default:
		return nil, ErrUnmanaged
	}
}

func currentInstallation(config, dataDir string) (Installation, error) {
	if os.Geteuid() != 0 || config == "" {
		return Installation{}, ErrUnmanaged
	}
	binary, err := os.Executable()
	if err != nil {
		return Installation{}, err
	}
	install := Installation{}
	for input, target := range map[string]*string{binary: &install.Binary, config: &install.Config, dataDir: &install.DataDir} {
		resolved, err := filepath.EvalSymlinks(input)
		if err != nil {
			return Installation{}, ErrUnmanaged
		}
		*target, err = filepath.Abs(resolved)
		if err != nil {
			return Installation{}, err
		}
	}
	if filepath.Base(install.Binary) != "openmili-panel" || filepath.Base(install.Config) != "config.yaml" || install.DataDir == "/" ||
		!trustedPath(install.Binary, false) || !trustedPath(install.Config, false) || !trustedPath(install.DataDir, true) ||
		!trustedPath(filepath.Dir(install.Config), true) || !trustedPath(filepath.Dir(install.Binary), true) {
		return Installation{}, ErrUnmanaged
	}
	return install, nil
}

func trustedPath(path string, directory bool) bool {
	info, err := os.Lstat(path)
	if err != nil || info.Mode().Perm()&0o022 != 0 {
		return false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Uid == 0 && ((directory && info.IsDir()) || (!directory && info.Mode().IsRegular()))
}

func (i *Installation) QueueUninstall(purge bool) error {
	mode := "keep"
	if purge {
		mode = "purge"
	}
	args := []string{"--config", i.Config, "--remove-managed-install", mode}
	if i.Service == "systemd" {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		runArgs := []string{"--quiet", "--unit=openmili-uninstall", "--on-active=3s", "--timer-property=AccuracySec=1s", "--", i.Binary}
		return exec.CommandContext(ctx, "systemd-run", append(runArgs, args...)...).Run()
	}
	// Leave the calling session before stopping a standalone or OpenRC panel.
	cmd := exec.Command(i.Binary, append(args, "--uninstall-wait")...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func (i *Installation) Uninstall(purge bool) error {
	if err := i.stopService(); err != nil {
		return err
	}
	if purge {
		if err := purgeManagedData(i.DataDir); err != nil {
			return err
		}
	}
	installDir, configDir := filepath.Dir(i.Binary), filepath.Dir(i.Config)
	if err := removeFile(i.Binary); err != nil {
		return err
	}
	bundledCore := filepath.Join(installDir, ".mili-bundled-core")
	if trustedPath(bundledCore, false) {
		if err := errors.Join(removeFile(filepath.Join(installDir, "sing-box")), removeFile(bundledCore)); err != nil {
			return err
		}
	}
	if err := removeMenu(); err != nil {
		return err
	}
	const paths = "/etc/openmili-vpn/mili.paths"
	if trustedPath(paths, false) {
		if raw, err := os.ReadFile(paths); err == nil {
			lines := strings.SplitN(string(raw), "\n", 3)
			if len(lines) >= 2 && lines[0] == i.Binary && lines[1] == i.Config {
				if err := removeFile(paths); err != nil {
					return err
				}
			}
		}
	}
	if purge {
		if err := errors.Join(removeFile(i.Config), removeFile(filepath.Join(configDir, "cli.lang"))); err != nil {
			return err
		}
	}
	if err := removeFile(filepath.Join(configDir, markerFile)); err != nil {
		return err
	}
	for _, dir := range []string{installDir, configDir, i.DataDir} {
		_ = syscall.Rmdir(dir) // Only remove directories that are empty.
	}
	return nil
}

func (i *Installation) stopService() error {
	const name = "openmili-panel"
	switch i.Service {
	case "systemd":
		const unit = "/etc/systemd/system/openmili-panel.service"
		if err := i.checkServiceFile(unit); err != nil {
			return err
		}
		if err := runService("systemctl", "disable", "--now", name); err != nil {
			return err
		}
		if err := removeFile(unit); err != nil {
			return err
		}
		return runService("systemctl", "daemon-reload")
	case "openrc":
		const unit = "/etc/init.d/openmili-panel"
		if err := i.checkServiceFile(unit); err != nil {
			return err
		}
		if err := runService("rc-service", "--ifstarted", name, "stop"); err != nil {
			return err
		}
		_ = runService("rc-update", "del", name, "default")
		return removeFile(unit)
	default:
		return i.stopStandalone()
	}
}

func (i *Installation) checkServiceFile(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !trustedPath(path, false) || !strings.Contains(string(raw), i.Binary) || !strings.Contains(string(raw), i.Config) {
		return errors.New("service file does not match the managed installation")
	}
	return nil
}

func runService(command string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, command, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %w: %s", command, err, strings.TrimSpace(string(output)))
	}
	return nil
}

func (i *Installation) stopStandalone() error {
	raw, err := os.ReadFile(filepath.Join(i.DataDir, "openmili-panel.pid"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || pid <= 1 {
		return errors.New("invalid panel process ID")
	}
	processPath := fmt.Sprintf("/proc/%d/exe", pid)
	target, err := os.Readlink(processPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if strings.TrimSuffix(target, " (deleted)") != i.Binary {
		return errors.New("panel process ID belongs to another program")
	}
	process, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	defer process.Release()
	if err := process.Signal(syscall.SIGTERM); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	for deadline := time.Now().Add(12 * time.Second); time.Now().Before(deadline); {
		running, err := os.Readlink(processPath)
		if errors.Is(err, os.ErrNotExist) || (err == nil && running != target) {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return errors.New("panel did not stop in time")
}

func purgeManagedData(path string) error {
	root, err := os.OpenRoot(path)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, name := range []string{"backups", "certs", "sing-box", "ovpn", "cli.lang", "panel.host", "mili-https.yaml", "openmili-panel.pid", "openmili-panel.log", "openmili.db-wal", "openmili.db-shm", "openmili.db"} {
		if err := root.RemoveAll(name); err != nil {
			return err
		}
	}
	return nil
}

func removeMenu() error {
	var errs []error
	for _, alias := range []string{"/usr/local/bin/om", "/usr/local/bin/openmili"} {
		if dest, err := os.Readlink(alias); err == nil && dest == menuPath {
			errs = append(errs, removeFile(alias))
		}
	}
	if trustedPath(menuPath, false) {
		file, err := os.Open(menuPath)
		if err != nil {
			return errors.Join(errors.Join(errs...), err)
		}
		header, err := io.ReadAll(io.LimitReader(file, 256))
		_ = file.Close()
		if err != nil {
			return errors.Join(errors.Join(errs...), err)
		}
		if bytes.Contains(header, []byte(menuSignature)) || bytes.Contains(header, []byte(legacyMenuSignature)) {
			errs = append(errs, removeFile(menuPath))
		}
	}
	return errors.Join(errs...)
}

func removeFile(path string) error {
	if err := os.Remove(path); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
