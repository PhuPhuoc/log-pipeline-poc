package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"mime/multipart"
	"net"
	"net/smtp"
	"net/textproto"
	"strconv"
	"strings"
	"time"
)

type emailNotifier struct {
	host     string
	port     int
	username string
	password string
	from     string
	to       []string
	timeout  time.Duration
}

func newEmailNotifier(cfg config) *emailNotifier {
	return &emailNotifier{
		host:     cfg.smtpHost,
		port:     cfg.smtpPort,
		username: cfg.smtpUsername,
		password: cfg.smtpPassword,
		from:     cfg.smtpFrom,
		to:       cfg.smtpTo,
		timeout:  cfg.smtpTimeout,
	}
}

func (n *emailNotifier) Name() string {
	return "email to " + strings.Join(n.to, ",")
}

func (n *emailNotifier) Notify(ctx context.Context, note notification) error {
	addr := net.JoinHostPort(n.host, strconv.Itoa(n.port))
	conn, err := (&net.Dialer{Timeout: n.timeout}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("dial smtp: %w", err)
	}
	defer conn.Close()
	if n.timeout > 0 {
		_ = conn.SetDeadline(time.Now().Add(n.timeout))
	}

	client, err := smtp.NewClient(conn, n.host)
	if err != nil {
		return smtpFailure("greeting", err)
	}
	defer client.Close()

	if ok, _ := client.Extension("STARTTLS"); ok {
		tlsConfig := &tls.Config{ServerName: n.host, MinVersion: tls.VersionTLS12}
		if err := client.StartTLS(tlsConfig); err != nil {
			return smtpFailure("starttls", err)
		}
	} else if n.username != "" {
		return errors.New("smtp server does not support STARTTLS")
	}

	if n.username != "" {
		auth := smtp.PlainAuth("", n.username, n.password, n.host)
		if err := client.Auth(auth); err != nil {
			return smtpFailure("auth", err)
		}
	}

	if err := client.Mail(n.from); err != nil {
		return smtpFailure("mail from", err)
	}
	for _, recipient := range n.to {
		if err := client.Rcpt(recipient); err != nil {
			return smtpFailure("rcpt "+recipient, err)
		}
	}

	w, err := client.Data()
	if err != nil {
		return smtpFailure("data", err)
	}
	if _, err := w.Write(emailMessage(n.from, n.to, note)); err != nil {
		_ = w.Close()
		return fmt.Errorf("smtp write: %w", err)
	}
	if err := w.Close(); err != nil {
		return smtpFailure("finish data", err)
	}
	// The message was accepted by the server. A failed QUIT must not cause a
	// retry and duplicate delivery.
	_ = client.Quit()
	return nil
}

func smtpFailure(op string, err error) error {
	var protoErr *textproto.Error
	if errors.As(err, &protoErr) && protoErr.Code >= 500 && protoErr.Code < 600 {
		return permanentErrorf("smtp %s: %w", op, err)
	}
	return fmt.Errorf("smtp %s: %w", op, err)
}

func crlfText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\n", "\r\n")
}

func emailMessage(from string, to []string, note notification) []byte {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)

	textHeader := textproto.MIMEHeader{}
	textHeader.Set("Content-Type", "text/plain; charset=UTF-8")
	textHeader.Set("Content-Transfer-Encoding", "8bit")
	if part, err := mw.CreatePart(textHeader); err == nil {
		_, _ = part.Write([]byte(crlfText(note.Body) + "\r\n"))
	}

	htmlHeader := textproto.MIMEHeader{}
	htmlHeader.Set("Content-Type", "text/html; charset=UTF-8")
	htmlHeader.Set("Content-Transfer-Encoding", "8bit")
	if part, err := mw.CreatePart(htmlHeader); err == nil {
		_, _ = part.Write([]byte(crlfText(emailHTML(note))))
	}
	_ = mw.Close()

	var b strings.Builder
	fmt.Fprintf(&b, "From: %s\r\n", sanitizeHeader(from))
	fmt.Fprintf(&b, "To: %s\r\n", sanitizeHeader(strings.Join(to, ", ")))
	fmt.Fprintf(&b, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", sanitizeHeader(note.Title)))
	fmt.Fprintf(&b, "Date: %s\r\n", time.Now().Format(time.RFC1123Z))
	b.WriteString("MIME-Version: 1.0\r\n")
	fmt.Fprintf(&b, "Content-Type: multipart/alternative; boundary=%q\r\n", mw.Boundary())
	b.WriteString("\r\n")
	b.Write(body.Bytes())
	return []byte(b.String())
}

func sanitizeHeader(value string) string {
	return strings.NewReplacer("\r", "", "\n", "").Replace(value)
}
