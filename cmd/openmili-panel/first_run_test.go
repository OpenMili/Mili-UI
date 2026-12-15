package main

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/openmili/openmili-vpn/internal/config"
	"github.com/openmili/openmili-vpn/internal/store"
)

func TestFirstRunHost(t *testing.T) {
	for raw, want := range map[string]string{
		"https://Panel.Example.test/": "panel.example.test", "192.0.2.9": "192.0.2.9", "[2001:db8::7]": "2001:db8::7",
		"host.example:123": "", "localhost/path": "", "example.org\nPASSWORD=bad": "", "*": "", "0.0.0.0": "", "::::": "", "999.4.5.6": "",
	} {
		host, ok := normalizePanelHost(raw)
		if host != want || ok != (want != "") {
			t.Errorf("host %q -> %q valid=%t", raw, host, ok)
		}
	}
	if host, _ := panelAddress("2001:db8::7"); host != "[2001:db8::7]" {
		t.Error("IPv6 URL is not bracketed")
	}
	if _, local := panelAddress("192.168.1.6"); !local {
		t.Error("missing private address warning")
	}
}

func TestFirstRunEnterAndUnattendedDefaults(t *testing.T) {
	answers := []setupAnswers{}
	for _, interactive := range []bool{true, false} {
		c := setupConsole{input: bufio.NewReader(strings.NewReader("\n\n\n\n\n")), output: io.Discard, lang: "zh-CN", interactive: interactive, secret: func() (string, error) { return "", nil }}
		cfg := config.DefaultConfig()
		cfg.DataDir = "" // No external requests in prompt tests.
		a, err := c.collect(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(a.user, "mili_") || len(a.user) != 11 || len(a.password) != 14 || strings.ContainsAny(a.password, "01IOl") || len(a.path) != 17 || !webPathRe.MatchString(a.path) || a.port < 10000 || a.port >= 60000 || a.domain != "" {
			t.Fatal("unsafe or invalid defaults")
		}
		if err = checkTCPPort(a.port); err != nil {
			t.Fatal(err)
		}
		answers = append(answers, a)
	}
	if answers[0].path == answers[1].path || answers[0].user == answers[1].user || answers[0].password == answers[1].password {
		t.Fatal("reused credentials")
	}
}

func TestQuickSetupAndExplicitDefaults(t *testing.T) {
	for lang := range setupTranslations {
		var prompts bytes.Buffer
		cfg := config.DefaultConfig()
		cfg.SetupHost, cfg.SetupPath = "panel.example.test", "/manual"
		c := setupConsole{interactive: true, lang: lang, output: &prompts, input: bufio.NewReader(strings.NewReader("9\n\nn\n"))}
		a, err := c.collect(cfg)
		if err != nil || a.host != "panel.example.test" || a.path != "/manual" || len(a.password) != 14 || !strings.HasPrefix(a.user, "mili_") || a.domain != "" {
			t.Fatalf("invalid quick setup for %s: %v", lang, err)
		}
		if !strings.Contains(prompts.String(), "[y/N]") || strings.Contains(prompts.String(), "4/6") || strings.Contains(prompts.String(), a.password) {
			t.Fatal("unexpected quick prompts")
		}
	}
}

func TestFirstRunInputRetryAndPasswordPrivacy(t *testing.T) {
	busy, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	port := strconv.Itoa(busy.Addr().(*net.TCPAddr).Port)
	const valid = " $special!test=123 "
	passwords := []string{"short", "mismatched", "different", valid, valid}
	var prompts bytes.Buffer
	c := setupConsole{interactive: true, lang: "en-US", output: &prompts,
		input: bufio.NewReader(strings.NewReader("2\nbad/path\nhttps://Panel.example.test/\n9090\n" + port + "\n\n/api\n/my-login\nAlice\nn\n")),
		secret: func() (string, error) {
			if len(passwords) == 0 {
				return "", io.EOF
			}
			s := passwords[0]
			passwords = passwords[1:]
			return s, nil
		},
	}
	a, err := c.collect(config.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	if a.host != "panel.example.test" || a.path != "/my-login" || a.user != "Alice" || a.password != valid || a.port == busy.Addr().(*net.TCPAddr).Port {
		t.Fatal("wizard did not preserve the corrected answers")
	}
	if strings.Contains(prompts.String(), valid) || !strings.Contains(prompts.String(), "Passwords do not match") {
		t.Fatal("unexpected password prompt")
	}
	if _, err = c.collect(config.DefaultConfig()); !errors.Is(err, io.EOF) {
		t.Fatal("cancelled input should stop setup")
	}
}

func TestExistingPanelIsNotReinitialized(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.DataDir = t.TempDir()
	cfg.SetupAuto = true
	st, pw, err := store.Open(cfg.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err = initializePanel(cfg); err == nil {
		t.Fatal("unexpected replacement")
	}
	if !st.VerifyAdminLogin("admin", pw) {
		t.Fatal("old credentials are no longer valid")
	}
	if _, err = os.Stat(filepath.Join(cfg.DataDir, "cli.lang")); !os.IsNotExist(err) {
		t.Fatal("modified existing data")
	}
}

func TestLoginHostOverridesAndIPv6(t *testing.T) {
	if got := defaultPanelHost("10.0.0.1", "2606:4700:4700::1111"); got != "2606:4700:4700::1111" {
		t.Fatalf("unexpected fallback %q", got)
	}
	if got := defaultPanelHost("", ""); got != "127.0.0.1" {
		t.Fatal(got)
	}
	cfg := config.DefaultConfig()
	cfg.DataDir = t.TempDir()
	st, pw, err := store.Open(cfg.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for _, host := range []string{"panel.example.test", "192.168.1.4", "[2606:4700:4700::1111]"} {
		cfg.SetHost = host
		if handled, err := runInstallOperation(cfg); err != nil || !handled {
			t.Fatal(err)
		}
		if got, local := loginHost(cfg.DataDir); got != host || local != (host == "192.168.1.4") {
			t.Fatalf("override %s -> %s local %t", host, got, local)
		}
	}
	cfg.SetHost = "bad/path"
	if _, err := runInstallOperation(cfg); err == nil || savedPanelHost(cfg.DataDir) != "2606:4700:4700::1111" {
		t.Fatal("invalid host replaced override")
	}
	cfg.SetHost = "auto"
	if _, err := runInstallOperation(cfg); err != nil || savedPanelHost(cfg.DataDir) != "" {
		t.Fatal("failed to remove override")
	}
	if !st.VerifyAdminLogin("admin", pw) {
		t.Fatal("host change reset account")
	}
}
