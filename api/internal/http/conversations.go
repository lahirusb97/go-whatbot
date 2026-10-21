package http

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"whatsapp-api/internal/store"
)

func mountConversations(d Deps) func(chi.Router) {
	return func(r chi.Router) {
		r.Get("/", d.listConversations)
		r.Get("/unread-by-product", d.unreadByProduct)
		r.Get("/{id}", d.getThread)
		r.Post("/{id}/read", d.markRead)
		r.Post("/{id}/calls", d.logCall)
		r.Put("/{id}/note", d.saveNote)
	}
}

func (d Deps) listConversations(w http.ResponseWriter, r *http.Request) {
	product := r.URL.Query().Get("product")
	switch product {
	case "", productOptical, productChanneling, productClinic, store.ProductOther:
	default:
		writeError(w, http.StatusBadRequest, "product must be optical, channeling, clinic or other")
		return
	}
	list, err := d.Store.ListConversations(r.URL.Query().Get("q"), product)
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
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	msgs, err := d.Store.ListMessages(id, before, 100)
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

const (
	maxCallNote   = 500
	maxClientNote = 2000
)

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

// saveNote replaces the free-text note kept on the chat's client; an empty note clears it.
func (d Deps) saveNote(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Note string `json:"note"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	in.Note = strings.TrimSpace(in.Note)
	if len([]rune(in.Note)) > maxClientNote {
		writeError(w, http.StatusBadRequest, "note is too long")
		return
	}
	if !d.conversationExists(w, id) {
		return
	}
	if err := d.Store.SetClientNote(id, in.Note); err != nil {
		d.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"note": in.Note})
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
