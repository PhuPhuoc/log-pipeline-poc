package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
	if err := newAPINotifier(srv.URL, "test-token", "user@example.com", srv.Client()).Notify(context.Background(), note); err != nil {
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

			err := newAPINotifier(srv.URL, "token", "user@example.com", srv.Client()).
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
	t.Setenv("NOTIFY_API_TO_PERSON_EMAIL", "user@example.com")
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
	if cfg.apiToken != "test-token" || cfg.apiToEmail != "user@example.com" {
		t.Fatalf("api config = %q/%q", cfg.apiToken, cfg.apiToEmail)
	}

	sink, err := newNotifier(cfg, http.DefaultClient)
	if err != nil {
		t.Fatalf("newNotifier() with NOTIFY_CHANNEL=api: %v", err)
	}
	if got := sink.Name(); got != "api to user@example.com" {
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
}
