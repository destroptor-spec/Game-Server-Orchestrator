package notify

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/smtp"
	"strings"
	"testing"
	"time"

	"github.com/lgsm-gui/control-plane/backend/internal/domain"
)

type idCipher struct{}

func (idCipher) Decrypt(v string) (string, error) { return v, nil }

func discardLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func testNote() domain.Notification {
	return domain.Notification{Type: "test", Severity: domain.SeverityWarning, Title: "Title", Body: "Body"}
}

func TestSendWebhookDeliversJSON(t *testing.T) {
	var got domain.Notification
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	d := NewDispatcher(nil, idCipher{}, discardLogger())
	ch := domain.NotificationChannel{Type: TypeWebhook, Secret: srv.URL}
	if err := d.Test(context.Background(), ch, testNote()); err != nil {
		t.Fatalf("send: %v", err)
	}
	if got.Title != "Title" {
		t.Fatalf("webhook payload title = %q", got.Title)
	}
}

func TestSendDiscordAndSlackFormat(t *testing.T) {
	for _, tc := range []struct {
		typ   string
		field string
	}{{TypeDiscord, "content"}, {TypeSlack, "text"}} {
		var body map[string]string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewDecoder(r.Body).Decode(&body)
			w.WriteHeader(http.StatusNoContent)
		}))
		d := NewDispatcher(nil, idCipher{}, discardLogger())
		ch := domain.NotificationChannel{Type: tc.typ, Secret: srv.URL}
		if err := d.Test(context.Background(), ch, testNote()); err != nil {
			t.Fatalf("%s send: %v", tc.typ, err)
		}
		if !strings.Contains(body[tc.field], "Title") {
			t.Fatalf("%s message %q missing title", tc.typ, body[tc.field])
		}
		srv.Close()
	}
}

func TestSendTelegram(t *testing.T) {
	var path string
	var body map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	d := NewDispatcher(nil, idCipher{}, discardLogger())
	d.telegramBase = srv.URL
	ch := domain.NotificationChannel{Type: TypeTelegram, Secret: "bot-token", Config: map[string]string{"chatId": "9001"}}
	if err := d.Test(context.Background(), ch, testNote()); err != nil {
		t.Fatalf("telegram send: %v", err)
	}
	if path != "/botbot-token/sendMessage" {
		t.Fatalf("telegram path = %q", path)
	}
	if body["chat_id"] != "9001" {
		t.Fatalf("telegram chat_id = %q", body["chat_id"])
	}
}

func TestSendEmail(t *testing.T) {
	var gotAddr, gotFrom string
	var gotTo []string
	var gotMsg []byte
	d := NewDispatcher(nil, idCipher{}, discardLogger())
	d.sendMail = func(addr string, _ smtp.Auth, from string, to []string, msg []byte) error {
		gotAddr, gotFrom, gotTo, gotMsg = addr, from, to, msg
		return nil
	}
	ch := domain.NotificationChannel{Type: TypeEmail, Secret: "pw", Config: map[string]string{
		"host": "smtp.local", "port": "587", "from": "ops@local", "to": "a@local, b@local", "username": "ops",
	}}
	if err := d.Test(context.Background(), ch, testNote()); err != nil {
		t.Fatalf("email send: %v", err)
	}
	if gotAddr != "smtp.local:587" || gotFrom != "ops@local" {
		t.Fatalf("addr=%q from=%q", gotAddr, gotFrom)
	}
	if len(gotTo) != 2 {
		t.Fatalf("recipients = %v", gotTo)
	}
	if !strings.Contains(string(gotMsg), "Subject: [WARNING] Title") {
		t.Fatalf("message missing subject: %s", gotMsg)
	}
}

func TestNon2xxIsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	d := NewDispatcher(nil, idCipher{}, discardLogger())
	ch := domain.NotificationChannel{Type: TypeWebhook, Secret: srv.URL}
	if err := d.Test(context.Background(), ch, testNote()); err == nil {
		t.Fatal("expected error for 500 response")
	}
}

func TestChannelMatches(t *testing.T) {
	prodHost := domain.Host{Labels: map[string]string{"tier": "production"}}
	warn := domain.Notification{Severity: domain.SeverityWarning, Type: "job_failed", HostID: "h1"}

	cases := []struct {
		name    string
		channel domain.NotificationChannel
		host    domain.Host
		want    bool
	}{
		{"disabled", domain.NotificationChannel{Enabled: false, Severity: domain.SeverityInfo}, prodHost, false},
		{"below threshold", domain.NotificationChannel{Enabled: true, Severity: domain.SeverityCritical}, prodHost, false},
		{"at threshold", domain.NotificationChannel{Enabled: true, Severity: domain.SeverityWarning}, prodHost, true},
		{"label filter match", domain.NotificationChannel{Enabled: true, Severity: domain.SeverityInfo, Filters: map[string]string{"tier": "production"}}, prodHost, true},
		{"label filter miss", domain.NotificationChannel{Enabled: true, Severity: domain.SeverityInfo, Filters: map[string]string{"tier": "staging"}}, prodHost, false},
		{"field filter match", domain.NotificationChannel{Enabled: true, Severity: domain.SeverityInfo, Filters: map[string]string{"type": "job_failed"}}, prodHost, true},
	}
	for _, tc := range cases {
		if got := channelMatches(tc.channel, warn, tc.host); got != tc.want {
			t.Errorf("%s: channelMatches = %v, want %v", tc.name, got, tc.want)
		}
	}
}

type fakeStore struct {
	channels []domain.NotificationChannel
}

func (f *fakeStore) ListNotificationChannels(context.Context) ([]domain.NotificationChannel, error) {
	return f.channels, nil
}
func (f *fakeStore) CreateNotification(_ context.Context, n domain.Notification) (domain.Notification, error) {
	return n, nil
}
func (f *fakeStore) GetHost(context.Context, string) (domain.Host, error) {
	return domain.Host{}, nil
}

func TestEmitStoresAndDispatches(t *testing.T) {
	hit := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hit <- struct{}{}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	store := &fakeStore{channels: []domain.NotificationChannel{
		{ID: "c1", Type: TypeWebhook, Enabled: true, Severity: domain.SeverityInfo, Secret: srv.URL},
	}}
	d := NewDispatcher(store, idCipher{}, discardLogger())
	if _, err := d.Emit(context.Background(), testNote()); err != nil {
		t.Fatalf("emit: %v", err)
	}
	select {
	case <-hit:
	case <-time.After(3 * time.Second):
		t.Fatal("dispatch did not reach the channel")
	}
}
