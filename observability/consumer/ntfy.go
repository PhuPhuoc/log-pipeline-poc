package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
)

type ntfyNotifier struct {
	url    string
	client *http.Client
}

func newNtfyNotifier(url string, client *http.Client) *ntfyNotifier {
	return &ntfyNotifier{url: url, client: client}
}

func (n *ntfyNotifier) Name() string {
	return "ntfy " + n.url
}

func (n *ntfyNotifier) Notify(ctx context.Context, note notification) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.url, strings.NewReader(note.Body))
	if err != nil {
		return permanentErrorf("create ntfy request: %w", err)
	}
	req.Header.Set("Content-Type", "text/plain; charset=utf-8")
	req.Header.Set("Markdown", "yes")
	req.Header.Set("Title", note.Title)
	req.Header.Set("Priority", note.Priority)
	req.Header.Set("Tags", note.Tags)

	resp, err := n.client.Do(req)
	if err != nil {
		return fmt.Errorf("publish: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		if resp.StatusCode >= 400 && resp.StatusCode < 500 &&
			resp.StatusCode != http.StatusRequestTimeout &&
			resp.StatusCode != http.StatusTooManyRequests {
			return permanentErrorf("publish: %s: %s", resp.Status, strings.TrimSpace(string(msg)))
		}
		return fmt.Errorf("publish: %s: %s", resp.Status, strings.TrimSpace(string(msg)))
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
	return nil
}
