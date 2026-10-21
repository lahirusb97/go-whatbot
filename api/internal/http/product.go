package http

import "strings"

// Products the ad campaigns advertise. Each ad pre-fills the customer's first message,
// e.g. "Hello! Can I get more info on this channeling software?", which names the product.
// The value also names the knowledge file: knowledge/products/<product>.md.
const (
	productOptical    = "optical"
	productChanneling = "channeling" // channel centers with several doctors
	productClinic     = "clinic"     // a doctor's own clinic: dispensary + personal channeling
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

// channelCenterWords say the customer means a center with several doctors.
var channelCenterWords = []string{"center", "centre", "several doctors", "multiple doctors", "සෙන්ටර්", "මධ්‍යස්ථාන"}

// ambiguousChanneling reports a message that says "channeling" but not which kind of customer they
// are (a center with several doctors, or a doctor's own clinic): the right product, and whether it
// has a free trial, depends on it, so the customer is asked instead of the bot guessing.
func ambiguousChanneling(text string) bool {
	t := strings.ToLower(text)
	if productFromText(t) != productChanneling {
		return false
	}
	for _, w := range channelCenterWords {
		if strings.Contains(t, w) {
			return false
		}
	}
	return true
}
