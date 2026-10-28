package http

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
)

const maxReminderNote = 500

func mountReminders(d Deps) func(chi.Router) {
	return func(r chi.Router) {
		r.Get("/", d.listReminders)
		r.Post("/{id}/done", d.setReminderDone)
		r.Delete("/{id}", d.deleteReminder)
	}
}

// listReminders returns reminders soonest first; ?conversationId= narrows it to one chat.
func (d Deps) listReminders(w http.ResponseWriter, r *http.Request) {
	var convID int64
	if v := r.URL.Query().Get("conversationId"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid conversationId")
			return
		}
		convID = id
	}
	list, err := d.Store.ListReminders(convID)
	if err != nil {
		d.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// addReminder sets a follow-up on the chat for the given unix time.
func (d Deps) addReminder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		DueAt int64  `json:"dueAt"`
		Note  string `json:"note"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	in.Note = strings.TrimSpace(in.Note)
	if in.DueAt <= 0 {
		writeError(w, http.StatusBadRequest, "dueAt is required")
		return
	}
	if len([]rune(in.Note)) > maxReminderNote {
		writeError(w, http.StatusBadRequest, "note is too long")
		return
	}
	if !d.conversationExists(w, id) {
		return
	}
	rid, err := d.Store.AddReminder(id, in.DueAt, in.Note, r.Context().Value(ctxKey{}).(*claims).Email)
	if err != nil {
		d.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]int64{"id": rid})
}

func (d Deps) setReminderDone(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Done bool `json:"done"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	found, err := d.Store.SetReminderDone(id, in.Done)
	if err != nil {
		d.serverError(w, err)
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "reminder not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (d Deps) deleteReminder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	found, err := d.Store.DeleteReminder(id)
	if err != nil {
		d.serverError(w, err)
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "reminder not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
