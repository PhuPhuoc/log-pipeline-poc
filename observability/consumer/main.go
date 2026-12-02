package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type config struct {
	openSearchURL   string
	openSearchIndex string
	notifyChannel   string
	notifyLevels    []string
	ntfyURL         string
	smtpHost        string
	smtpPort        int
	smtpUsername    string
	smtpPassword    string
	smtpFrom        string
	smtpTo          []string
	smtpTimeout     time.Duration
	apiURL          string
	apiToken        string
	apiToEmail      string
	maxFutureSkew   time.Duration
	pollInterval    time.Duration
	overlap         time.Duration
	pageSize        int
	httpTimeout     time.Duration
}

type consumerState struct {
	watermark time.Time
	seen      map[string]time.Time
}

func main() {
	cfg, err := loadConfig()
	if err != nil {
		log.Fatalf("consumer: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, cfg); err != nil {
		log.Fatalf("consumer: %v", err)
	}
}

func loadConfig() (config, error) {
	cfg := config{
		openSearchURL:   stringEnv("OPENSEARCH_URL", "http://opensearch:9200"),
		openSearchIndex: stringEnv("OPENSEARCH_INDEX", "app-logs-*"),
		notifyChannel:   strings.ToLower(strings.TrimSpace(stringEnv("NOTIFY_CHANNEL", "ntfy"))),
		ntfyURL:         strings.TrimSpace(os.Getenv("NTFY_URL")),
		smtpHost:        strings.TrimSpace(os.Getenv("SMTP_HOST")),
		smtpPort:        587,
		smtpUsername:    os.Getenv("SMTP_USERNAME"),
		smtpPassword:    os.Getenv("SMTP_PASSWORD"),
		smtpFrom:        strings.TrimSpace(os.Getenv("SMTP_FROM")),
		smtpTo:          splitList(os.Getenv("SMTP_TO")),
		smtpTimeout:     10 * time.Second,
		apiURL:          strings.TrimSpace(os.Getenv("NOTIFY_API_URL")),
		apiToken:        strings.TrimSpace(os.Getenv("NOTIFY_API_TOKEN")),
		apiToEmail:      strings.TrimSpace(os.Getenv("NOTIFY_API_TO_PERSON_EMAIL")),
		maxFutureSkew:   2 * time.Minute,
		pollInterval:    3 * time.Second,
		overlap:         10 * time.Second,
		pageSize:        100,
		httpTimeout:     10 * time.Second,
	}

	var err error
	if cfg.notifyLevels, err = levelsEnv("NOTIFY_LEVELS", defaultNotifyLevels()); err != nil {
		return cfg, err
	}
	if cfg.pollInterval, err = durationEnv("POLL_INTERVAL", cfg.pollInterval); err != nil {
		return cfg, err
	}
	if cfg.overlap, err = durationEnv("OVERLAP", cfg.overlap); err != nil {
		return cfg, err
	}
	if cfg.httpTimeout, err = durationEnv("HTTP_TIMEOUT", cfg.httpTimeout); err != nil {
		return cfg, err
	}
	if cfg.smtpTimeout, err = durationEnv("SMTP_TIMEOUT", cfg.smtpTimeout); err != nil {
		return cfg, err
	}
	if cfg.maxFutureSkew, err = durationEnv("MAX_FUTURE_SKEW", cfg.maxFutureSkew); err != nil {
		return cfg, err
	}
	if cfg.pageSize, err = intEnv("PAGE_SIZE", cfg.pageSize); err != nil {
		return cfg, err
	}
	if cfg.pageSize < 1 || cfg.pageSize > 1000 {
		return cfg, fmt.Errorf("PAGE_SIZE must be between 1 and 1000")
	}
	if cfg.smtpPort, err = intEnv("SMTP_PORT", cfg.smtpPort); err != nil {
		return cfg, err
	}

	cfg.openSearchURL = strings.TrimRight(strings.TrimSpace(cfg.openSearchURL), "/")
	cfg.openSearchIndex = strings.TrimSpace(cfg.openSearchIndex)
	cfg.ntfyURL = strings.TrimSpace(cfg.ntfyURL)
	if cfg.openSearchURL == "" {
		return cfg, errors.New("OPENSEARCH_URL must not be empty")
	}
	if cfg.openSearchIndex == "" {
		return cfg, errors.New("OPENSEARCH_INDEX must not be empty")
	}

	switch cfg.notifyChannel {
	case "ntfy":
		if cfg.ntfyURL == "" {
			return cfg, errors.New("NTFY_URL must not be empty when NOTIFY_CHANNEL=ntfy")
		}
	case "email":
		if cfg.smtpHost == "" {
			return cfg, errors.New("SMTP_HOST must not be empty when NOTIFY_CHANNEL=email")
		}
		if cfg.smtpPort < 1 || cfg.smtpPort > 65535 {
			return cfg, fmt.Errorf("SMTP_PORT must be between 1 and 65535")
		}
		if cfg.smtpFrom == "" {
			return cfg, errors.New("SMTP_FROM must not be empty when NOTIFY_CHANNEL=email")
		}
		if len(cfg.smtpTo) == 0 {
			return cfg, errors.New("SMTP_TO must not be empty when NOTIFY_CHANNEL=email")
		}
	case "api":
		if cfg.apiURL == "" {
			return cfg, errors.New("NOTIFY_API_URL must not be empty when NOTIFY_CHANNEL=api")
		}
		if cfg.apiToken == "" {
			return cfg, errors.New("NOTIFY_API_TOKEN must not be empty when NOTIFY_CHANNEL=api")
		}
		if cfg.apiToEmail == "" {
			return cfg, errors.New("NOTIFY_API_TO_PERSON_EMAIL must not be empty when NOTIFY_CHANNEL=api")
		}
	case "log":
		// No external transport: alerts go to the consumer's container log.
	default:
		return cfg, fmt.Errorf("NOTIFY_CHANNEL must be ntfy, email, api, or log")
	}

	return cfg, nil
}

func run(ctx context.Context, cfg config) error {
	client := &http.Client{Timeout: cfg.httpTimeout}
	sink, err := newNotifier(cfg, client)
	if err != nil {
		return err
	}
	state := &consumerState{
		// Start now: an in-memory watermark means restarts do not replay old
		// history. The overlap still catches records arriving around startup.
		watermark: time.Now().UTC(),
		seen:      make(map[string]time.Time),
	}

	log.Printf("consumer: polling %s/%s every %s (overlap %s, max future skew %s), notifying %s levels=%s",
		cfg.openSearchURL, cfg.openSearchIndex, cfg.pollInterval, cfg.overlap, cfg.maxFutureSkew,
		sink.Name(), strings.Join(cfg.notifyLevels, ","))

	ticker := time.NewTicker(cfg.pollInterval)
	defer ticker.Stop()

	for {
		if err := poll(ctx, client, cfg, state, sink); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			log.Printf("consumer: poll: %v", err)
		}

		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

// newNotifier selects the outbound channel. Add another provider here when
// the consumer needs to deliver to something other than ntfy, email, api,
// or log.
func newNotifier(cfg config, client *http.Client) (notifier, error) {
	switch cfg.notifyChannel {
	case "ntfy":
		return newNtfyNotifier(cfg.ntfyURL, client), nil
	case "email":
		return newEmailNotifier(cfg), nil
	case "api":
		return newAPINotifier(cfg.apiURL, cfg.apiToken, cfg.apiToEmail, client), nil
	case "log":
		return newLogNotifier(), nil
	default:
		return nil, fmt.Errorf("unsupported NOTIFY_CHANNEL %q", cfg.notifyChannel)
	}
}

func poll(ctx context.Context, client *http.Client, cfg config, state *consumerState, sink notifier) error {
	now := time.Now().UTC()
	lower := state.watermark.Add(-cfg.overlap)
	upper := now.Add(cfg.maxFutureSkew)
	var searchAfter []any

	for {
		hits, err := searchLogs(ctx, client, cfg, lower, upper, searchAfter)
		if err != nil {
			return err
		}
		if len(hits) == 0 {
			return nil
		}

		for _, hit := range hits {
			if _, ok := state.seen[hit.ID]; ok {
				continue
			}
			logReceived(hit)

			ts, err := time.Parse(time.RFC3339Nano, hit.Source.Timestamp)
			if err != nil {
				log.Printf("consumer: skip %s: invalid @timestamp %q: %v", hit.ID, hit.Source.Timestamp, err)
				continue
			}

			if err := sendNotification(ctx, sink, hit.Source); err != nil {
				if !isPermanent(err) {
					return fmt.Errorf("notify %s: %w", hit.ID, err)
				}
				log.Printf("consumer: drop %s: permanent notify error: %v", hit.ID, err)
			} else {
				log.Printf("consumer: notified %s %s: %s",
					hit.Source.Level, ts.Format(time.RFC3339), briefMessage(hit.Source.Message))
			}

			state.seen[hit.ID] = ts
			state.watermark = nextWatermark(state.watermark, ts, now)
		}

		cutoff := state.watermark.Add(-cfg.overlap)
		for id, ts := range state.seen {
			if ts.Before(cutoff) {
				delete(state.seen, id)
			}
		}

		if len(hits) < cfg.pageSize {
			return nil
		}

		last := hits[len(hits)-1]
		if len(last.Sort) == 0 {
			return errors.New("search response hit is missing sort values")
		}
		searchAfter = last.Sort
	}
}

// logReceived prints every new document the poller gets from OpenSearch, even
// when its notification later fails. The full raw log is kept because the
// message is usually only the first line of a multiline record.
func logReceived(hit searchHit) {
	doc := hit.Source
	level := strings.ToUpper(strings.TrimSpace(doc.Level))
	if level == "" {
		level = "LOG"
	}
	log.Printf("consumer: received %s id=%s @%s app=%s host=%s workflowId=%s runId=%s",
		level, hit.ID, logValue(doc.Timestamp), logValue(doc.App), logValue(doc.Host),
		logValue(doc.WorkflowID), logValue(doc.RunID))

	if raw := strings.TrimSpace(doc.Log); raw != "" {
		log.Printf("consumer: record %s:\n%s", hit.ID, raw)
	} else if message := strings.TrimSpace(doc.Message); message != "" {
		log.Printf("consumer: message %s: %s", hit.ID, message)
	}
}

func logValue(value string) string {
	if value = strings.TrimSpace(value); value != "" {
		return value
	}
	return "-"
}

// nextWatermark advances the watermark to ts, but never beyond now. A
// document with a future @timestamp (clock skew) may be notified, but it must
// not move the watermark past real time or normal logs would be skipped.
func nextWatermark(current, ts, now time.Time) time.Time {
	if ts.After(now) {
		ts = now
	}
	if ts.After(current) {
		return ts
	}
	return current
}

func defaultNotifyLevels() []string {
	return []string{"WARN", "ERROR"}
}

func levelsEnv(name string, fallback []string) ([]string, error) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback, nil
	}

	allowed := map[string]bool{"WARN": true, "ERROR": true}
	seen := make(map[string]bool)
	var levels []string
	for _, part := range strings.Split(raw, ",") {
		level := strings.ToUpper(strings.TrimSpace(part))
		if level == "" {
			continue
		}
		if !allowed[level] {
			return nil, fmt.Errorf("%s: unsupported level %q (use WARN and/or ERROR)", name, level)
		}
		if !seen[level] {
			seen[level] = true
			levels = append(levels, level)
		}
	}
	if len(levels) == 0 {
		return nil, fmt.Errorf("%s must contain at least one of WARN or ERROR", name)
	}
	return levels, nil
}

func splitList(raw string) []string {
	var items []string
	for _, part := range strings.Split(raw, ",") {
		if item := strings.TrimSpace(part); item != "" {
			items = append(items, item)
		}
	}
	return items
}

func stringEnv(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func durationEnv(name string, fallback time.Duration) (time.Duration, error) {
	v := os.Getenv(name)
	if v == "" {
		return fallback, nil
	}

	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", name, err)
	}
	if d <= 0 {
		return 0, fmt.Errorf("%s must be greater than 0", name)
	}
	return d, nil
}

func intEnv(name string, fallback int) (int, error) {
	v := os.Getenv(name)
	if v == "" {
		return fallback, nil
	}

	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", name, err)
	}
	return n, nil
}
