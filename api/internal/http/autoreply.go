package http

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"whatsapp-api/internal/ai"
	"whatsapp-api/internal/hub"
	"whatsapp-api/internal/store"
	"whatsapp-api/internal/wa"
)

// Token budget: only the most recent messages are sent, each trimmed.
const (
	historyMessages = 12
	maxTurnChars    = 600
)

// Quick-reply button ids for the language question.
const (
	langButtonEN = "lang_en"
	langButtonSI = "lang_si"
)

var langByButton = map[string]string{langButtonEN: "en", langButtonSI: "si"}

const langQuestion = "Welcome to Eyevixa 👋\nPlease choose your language.\nකරුණාකර ඔබේ භාෂාව තෝරන්න."

// languageFromText recognises a short typed language choice such as "English" or "සිංහල".
// Anything longer than three words is treated as a normal message, not a language choice.
func languageFromText(text string) string {
	t := strings.ToLower(strings.TrimSpace(text))
	if t == "" || len(strings.Fields(t)) > 3 {
		return ""
	}
	for _, w := range []string{"english", "ඉංග්‍රීසි", "ඉංග්රීසි"} {
		if strings.Contains(t, w) {
			return "en"
		}
	}
	for _, w := range []string{"sinhala", "සිංහල"} {
		if strings.Contains(t, w) {
			return "si"
		}
	}
	return ""
}

// autoReplyLocks serialises replies per conversation so a burst of messages gets one answer.
var autoReplyLocks sync.Map // conversation id -> *sync.Mutex

// autoReply answers the customer's latest message with OpenAI.
// Only runs in AI_MODE=auto and only while the 24h free-reply window is open.
// The first time, it asks the customer to pick English or Sinhala with buttons (no OpenAI call).
func (d Deps) autoReply(convID int64, trigger int64) {
	if d.AI == nil || d.Cfg.AIMode != "auto" || d.Cfg.OpenAIKey == "" {
		return
	}
	mu, _ := autoReplyLocks.LoadOrStore(convID, &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	defer mu.(*sync.Mutex).Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	conv, err := d.Store.GetConversation(convID)
	if err != nil {
		d.Log.Error("auto-reply: load conversation", "conversation", convID, "err", err)
		return
	}
	if !conv.WindowOpen {
		return
	}
	msgs, err := d.Store.ListMessages(convID, 0, historyMessages)
	if err != nil {
		d.Log.Error("auto-reply: load history", "conversation", convID, "err", err)
		return
	}
	// A newer message arrived while we waited: its own goroutine will answer it.
	if len(msgs) > 0 && msgs[len(msgs)-1].ID != trigger {
		return
	}

	lang, askedAt, err := d.Store.Language(convID)
	if err != nil {
		d.Log.Error("auto-reply: load language", "conversation", convID, "err", err)
		return
	}
	if lang == "" && askedAt == 0 {
		d.askLanguage(ctx, conv)
		return
	}

	history := toTurns(msgs)
	if len(history) == 0 {
		return
	}
	reply, usage, err := d.AI.Reply(ctx, history, lang)
	if err != nil {
		d.Log.Error("auto-reply: openai", "conversation", convID, "err", err)
		return
	}
	if len(reply) > 4096 {
		reply = reply[:4096]
	}
	if _, err := d.deliverText(ctx, conv, reply); err != nil {
		d.Log.Error("auto-reply: send", "conversation", convID, "err", err)
		return
	}
	d.Log.Info("auto-reply: sent", "conversation", convID, "lang", lang,
		"promptTokens", usage.Prompt, "cachedTokens", usage.Cached, "replyTokens", usage.Completion)
}

// askLanguage sends the English / Sinhala buttons. If the customer types instead of tapping,
// we don't ask again; the model then matches whatever language they write in.
func (d Deps) askLanguage(ctx context.Context, conv store.Conversation) {
	if err := d.Store.MarkLanguageAsked(conv.ID); err != nil {
		d.Log.Error("auto-reply: mark language asked", "conversation", conv.ID, "err", err)
		return
	}
	wamid, sendErr := d.WA.SendButtons(ctx, conv.WAID, langQuestion, []wa.Button{
		{ID: langButtonEN, Title: "English"},
		{ID: langButtonSI, Title: "සිංහල"},
	})
	status, errText := "sent", ""
	if sendErr != nil {
		status, errText = "failed", sendErr.Error()
		d.Log.Error("auto-reply: ask language", "conversation", conv.ID, "err", sendErr)
	}
	if _, err := d.Store.SaveOutbound(conv.ID, wamid, "interactive", store.Body{Text: langQuestion}, status, errText); err != nil {
		d.Log.Error("auto-reply: save language question", "conversation", conv.ID, "err", err)
		return
	}
	d.Hub.Publish(hub.Event{Type: "message.new", ConversationID: conv.ID})
}

// toTurns converts stored messages to model turns, dropping the language question/answer
// (the model gets the choice as a rule instead) and trimming long texts.
func toTurns(msgs []store.Message) []ai.Turn {
	var out []ai.Turn
	for _, m := range msgs {
		if m.Type == "interactive" {
			continue
		}
		var b struct {
			Text string `json:"text"`
		}
		if json.Unmarshal(m.Body, &b) != nil {
			continue
		}
		text := strings.TrimSpace(b.Text)
		if text == "" {
			continue
		}
		if r := []rune(text); len(r) > maxTurnChars {
			text = string(r[:maxTurnChars]) + "…"
		}
		role := "user"
		if m.Direction == "out" {
			role = "assistant"
		}
		out = append(out, ai.Turn{Role: role, Text: text})
	}
	return out
}
