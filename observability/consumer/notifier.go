package main

import "context"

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
