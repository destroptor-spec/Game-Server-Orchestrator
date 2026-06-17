// Package notify delivers notifications to configured channels (generic
// webhook, Discord, Slack, Telegram, and SMTP email). Channel secrets are
// stored encrypted and decrypted only at send time.
package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/smtp"
	"strings"
	"time"

	"github.com/lgsm-gui/control-plane/backend/internal/domain"
)

// Channel types understood by the dispatcher.
const (
	TypeWebhook  = "webhook"
	TypeDiscord  = "discord"
	TypeSlack    = "slack"
	TypeTelegram = "telegram"
	TypeEmail    = "email"
)

// Store is the narrow persistence surface the dispatcher needs.
type Store interface {
	ListNotificationChannels(ctx context.Context) ([]domain.NotificationChannel, error)
	CreateNotification(ctx context.Context, n domain.Notification) (domain.Notification, error)
	GetHost(ctx context.Context, id string) (domain.Host, error)
}

// Decryptor reverses the at-rest encryption applied to channel secrets.
type Decryptor interface {
	Decrypt(value string) (string, error)
}

// SMTPSender abstracts smtp.SendMail so email delivery is testable.
type SMTPSender func(addr string, auth smtp.Auth, from string, to []string, msg []byte) error

// Dispatcher fans notifications out to matching channels.
type Dispatcher struct {
	store        Store
	cipher       Decryptor
	logger       *slog.Logger
	client       *http.Client
	telegramBase string
	sendMail     SMTPSender
}

func NewDispatcher(store Store, cipher Decryptor, logger *slog.Logger) *Dispatcher {
	return &Dispatcher{
		store:        store,
		cipher:       cipher,
		logger:       logger,
		client:       &http.Client{Timeout: 15 * time.Second},
		telegramBase: "https://api.telegram.org",
		sendMail:     smtp.SendMail,
	}
}

// Emit persists the notification and dispatches it to matching channels in the
// background, returning the stored record immediately.
func (d *Dispatcher) Emit(ctx context.Context, n domain.Notification) (domain.Notification, error) {
	stored, err := d.store.CreateNotification(ctx, n)
	if err != nil {
		return domain.Notification{}, err
	}
	go d.dispatch(context.Background(), stored)
	return stored, nil
}

// Test sends a single notification to one channel synchronously and returns the
// delivery error, if any.
func (d *Dispatcher) Test(ctx context.Context, channel domain.NotificationChannel, n domain.Notification) error {
	return d.send(ctx, channel, n)
}

func (d *Dispatcher) dispatch(ctx context.Context, n domain.Notification) {
	channels, err := d.store.ListNotificationChannels(ctx)
	if err != nil {
		d.logger.Warn("notify: list channels failed", "error", err)
		return
	}
	var host domain.Host
	if n.HostID != "" {
		host, _ = d.store.GetHost(ctx, n.HostID)
	}
	for _, channel := range channels {
		if !channelMatches(channel, n, host) {
			continue
		}
		if err := d.send(ctx, channel, n); err != nil {
			d.logger.Warn("notify: delivery failed", "channel", channel.ID, "type", channel.Type, "error", err)
		}
	}
}

func (d *Dispatcher) send(ctx context.Context, channel domain.NotificationChannel, n domain.Notification) error {
	secret, err := d.cipher.Decrypt(channel.Secret)
	if err != nil {
		return fmt.Errorf("decrypt channel secret: %w", err)
	}
	switch channel.Type {
	case TypeWebhook:
		return d.sendWebhook(ctx, secret, n)
	case TypeDiscord:
		return d.postJSON(ctx, secret, map[string]string{"content": message(n)})
	case TypeSlack:
		return d.postJSON(ctx, secret, map[string]string{"text": message(n)})
	case TypeTelegram:
		return d.sendTelegram(ctx, secret, channel.Config, n)
	case TypeEmail:
		return d.sendEmail(channel.Config, secret, n)
	default:
		return fmt.Errorf("unsupported notification channel type %q", channel.Type)
	}
}

func (d *Dispatcher) sendWebhook(ctx context.Context, url string, n domain.Notification) error {
	if url == "" {
		return fmt.Errorf("webhook channel missing url secret")
	}
	return d.postJSON(ctx, url, n)
}

func (d *Dispatcher) sendTelegram(ctx context.Context, token string, config map[string]string, n domain.Notification) error {
	if token == "" {
		return fmt.Errorf("telegram channel missing bot token")
	}
	chatID := config["chatId"]
	if chatID == "" {
		return fmt.Errorf("telegram channel missing chatId")
	}
	url := fmt.Sprintf("%s/bot%s/sendMessage", strings.TrimRight(d.telegramBase, "/"), token)
	return d.postJSON(ctx, url, map[string]string{"chat_id": chatID, "text": message(n)})
}

func (d *Dispatcher) sendEmail(config map[string]string, password string, n domain.Notification) error {
	host := config["host"]
	port := config["port"]
	from := config["from"]
	to := splitList(config["to"])
	if host == "" || port == "" || from == "" || len(to) == 0 {
		return fmt.Errorf("email channel requires host, port, from, and to")
	}
	var auth smtp.Auth
	if user := config["username"]; user != "" {
		auth = smtp.PlainAuth("", user, password, host)
	}
	msg := buildEmail(from, to, "["+strings.ToUpper(string(n.Severity))+"] "+n.Title, n.Body)
	return d.sendMail(host+":"+port, auth, from, to, msg)
}

func (d *Dispatcher) postJSON(ctx context.Context, url string, body any) error {
	if url == "" {
		return fmt.Errorf("missing delivery url")
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := d.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("delivery returned status %d", resp.StatusCode)
	}
	return nil
}

func channelMatches(channel domain.NotificationChannel, n domain.Notification, host domain.Host) bool {
	if !channel.Enabled {
		return false
	}
	if severityRank(n.Severity) < severityRank(channel.Severity) {
		return false
	}
	for key, value := range channel.Filters {
		if !filterMatches(key, value, n, host) {
			return false
		}
	}
	return true
}

func filterMatches(key, value string, n domain.Notification, host domain.Host) bool {
	switch key {
	case "type":
		return n.Type == value
	case "hostId":
		return n.HostID == value
	case "instanceId":
		return n.InstanceID == value
	case "severity":
		return string(n.Severity) == value
	}
	if host.Labels != nil {
		return host.Labels[key] == value
	}
	return false
}

func severityRank(s domain.Severity) int {
	switch s {
	case domain.SeverityCritical:
		return 2
	case domain.SeverityWarning:
		return 1
	default:
		return 0
	}
}

func message(n domain.Notification) string {
	return "[" + strings.ToUpper(string(n.Severity)) + "] " + n.Title + "\n" + n.Body
}

func buildEmail(from string, to []string, subject, body string) []byte {
	var b strings.Builder
	b.WriteString("From: " + from + "\r\n")
	b.WriteString("To: " + strings.Join(to, ", ") + "\r\n")
	b.WriteString("Subject: " + subject + "\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	b.WriteString("\r\n")
	b.WriteString(body)
	return []byte(b.String())
}

func splitList(value string) []string {
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
