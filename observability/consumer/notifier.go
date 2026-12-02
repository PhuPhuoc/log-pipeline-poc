package main

import (
	"context"
	"errors"
	"fmt"
	"log"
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

// logNotifier writes the formatted alert to the consumer's own output, so the
// container log is the delivery channel. It needs no external service.
type logNotifier struct{}

func newLogNotifier() *logNotifier { return &logNotifier{} }

func (n *logNotifier) Name() string { return "log" }

func (n *logNotifier) Notify(_ context.Context, note notification) error {
	log.Printf("consumer: notification: %s\n%s", note.Title, note.Body)
	return nil
}

// sendNotification formats a log document and hands it to the configured
// notifier. Formatting is intentionally separate from transport.
func sendNotification(ctx context.Context, sink notifier, doc logDocument) error {
	return sink.Notify(ctx, notificationFor(doc))
}
