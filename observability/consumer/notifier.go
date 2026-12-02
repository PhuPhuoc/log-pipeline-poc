package main

import (
	"context"
	"errors"
	"fmt"
)

// permanentError marks a delivery failure that retrying cannot fix, such as a
// wrong ntfy topic (4xx) or a permanent SMTP 5xx response. The consumer
// advances past it instead of stalling the whole pipeline.
type permanentError struct {
	err error
}

func (e *permanentError) Error() string { return e.err.Error() }
func (e *permanentError) Unwrap() error { return e.err }

func permanentErrorf(format string, args ...any) error {
	return &permanentError{err: fmt.Errorf(format, args...)}
}

func isPermanent(err error) bool {
	var target *permanentError
	return errors.As(err, &target)
}

// notifier is the delivery channel for an alert. Implement this interface
// (Slack, Telegram, email, ...) without changing the polling logic.
type notifier interface {
	Notify(ctx context.Context, note notification) error
	Name() string
}

// sendNotification formats a log document and hands it to the configured
// notifier. Formatting is intentionally separate from transport.
func sendNotification(ctx context.Context, sink notifier, doc logDocument) error {
	return sink.Notify(ctx, notificationFor(doc))
}
