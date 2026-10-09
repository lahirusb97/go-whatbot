package http

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"whatsapp-api/internal/ai"
)

// autoReplyLocks serialises replies per conversation so a burst of messages gets one answer.
var autoReplyLocks sync.Map // conversation id -> *sync.Mutex

// autoReply answers the customer's latest message with OpenAI.
// Only runs in AI_MODE=auto and only while the 24h free-reply window is open.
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
	msgs, err := d.Store.ListMessages(convID, 0, 20)
	if err != nil {
		d.Log.Error("auto-reply: load history", "conversation", convID, "err", err)
		return
	}
	// A newer message arrived while we waited: its own goroutine will answer it.
	if len(msgs) > 0 && msgs[len(msgs)-1].ID != trigger {
		return
	}

	var history []ai.Turn
	for _, m := range msgs {
		var b struct {
			Text string `json:"text"`
		}
		if json.Unmarshal(m.Body, &b) != nil || strings.TrimSpace(b.Text) == "" {
			continue
		}
		role := "user"
		if m.Direction == "out" {
			role = "assistant"
		}
		history = append(history, ai.Turn{Role: role, Text: b.Text})
	}
	if len(history) == 0 {
		return
	}

	reply, err := d.AI.Reply(ctx, history)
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
	d.Log.Info("auto-reply: sent", "conversation", convID)
}
