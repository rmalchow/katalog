package provider

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// maxMessage caps error text kept from a provider.
const maxMessage = 300

var (
	bearerRe = regexp.MustCompile(`(?i)bearer\s+[A-Za-z0-9._~+/=-]+`)
	skRe     = regexp.MustCompile(`sk-[A-Za-z0-9._-]{4,}`)
	xKeyRe   = regexp.MustCompile(`(?i)x-api-key\s*:\s*\S+`)
)

// Redact removes key and anything shaped like a credential (Bearer …, sk-…, x-api-key: …) from text,
// replacing each with [redacted], and caps the result at 300 characters.
func Redact(text, key string) string {
	if key != "" {
		text = strings.ReplaceAll(text, key, "[redacted]")
	}
	text = bearerRe.ReplaceAllString(text, "Bearer [redacted]")
	text = skRe.ReplaceAllString(text, "[redacted]")
	text = xKeyRe.ReplaceAllString(text, "x-api-key: [redacted]")
	text = strings.Join(strings.Fields(text), " ")
	if len(text) > maxMessage {
		n := maxMessage
		for n > 0 && !utf8.RuneStart(text[n]) {
			n--
		}
		text = text[:n]
	}
	return text
}
