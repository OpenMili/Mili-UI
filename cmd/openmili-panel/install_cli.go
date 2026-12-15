package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/openmili/openmili-vpn/internal/auth"
	"github.com/openmili/openmili-vpn/internal/certs"
	"github.com/openmili/openmili-vpn/internal/config"
	"github.com/openmili/openmili-vpn/internal/maintenance"
	"github.com/openmili/openmili-vpn/internal/store"
	"gopkg.in/yaml.v3"
)

func runInstallOperation(cfg config.Config) (bool, error) {
	switch {
	case cfg.InitPanel:
		return true, initializePanel(cfg)
	case cfg.SetHost != "":
		if _, err := os.Stat(filepath.Join(cfg.DataDir, "openmili.db")); err != nil {
			return true, err
		}
		if cfg.SetHost == "auto" {
			err := os.Remove(filepath.Join(cfg.DataDir, "panel.host"))
			if errors.Is(err, os.ErrNotExist) {
				err = nil
			}
			return true, err
		}
		host, ok := normalizePanelHost(cfg.SetHost)
		if !ok {
			return true, errors.New("invalid panel host")
		}
		return true, writeSetupFile(cfg.DataDir, "panel.host", host+"\n")
	case cfg.CheckPort != 0:
		return true, checkTCPPort(cfg.CheckPort)
	case cfg.RegisterInstall != "":
		return true, maintenance.Register(cfg.ConfigFile, cfg.DataDir, cfg.RegisterInstall)
	case cfg.RemoveInstall != "":
		if cfg.RemoveInstall != "keep" && cfg.RemoveInstall != "purge" {
			return true, errors.New("uninstall mode must be keep or purge")
		}
		if cfg.UninstallWait {
			time.Sleep(3 * time.Second)
		}
		install, err := maintenance.Load(cfg.ConfigFile, cfg.DataDir)
		if err != nil {
			return true, err
		}
		return true, install.Uninstall(cfg.RemoveInstall == "purge")
	default:
		return false, nil
	}
}

func checkTCPPort(port int) error {
	if port < 1 || port > 65535 {
		return errors.New("port must be 1-65535")
	}
	listener, err := net.Listen("tcp", ":"+strconv.Itoa(port))
	if err != nil {
		return fmt.Errorf("TCP port %d is unavailable: %w", port, err)
	}
	return listener.Close()
}

func readPassword(r io.Reader) (string, error) {
	value, err := io.ReadAll(io.LimitReader(r, 76))
	if err != nil {
		return "", err
	}
	password := strings.TrimSuffix(strings.TrimSuffix(string(value), "\n"), "\r")
	if len(password) > 72 || strings.ContainsAny(password, "\r\n\x00") {
		return "", errors.New("password must be a single line of at most 72 bytes")
	}
	return password, nil
}

func configureAdminFromReader(st *store.Store, user string, input io.Reader, output io.Writer) error {
	user = strings.TrimSpace(user)
	if user == "" || len(user) > 64 || !safeSetupText(user) {
		return errors.New("enter an administrator username of 1-64 bytes")
	}
	password, err := readPassword(input)
	if err != nil {
		return err
	}
	if password == "" {
		password = auth.RandomAdminPassword()
	} else if len(password) < 8 || !safeSetupText(password) || strings.TrimSpace(password) == "" {
		return errors.New("password must be 8–72 bytes and not blank or contain control characters")
	}
	settings, err := st.GetSettings()
	if err != nil {
		return err
	}
	settings.AdminUsername = user
	if err := st.SaveSettingsWithPassword(settings, password); err != nil {
		return err
	}
	_, err = fmt.Fprintf(output, "USERNAME=%s\nPASSWORD=%s\n", user, password)
	return err
}

func verifyAdminFromReader(st *store.Store, input io.Reader) error {
	password, err := readPassword(input)
	if err != nil {
		return err
	}
	settings, err := st.GetSettings()
	if err != nil {
		return err
	}
	if !st.VerifyAdminLogin(settings.AdminUsername, password) {
		return errors.New("incorrect administrator password")
	}
	return nil
}

func enablePanelHTTPS(cfg config.Config, st *store.Store) error {
	if cfg.ConfigFile == "" && os.Getenv("MILI_CONTAINER") != "1" {
		return errors.New("a configuration file is required to save the HTTPS listener")
	}
	domain, err := certs.NormalizeCertificateDomain(cfg.IssuePanelCert)
	if err != nil {
		return err
	}
	settings, err := st.GetSettings()
	if err != nil {
		return err
	}
	currentPort := addressPort(cfg.TLSListen)
	port := cfg.HTTPSPort
	if port == 0 {
		port = currentPort
	}
	if port == 0 {
		port = 8443
	}
	httpPort := settings.ListenPort
	if cfg.ListenExplicit {
		httpPort = addressPort(cfg.Listen)
	}
	if port < 1 || port > 65535 || port == 80 || port == httpPort || port == cfg.ClashAPIPort {
		return errors.New("select a separate HTTPS port such as 8443")
	}
	nodes, err := st.ListNodes()
	if err != nil {
		return err
	}
	for _, node := range nodes {
		if node.Enabled && node.Port == port && node.Protocol != "hysteria2" {
			return fmt.Errorf("HTTPS port %d is assigned to an enabled panel node", port)
		}
	}
	if port != currentPort {
		if err := checkTCPPort(port); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cert, err := certs.NewManager(st.DataDir()).IssueHTTP(ctx, domain, cfg.ACMEWebroot)
	if err != nil {
		return err
	}
	if err := st.SaveCertificate(cert); err != nil {
		return err
	}
	// Keep the existing listener host when renewing on the same port.
	tlsAddress := cfg.TLSListen
	if port != currentPort {
		tlsAddress = ":" + strconv.Itoa(port)
	}
	if cfg.ConfigFile == "" {
		if err := writeSetupFile(cfg.DataDir, config.ContainerTLSFile, fmt.Sprintf("tls_listen: %q\n", tlsAddress)); err != nil {
			return err
		}
	} else if err := writeTLSListen(cfg.ConfigFile, tlsAddress); err != nil {
		return err
	}
	settings.PanelCertID = &cert.ID
	settings.ForceHTTPS = true
	if err := st.SaveSettings(settings); err != nil {
		return err
	}
	fmt.Printf("TLS_DOMAIN=%s\nTLS_PORT=%d\n", domain, port)
	return nil
}

func addressPort(address string) int {
	_, raw, err := net.SplitHostPort(address)
	if err != nil {
		return 0
	}
	port, _ := strconv.Atoi(raw)
	return port
}

func writeTLSListen(configFile, address string) error {
	path, err := filepath.EvalSymlinks(configFile)
	if err != nil {
		return err
	}
	prior, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var document yaml.Node
	if err := yaml.Unmarshal(prior, &document); err != nil {
		return err
	}
	if len(document.Content) != 1 || document.Content[0].Kind != yaml.MappingNode {
		return errors.New("invalid YAML configuration")
	}
	mapping := document.Content[0]
	updated := false
	value := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: address}
	for idx := 0; idx+1 < len(mapping.Content); idx += 2 {
		if mapping.Content[idx].Value == "tls_listen" {
			mapping.Content[idx+1] = value
			updated = true
			break
		}
	}
	if !updated {
		mapping.Content = append(mapping.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "tls_listen"}, value)
	}
	out, err := yaml.Marshal(&document)
	if err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".mili-config-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	_, writeErr := temp.Write(out)
	if err := errors.Join(writeErr, temp.Close()); err != nil {
		return err
	}
	return os.Rename(temp.Name(), path)
}
