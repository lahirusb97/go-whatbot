package http

import (
	"fmt"
	"strings"
	"time"

	"whatsapp-api/internal/ai"
	"whatsapp-api/internal/store"
)

const (
	memorySummaries = 3 // past sessions shown to the model
	memoryHeader    = "What we remember about this customer from earlier chats. Use it quietly to answer more helpfully and to skip questions they already answered. " +
		"Do not recite it or announce that you remember. If the customer's current messages disagree with it, trust the current messages."
)

// memoryTurn builds the system message that carries a customer's profile and recent session
// summaries. It comes after the shared prompt, so the cacheable prefix is unchanged. The second
// result is false when there is nothing to remember yet (or the lookup failed: replies must not depend on it).
func (d Deps) memoryTurn(convID int64) (ai.Turn, bool) {
	contactID, err := d.Store.ContactOf(convID)
	if err != nil {
		d.Log.Warn("memory: contact", "conversation", convID, "err", err)
		return ai.Turn{}, false
	}
	facts, err := d.Store.Profile(contactID)
	if err != nil {
		d.Log.Warn("memory: profile", "conversation", convID, "err", err)
		return ai.Turn{}, false
	}
	sums, err := d.Store.RecentSummaries(convID, memorySummaries)
	if err != nil {
		d.Log.Warn("memory: summaries", "conversation", convID, "err", err)
	}
	text := formatMemory(facts, sums)
	if text == "" {
		return ai.Turn{}, false
	}
	return ai.Turn{Role: "system", Text: text}, true
}

// formatMemory renders the memory block, or "" when there is nothing to say.
func formatMemory(facts map[string]any, sums []store.Summary) string {
	var known []string
	for _, k := range ai.FactKeys {
		if v, ok := facts[k].(string); ok && v != "" {
			known = append(known, fmt.Sprintf("%s: %s", strings.ReplaceAll(k, "_", " "), v))
		}
	}
	if len(known) == 0 && len(sums) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString(memoryHeader)
	if len(known) > 0 {
		sb.WriteString("\nKnown: " + strings.Join(known, "; "))
	}
	if len(sums) > 0 {
		sb.WriteString("\nEarlier chats:")
		for _, s := range sums {
			sb.WriteString("\n- " + time.Unix(s.CreatedAt, 0).UTC().Format("2006-01-02") + ": " + s.Text)
		}
	}
	return sb.String()
}
