package content

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestSharedUnicodeCounts(t *testing.T) {
	data, err := os.ReadFile("../../../tests/fixtures/unicode.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Input string
		Count int
	}
	if err := json.Unmarshal(data, &cases); err != nil || len(cases) == 0 {
		t.Fatalf("missing Unicode fixtures: %v", err)
	}
	for _, tc := range cases {
		if got := checkField(tc.Input, 0, true, nil).TemplateLength; got != tc.Count {
			t.Errorf("%q: got %d, want %d", tc.Input, got, tc.Count)
		}
	}
}

func TestTemplateLimits(t *testing.T) {
	copy := Templates{strings.Repeat("😀", 160), strings.Repeat("I\u0307", 80), strings.Repeat("a", 500)}
	if got := Validate(copy, nil); !got.Valid || got.SMS.Message.TemplateLength != 160 ||
		got.Email.Subject.TemplateLength != 80 || got.Email.Body.TemplateLength != 500 {
		t.Fatalf("exact limits with no recipients: %+v", got)
	}
	// A short name could make both fit. The templates must pass independently.
	copy.SMS = strings.Repeat("a", 147) + firstName
	copy.Subject = strings.Repeat("b", 67) + firstName
	for _, recipients := range [][]Recipient{nil, {{"A", true, true}}} {
		got := Validate(copy, recipients)
		if got.Valid || got.SMS.Message.TemplateError != "too_long" || got.SMS.Message.TemplateLength != 161 ||
			got.Email.Subject.TemplateError != "too_long" || got.Email.Subject.TemplateLength != 81 {
			t.Fatalf("oversized templates: %+v", got)
		}
	}
}

func TestReachableRenderLimits(t *testing.T) {
	copy := Templates{strings.Repeat("a", 146) + firstName, strings.Repeat("b", 66) + firstName, firstName}
	exact := strings.Repeat("e\u0301", 14)
	over := exact + "😀"
	recipients := []Recipient{{exact, true, true}, {over, false, false}}
	got := Validate(copy, recipients)
	if !got.Valid || got.SMS.Message.MaxRenderedLength != 160 || got.Email.Subject.MaxRenderedLength != 80 {
		t.Fatalf("exact limits: %+v", got)
	}
	for _, tc := range []struct {
		row                                      Recipient
		smsOver, subjectOver, smsMax, subjectMax int
	}{
		{Recipient{over, true, false}, 2, 0, 161, 80},
		{Recipient{over, false, true}, 0, 2, 160, 81},
		{Recipient{over, true, true}, 2, 2, 161, 81},
	} {
		got = Validate(copy, append(recipients, tc.row, tc.row))
		sms, subject := got.SMS.Message, got.Email.Subject
		if got.Valid || sms.OverflowCount != tc.smsOver || subject.OverflowCount != tc.subjectOver ||
			sms.MaxRenderedLength != tc.smsMax || subject.MaxRenderedLength != tc.subjectMax ||
			got.Email.Body.OverflowCount != 0 {
			t.Errorf("channels %+v: %+v", tc.row, got)
		}
	}
}

func TestTemplateGrammar(t *testing.T) {
	for _, text := range []string{"{", "}", "{{coupon}}", "{{first_name", "{{ first_name }}",
		"{{FIRST_NAME}}", "{{{first_name}}}", firstName + "}", "{" + firstName + "}", "{{}}"} {
		got := Validate(Templates{text, text, text}, nil)
		if got.Valid || got.SMS.Message.TemplateError != "invalid_placeholder" ||
			got.Email.Subject.TemplateError != "invalid_placeholder" || got.Email.Body.TemplateError != "invalid_placeholder" {
			t.Errorf("accepted %q: %+v", text, got)
		}
	}
	got := Validate(Templates{"", " ", "\n"}, nil)
	if got.Valid || got.SMS.Message.TemplateError != "required" || got.Email.Subject.TemplateError != "required" ||
		got.Email.Body.TemplateError != "required" {
		t.Fatalf("blank content: %+v", got)
	}
}

func TestSinglePass(t *testing.T) {
	text := "Merhaba " + firstName + " " + firstName
	if got := render(text, "I\u0307pek"); got != "Merhaba İpek İpek" {
		t.Fatalf("repeated token: %q", got)
	}
	if got := render("I"+firstName, "\u0307pek"); got != "İpek" {
		t.Fatalf("NFC across replacement: %q", got)
	}
	for _, name := range []string{firstName, "{{coupon}}", "", " ", "A}"} {
		if got := render(text, name); got != "Merhaba "+name+" "+name {
			t.Errorf("substitution changed the inserted value: %q", got)
		}
		rows := []Recipient{{name, true, true}}
		got := Validate(Templates{text, text, text}, rows)
		if got.Valid || got.SMS.Message.InvalidCount != 1 || got.Email.Subject.InvalidCount != 1 ||
			got.Email.Body.InvalidCount != 1 {
			t.Errorf("invalid name %q: %+v", name, got)
		}
		if !Validate(Templates{"A", "B", "C"}, rows).Valid {
			t.Error("unused name affected a literal template")
		}
	}
}

func TestControlsBeforeAndAfterRendering(t *testing.T) {
	for r := rune(0); r <= 0x9f; r++ {
		if r >= 0x20 && r < 0x7f {
			continue
		}
		text := "A" + string(r) + "B"
		wantMultiline := r == '\n' || r == '\r'
		original := Validate(Templates{text, text, text}, nil)
		if original.Valid || original.Email.Subject.TemplateError != "invalid_character" ||
			original.Email.Body.valid() != wantMultiline || original.SMS.Message.valid() != wantMultiline {
			t.Errorf("template %U: %+v", r, original)
		}
		got := Validate(Templates{firstName, firstName, firstName}, []Recipient{{text, true, true}})
		if got.Valid || got.Email.Subject.InvalidCount != 1 || got.Email.Body.valid() != wantMultiline ||
			got.SMS.Message.valid() != wantMultiline {
			t.Errorf("rendered %U: %+v", r, got)
		}
	}
}

func TestLineEndingsBeforeAndAfterRendering(t *testing.T) {
	for _, ending := range []string{"\n", "\r", "\r\n"} {
		// Match the token's 14 code points so template and render both reach 160.
		text := "A" + ending + "BCDEFGHIJKLM"
		recipients := []Recipient{{text, true, true}}
		prefix := strings.Repeat("a", 146)
		for _, value := range []string{text, firstName} {
			got := Validate(Templates{prefix + value, "Subject", value}, recipients)
			if !got.Valid || got.SMS.Message.TemplateLength != 160 || got.SMS.Message.MaxRenderedLength != 160 ||
				got.Email.Body.MaxRenderedLength != 14 {
				t.Errorf("line ending %q, field %q: %+v", ending, value, got)
			}
		}
		if got := render(firstName, text); got != "A\nBCDEFGHIJKLM" {
			t.Errorf("line ending %q rendered as %q", ending, got)
		}
		subject := Validate(Templates{"SMS", text, "Body"}, recipients)
		personalized := Validate(Templates{"SMS", firstName, "Body"}, recipients)
		if subject.Valid || subject.Email.Subject.TemplateError != "invalid_character" ||
			personalized.Valid || personalized.Email.Subject.InvalidCount != 1 {
			t.Errorf("subject accepted line ending %q", ending)
		}
	}
}
