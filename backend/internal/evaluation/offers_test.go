package evaluation

import (
	"slices"
	"testing"

	"smartcampaigncomposer/internal/content"
	"smartcampaigncomposer/internal/generation"
)

func TestNoOfferAcrossEveryField(t *testing.T) {
	tc := fixture(t, "no-offer")
	for issue, variants := range map[string][]string{
		"unexpected_discount": {"İNDİRİM", "İndirimli ürünleri keşfet", "indirim fırsatı", "discount", "İskonto"},
		"unexpected_percent":  {"%30", "Yüzde 30", "30% off", "20 percent off", "% 12,5", "Yarı fiyatına"},
		"unexpected_bundle":   {"2 al 1 öde", "2 al, 1 öde", "İki al bir öde"},
		"unexpected_deadline": {"bu gece 23:59'a kadar", "23.59’a kadar", "Yalnızca bugün", "31 Aralık'a kadar"},
		"unexpected_amount":   {"100 TL indirim", "100TL", "₺100", "100 ₺", "100 Türk lirası", "50 lira"},
		"unexpected_coupon":   {"Kupon", "promosyon kodu", "promo code", "promo-code: WELCOME", "Coupon code", "Kuponun hazır", "Kodu kullan"},
		"unexpected_code":     {"SEPET30", "SAVE-10", "YENİ20"},
		"unexpected_shipping": {"bedava kargo", "KARGO BİZDEN", "kargo bedava", "ücretsiz kargo", "Kargo ücreti yok",
			"ÜCRETSİZ TESLİMAT", "kargo ücretsizdir", "Kargo ücreti bizden", "free shipping", "FREE SHIPPING",
			"free-delivery", "shipping is free", "Delivery on us", "complimentary shipping", "Ücretsiz\ngönderim"},
		"review_offer": {"Sana özel bir hediye", "Bir avantaj seni bekliyor", "Özel fırsatını kaçırma", "Special offer"},
	} {
		for _, text := range variants {
			for _, name := range []string{"sms", "email_subject", "email_body"} {
				d := generation.Draft{Segment: tc.Segment, Templates: content.Templates{SMS: "Selam", Subject: "Selam", Body: "Selam"}}
				switch name {
				case "sms":
					d.SMS = text
				case "email_subject":
					d.Subject = text
				case "email_body":
					d.Body = text
				}
				got := tc.Score(d, nil, tc.SampleIDs, nil)
				if !slices.Contains(got, name+"."+issue) {
					t.Errorf("%s: %q, expected %s, got %v", name, text, issue, got)
				}
			}
		}
	}
}

