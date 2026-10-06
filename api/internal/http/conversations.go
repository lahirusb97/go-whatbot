package http

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"whatsapp-api/internal/store"
)

func mountConversations(d Deps) func(chi.Router) {
	return func(r chi.Router) {
		r.Get("/", d.listConversations)
		r.Get("/{id}", d.getThread)
		r.Post("/{id}/read", d.markRead)
	}
}

func (d Deps) listConversations(w http.ResponseWriter, r *http.Request) {
	list, err := d.Store.ListConversations(r.URL.Query().Get("q"))
	if err != nil {
		d.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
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
	writeJSON(w, http.StatusOK, struct {
		Conversation store.Conversation `json:"conversation"`
		Messages     []store.Message    `json:"messages"`
	}{conv, msgs})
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
