package tgbot

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"time"

	"github.com/openmili/openmili-vpn/internal/model"
)

type Notifier struct {
	client *http.Client
}

func NewNotifier() *Notifier {
	return &Notifier{
		client: &http.Client{Timeout: 6 * time.Second},
	}
}

func (n *Notifier) SendAlert(settings model.PanelSettings, title, body string) error {
	var errs []string
	if settings.TelegramEnabled && strings.TrimSpace(settings.TelegramBotToken) != "" && strings.TrimSpace(settings.TelegramChatID) != "" {
		endpoint := fmt.Sprintf("https://api.telegram.org/bot%s/sendMessage", strings.TrimSpace(settings.TelegramBotToken))
		payload, _ := json.Marshal(map[string]any{
			"chat_id":    strings.TrimSpace(settings.TelegramChatID),
			"text":       fmt.Sprintf("*[OpenMili-VPN] %s*\n%s", title, body),
			"parse_mode": "Markdown",
		})
		resp, err := n.client.Post(endpoint, "application/json", bytes.NewReader(payload))
		if err != nil {
			errs = append(errs, "telegram: "+err.Error())
		} else {
			_ = resp.Body.Close()
			if resp.StatusCode >= 300 {
				errs = append(errs, fmt.Sprintf("telegram http %d", resp.StatusCode))
			}
		}
	}

	if strings.TrimSpace(settings.WebhookURL) != "" {
		payload, _ := json.Marshal(map[string]any{
			"source":    "openmili-vpn",
			"title":     title,
			"message":   body,
			"timestamp": time.Now().UTC().Format(time.RFC3339),
		})
		resp, err := n.client.Post(strings.TrimSpace(settings.WebhookURL), "application/json", bytes.NewReader(payload))
		if err != nil {
			errs = append(errs, "webhook: "+err.Error())
		} else {
			_ = resp.Body.Close()
		}
	}

	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return nil
}

func (n *Notifier) SendBackupDocument(settings model.PanelSettings, filename string, data []byte) error {
	if !settings.TelegramEnabled || settings.TelegramBotToken == "" || settings.TelegramChatID == "" {
		return nil
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("chat_id", settings.TelegramChatID)
	_ = mw.WriteField("caption", "OpenMili-VPN scheduled backup: "+filename)
	part, err := mw.CreateFormFile("document", filename)
	if err != nil {
		return err
	}
	if _, err := io.Copy(part, bytes.NewReader(data)); err != nil {
		return err
	}
	_ = mw.Close()

	endpoint := fmt.Sprintf("https://api.telegram.org/bot%s/sendDocument", settings.TelegramBotToken)
	resp, err := n.client.Post(endpoint, mw.FormDataContentType(), &buf)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	return nil
}
