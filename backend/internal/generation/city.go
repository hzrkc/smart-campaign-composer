package generation

import (
	"strings"

	"golang.org/x/text/cases"
	"golang.org/x/text/language"
	"golang.org/x/text/unicode/norm"
)

var asciiAliases = strings.NewReplacer("ı", "i", "ç", "c", "ğ", "g", "ö", "o", "ş", "s", "ü", "u")

func cityKey(city string) string {
	city = norm.NFC.String(strings.TrimSpace(city))
	return asciiAliases.Replace(cases.Lower(language.Turkish).String(city))
}

// Even an exact spelling is ambiguous if multiple stored cities share its alias.
func resolveCity(value string, cities []string) (string, error) {
	key := cityKey(value)
	match := ""
	for _, city := range cities {
		if cityKey(city) != key {
			continue
		}
		if match != "" && match != city {
			return "", UnknownCity
		}
		match = city
	}
	if match == "" || key == "" {
		return "", UnknownCity
	}
	return match, nil
}
