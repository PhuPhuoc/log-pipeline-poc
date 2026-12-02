package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"
)

type config struct {
	infoInterval  time.Duration
	warnInterval  time.Duration
	errorInterval time.Duration
}

func main() {
	cfg, err := loadConfig()
	if err != nil {
		log.Fatalf("target-app: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, cfg); err != nil {
		log.Fatalf("target-app: %v", err)
	}
}

func loadConfig() (config, error) {
	cfg := config{
		infoInterval:  10 * time.Second,
		warnInterval:  30 * time.Second,
		errorInterval: 50 * time.Second,
	}

	var err error
	if cfg.infoInterval, err = durationEnv("LOG_INTERVAL", cfg.infoInterval); err != nil {
		return cfg, err
	}
	if cfg.warnInterval, err = durationEnv("WARN_INTERVAL", cfg.warnInterval); err != nil {
		return cfg, err
	}
	if cfg.errorInterval, err = durationEnv("ERROR_INTERVAL", cfg.errorInterval); err != nil {
		return cfg, err
	}

	return cfg, nil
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

func run(ctx context.Context, cfg config) error {
	log.Printf("writing INFO every %s, WARN every %s, ERROR every %s",
		cfg.infoInterval, cfg.warnInterval, cfg.errorInterval)

	gen := newGenerator()
	infoTicker := time.NewTicker(cfg.infoInterval)
	warnTicker := time.NewTicker(cfg.warnInterval)
	errorTicker := time.NewTicker(cfg.errorInterval)
	defer infoTicker.Stop()
	defer warnTicker.Stop()
	defer errorTicker.Stop()

	write := func(w *os.File, record string) error {
		if _, err := w.WriteString(record); err != nil {
			return fmt.Errorf("write log: %w", err)
		}
		return nil
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-infoTicker.C:
			if err := write(os.Stdout, gen.info(time.Now())); err != nil {
				return err
			}
		case <-warnTicker.C:
			if err := write(os.Stderr, gen.warning(time.Now())); err != nil {
				return err
			}
		case <-errorTicker.C:
			if err := write(os.Stderr, gen.error(time.Now())); err != nil {
				return err
			}
		}
	}
}
