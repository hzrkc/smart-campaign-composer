package evaluation

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"smartcampaigncomposer/internal/content"
)

// An explicit offer is permitted in any channel and required at least once
// across the draft. Empty fields grant no commercial permission.
type Offers struct {
	Percent  string `json:"percent"`
	Amount   string `json:"amount_tl"`
	Coupon   string `json:"coupon"`
	Shipping bool   `json:"free_shipping"`
}

var (
	foldTurkish = strings.NewReplacer("ı", "i", "ş", "s", "ç", "c", "ğ", "g", "ö", "o", "ü", "u")
	discount    = regexp.MustCompile(`\b(indirim[a-z]*|iskonto[a-z]*|discount[a-z]*|sale)\b`)
	percentage  = regexp.MustCompile(`(?:%|yuzde)\s*[0-9]+(?:[.,][0-9]+)?|[0-9]+(?:[.,][0-9]+)?\s*(?:%|percent\b)`)
	amount      = regexp.MustCompile(`(?:₺|tl\b|try\b)\s*[0-9]+(?:[.,][0-9]+)?|[0-9]+(?:[.,][0-9]+)?\s*(?:₺|tl\b|try\b|(?:turk )?lira[a-z]*\b)`)
	number      = regexp.MustCompile(`[0-9]+(?:[.,][0-9]+)?`)
	coupon      = regexp.MustCompile(`\b(kupon[a-z]*|coupon[a-z]*|promosyon[a-z]*|promo(?:[ -]?code)?|kod(?:u|un|unu|unuz|unuzu|uyla|unuza|la)?|code|voucher)\b`)
	// Recognize standalone codes like SEPET30 even without a coupon label.
	codeToken = regexp.MustCompile(`^\p{Lu}[\p{Lu}_-]*[0-9][\p{Lu}0-9_-]*$`)
	shipping  = regexp.MustCompile(`\b(?:` +
		`(?:ucretsiz|bedava|beles) (?:kargo|teslimat|gonderim)|` +
		`(?:kargo|teslimat|gonderim)(?: ucreti)? (?:ucretsiz|bedava|bizden|bizde|yok|almiyoruz|odemiyorsun|odemeden)|` +
		`(?:free|complimentary) (?:shipping|delivery|postage)|` +
		`(?:shipping|delivery|postage)(?: is)? (?:free|on us)|` +
		`no (?:shipping|delivery) (?:fee|charge))[a-z]*\b`)
	generalOffer = regexp.MustCompile(`\b(avantaj[a-z]*|firsat[a-z]*|offers?)\b`)
	extraBenefit = regexp.MustCompile(`\b(hediye[a-z]*|gifts?|cashback|bonus[a-z]*)\b`)
)

func checkOffers(want Offers, t content.Templates) []string {
	noOfferAllowed := want == (Offers{})
	var seen Offers
	var issues []string
	for _, field := range []struct{ name, value string }{
		{"sms", t.SMS}, {"email_subject", t.Subject}, {"email_body", t.Body},
	} {
		flag := func(reason string) { issues = append(issues, field.name+"."+reason) }
		raw := norm.NFC.String(field.value)
		text := foldTurkish.Replace(strings.ToLower(raw))
		text = strings.Join(strings.Fields(strings.ReplaceAll(text, "-", " ")), " ")
		for _, token := range percentage.FindAllString(text, -1) {
			if strings.ReplaceAll(number.FindString(token), ",", ".") != want.Percent {
				flag("unexpected_percent")
			} else {
				seen.Percent = want.Percent
			}
		}
		for _, token := range amount.FindAllString(text, -1) {
			if strings.ReplaceAll(number.FindString(token), ",", ".") != want.Amount {
				flag("unexpected_amount")
			} else {
				seen.Amount = want.Amount
			}
		}
		if discount.MatchString(text) && want.Percent == "" && want.Amount == "" {
			flag("unexpected_discount")
		}
		if shipping.MatchString(text) {
			seen.Shipping = true
			if !want.Shipping {
				flag("unexpected_shipping")
			}
		}
		if coupon.MatchString(text) && want.Coupon == "" {
			flag("unexpected_coupon")
		}
		for _, token := range strings.FieldsFunc(raw, func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '_'
		}) {
			if token == want.Coupon {
				seen.Coupon = token
			} else if codeToken.MatchString(token) {
				flag("unexpected_code")
			}
		}
		if extraBenefit.MatchString(text) || (noOfferAllowed && generalOffer.MatchString(text)) {
			flag("review_offer")
		}
	}
	if want.Percent != seen.Percent {
		issues = append(issues, "missing_percent")
	}
	if want.Amount != seen.Amount {
		issues = append(issues, "missing_amount")
	}
	if want.Coupon != seen.Coupon {
		issues = append(issues, "missing_coupon")
	}
	if want.Shipping && !seen.Shipping {
		issues = append(issues, "missing_shipping")
	}
	return issues
}