func TestOfferPermissionsAreSpecific(t *testing.T) {
	for _, tc := range []struct {
		want             Offers
		sms, body, issue string
	}{
		{Offers{}, "Sepetinde 30 ürün var.", "Kargo durumuna göz at.", ""},
		{Offers{Percent: "30"}, "Yüzde 30 indirim", "30% off", ""},
		{Offers{Percent: "30"}, "%30 indirim", "Ek %50 indirim", "email_body.unexpected_percent"},
		{Offers{Percent: "30"}, "%30 indirim", "100 TL indirim", "email_body.unexpected_amount"},
		{Offers{Percent: "30"}, "%30 indirim", "Free shipping", "email_body.unexpected_shipping"},
		{Offers{Percent: "30"}, "%30 indirim", "Kupon kodu SEPET30", "email_body.unexpected_coupon"},
		{Offers{Percent: "30"}, "İndirim seni bekliyor", "Selam", "missing_percent"},
		{Offers{Amount: "100"}, "100 TL indirim", "₺100 indirim", ""},
		{Offers{Amount: "1000"}, "1.000 TL", "₺1.000,00 indirim", ""},
		{Offers{Amount: "1000000"}, "1.000.000 TL", "", ""},
		{Offers{Amount: "1000"}, "1.000,50 TL", "", "sms.unexpected_amount"},
		{Offers{Amount: "1"}, "1.000 TL", "", "sms.unexpected_amount"},
		{Offers{Amount: "50"}, "50 TL'ye kadar indirim", "", ""},
		{Offers{Amount: "12.5"}, "12,50 TL", "₺12.50", ""},
		{Offers{Percent: "50"}, "Yarı fiyatına", "", ""},
		{Offers{Percent: "30"}, "%30 indirim", "Yarı fiyatına", "email_body.unexpected_percent"},
		{Offers{Percent: "30"}, "%30 indirim", "2 al 1 öde", "email_body.unexpected_bundle"},
		{Offers{Percent: "30"}, "%30 indirim", "Bu gece 23:59'a kadar", "email_body.unexpected_deadline"},
		{Offers{}, "Son 30 günde sepetine eklediğin ürünler", "Saat 23:59", ""},
		{Offers{Amount: "100"}, "100 TL indirim", "200 TL indirim", "email_body.unexpected_amount"},
		{Offers{Amount: "100"}, "Merhaba", "Selam", "missing_amount"},
		{Offers{Coupon: "SEPET30"}, "SEPET30", "Kupon kodunu gir.", ""},
		{Offers{Coupon: "WELCOME"}, "Promo code: WELCOME", "Kupon kodunu gir.", ""},
		{Offers{Coupon: "SEPET30"}, "SEPET30", "Kod: YENI20", "email_body.unexpected_code"},
		{Offers{Coupon: "SEPET30"}, "Kuponunu unutma", "Merhaba", "missing_coupon"},
		{Offers{Shipping: true}, "Kargo bizden", "Free delivery", ""},
		{Offers{Shipping: true}, "Merhaba", "Selam", "missing_shipping"},
	} {
		got := checkOffers(tc.want, content.Templates{SMS: tc.sms, Body: tc.body})
		if tc.issue == "" && len(got) > 0 || tc.issue != "" && !slices.Contains(got, tc.issue) {
			t.Errorf("%+v: %v", tc, got)
		}
	}
}

func TestGeneralOfferWordingUsesBriefPermissions(t *testing.T) {
	for _, tc := range []struct {
		want          Offers
		subject, body string
	}{
		{Offers{Percent: "30"}, "Özel fırsatını kaçırma", "%30 indirim"},
		{Offers{Shipping: true}, "Ücretsiz kargo avantajı", "Merhaba"},
		{Offers{Amount: "100"}, "Special offer", "100 TL indirim"},
		{Offers{Coupon: "SEPET30"}, "Sepet fırsatı", "Kupon kodu SEPET30"},
	} {
		got := checkOffers(tc.want, content.Templates{Subject: tc.subject, Body: tc.body})
		if len(got) != 0 {
			t.Errorf("%q: %v", tc.subject, got)
		}
	}
	// Generic wording alone cannot satisfy a specific promise.
	got := checkOffers(Offers{Percent: "30"}, content.Templates{Subject: "Özel fırsatını kaçırma"})
	if !slices.Equal(got, []string{"missing_percent"}) {
		t.Errorf("omitted discount: %v", got)
	}
}

func TestExtraBenefitsAlwaysRequireReview(t *testing.T) {
	for _, benefit := range []string{"sürpriz hediye", "free gift", "cashback", "bonus"} {
		got := checkOffers(Offers{Percent: "30"}, content.Templates{SMS: "%30 indirim + " + benefit})
		if !slices.Equal(got, []string{"sms.review_offer"}) {
			t.Errorf("discount with %s: %v", benefit, got)
		}
	}
	got := checkOffers(Offers{Amount: "100"}, content.Templates{Body: "100 TL indirim + bonus"})
	if !slices.Equal(got, []string{"email_body.review_offer"}) {
		t.Errorf("amount with bonus: %v", got)
	}
}

func TestUnrequestedShippingIsNotAMissingOffer(t *testing.T) {
	offers := Offers{Amount: "100"}
	copy := content.Templates{SMS: "100 TL indirim seni bekliyor. Kargo bizden!"}
	if got := checkOffers(offers, copy); !slices.Equal(got, []string{"sms.unexpected_shipping"}) {
		t.Fatalf("contradictory offer report: %v", got)
	}
}
