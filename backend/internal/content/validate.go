// Package content validates plain-text campaign copy without retaining recipient data.
package content

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const (
	firstName    = "{{first_name}}"
	smsLimit     = 160
	subjectLimit = 80
)

type Templates struct {
	SMS     string `json:"sms"`
	Subject string `json:"email_subject"`
	Body    string `json:"email_body"`
}

// Normalized returns the same NFC text and LF line endings used by validation.
func (t Templates) Normalized() Templates {
	return Templates{
		SMS:     normalizeText(t.SMS),
		Subject: normalizeText(t.Subject),
		Body:    normalizeText(t.Body),
	}
}

type Recipient struct {
	FirstName  string
	SMS, Email bool
}

type FieldReport struct {
	TemplateLength    int    `json:"template_length"`
	Limit             int    `json:"limit,omitempty"`
	TemplateError     string `json:"template_error,omitempty"`
	MaxRenderedLength int    `json:"max_rendered_length"`
	OverflowCount     int    `json:"overflow_count"`
	InvalidCount      int    `json:"invalid_count"`
}

type Report struct {
	Valid bool `json:"valid"`
	SMS   struct {
		Reachable int         `json:"reachable"`
		Message   FieldReport `json:"message"`
	} `json:"sms"`
	Email struct {
		Reachable int         `json:"reachable"`
		Subject   FieldReport `json:"subject"`
		Body      FieldReport `json:"body"`
	} `json:"email"`
}

func (f FieldReport) valid() bool {
	return f.TemplateError == "" && f.OverflowCount == 0 && f.InvalidCount == 0
}

// Validate checks templates even when the segment has no reachable recipients.
func Validate(templates Templates, recipients []Recipient) Report {
	var report Report
	var smsNames, emailNames []string
	for _, r := range recipients {
		if r.SMS {
			smsNames = append(smsNames, r.FirstName)
		}
		if r.Email {
			emailNames = append(emailNames, r.FirstName)
		}
	}
	report.SMS.Reachable = len(smsNames)
	report.Email.Reachable = len(emailNames)
	report.SMS.Message = checkField(templates.SMS, smsLimit, true, smsNames)
	report.Email.Subject = checkField(templates.Subject, subjectLimit, false, emailNames)
	report.Email.Body = checkField(templates.Body, 0, true, emailNames)
	report.Valid = report.SMS.Message.valid() && report.Email.Subject.valid() && report.Email.Body.valid()
	return report
}

func checkField(text string, limit int, multiline bool, names []string) FieldReport {
	text = normalizeText(text)
	field := FieldReport{TemplateLength: utf8.RuneCountInString(text), Limit: limit}
	switch {
	case invalidText(text, multiline):
		field.TemplateError = "invalid_character"
	case strings.TrimSpace(text) == "":
		field.TemplateError = "required"
	case strings.ContainsAny(strings.ReplaceAll(text, firstName, ""), "{}"):
		field.TemplateError = "invalid_placeholder"
	case limit > 0 && field.TemplateLength > limit:
		field.TemplateError = "too_long"
	}
	if field.TemplateError != "" || len(names) == 0 {
		return field
	}
	if !strings.Contains(text, firstName) {
		field.MaxRenderedLength = field.TemplateLength
		return field
	}

	for _, name := range names {
		rendered := Render(text, name)
		if strings.TrimSpace(name) == "" || invalidText(rendered, multiline) || strings.ContainsAny(rendered, "{}") {
			field.InvalidCount++
			continue
		}
		length := utf8.RuneCountInString(rendered)
		field.MaxRenderedLength = max(field.MaxRenderedLength, length)
		if limit > 0 && length > limit {
			field.OverflowCount++
		}
	}
	return field
}

// Render normalizes after the single substitution pass. Combining marks can cross a token boundary.
func Render(text, name string) string {
	return normalizeText(strings.ReplaceAll(text, firstName, name))
}

// ValidRendered checks the final wire copy without another substitution pass.
func ValidRendered(channel string, subject *string, body string) bool {
	valid := func(text string, limit int, multiline bool) bool {
		return !invalidText(text, multiline) && strings.TrimSpace(text) != "" &&
			!strings.ContainsAny(text, "{}") && text == normalizeText(text) &&
			(limit == 0 || utf8.RuneCountInString(text) <= limit)
	}
	switch channel {
	case "sms":
		return subject == nil && valid(body, smsLimit, true)
	case "email":
		return subject != nil && valid(*subject, subjectLimit, false) && valid(body, 0, true)
	}
	return false
}

func invalidText(text string, multiline bool) bool {
	return !utf8.ValidString(text) || strings.IndexFunc(text, func(r rune) bool {
		return unicode.IsControl(r) && !(multiline && r == '\n')
	}) >= 0
}

// Count and validate the same canonical text, including recipient substitutions.
func normalizeText(text string) string {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	return norm.NFC.String(text)
}
