package mockprovider

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestProviderConfig(t *testing.T) {
	for _, c := range []struct {
		scenario, delay string
		valid           bool
	}{
		{"success", "0", true}, {"disconnect", "30000", true},
		{"unknown", "1", false}, {"success", "30001", false}, {"success", "-1", false},
		{"success", "oops", false},
	} {
		if _, err := Configure(c.scenario, c.delay); (err == nil) != c.valid {
			t.Errorf("unexpected config result for %v", c)
		}
	}
}

func TestProviderPayload(t *testing.T) {
	subject := strings.Repeat("İ", 80)
	sms := Message{Channel: "sms", Destination: "phone", Body: strings.Repeat("👋", 160)}
	email := Message{Channel: "email", Destination: "a@example.test", Subject: &subject, Body: "Selam\nÇağrı"}
	for _, m := range []Message{sms, email} {
		a := Attempt{Key: strings.Repeat("a", 128), ReceivedAt: time.Now(), Message: m}
		if _, _, err := a.Fingerprints(); err != nil {
			t.Fatal(err)
		}
		a.Key += "b"
		if _, _, err := a.Fingerprints(); !errors.Is(err, ErrInvalid) {
			t.Fatal("accepted oversized key")
		}
	}
	long, multiline := subject+"a", "a\nb"
	for _, m := range []Message{
		{"push", "phone", nil, "x"}, {"sms", " ", nil, "x"}, {"sms", "a\rb", nil, "x"},
		{"sms", "phone", &subject, "x"}, {"sms", "phone", nil, sms.Body + "x"},
		{"sms", "phone", nil, "{{first_name}}"}, {"sms", "phone", nil, "I\u0307"},
		{"email", "mail", nil, "x"}, {"email", "mail", &long, "x"}, {"email", "mail", &multiline, "x"},
		{"email", "mail", &subject, "x\r\n"}, {"email", "mail", &subject, "  "},
	} {
		a := Attempt{Key: "a", ReceivedAt: time.Now(), Message: m}
		if _, _, err := a.Fingerprints(); !errors.Is(err, ErrInvalid) {
			t.Error("accepted invalid payload")
		}
	}
}
