package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/openmili/openmili-vpn/internal/auth"
	"github.com/openmili/openmili-vpn/internal/certs"
	"github.com/openmili/openmili-vpn/internal/config"
	"github.com/openmili/openmili-vpn/internal/core"
	"github.com/openmili/openmili-vpn/internal/store"
	"golang.org/x/term"
)

// Keep prompts on stderr. Only the invoking installer receives the one-time
// credentials on stdout. Do not put credentials in argv, config or service logs.
type setupConsole struct {
	input       *bufio.Reader
	output      io.Writer
	secret      func() (string, error)
	lang        string
	interactive bool
}

type setupAnswers struct {
	host, path, user, password, domain string
	port                               int
}

func (c setupConsole) text(zh, en string) string {
	if strings.HasPrefix(c.lang, "zh-") {
		return zh
	}
	return en
}

func (c setupConsole) ask(prompt string) (string, error) {
	if !c.interactive {
		return "", nil
	}
	fmt.Fprint(c.output, "  ", prompt, "  ")
	line, err := c.input.ReadString('\n')
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

func (c setupConsole) chooseHost(preset string) (string, error) {
	for {
		host := preset
		if host == "" {
			var err error
			host, err = c.ask(setupTranslations[c.lang].host)
			if err != nil {
				return "", err
			}
			if host == "" {
				return "", nil
			}
		}
		if v, ok := normalizePanelHost(host); ok {
			return v, nil
		}
		if preset != "" {
			return "", errors.New("invalid panel host")
		}
		fmt.Fprintln(c.output, c.text("请输入域名或 IP，不带端口和路径。回车自动识别。", "Enter a domain or IP without port or path. Enter for auto-detection."))
	}
}

func normalizePanelHost(raw string) (string, bool) {
	host := strings.TrimSpace(strings.ToLower(raw))
	host = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(host, "https://"), "http://"), "/")
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = host[1 : len(host)-1]
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		ip = ip.Unmap()
		if ip.IsUnspecified() || ip.IsMulticast() || ip.Zone() != "" {
			return "", false
		}
		return ip.String(), true
	}
	if strings.Trim(host, "0123456789.") == "" {
		return "", false
	}
	domain, err := certs.NormalizeCertificateDomain(host)
	return domain, err == nil
}

func savedPanelHost(dir string) string {
	if raw, err := os.ReadFile(filepath.Join(dir, "panel.host")); err == nil {
		if host, ok := normalizePanelHost(string(raw)); ok {
			return host
		}
	}
	return ""
}

func defaultPanelHost(v4, v6 string) string {
	if core.IsPublicIP(v4) {
		return v4
	}
	if core.IsPublicIP(v6) {
		return v6
	}
	if v4 != "" {
		return v4
	}
	if v6 != "" {
		return v6
	}
	return "127.0.0.1"
}

func loginHost(dir string) (string, bool) {
	host := savedPanelHost(dir)
	if host == "" {
		host = defaultPanelHost(core.DetectAddresses(context.Background(), dir))
	}
	return panelAddress(host)
}

func panelAddress(host string) (string, bool) {
	if ip, err := netip.ParseAddr(host); err == nil {
		if ip.Is6() {
			host = "[" + host + "]"
		}
		return host, !core.IsPublicIP(ip.String())
	}
	return host, false
}

func freeSetupPort(exclude ...int) (int, error) {
	for range 64 {
		n, err := rand.Int(rand.Reader, big.NewInt(50000))
		if err != nil {
			return 0, err
		}
		port := 10000 + int(n.Int64())
		used := port == 10080 // Browsers restrict this port.
		for _, v := range exclude {
			if v == port {
				used = true
				break
			}
		}
		if !used && checkTCPPort(port) == nil {
			return port, nil
		}
	}
	return 0, errors.New("no available TCP port, specify --port")
}

func (c setupConsole) choosePort(cfg config.Config) (int, error) {
	for {
		raw := cfg.SetupPort
		if raw == "" && cfg.ListenExplicit {
			raw = strconv.Itoa(addressPort(cfg.Listen))
		}
		if raw == "" {
			var err error
			raw, err = c.ask(setupTranslations[c.lang].port)
			if err != nil {
				return 0, err
			}
			if raw == "" {
				return freeSetupPort(cfg.ClashAPIPort, addressPort(cfg.TLSListen))
			}
		}
		port, err := strconv.Atoi(raw)
		if err == nil && port != 10080 && port != cfg.ClashAPIPort && port != addressPort(cfg.TLSListen) && checkTCPPort(port) == nil {
			return port, nil
		}
		msg := c.text("端口无效、已占用或已预留。回车随机选择空闲端口。", "Invalid, busy or reserved port. Enter selects a free port.")
		if cfg.SetupPort != "" || cfg.ListenExplicit {
			return 0, errors.New(msg)
		}
		fmt.Fprintln(c.output, msg)
	}
}

