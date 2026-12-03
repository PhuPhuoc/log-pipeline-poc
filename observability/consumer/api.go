package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// apiNotifier posts alerts as a JSON message to a messaging API endpoint.
// The endpoint expects a bearer token and the same request shape as the
// messages API used by this POC.
type apiNotifier struct {
	url      string
	token    string
	toEmails []string
	client   *http.Client
}

func newAPINotifier(url, token string, toEmails []string, client *http.Client) *apiNotifier {
	return &apiNotifier{
		url:      url,
		token:    token,
		toEmails: toEmails,
		client:   client,
	}
}

func (n *apiNotifier) Name() string {
	return "api to " + strings.Join(n.toEmails, ", ")
}

type apiMessage struct {
	ToPersonEmail string `json:"toPersonEmail"`
	Markdown      string `json:"markdown"`
}

// Notify sends one message per recipient. The endpoint accepts a single
// toPersonEmail per request, so N recipients means N requests. Every recipient
// is attempted even when one fails.
func (n *apiNotifier) Notify(ctx context.Context, note notification) error {
	var permanent, transient []error
	for _, email := range n.toEmails {
		err := n.send(ctx, email, note)
		switch {
		case err == nil:
		case isPermanent(err):
			permanent = append(permanent, err)
		default:
			transient = append(transient, err)
		}
	}

	// A transient failure wins so the poller retries. That retry re-sends to
	// the recipients that already succeeded, but dropping the notification
	// would lose it for the recipient whose failure was transient.
	if len(transient) > 0 {
		return errors.Join(transient...)
	}
	if len(permanent) > 0 {
		return errors.Join(permanent...)
	}
	return nil
}

func (n *apiNotifier) send(ctx context.Context, toPersonEmail string, note notification) error {
	payload, err := json.Marshal(apiMessage{
		ToPersonEmail: toPersonEmail,
		Markdown:      note.Body,
	})
	if err != nil {
		return fmt.Errorf("marshal api message: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.url, bytes.NewReader(payload))
	if err != nil {
		return permanentErrorf("%s: create api request: %w", toPersonEmail, err)
	}
	req.Header.Set("Authorization", "Bearer "+n.token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := n.client.Do(req)
	if err != nil {
		return fmt.Errorf("%s: api publish: %w", toPersonEmail, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		// Bad credentials, unknown recipient, or a malformed message cannot
		// succeed on retry. 408 and 429 are still transient.
		if resp.StatusCode >= 400 && resp.StatusCode < 500 &&
			resp.StatusCode != http.StatusRequestTimeout &&
			resp.StatusCode != http.StatusTooManyRequests {
			return permanentErrorf("%s: api publish: %s: %s", toPersonEmail, resp.Status, strings.TrimSpace(string(msg)))
		}
		return fmt.Errorf("%s: api publish: %s: %s", toPersonEmail, resp.Status, strings.TrimSpace(string(msg)))
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
	return nil
}
