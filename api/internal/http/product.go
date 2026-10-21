package http

import "strings"

// Products the ad campaigns advertise. Each ad pre-fills the customer's first message,
// e.g. "Hello! Can I get more info on this channeling software?", which names the product.
// The value also names the knowledge file: knowledge/products/<product>.md.
const (
	productOptical    = "optical"
	productChanneling = "channeling" // channel centers with several doctors
	productClinic     = "clinic"     // a doctor's own clinic: personal channeling
)

// productKeywords is checked in order; the first product with a matching word wins.
// Clinic comes before channeling so "personal channeling" is a clinic, not a channel center.
var productKeywords = []struct {
	product string
	words   []string
}{
	{productClinic, []string{"personal", "doctor clinic", "dispens", "dispencary", "dispencery", "pharmacy", "ඩිස්පෙන්"}},
	{productChanneling, []string{"channel", "chanel", "චැනල්"}},
	{productOptical, []string{"optical", "optic", "spectacle", "ඔප්ටිකල්"}},
}

// productFromText recognises which software a message asks about, or "".
func productFromText(text string) string {
	t := strings.ToLower(text)
	for _, k := range productKeywords {
		for _, w := range k.words {
			if strings.Contains(t, w) {
				return k.product
			}
		}
	}
	return ""
}

// ambiguousChanneling reports a message about "channeling": it could be a channel center with
// several doctors (demo only) or a doctor's own clinic (free trial), so the customer is always
// asked instead of the bot guessing.
func ambiguousChanneling(text string) bool {
	return productFromText(text) == productChanneling
}
