package main

import (
	"strings"
	"testing"
)

func TestEmailHTMLThemesAndEscaping(t *testing.T) {
	tests := []struct {
		name   string
		level  string
		accent string
		icon   string
	}{
		{"warning", "WARN", "#D97706", "⚠️"},
		{"error", "ERROR", "#DC2626", "🚨"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			html := emailHTML(notification{
				Title:      "[WARN] Workflow failed",
				Level:      tt.level,
				Summary:    "Workflow failed",
				Message:    `<script>alert("x")</script>`,
				Log:        `<img src=x onerror=alert(1)>`,
				App:        "target-app",
				Host:       "host-1",
				WorkflowID: "wf-1",
				Cause:      "connection refused",
			})

			for _, want := range []string{
				tt.accent,
				tt.icon,
				"Workflow failed",
				"wf-1",
				"connection refused",
				"&lt;script&gt;",
				"&lt;img",
			} {
				if !strings.Contains(html, want) {
					t.Errorf("emailHTML() missing %q", want)
				}
			}
			for _, bad := range []string{"<script>", "<img src=x"} {
				if strings.Contains(html, bad) {
					t.Errorf("emailHTML() contains unescaped %q", bad)
				}
			}
		})
	}
}

func TestEmailMessageIsMultipartAlternative(t *testing.T) {
	msg := string(emailMessage("from@example.com", []string{"to@example.com"}, notification{
		Title:   "[WARN] workflow failed",
		Body:    "plain body",
		Level:   "WARN",
		Summary: "workflow failed",
	}))

	for _, want := range []string{
		"Content-Type: multipart/alternative;",
		"Content-Type: text/plain; charset=UTF-8",
		"Content-Type: text/html; charset=UTF-8",
		"plain body",
		"<!doctype html>",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("emailMessage() missing %q", want)
		}
	}
}
