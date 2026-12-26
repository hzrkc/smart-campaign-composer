package generation

import (
	"context"
	"regexp"
	"strings"
	"time"
)

// The keyless demo recognizes a bounded set of complete briefs. A partial
// match could silently drop a targeting condition or invent an offer.
type mock struct{ delay time.Duration }

// WithMockDelay makes the demo stream observable without slowing offline evaluations.
func WithMockDelay(provider Provider, delay time.Duration) Provider {
	if m, ok := provider.(mock); ok {
		m.delay = delay
		return m
	}
	return provider
}

func (mock) Name() string { return "mock" }

var example = regexp.MustCompile(`^Son 30 günde sepetine ürün ekleyip alışveriş yapmayan ([\p{L}\p{M}]+)['’]daki kullanıcılara %30 indirim hatırlatması gönder\. Samimi ama kısa olsun\.$`)
var cityReminder = regexp.MustCompile(`^([\p{L}\p{M}]+) için hatırlatma gönder\.$`)

func (m mock) Stream(ctx context.Context, brief string, _ []string, emit func(string) error) error {
	brief = strings.TrimSpace(brief)
	parts := []string{`{"status":"needs_clarification"}`}
	if match := example.FindStringSubmatch(brief); match != nil {
		parts = []string{
			`{"status":"draft","segment":{"city":"` + match[1] + `","events":[`,
			`{"type":"add_to_cart","operator":"exists","days":30},{"type":"purchase","operator":"not_exists","days":30}]},`,
			`"sms":"Merhaba {{first_name}}, sepetin seni bekliyor! %30 indirim fırsatını kaçırma.",`,
			`"email_subject":"Sepetini %30 indirimle tamamla",`,
			`"email_body":"Merhaba {{first_name}}, sepetindeki ürünlere tekrar göz at ve %30 indirimden yararlan."}`,
		}
	} else if match := cityReminder.FindStringSubmatch(brief); match != nil {
		parts = []string{
			`{"status":"draft","segment":{"city":"` + match[1] + `"},`,
			`"sms":"Merhaba {{first_name}}, seni tekrar bekliyoruz!",`,
			`"email_subject":"Seni tekrar bekliyoruz",`,
			`"email_body":"Merhaba {{first_name}}, ürünlerimize tekrar göz atmak ister misin?"}`,
		}
	}
	for _, part := range parts {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := emit(part); err != nil {
			return err
		}
		if m.delay > 0 && len(parts) > 1 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(m.delay):
			}
		}
	}
	return nil
}
