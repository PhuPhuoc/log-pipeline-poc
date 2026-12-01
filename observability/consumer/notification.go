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
		Title:    fmt.Sprintf("[%s] %s", level, truncateRunes(summary, 100)),
		Body:     strings.TrimSpace(body.String()),
		Priority: priority,
		Tags:     tags,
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
