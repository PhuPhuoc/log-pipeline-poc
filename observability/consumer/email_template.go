package main

import (
	_ "embed"
	"html"
	"html/template"
	"strings"
)

//go:embed email_template.html
var emailTemplateSource string

var emailTemplate = template.Must(template.New("email").Parse(emailTemplateSource))

type emailTheme struct {
	Icon   string
	Accent string
	Soft   string
}

type emailDetail struct {
	Label string
	Value string
}

type emailView struct {
	Title      string
	Preheader  string
	Level      string
	Icon       string
	Accent     string
	Soft       string
	Summary    string
	App        string
	Message    string
	HasMessage bool
	Details    []emailDetail
	HasDetails bool
	Cause      string
	HasCause   bool
	RawLog     string
	HasRawLog  bool
	Host       string
	Time       string
}

func emailThemeFor(level string) emailTheme {
	switch strings.ToUpper(strings.TrimSpace(level)) {
	case "ERROR":
		return emailTheme{Icon: "🚨", Accent: "#DC2626", Soft: "#FEE2E2"}
	case "WARN":
		return emailTheme{Icon: "⚠️", Accent: "#D97706", Soft: "#FEF3C7"}
	default:
		return emailTheme{Icon: "🔔", Accent: "#2563EB", Soft: "#DBEAFE"}
	}
}

// emailHTML renders the notification as an inline-styled HTML card. The
// template uses only table layout and inline CSS so it survives common email
// clients; html/template escapes every log-derived value.
func emailHTML(note notification) string {
	level := strings.ToUpper(strings.TrimSpace(note.Level))
	if level == "" {
		level = "LOG"
	}
	theme := emailThemeFor(level)

	summary := strings.TrimSpace(note.Summary)
	if summary == "" {
		summary = strings.TrimSpace(note.Title)
	}
	if summary == "" {
		summary = "Log alert"
	}

	app := strings.TrimSpace(note.App)
	if app == "" {
		app = "target-app"
	}
	message := strings.TrimSpace(note.Message)
	rawLog := strings.TrimSpace(note.Log)
	if rawLog == message {
		rawLog = ""
	}

	var details []emailDetail
	for _, item := range []struct {
		label string
		value string
	}{
		{"Workflow ID", note.WorkflowID},
		{"Run ID", note.RunID},
		{"Task queue", note.TaskQueue},
		{"Workflow type", note.WorkflowType},
	} {
		if value := strings.TrimSpace(item.value); value != "" {
			details = append(details, emailDetail{Label: item.label, Value: value})
		}
	}

	preheader := summary
	if message != "" && message != summary {
		preheader += " — " + strings.Join(strings.Fields(message), " ")
	}

	view := emailView{
		Title:      note.Title,
		Preheader:  truncateRunes(preheader, 140),
		Level:      level,
		Icon:       theme.Icon,
		Accent:     theme.Accent,
		Soft:       theme.Soft,
		Summary:    summary,
		App:        app,
		Message:    message,
		HasMessage: message != "" && message != summary,
		Details:    details,
		HasDetails: len(details) > 0,
		Cause:      strings.TrimSpace(note.Cause),
		HasCause:   strings.TrimSpace(note.Cause) != "",
		RawLog:     rawLog,
		HasRawLog:  rawLog != "",
		Host:       strings.TrimSpace(note.Host),
		Time:       strings.TrimSpace(note.Time),
	}

	var b strings.Builder
	if err := emailTemplate.Execute(&b, view); err != nil {
		return "<!doctype html><html><body><p>" + html.EscapeString(summary) + "</p></body></html>"
	}
	return b.String()
}
