package ai

import "testing"

func TestParseMemoryKeepsOnlyAllowedFacts(t *testing.T) {
	m, err := ParseMemory(`{"summary":" Asked about optical pricing. ","facts":{"name":"Nimal","password":"x","town":"","stage":"interested","notes":123}}`)
	if err != nil {
		t.Fatal(err)
	}
	if m.Summary != "Asked about optical pricing." {
		t.Errorf("summary = %q", m.Summary)
	}
	if len(m.Facts) != 2 || m.Facts["name"] != "Nimal" || m.Facts["stage"] != "interested" {
		t.Errorf("facts = %v", m.Facts)
	}
}

func TestParseMemoryRejectsBadJSON(t *testing.T) {
	if _, err := ParseMemory("not json"); err == nil {
		t.Fatal("want error")
	}
}

func TestMergeFactsNeverErasesWithEmpty(t *testing.T) {
	got := MergeFacts(map[string]any{"name": "Nimal", "town": "Kandy"}, map[string]string{"town": "", "stage": "trial_started", "name": "Nimal P"})
	if got["name"] != "Nimal P" || got["town"] != "Kandy" || got["stage"] != "trial_started" {
		t.Errorf("merged = %v", got)
	}
}

func TestRedactHidesNumbers(t *testing.T) {
	got := Redact("call me on +94 77 123 4567 or 0771234567, order 12")
	if got != "call me on [number] or [number], order 12" {
		t.Errorf("redacted = %q", got)
	}
}