func (c setupConsole) chooseQuickSetup() (bool, error) {
	mode := setupModes[c.lang]
	fmt.Fprintf(c.output, "\n  [1]  %s\n  [2]  %s\n\n", mode.quick, mode.custom)
	for {
		choice, err := c.ask(mode.choice + " [1/2, Enter = 1]")
		if err != nil {
			return false, err
		}
		switch choice {
		case "", "1":
			return true, nil
		case "2":
			return false, nil
		default:
			fmt.Fprintln(c.output, c.text("  请输入 1 或 2。", "  Enter 1 or 2."))
		}
	}
}

func (c setupConsole) collect(cfg config.Config) (a setupAnswers, err error) {
	quick := !c.interactive
	if c.interactive {
		if quick, err = c.chooseQuickSetup(); err != nil {
			return a, err
		}
	}
	// Quick mode uses the same validation and secure defaults as custom mode.
	// Keep the HTTPS question interactive in both modes.
	login := c
	login.interactive = !quick
	if a, err = login.loginDetails(cfg); err != nil {
		return a, err
	}
	if !c.interactive {
		return a, nil
	}
	labels := setupTranslations[c.lang]
	prompt := labels.https
	if quick {
		prompt = setupModes[c.lang].https + " [y/N]"
	}
	reply, e := c.ask(prompt)
	if e != nil {
		return a, e
	}
	if !strings.EqualFold(reply, "y") && !strings.EqualFold(reply, "yes") && reply != "是" {
		return a, nil
	}
	if a.port == 80 || checkTCPPort(80) != nil {
		fmt.Fprintln(c.output, c.text("  80 端口已占用或不可用，已跳过证书。先使用 HTTP，未停止其他服务。", "  Port 80 is in use or unavailable. Skipping HTTPS and continuing with HTTP."))
		return a, nil
	}
	a.domain, _ = certs.NormalizeCertificateDomain(a.host)
	if a.domain == "" {
		raw, e := c.ask(labels.domain)
		if e != nil {
			return a, e
		}
		if h, ok := normalizePanelHost(raw); ok {
			a.domain, _ = certs.NormalizeCertificateDomain(h)
		}
	}
	if a.domain == "" {
		fmt.Fprintln(c.output, c.text("  没有有效域名，已跳过证书。", "  No valid domain. Skipping HTTPS."))
	}
	return a, nil
}

func (c setupConsole) loginDetails(cfg config.Config) (a setupAnswers, err error) {
	labels := setupTranslations[c.lang]
	if c.interactive {
		fmt.Fprintf(c.output, "\n  ── %s\n\n", labels.intro)
	}
	if a.host, err = c.chooseHost(cfg.SetupHost); err != nil {
		return a, err
	}
	if c.interactive && a.host == "" && cfg.DataDir != "" {
		if err = os.MkdirAll(cfg.DataDir, 0o700); err != nil {
			return a, err
		}
		host := defaultPanelHost(core.DetectAddresses(context.Background(), cfg.DataDir))
		if core.IsPublicIP(host) {
			fmt.Fprintln(c.output, c.text("      检测到公网 IP", "      Public IP"), host)
		} else {
			fmt.Fprintln(c.output, c.text("      仅检测到本地地址", "      Local address only"), host)
		}
	}
	if a.port, err = c.choosePort(cfg); err != nil {
		return a, err
	}
	for {
		path := cfg.SetupPath
		if path == "" {
			path, err = c.ask(labels.path)
			if err != nil {
				return a, err
			}
		}
		if path == "" {
			path = rand.Text()[:16]
		}
		path = "/" + strings.TrimPrefix(path, "/")
		if validSetupPath(path) {
			a.path = path
			break
		}
		msg := c.text("请换个后缀，使用 3–128 个字母、数字、短横线或下划线。", "Use 3–128 letters, digits, hyphens or underscores.")
		if cfg.SetupPath != "" {
			return a, errors.New(msg)
		}
		fmt.Fprintln(c.output, msg)
	}
	for {
		a.user, err = c.ask(labels.user)
		if err != nil {
			return a, err
		}
		if a.user == "" {
			a.user = "mili_" + strings.ToLower(rand.Text()[:6])
			break
		}
		if len(a.user) <= 64 && safeSetupText(a.user) {
			break
		}
		fmt.Fprintln(c.output, c.text("账号最多 64 字节，不能有控制字符。", "Use up to 64 bytes without control characters."))
	}
	if c.interactive {
		for {
			fmt.Fprint(c.output, "  ", labels.password, "  ")
			a.password, err = c.secret()
			if err != nil {
				return a, err
			}
			if a.password == "" {
				break
			}
			if len(a.password) < 8 || len(a.password) > 72 || !safeSetupText(a.password) || strings.TrimSpace(a.password) == "" {
				fmt.Fprintln(c.output, c.text("密码需为 8–72 字节，不能全为空白。", "Use 8–72 bytes, not only whitespace."))
				continue
			}
			fmt.Fprint(c.output, "  ", labels.repeat, "  ")
			again, e := c.secret()
			if e != nil {
				return a, e
			}
			if again == a.password {
				break
			}
			fmt.Fprintln(c.output, c.text("两次密码不同，请重新输入。", "Passwords do not match. Please try again."))
		}
	}
	if a.password == "" {
		a.password = auth.RandomAdminPassword()
	}
	return a, nil
}

