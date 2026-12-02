package main

import (
	"fmt"
	"strings"
)

type notification struct {
	Title    string
	Body     string
	Priority string
	Tags     string

	// Structured fields used by the HTML email template. They are populated
	// from the same document as Body so transports do not re-parse Markdown.
	Level        string
	Summary      string
	Message      string
	App          string
	Host         string
	WorkflowID   string
	RunID        string
	TaskQueue    string
	WorkflowType string
	Cause        string
	Time         string
	Log          string
}

func notificationFor(doc logDocument) notification {
	level := strings.ToUpper(strings.TrimSpace(doc.Level))
	if level == "" {
		level = "LOG"
	}

	summary := briefMessage(doc.Message)
	if summary == "" {
		summary = "Log alert"
	}

	priority := "default"
	tags := "memo"
	switch level {
	case "ERROR":
		priority = "urgent"
		tags = "rotating_light"
	case "WARN":
		priority = "default"
		tags = "warning"
	}

	app := strings.TrimSpace(doc.App)
	if app == "" {
		app = "target-app"
	}

	runID, cause := extractDetails(doc)

	var body strings.Builder
	fmt.Fprintf(&body, "**%s** · `%s`\n\n", level, app)
	addField(&body, "Message", doc.Message)
	addField(&body, "Workflow ID", doc.WorkflowID)
	addField(&body, "Run ID", runID)
	addField(&body, "Task queue", doc.TaskQueue)
	addField(&body, "Workflow type", doc.WorkflowType)
	addField(&body, "Cause", cause)
	addField(&body, "Host", doc.Host)
	addField(&body, "Time", doc.Timestamp)

	return notification{
		Title:        fmt.Sprintf("[%s] %s", level, truncateRunes(summary, 100)),
		Body:         strings.TrimSpace(body.String()),
		Priority:     priority,
		Tags:         tags,
		Level:        level,
		Summary:      summary,
		Message:      doc.Message,
		App:          app,
		Host:         doc.Host,
		WorkflowID:   doc.WorkflowID,
		RunID:        runID,
		TaskQueue:    doc.TaskQueue,
		WorkflowType: doc.WorkflowType,
		Cause:        cause,
		Time:         doc.Timestamp,
		Log:          doc.Log,
	}
}

func extractDetails(doc logDocument) (runID, cause string) {
	runID = strings.TrimSpace(doc.RunID)
	cause = strings.TrimSpace(doc.Cause)

	for _, line := range strings.Split(doc.Log, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case runID == "" && strings.HasPrefix(line, "run-id:"):
			runID = strings.TrimSpace(strings.TrimPrefix(line, "run-id:"))
		case cause == "" && strings.HasPrefix(line, "raw error:"):
			cause = strings.TrimSpace(strings.TrimPrefix(line, "raw error:"))
		}
	}

	return runID, cause
}

func addField(body *strings.Builder, label, value string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	fmt.Fprintf(body, "**%s**\n%s\n\n", label, value)
}

func briefMessage(message string) string {
	return strings.Join(strings.Fields(message), " ")
}

func truncateRunes(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max-3]) + "..."
}
