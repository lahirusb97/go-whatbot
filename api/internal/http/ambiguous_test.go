package http

import "testing"

func TestWantsLanguageMenuToleratesTypos(t *testing.T) {
	for _, text := range []string{"Change alnguage", "change langauge", "change language", "laguage"} {
		if !wantsLanguageMenu(text) {
			t.Errorf("wantsLanguageMenu(%q) = false", text)
		}
	}
}
