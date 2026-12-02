package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"testing"
	"time"
)

func TestNextWatermark(t *testing.T) {
	now := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	past := now.Add(-time.Minute)
	future := now.Add(time.Minute)

	tests := []struct {
		name    string
		current time.Time
		ts      time.Time
		want    time.Time
	}{
		{"advance to past", past, now.Add(-time.Second), now.Add(-time.Second)},
		{"future capped at now", past, future, now},
		{"no regression", now, past, now},
		{"equal", now, now, now},
		{"current already future", future, past, future},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := nextWatermark(tt.current, tt.ts, now); !got.Equal(tt.want) {
				t.Fatalf("nextWatermark() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestIsPermanent(t *testing.T) {
	if !isPermanent(permanentErrorf("bad topic")) {
		t.Fatal("permanentErrorf should be permanent")
	}
	wrapped := fmt.Errorf("wrap: %w", permanentErrorf("wrapped"))
	if !isPermanent(wrapped) {
		t.Fatal("wrapped permanent error should be permanent")
	}
	if isPermanent(errors.New("network down")) {
		t.Fatal("plain error must be transient")
	}
}

func TestNtfyPermanentClassification(t *testing.T) {
	tests := []struct {
		code int
		want bool
	}{
		{http.StatusNotFound, true},
		{http.StatusRequestEntityTooLarge, true},
		{http.StatusBadRequest, true},
		{http.StatusRequestTimeout, false},
		{http.StatusTooManyRequests, false},
		{http.StatusInternalServerError, false},
	}

	for _, tt := range tests {
		t.Run(http.StatusText(tt.code), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.code)
			}))
			defer srv.Close()

			err := newNtfyNotifier(srv.URL, srv.Client()).Notify(context.Background(), notification{
				Title: "t",
				Body:  "b",
			})
			if err == nil {
				t.Fatal("expected an error")
			}
			if got := isPermanent(err); got != tt.want {
				t.Fatalf("isPermanent(%d) = %v, want %v", tt.code, got, tt.want)
			}
		})
	}
}

type fakeNotifier struct {
	calls int
}

func (f *fakeNotifier) Notify(ctx context.Context, note notification) error {
	f.calls++
	if f.calls == 1 {
		return permanentErrorf("bad topic")
	}
	return nil
}

func (f *fakeNotifier) Name() string { return "fake" }

func TestPollContinuesAfterPermanentNotifyError(t *testing.T) {
	ts1 := time.Now().UTC().Add(-2 * time.Minute)
	ts2 := ts1.Add(5 * time.Second)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"hits":{"hits":[`+
			`{"_id":"1","_source":{"@timestamp":%q,"level":"WARN","message":"one"}},`+
			`{"_id":"2","_source":{"@timestamp":%q,"level":"ERROR","message":"two"}}]}}`,
			ts1.Format(time.RFC3339Nano), ts2.Format(time.RFC3339Nano))
	}))
	defer srv.Close()

	cfg := config{
		openSearchURL:   srv.URL,
		openSearchIndex: "app-logs-*",
		notifyLevels:    []string{"WARN", "ERROR"},
		pageSize:        100,
		overlap:         10 * time.Second,
		maxFutureSkew:   2 * time.Minute,
	}
	state := &consumerState{
		watermark: ts1.Add(-time.Minute),
		seen:      make(map[string]time.Time),
	}
	sink := &fakeNotifier{}

	if err := poll(context.Background(), srv.Client(), cfg, state, sink); err != nil {
		t.Fatalf("poll() returned error: %v", err)
	}
	if sink.calls != 2 {
		t.Fatalf("notify calls = %d, want 2", sink.calls)
	}
	for _, id := range []string{"1", "2"} {
		if _, ok := state.seen[id]; !ok {
			t.Fatalf("hit %s was not marked seen", id)
		}
	}
}

func TestSMTPFailureClassification(t *testing.T) {
	if !isPermanent(smtpFailure("rcpt", &textproto.Error{Code: 550, Msg: "no such user"})) {
		t.Fatal("SMTP 550 should be permanent")
	}
	if !isPermanent(smtpFailure("auth", &textproto.Error{Code: 535, Msg: "auth failed"})) {
		t.Fatal("SMTP 535 should be permanent")
	}
	if isPermanent(smtpFailure("rcpt", &textproto.Error{Code: 451, Msg: "try later"})) {
		t.Fatal("SMTP 451 should be transient")
	}
	if isPermanent(smtpFailure("data", errors.New("network"))) {
		t.Fatal("non-SMTP error should be transient")
	}
}
