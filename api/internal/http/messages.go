package http

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"whatsapp-api/internal/hub"
	"whatsapp-api/internal/store"
)

func mountMessages(d Deps) func(chi.Router) {
	return func(r chi.Router) {
		r.Post("/", d.sendMessage)
		r.Get("/{id}/media", d.messageMedia)
	}
}

func (d Deps) sendMessage(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ConversationID int64  `json:"conversationId"`
		Text           string `json:"text"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	in.Text = strings.TrimSpace(in.Text)
	if in.Text == "" || len(in.Text) > 4096 {
		writeError(w, http.StatusBadRequest, "text must be 1-4096 characters")
		return
	}

	conv, err := d.Store.GetConversation(in.ConversationID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "conversation not found")
		return
	} else if err != nil {
		d.serverError(w, err)
		return
	}
	// Free-form text is only allowed within 24h of the customer's last message.
	if !conv.WindowOpen {
		writeError(w, http.StatusUnprocessableEntity, "24-hour window closed: send a template instead")
		return
	}

	agent := ""
	if c, ok := r.Context().Value(ctxKey{}).(*claims); ok {
		agent = c.Email
	}
	msg, err := d.deliverTextAs(r.Context(), conv, in.Text, store.SenderAgent, agent)
	if err != nil && msg.ID == 0 {
		d.serverError(w, err)
		return
	}
	if err != nil {
		// The failed message is stored so it shows in the thread; tell the client why.
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": msg.Error, "message": msg})
		return
	}
	writeJSON(w, http.StatusCreated, msg)
}

// deliverText sends text to the customer, stores it (failed sends too) and notifies the UI.
// When the send fails but the row was stored, it returns the stored message and the send error.
func (d Deps) deliverText(ctx context.Context, conv store.Conversation, text string) (store.Message, error) {
	return d.deliverTextAs(ctx, conv, text, store.SenderBot, "")
}

// deliverTextAs is deliverText with the sender recorded: store.SenderAI, SenderAgent (with the
// staff email) or SenderBot for scripted texts.
func (d Deps) deliverTextAs(ctx context.Context, conv store.Conversation, text, sender, agent string) (store.Message, error) {
	wamid, sendErr := d.WA.SendText(ctx, conv.WAID, text)
	status, errText := "sent", ""
	if sendErr != nil {
		status, errText = "failed", sendErr.Error()
		d.Log.Error("send message", "conversation", conv.ID, "err", sendErr)
	}

	msg, err := d.Store.SaveOutboundAs(conv.ID, wamid, "text", store.Body{Text: text}, status, errText, sender, agent)
	if err != nil {
		return store.Message{}, err
	}
	d.Hub.Publish(hub.Event{Type: "message.new", ConversationID: conv.ID})
	return msg, sendErr
}
