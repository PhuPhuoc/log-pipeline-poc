package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestAPINotifyPostsMarkdown(t *testing.T) {
	var got apiMessage
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if auth := r.Header.Get("Authorization"); auth != "Bearer test-token" {
			t.Errorf("Authorization = %q, want Bearer test-token", auth)
		}
		if ct := r.Header.Get("Content-Type"); ct != "application/json" {
			t.Errorf("Content-Type = %q, want application/json", ct)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode request: %v", err)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	note := notification{Title: "[ERROR] boom", Body: "**ERROR** · `app`\n\nboom"}
	if err := newAPINotifier(srv.URL, "test-token", []string{"user@example.com"}, srv.Client()).Notify(context.Background(), note); err != nil {
		t.Fatalf("Notify() error: %v", err)
	}
	if got.ToPersonEmail != "user@example.com" {
		t.Fatalf("toPersonEmail = %q, want user@example.com", got.ToPersonEmail)
	}
	if got.Markdown != note.Body {
		t.Fatalf("markdown = %q, want %q", got.Markdown, note.Body)
	}
}

func TestAPIPermanentClassification(t *testing.T) {
	tests := []struct {
		code int
		want bool
	}{
		{http.StatusBadRequest, true},
		{http.StatusUnauthorized, true},
		{http.StatusForbidden, true},
		{http.StatusNotFound, true},
		{http.StatusUnsupportedMediaType, true},
		{http.StatusRequestTimeout, false},
		{http.StatusTooManyRequests, false},
		{http.StatusInternalServerError, false},
		{http.StatusServiceUnavailable, false},
	}

	for _, tt := range tests {
		t.Run(http.StatusText(tt.code), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.code)
			}))
			defer srv.Close()

			err := newAPINotifier(srv.URL, "token", []string{"user@example.com"}, srv.Client()).
				Notify(context.Background(), notification{Body: "b"})
			if err == nil {
				t.Fatal("expected an error")
			}
			if got := isPermanent(err); got != tt.want {
				t.Fatalf("isPermanent(%d) = %v, want %v", tt.code, got, tt.want)
			}
		})
	}
}

func TestLoadConfigAPIChannel(t *testing.T) {
	t.Setenv("NOTIFY_CHANNEL", "api")
	t.Setenv("NOTIFY_API_URL", "https://messages.example.test/v1/messages")
	t.Setenv("NOTIFY_API_TOKEN", "test-token")
	t.Setenv("NOTIFY_API_TO_PERSON_EMAIL", "user@example.com, second@example.com ")
	t.Setenv("NTFY_URL", "")
	t.Setenv("SMTP_HOST", "")
	t.Setenv("SMTP_FROM", "")
	t.Setenv("SMTP_TO", "")

	cfg, err := loadConfig()
	if err != nil {
		t.Fatalf("loadConfig() with NOTIFY_CHANNEL=api: %v", err)
	}
	if cfg.apiURL != "https://messages.example.test/v1/messages" {
		t.Fatalf("apiURL = %q, want configured endpoint", cfg.apiURL)
	}
	if cfg.apiToken != "test-token" || len(cfg.apiToEmails) != 2 ||
		cfg.apiToEmails[0] != "user@example.com" || cfg.apiToEmails[1] != "second@example.com" {
		t.Fatalf("api config = %q/%v", cfg.apiToken, cfg.apiToEmails)
	}

	sink, err := newNotifier(cfg, http.DefaultClient)
	if err != nil {
		t.Fatalf("newNotifier() with NOTIFY_CHANNEL=api: %v", err)
	}
	if got := sink.Name(); got != "api to user@example.com, second@example.com" {
		t.Fatalf("notifier name = %q", got)
	}
}

func TestLoadConfigAPIRequiresEndpointTokenAndRecipient(t *testing.T) {
	t.Setenv("NOTIFY_CHANNEL", "api")
	t.Setenv("NOTIFY_API_URL", "")
	t.Setenv("NOTIFY_API_TOKEN", "test-token")
	t.Setenv("NOTIFY_API_TO_PERSON_EMAIL", "user@example.com")
	if _, err := loadConfig(); err == nil {
		t.Fatal("loadConfig() must fail without NOTIFY_API_URL")
	}

	t.Setenv("NOTIFY_API_URL", "https://messages.example.test/v1/messages")
	t.Setenv("NOTIFY_API_TOKEN", "")
	if _, err := loadConfig(); err == nil {
		t.Fatal("loadConfig() must fail without NOTIFY_API_TOKEN")
	}

	t.Setenv("NOTIFY_API_TOKEN", "test-token")
	t.Setenv("NOTIFY_API_TO_PERSON_EMAIL", "")
	if _, err := loadConfig(); err == nil {
		t.Fatal("loadConfig() must fail without NOTIFY_API_TO_PERSON_EMAIL")
	}

	t.Setenv("NOTIFY_API_TO_PERSON_EMAIL", " , ")
	if _, err := loadConfig(); err == nil {
		t.Fatal("loadConfig() must fail when NOTIFY_API_TO_PERSON_EMAIL has no addresses")
	}
}

