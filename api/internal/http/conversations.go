package http

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"whatsapp-api/internal/hub"
	"whatsapp-api/internal/store"
)

// maxPageSize caps one page of chats or messages.
const maxPageSize = 100

func mountConversations(d Deps) func(chi.Router) {
	return func(r chi.Router) {
		r.Get("/", d.listConversations)
		r.Get("/unread-by-product", d.unreadByProduct)
		r.Get("/{id}", d.getThread)
		r.Post("/{id}/read", d.markRead)
		r.Post("/{id}/calls", d.logCall)
		r.Post("/{id}/reminders", d.addReminder)
		r.Post("/{id}/ai", d.setAI)
		r.Post("/{id}/recordings", d.uploadRecording)
		r.Get("/{id}/recordings", d.listRecordings)
		r.Get("/register-options", d.registerOptions)
		r.Post("/{id}/register", d.registerManual)
		r.Post("/{id}/send-credentials", d.sendCredentials)
	}
}

func (d Deps) listConversations(w http.ResponseWriter, r *http.Request) {
	product := r.URL.Query().Get("product")
	switch product {
	case "", productOptical, productChanneling, productHotel, store.ProductOther:
	default:
		writeError(w, http.StatusBadRequest, "product must be optical, channeling, hotel or other")
		return
	}
	// Paging: ?limit=30 returns one page, and ?beforeAt=&beforeId= (the last chat of the previous page)
	// asks for the next one. Without limit the list is the latest 200, as before.
	query := r.URL.Query()
	limit := store.LegacyListLimit
	if v := query.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxPageSize {
			writeError(w, http.StatusBadRequest, "limit must be between 1 and "+strconv.Itoa(maxPageSize))
			return
		}
		limit = n
	}
	beforeAt, _ := strconv.ParseInt(query.Get("beforeAt"), 10, 64)
	beforeID, _ := strconv.ParseInt(query.Get("beforeId"), 10, 64)
	list, err := d.Store.ListConversationsPage(query.Get("q"), product, limit, beforeAt, beforeID)
	if err != nil {
		d.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// unreadByProduct backs the inbox tabs' unread counts.
func (d Deps) unreadByProduct(w http.ResponseWriter, r *http.Request) {
	counts, err := d.Store.UnreadByProduct()
	if err != nil {
		d.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, counts)
}

func (d Deps) getThread(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	conv, err := d.Store.GetConversation(id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "conversation not found")
		return
	} else if err != nil {
		d.serverError(w, err)
		return
	}
	// ?limit=40 sets the page size (default and maximum 100); ?before=<message id> loads older ones.
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	pageSize := maxPageSize
	if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && n >= 1 && n <= maxPageSize {
		pageSize = n
	}
	msgs, err := d.Store.ListMessages(id, before, pageSize)
	if err != nil {
		d.serverError(w, err)
		return
	}
	calls, err := d.Store.ListCalls(id, 50)
	if err != nil {
		d.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Conversation store.Conversation `json:"conversation"`
		Messages     []store.Message    `json:"messages"`
		Calls        []store.CallLog    `json:"calls"`
	}{conv, msgs, calls})
}

func (d Deps) markRead(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := d.Store.MarkRead(id); err != nil {
		d.serverError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return 0, false
	}
	return id, true
}

const maxCallNote = 500

// logCall records that support called the client: answered or not, with an optional note.
func (d Deps) logCall(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Outcome string `json:"outcome"`
		Note    string `json:"note"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	in.Note = strings.TrimSpace(in.Note)
	if in.Outcome != store.CallAnswered && in.Outcome != store.CallNotAnswered {
		writeError(w, http.StatusBadRequest, "outcome must be answered or not_answered")
		return
	}
	if len([]rune(in.Note)) > maxCallNote {
		writeError(w, http.StatusBadRequest, "note is too long")
		return
	}
	if !d.conversationExists(w, id) {
		return
	}
	call, err := d.Store.AddCall(id, in.Outcome, in.Note, r.Context().Value(ctxKey{}).(*claims).Email)
	if err != nil {
		d.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, call)
}

// conversationExists writes the error response and returns false when the chat is missing.
func (d Deps) conversationExists(w http.ResponseWriter, id int64) bool {
	if _, err := d.Store.GetConversation(id); errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "conversation not found")
		return false
	} else if err != nil {
		d.serverError(w, err)
		return false
	}
	return true
}

// setAI switches the AI auto-reply on or off for one chat; other chats are not affected.
func (d Deps) setAI(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Enabled *bool `json:"enabled"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil || in.Enabled == nil {
		writeError(w, http.StatusBadRequest, "enabled must be true or false")
		return
	}
	if !d.conversationExists(w, id) {
		return
	}
	if err := d.Store.SetAIPaused(id, !*in.Enabled); err != nil {
		d.serverError(w, err)
		return
	}
	d.Hub.Publish(hub.Event{Type: "message.status", ConversationID: id}) // refresh open screens
	w.WriteHeader(http.StatusNoContent)
}
