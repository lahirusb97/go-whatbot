package http

import (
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

	body := store.Body{Text: in.Text}
	wamid, sendErr := d.WA.SendText(r.Context(), conv.WAID, in.Text)
	status, errText := "sent", ""
	if sendErr != nil {
		status, errText = "failed", sendErr.Error()
		d.Log.Error("send message", "conversation", conv.ID, "err", sendErr)
	}

	msg, err := d.Store.SaveOutbound(conv.ID, wamid, "text", body, status, errText)
	if err != nil {
		d.serverError(w, err)
		return
	}
	d.Hub.Publish(hub.Event{Type: "message.new", ConversationID: conv.ID})

	if sendErr != nil {
		// The failed message is stored so it shows in the thread; tell the client why.
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": errText, "message": msg})
		return
	}
	writeJSON(w, http.StatusCreated, msg)
}