func TestAPINotifyMultipleRecipients(t *testing.T) {
	var (
		mu  sync.Mutex
		got []apiMessage
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var msg apiMessage
		if err := json.NewDecoder(r.Body).Decode(&msg); err != nil {
			t.Errorf("decode body: %v", err)
		}
		mu.Lock()
		got = append(got, msg)
		mu.Unlock()
	}))
	defer srv.Close()

	emails := []string{"a@example.com", "b@example.com", "c@example.com"}
	note := notification{Body: "**ERROR** · `app`\n\nboom"}
	sink := newAPINotifier(srv.URL, "token", emails, srv.Client())
	if err := sink.Notify(context.Background(), note); err != nil {
		t.Fatalf("Notify() error: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(got) != len(emails) {
		t.Fatalf("requests = %d, want %d", len(got), len(emails))
	}
	for i, email := range emails {
		if got[i].ToPersonEmail != email {
			t.Fatalf("request %d toPersonEmail = %q, want %q", i, got[i].ToPersonEmail, email)
		}
		if got[i].Markdown != note.Body {
			t.Fatalf("request %d markdown = %q, want %q", i, got[i].Markdown, note.Body)
		}
	}
	if name := sink.Name(); name != "api to a@example.com, b@example.com, c@example.com" {
		t.Fatalf("Name() = %q", name)
	}
}

func TestAPINotifyContinuesAfterPermanentFailure(t *testing.T) {
	var (
		mu   sync.Mutex
		seen []string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var msg apiMessage
		if err := json.NewDecoder(r.Body).Decode(&msg); err != nil {
			t.Errorf("decode body: %v", err)
		}
		mu.Lock()
		seen = append(seen, msg.ToPersonEmail)
		mu.Unlock()
		if msg.ToPersonEmail == "bad@example.com" {
			http.Error(w, "unknown recipient", http.StatusBadRequest)
			return
		}
	}))
	defer srv.Close()

	err := newAPINotifier(srv.URL, "token", []string{"bad@example.com", "good@example.com"}, srv.Client()).
		Notify(context.Background(), notification{Body: "b"})
	if err == nil {
		t.Fatal("expected an error for the rejected recipient")
	}
	if !isPermanent(err) {
		t.Fatalf("error must stay permanent, got %v", err)
	}
	if !strings.Contains(err.Error(), "bad@example.com") {
		t.Fatalf("error %q must name the rejected recipient", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(seen) != 2 || seen[0] != "bad@example.com" || seen[1] != "good@example.com" {
		t.Fatalf("attempted recipients = %v, want both in order", seen)
	}
}

func TestAPINotifyTransientWinsOverPermanent(t *testing.T) {
	var (
		mu   sync.Mutex
		seen []string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var msg apiMessage
		if err := json.NewDecoder(r.Body).Decode(&msg); err != nil {
			t.Errorf("decode body: %v", err)
		}
		mu.Lock()
		seen = append(seen, msg.ToPersonEmail)
		mu.Unlock()
		switch msg.ToPersonEmail {
		case "bad@example.com":
			http.Error(w, "unknown recipient", http.StatusBadRequest)
		case "down@example.com":
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
		}
	}))
	defer srv.Close()

	err := newAPINotifier(srv.URL, "token",
		[]string{"bad@example.com", "down@example.com", "ok@example.com"}, srv.Client()).
		Notify(context.Background(), notification{Body: "b"})
	if err == nil {
		t.Fatal("expected an error")
	}
	if isPermanent(err) {
		t.Fatalf("error must stay retryable while a transient failure remains, got %v", err)
	}
	if !strings.Contains(err.Error(), "down@example.com") {
		t.Fatalf("error %q must name the recipient that failed transiently", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(seen) != 3 {
		t.Fatalf("attempted %d recipients, want all 3", len(seen))
	}
}