func validSetupPath(path string) bool {
	switch strings.ToLower(path) {
	case "/api", "/sub", "/assets", "/nodes", "/subscriptions", "/inbounds", "/outbounds", "/routing", "/settings", "/marketplace", "/free-outbounds":
		return false
	}
	return len(path) <= 129 && webPathRe.MatchString(path)
}

func safeSetupText(s string) bool {
	return utf8.ValidString(s) && strings.IndexFunc(s, unicode.IsControl) < 0
}

func writeSetupFile(dir, name, value string) error {
	temp, err := os.CreateTemp(dir, ".mili-setup-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	_, e := io.WriteString(temp, value)
	if err = errors.Join(e, temp.Close()); err != nil {
		return err
	}
	return os.Rename(temp.Name(), filepath.Join(dir, name))
}

func initializePanel(cfg config.Config) error {
	if _, err := os.Stat(filepath.Join(cfg.DataDir, "openmili.db")); err == nil {
		return errors.New("an existing installation was found, settings unchanged")
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	fd := int(os.Stdin.Fd())
	c := setupConsole{input: bufio.NewReader(os.Stdin), output: os.Stderr, interactive: !cfg.SetupAuto && term.IsTerminal(fd), lang: cfg.SetupLang}
	c.secret = func() (string, error) {
		b, err := term.ReadPassword(fd)
		fmt.Fprintln(os.Stderr)
		return string(b), err
	}
	if c.lang == "" && c.interactive {
		fmt.Fprintln(c.output, "\n  Mili-UI   ·   Language / 选择语言\n\n  1  简体中文     2  繁體中文     3  English\n  4  日本語       5  한국어       6  Русский    7  Español")
		for c.lang == "" {
			choice, err := c.ask("选择语言 / Language [1-7, Enter = 1]")
			if err != nil {
				return err
			}
			c.lang = map[string]string{"": "zh-CN", "1": "zh-CN", "2": "zh-TW", "3": "en-US", "4": "ja-JP", "5": "ko-KR", "6": "ru-RU", "7": "es-ES"}[choice]
		}
	}
	if _, ok := setupTranslations[c.lang]; !ok {
		c.lang = "zh-CN"
	}
	answers, err := c.collect(cfg)
	if err != nil {
		return err
	}
	st, firstPassword, err := store.Open(cfg.DataDir)
	if err != nil {
		return err
	}
	defer st.Close()
	if firstPassword == "" {
		return errors.New("already initialized, settings unchanged")
	}
	settings, err := st.GetSettings()
	if err != nil {
		return err
	}
	settings.AdminUsername, settings.WebPath, settings.ListenPort = answers.user, answers.path, answers.port
	settings.Language = c.lang
	if c.lang == "ko-KR" || c.lang == "es-ES" {
		settings.Language = "en-US"
	}
	if err = st.SaveSettingsWithPassword(settings, answers.password); err != nil {
		return err
	}
	if answers.host != "" {
		if err = writeSetupFile(cfg.DataDir, "panel.host", answers.host+"\n"); err != nil {
			return err
		}
	}
	if err = writeSetupFile(cfg.DataDir, "cli.lang", c.lang+"\n"); err != nil {
		return err
	}
	if answers.domain != "" {
		fmt.Fprintln(c.output, c.text("正在申请证书，请稍候…", "Requesting a certificate…"))
		cfg.IssuePanelCert = answers.domain
		cfg.HTTPSPort, err = freeSetupPort(answers.port, cfg.ClashAPIPort)
		if err == nil {
			err = enablePanelHTTPS(cfg, st)
		}
		if err != nil {
			fmt.Fprintln(c.output, c.text("证书申请失败，已跳过。可先使用 HTTP。", "Certificate request failed. Continuing with HTTP."))
		}
	}
	fmt.Printf("SETUP_LANG=%s\nUSERNAME=%s\nPASSWORD=%s\nLISTEN_PORT=%d\nWEB_PATH=%s\n", c.lang, answers.user, answers.password, answers.port, answers.path)
	return nil
}
