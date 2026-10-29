package http

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"whatsapp-api/internal/ai"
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

// typingDelay is how long "typing…" shows before a reply: about 1s plus 40ms per character,
// capped at 6s (WhatsApp hides the indicator after 25s). Tests set it to zero.
var typingDelay = func(reply string) time.Duration {
	d := time.Second + time.Duration(len([]rune(reply)))*40*time.Millisecond
	return min(d, 6*time.Second)
}

// wantsLanguageMenu recognises a short request to change language or start over, such as
// "change language" or "start again", which re-sends the language buttons.
func wantsLanguageMenu(text string) bool {
	t := strings.ToLower(strings.TrimSpace(text))
	if t == "" || len(strings.Fields(t)) > 5 || languageFromText(t) != "" {
		return false
	}
	for _, w := range []string{"language", "langauge", "nguage", "laguage", "langage", "lang", "භාෂාව", "basha", "bhasha",
		"restart", "start over", "start again", "beginning", "begining", "menu", "reset",
		"from the start", "from start", "නැවත ආරම්භ", "ආරම්භයේ"} {
		if strings.Contains(t, w) {
			return true
		}
	}
	return false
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
	// Support switched the AI off for this chat: a person is handling it.
	if !conv.WindowOpen || !conv.AIEnabled {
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
	if len(msgs) == 0 {
		return
	}
	last := msgs[len(msgs)-1]
	// Meta re-delivers messages it could not hand over earlier (e.g. while the webhook was failing).
	// If we already replied after this message was written, answering it now would be out of place.
	for _, m := range msgs[:len(msgs)-1] {
		if m.Direction == "out" && m.CreatedAt > last.CreatedAt {
			return
		}
	}
	start := time.Now()
	if last.WAMID != "" {
		if err := d.WA.MarkReadTyping(ctx, last.WAMID); err != nil {
			d.Log.Warn("auto-reply: typing indicator", "conversation", convID, "err", err)
		}
	}
	if (last.Type == "text" || last.Type == "interactive" || last.Type == "button") && wantsLanguageMenu(bodyText(last)) {
		d.askLanguage(ctx, conv)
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
	product, err := d.Store.Product(convID)
	if err != nil {
		d.Log.Error("auto-reply: load product", "conversation", convID, "err", err)
		return
	}

	// Fixed menu flow: language chosen -> menu; menu button -> info or trial/demo. No OpenAI call.
	if last.Type == "text" || last.Type == "interactive" || last.Type == "button" {
		text := bodyText(last)
		switch {
		case languageFromText(text) != "":
			d.sendMenuOrPicker(ctx, conv, lang, product)
			return
		case pickedProduct(text) != "":
			d.sendMenu(ctx, conv, lang, product)
			return
		case confirmAnswer(text, msgs) == "yes":
			d.detailsConfirmed(ctx, conv, lang, product)
			return
		case confirmAnswer(text, msgs) == "no":
			d.sendTrialText(ctx, conv, trialFor(lang).changeDetails)
			return
		case menuAction(text) == "info":
			d.sendInfo(ctx, conv, lang, product)
			return
		case menuAction(text) == "trial":
			if product == "" {
				d.sendProductPicker(ctx, conv, lang)
				return
			}
			d.startTrial(ctx, conv, lang, product)
			return
		}
	}

	// The model must not have to ask which software: until it is known, offer the buttons.
	if product == "" {
		d.sendProductPicker(ctx, conv, lang)
		return
	}

	// Starting over: the model only sees what was said after the latest language question.
	history := toTurns(msgs[afterLanguageQuestion(msgs):])
	if len(history) == 0 {
		return
	}
	if mem, ok := d.memoryTurn(convID); ok {
		history = append([]ai.Turn{mem}, history...)
	}
	aiStart := time.Now()
	ans, usage, err := d.AI.Reply(ctx, history, lang, product)
	run := store.AIRun{
		ConversationID: convID, Model: d.AI.ModelFor(lang), PromptVersion: ai.PromptVersion,
		PromptTokens: usage.Prompt, CachedTokens: usage.Cached, CompletionTokens: usage.Completion,
		LatencyMS: int(time.Since(aiStart).Milliseconds()),
	}
	if err != nil {
		d.Log.Error("auto-reply: openai", "conversation", convID, "err", err)
		run.Outcome, run.Error = "error", err.Error()
		d.recordRun(run)
		return
	}
	if ans.AskLanguage {
		run.Outcome = "ask_language"
		d.recordRun(run)
		d.askLanguage(ctx, conv)
		return
	}
	if ans.AskProduct {
		run.Outcome = "ask_product"
		d.recordRun(run)
		d.sendProductPicker(ctx, conv, lang)
		d.Log.Info("auto-reply: ask_product", "conversation", convID, "lang", lang, "product", product)
		return
	}
	if ans.Reminder != nil {
		run.Outcome = "set_reminder"
		d.recordRun(run)
		d.bookCallback(ctx, conv, *ans.Reminder)
		return
	}
	if ans.Register != nil {
		run.Outcome = "register_trial"
		d.recordRun(run)
		d.registerTrial(ctx, conv, lang, product, *ans.Register)
		d.Log.Info("auto-reply: register_trial", "conversation", convID, "lang", lang, "product", product,
			"promptTokens", usage.Prompt, "cachedTokens", usage.Cached, "replyTokens", usage.Completion)
		return
	}
	reply := ans.Text
	if len(reply) > 4096 {
		reply = reply[:4096]
	}
	// Keep "typing…" visible for a believable moment instead of answering instantly.
	if wait := typingDelay(reply) - time.Since(start); wait > 0 {
		select {
		case <-time.After(wait):
		case <-ctx.Done():
		}
	}
	msg, err := d.deliverTextAs(ctx, conv, reply, store.SenderAI, "")
	run.Outcome, run.MessageID = "text", msg.ID
	if err != nil {
		run.Error = err.Error()
	}
	d.recordRun(run)
	if err != nil {
		d.Log.Error("auto-reply: send", "conversation", convID, "err", err)
		return
	}
	d.Log.Info("auto-reply: sent", "conversation", convID, "lang", lang, "product", product,
		"promptTokens", usage.Prompt, "cachedTokens", usage.Cached, "replyTokens", usage.Completion)
}

func (d Deps) recordRun(r store.AIRun) {
	if err := d.Store.RecordAIRun(r); err != nil {
		d.Log.Warn("auto-reply: record ai run", "conversation", r.ConversationID, "err", err)
	}
}

// askLanguage sends the English / Sinhala buttons. If the customer types instead of tapping,
// we don't ask again; the model then matches whatever language they write in.
func (d Deps) askLanguage(ctx context.Context, conv store.Conversation) {
	if err := d.Store.MarkLanguageAsked(conv.ID); err != nil {
		d.Log.Error("auto-reply: mark language asked", "conversation", conv.ID, "err", err)
		return
	}
	d.sendButtons(ctx, conv, langQuestion, []wa.Button{
		{ID: langButtonEN, Title: "English"},
		{ID: langButtonSI, Title: "සිංහල"},
	})
}

// afterLanguageQuestion returns the index of the first message after the most recent language
// question we sent (0 if there is none), so a restart begins a fresh conversation for the model.
func afterLanguageQuestion(msgs []store.Message) int {
	for i := len(msgs) - 1; i >= 0; i-- {
		if m := msgs[i]; m.Direction == "out" && m.Type == "interactive" && bodyText(m) == langQuestion {
			return i + 1
		}
	}
	return 0
}

// toTurns converts stored messages to model turns, dropping the language question/answer
// (the model gets the choice as a rule instead) and trimming long texts.
func toTurns(msgs []store.Message) []ai.Turn {
	var out []ai.Turn
	for _, m := range msgs {
		if m.Type == "interactive" {
			continue
		}
		text := strings.TrimSpace(bodyText(m))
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

// bodyText returns the text of a stored message, or "" for media without a caption.
func bodyText(m store.Message) string {
	var b struct {
		Text string `json:"text"`
	}
	_ = json.Unmarshal(m.Body, &b)
	return b.Text
}

// sendMenuOrPicker follows a language choice: the menu for a known product, else the product buttons.
func (d Deps) sendMenuOrPicker(ctx context.Context, conv store.Conversation, lang, product string) {
	if product == "" {
		d.sendProductPicker(ctx, conv, lang)
		return
	}
	d.sendMenu(ctx, conv, lang, product)
}

// bookCallback saves the call-back time the customer gave as a reminder for our team, then sends
// the model's confirmation. A time we can't read still gets the confirmation (the chat has it).
func (d Deps) bookCallback(ctx context.Context, conv store.Conversation, r ai.Reminder) {
	due, err := time.ParseInLocation(ai.ReminderTimeLayout, strings.TrimSpace(r.Due), ai.Location)
	if err != nil {
		d.Log.Warn("auto-reply: reminder time", "conversation", conv.ID, "due", r.Due, "err", err)
	} else if id, err := d.Store.SetAIReminder(conv.ID, due.Unix(), strings.TrimSpace(r.Note)); err != nil {
		d.Log.Error("auto-reply: save reminder", "conversation", conv.ID, "err", err)
	} else {
		d.Log.Info("auto-reply: reminder", "conversation", conv.ID, "reminder", id, "due", due)
	}
	reply := strings.TrimSpace(r.Reply)
	if reply == "" {
		return
	}
	if len(reply) > 4096 {
		reply = reply[:4096]
	}
	if _, err := d.deliverTextAs(ctx, conv, reply, store.SenderAI, ""); err != nil {
		d.Log.Error("auto-reply: send reminder confirmation", "conversation", conv.ID, "err", err)
	}
}
