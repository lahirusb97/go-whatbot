package http

import "testing"

func TestAmbiguousChanneling(t *testing.T) {
	cases := map[string]bool{
		"Hi! I'd like more info about the Smart Channeling System.": true,
		"channeling software":                   true,
		"I run a channel center with 5 doctors": false,
		"channeling centre software":            false,
		"personal channeling for my clinic":     false, // clinic keyword wins
		"optical shop software":                 false,
	}
	for text, want := range cases {
		if got := ambiguousChanneling(text); got != want {
			t.Errorf("ambiguousChanneling(%q) = %v, want %v", text, got, want)
		}
	}
}

func TestWantsLanguageMenuToleratesTypos(t *testing.T) {
	for _, text := range []string{"Change alnguage", "change langauge", "change language", "laguage"} {
		if !wantsLanguageMenu(text) {
			t.Errorf("wantsLanguageMenu(%q) = false", text)
		}
	}
}
