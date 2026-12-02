package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// apiNotifier posts alerts as a JSON message to a messaging API endpoint.
// The endpoint expects a bearer token and the same request shape as the
// messages API used by this POC.
type apiNotifier struct {
	url           string
	token         string
	toPersonEmail string
	client        *http.Client
}

func newAPINotifier(url, token, toPersonEmail string, client *http.Client) *apiNotifier {
	return &apiNotifier{
		url:           url,
		token:         token,
		toPersonEmail: toPersonEmail,
		client:        client,
	}
}

func (n *apiNotifier) Name() string {
	return "api to " + n.toPersonEmail
}

type apiMessage struct {
	ToPersonEmail string `json:"toPersonEmail"`
	Markdown      string `json:"markdown"`
}

func (n *apiNotifier) Notify(ctx context.Context, note notification) error {
	payload, err := json.Marshal(apiMessage{
		ToPersonEmail: n.toPersonEmail,
		Markdown:      note.Body,
	})
	if err != nil {
		return fmt.Errorf("marshal api message: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.url, bytes.NewReader(payload))
	if err != nil {
		return permanentErrorf("create api request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+n.token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := n.client.Do(req)
	if err != nil {
		return fmt.Errorf("api publish: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		// Bad credentials, unknown recipient, or a malformed message cannot
		// succeed on retry. 408 and 429 are still transient.
		if resp.StatusCode >= 400 && resp.StatusCode < 500 &&
			resp.StatusCode != http.StatusRequestTimeout &&
			resp.StatusCode != http.StatusTooManyRequests {
			return permanentErrorf("api publish: %s: %s", resp.Status, strings.TrimSpace(string(msg)))
		}
		return fmt.Errorf("api publish: %s: %s", resp.Status, strings.TrimSpace(string(msg)))
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
	return nil
}
