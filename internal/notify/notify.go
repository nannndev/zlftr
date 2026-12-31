package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/username/zlftr/internal/config"
)

type Notifier struct {
	telegramToken  string
	telegramChatID string
	webhookURL     string
	httpClient     *http.Client
}

func NewNotifier(cfg config.Config) *Notifier {
	return &Notifier{
		telegramToken:  cfg.TelegramBotToken,
		telegramChatID: cfg.TelegramChatID,
		webhookURL:     cfg.WebhookURL,
		httpClient:     &http.Client{Timeout: 10 * time.Second},
	}
}

type Payload struct {
	Event     string `json:"event"`
	Platform  string `json:"platform"`
	PostTitle string `json:"post_title"`
	Status    string `json:"status"`
	Permalink string `json:"permalink,omitempty"`
	Error     string `json:"error,omitempty"`
	Timestamp string `json:"timestamp"`
}

func (n *Notifier) Send(ctx context.Context, p Payload) {
	if n == nil {
		return
	}
	if p.Timestamp == "" {
		p.Timestamp = time.Now().UTC().Format(time.RFC3339)
	}

	if n.telegramToken != "" && n.telegramChatID != "" {
		go n.sendTelegram(context.Background(), p)
	}
	if n.webhookURL != "" {
		go n.sendWebhook(context.Background(), p)
	}
}

func (n *Notifier) sendTelegram(ctx context.Context, p Payload) {
	icon := "✅"
	if p.Status == "failed" {
		icon = "❌"
	}
	text := fmt.Sprintf("%s *zlftr — %s*\nPost: %s\nStatus: `%s`", icon, p.Platform, p.PostTitle, p.Status)
	if p.Permalink != "" {
		text += fmt.Sprintf("\nLink: %s", p.Permalink)
	}
	if p.Error != "" {
		text += fmt.Sprintf("\nError: `%s`", p.Error)
	}

	body, _ := json.Marshal(map[string]any{
		"chat_id":    n.telegramChatID,
		"text":       text,
		"parse_mode": "Markdown",
	})
	endpoint := fmt.Sprintf("https://api.telegram.org/bot%s/sendMessage", n.telegramToken)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := n.httpClient.Do(req)
	if err != nil {
		log.Printf("gagal kirim notifikasi Telegram: %v", err)
		return
	}
	_ = resp.Body.Close()
}

func (n *Notifier) sendWebhook(ctx context.Context, p Payload) {
	body, err := json.Marshal(p)
	if err != nil {
		return
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.webhookURL, bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := n.httpClient.Do(req)
	if err != nil {
		log.Printf("gagal kirim webhook notifikasi: %v", err)
		return
	}
	_ = resp.Body.Close()
}
