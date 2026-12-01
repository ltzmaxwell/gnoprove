// Package mdalert provides support for creating Markdown alerts.
//
// It defines supported alert types and helper functions that can be
// called to generate Markdown for different alert types.
//
// The different alert types are documented in the Markdown docs realm:
// https://gno.land/r/docs/markdown#alerts
package mdalert
// Verbatim from gno.land/p/nt/mdalert/v0 (doc.gno, mdalert.gno) but for
// `// @` lines: the whole package. Text is uninterpreted (ufmt).


import (
	"strings"

	"gno.land/p/nt/ufmt/v0"
)

// Types of alerts.
const (
	TypeCaution Type = "CAUTION"
	TypeInfo         = "INFO"
	TypeNote         = "NOTE"
	TypeSuccess      = "SUCCESS"
	TypeTip          = "TIP"
	TypeWarning      = "WARNING"
)

type (
	// Type defines a type for the alert types.
	Type string

	// Alert defines a type for alerts.
	Alert struct {
		// Type defines the type of alert.
		Type Type

		// Title contains an optional title for the alert.
		Title string

		// Message contains alerts's message.
		Message string

		// Folded indicates that the alert must be folded on render.
		// Message is not initially visible when folded, only title is visible.
		Folded bool
	}
)

// String returns the alert as a Markdown string.
// The header is built with ufmt, so the model cannot see its text; what it
// can see is the path that returns the empty string.
// @ ensures a.Type == "" ==> result == ""
func (a Alert) String() string {
	alertType := string(a.Type)
	msg := strings.TrimSpace(a.Message)
	if msg == "" || alertType == "" {
		return ""
	}

	// Init alert fold marker
	var fold string
	if a.Folded {
		fold = "-"
	}

	// Write alert header
	var b strings.Builder
	header := ufmt.Sprintf("> [!%s]%s %s", alertType, fold, a.Title)
	b.WriteString(strings.TrimSpace(header) + "\n")

	// Write alert message
	lines := strings.Split(msg, "\n")
	for _, line := range lines {
		b.WriteString("> " + line + "\n")
	}
	return b.String()
}

// New creates a new alert.
// @ ensures result.Type == t && result.Title == title && result.Message == msg && result.Folded == folded
func New(t Type, title, msg string, folded bool) Alert {
	return Alert{
		Type:    t,
		Title:   title,
		Message: msg,
		Folded:  folded,
	}
}

// Caution returns an alert Markdown of type caution.
// @ ensures msg == "" ==> result == ""
func Caution(title, msg string) string {
	return New(TypeCaution, title, msg, false).String()
}

// Cautionf returns an alert Markdown of type caution with a formatted message.
// @ ensures format == "" && len(a) == 0 ==> result == ""
func Cautionf(title, format string, a ...any) string {
	return New(TypeCaution, title, ufmt.Sprintf(format, a...), false).String()
}

// Info returns an alert Markdown of type info.
// @ ensures msg == "" ==> result == ""
func Info(title, msg string) string {
	return New(TypeInfo, title, msg, false).String()
}

// Infof returns an alert Markdown of type info with a formatted message.
// @ ensures format == "" && len(a) == 0 ==> result == ""
func Infof(title, format string, a ...any) string {
	return New(TypeInfo, title, ufmt.Sprintf(format, a...), false).String()
}

// Note returns an alert Markdown of type note.
// @ ensures msg == "" ==> result == ""
func Note(title, msg string) string {
	return New(TypeNote, title, msg, false).String()
}

// Notef returns an alert Markdown of type note with a formatted message.
// @ ensures format == "" && len(a) == 0 ==> result == ""
func Notef(title, format string, a ...any) string {
	return New(TypeNote, title, ufmt.Sprintf(format, a...), false).String()
}

// Success returns an alert Markdown of type success.
// @ ensures msg == "" ==> result == ""
func Success(title, msg string) string {
	return New(TypeSuccess, title, msg, false).String()
}

// Notef returns an alert Markdown of type success with a formatted message.
// @ ensures format == "" && len(a) == 0 ==> result == ""
func Successf(title, format string, a ...any) string {
	return New(TypeSuccess, title, ufmt.Sprintf(format, a...), false).String()
}

// Tip returns an alert Markdown of type tip.
// @ ensures msg == "" ==> result == ""
func Tip(title, msg string) string {
	return New(TypeTip, title, msg, false).String()
}

// Tipf returns an alert Markdown of type tip with a formatted message.
// @ ensures format == "" && len(a) == 0 ==> result == ""
func Tipf(title, format string, a ...any) string {
	return New(TypeTip, title, ufmt.Sprintf(format, a...), false).String()
}

// Warning returns an alert Markdown of type warning.
// @ ensures msg == "" ==> result == ""
func Warning(title, msg string) string {
	return New(TypeWarning, title, msg, false).String()
}

// Warningf returns an alert Markdown of type warning with a formatted message.
// @ ensures format == "" && len(a) == 0 ==> result == ""
func Warningf(title, format string, a ...any) string {
	return New(TypeWarning, title, ufmt.Sprintf(format, a...), false).String()
}
