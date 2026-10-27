package http

import "strings"

// Products the ad campaigns advertise. Each ad pre-fills the customer's first message,
// e.g. "Hello! Can I get more info on this channeling software?", which names the product.
// The value also names the knowledge file: knowledge/products/<product>.md.
const (
	productOptical    = "optical"
	productChanneling = "channeling" // channel centers with several doctors
	productHotel      = "hotel"      // hotels, resorts and guest houses
)

// productKeywords is checked in order; the first product with a matching word wins.
var productKeywords = []struct {
	product string
	words   []string
}{
	{productHotel, []string{"hotel", "resort", "guest house", "guesthouse", "villa", "හෝටල්"}},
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
