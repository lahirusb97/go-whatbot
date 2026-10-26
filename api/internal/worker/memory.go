// Package worker runs background jobs: customer memory and old-data cleanup.
package worker

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"time"

	"whatsapp-api/internal/ai"
	"whatsapp-api/internal/store"
)

const (
	batchConversations = 20
	maxTranscriptMsgs  = 80
	maxTranscriptChars = 6000
	maxTurnChars       = 500
)

// Memory turns finished chats into customer memory (a profile and a session summary) and
// deletes old raw webhook payloads. Run it once in the server process.
type Memory struct {
	Store *store.Store
	AI    *ai.Client // nil or without a key: no summaries, cleanup still runs
	Log   *slog.Logger

	IdleFor          time.Duration // a chat is summarised after this long without messages
	WebhookRetention time.Duration // 0 keeps raw webhook payloads forever
	Interval         time.Duration // how often Tick runs; default 10 minutes
}

// Run calls Tick every Interval until ctx ends.
func (m *Memory) Run(ctx context.Context) {
	every := m.Interval
	if every <= 0 {
		every = 10 * time.Minute
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		m.Tick(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Tick does one pass: summarise idle chats, then purge old webhook payloads.
func (m *Memory) Tick(ctx context.Context) {
	if m.AI != nil && m.AI.APIKey != "" {
		m.summariseIdle(ctx)
	}
	if m.WebhookRetention > 0 {
		cutoff := time.Now().Add(-m.WebhookRetention).Unix()
		if n, err := m.Store.PurgeWebhookEvents(cutoff); err != nil {
			m.Log.Warn("memory: purge webhook events", "err", err)
		} else if n > 0 {
			m.Log.Info("memory: purged webhook events", "rows", n)
		}
	}
}

func (m *Memory) summariseIdle(ctx context.Context) {
	idle := m.IdleFor
	if idle <= 0 {
		idle = 2 * time.Hour
	}
	ids, err := m.Store.IdleConversationsToSummarise(time.Now().Add(-idle).Unix(), batchConversations)
	if err != nil {
		m.Log.Warn("memory: find idle chats", "err", err)
		return
	}
	for _, id := range ids {
		if ctx.Err() != nil {
			return
		}
		if err := m.summarise(ctx, id); err != nil {
			m.Log.Warn("memory: summarise", "conversation", id, "err", err) // retried on the next pass
		}
	}
}

func (m *Memory) summarise(ctx context.Context, convID int64) error {
	msgs, err := m.Store.UnsummarisedMessages(convID, maxTranscriptMsgs)
	if err != nil || len(msgs) == 0 {
		return err
	}
	first, last := msgs[0].ID, msgs[len(msgs)-1].ID
	transcript, hasCustomerText := Transcript(msgs)
	if !hasCustomerText { // only button taps or media: nothing to learn, just move the mark forward
		return m.Store.AddSummary(convID, first, last, "")
	}

	contactID, err := m.Store.ContactOf(convID)
	if err != nil {
		return err
	}
	known, err := m.Store.Profile(contactID)
	if err != nil {
		return err
	}
	start := time.Now()
	mem, usage, err := m.AI.Extract(ctx, known, transcript)
	run := store.AIRun{
		ConversationID: convID, Kind: "memory", Model: m.AI.Model, PromptVersion: ai.PromptVersion,
		PromptTokens: usage.Prompt, CachedTokens: usage.Cached, CompletionTokens: usage.Completion,
		LatencyMS: int(time.Since(start).Milliseconds()), Outcome: "summary",
	}
	if err != nil {
		run.Outcome, run.Error = "error", err.Error()
		_ = m.Store.RecordAIRun(run)
		return err
	}
	_ = m.Store.RecordAIRun(run)
	if len(mem.Facts) > 0 {
		if err := m.Store.SaveProfile(contactID, ai.MergeFacts(known, mem.Facts)); err != nil {
			return err
		}
	}
	return m.Store.AddSummary(convID, first, last, mem.Summary)
}

// Transcript renders messages as "Customer: ..." / "Us: ..." lines with phone-like numbers
// hidden, keeping the most recent part within the size limit. The second result reports whether
// the customer wrote any text. Menu buttons and media without a caption are left out.
func Transcript(msgs []store.Message) (string, bool) {
	var lines []string
	customer := false
	for _, msg := range msgs {
		if msg.Type == "interactive" {
			continue
		}
		var b struct {
			Text string `json:"text"`
		}
		_ = json.Unmarshal(msg.Body, &b)
		text := strings.TrimSpace(ai.Redact(b.Text))
		if text == "" {
			continue
		}
		if r := []rune(text); len(r) > maxTurnChars {
			text = string(r[:maxTurnChars]) + "…"
		}
		who := "Us"
		if msg.Direction == "in" {
			who, customer = "Customer", true
		}
		lines = append(lines, who+": "+text)
	}
	out := strings.Join(lines, "\n")
	if r := []rune(out); len(r) > maxTranscriptChars {
		out = string(r[len(r)-maxTranscriptChars:])
	}
	return out, customer
}
