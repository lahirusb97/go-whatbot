package http

import (
	"database/sql"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"whatsapp-api/internal/store"
)

// maxRecordingBytes caps one upload (nginx's client_max_body_size must allow it too).
const maxRecordingBytes = 45 << 20

// recordingTypes are the audio formats phones save calls in. Only these are stored or served, with
// a fixed content type, so an upload can never be served back as a web page.
var recordingTypes = map[string]string{
	".m4a": "audio/mp4", ".mp4": "audio/mp4", ".aac": "audio/aac", ".mp3": "audio/mpeg",
	".amr": "audio/amr", ".3gp": "audio/3gpp", ".ogg": "audio/ogg", ".opus": "audio/ogg", ".wav": "audio/wav",
}

func mountRecordings(d Deps) func(chi.Router) {
	return func(r chi.Router) {
		r.Get("/{id}/audio", d.recordingAudio)
	}
}

func (d Deps) recordingsDir() string { return filepath.Join(d.Media.Dir, "recordings") }

func (d Deps) recordingPath(r store.Recording) string {
	return filepath.Join(d.recordingsDir(), strconv.FormatInt(r.ID, 10)+r.Ext)
}

// uploadRecording saves a call recording (multipart: file, recordedAt, durationSec) on the chat.
func (d Deps) uploadRecording(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if d.Media == nil {
		writeError(w, http.StatusServiceUnavailable, "recording storage is not configured")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxRecordingBytes+1<<20)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "invalid upload or file too large")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "file is required")
		return
	}
	defer file.Close()
	ext := strings.ToLower(filepath.Ext(header.Filename))
	if recordingTypes[ext] == "" {
		writeError(w, http.StatusBadRequest, "unsupported audio type")
		return
	}
	if header.Size <= 0 || header.Size > maxRecordingBytes {
		writeError(w, http.StatusBadRequest, "recording is empty or too large")
		return
	}
	recordedAt, _ := strconv.ParseInt(r.FormValue("recordedAt"), 10, 64)
	duration, _ := strconv.Atoi(r.FormValue("durationSec"))
	if recordedAt <= 0 {
		writeError(w, http.StatusBadRequest, "recordedAt is required")
		return
	}
	if !d.conversationExists(w, id) {
		return
	}

	rec, err := d.Store.AddRecording(store.Recording{
		ConversationID: id, Ext: ext, Size: header.Size, DurationSec: max(duration, 0), RecordedAt: recordedAt,
		CreatedBy: r.Context().Value(ctxKey{}).(*claims).Email,
	})
	if err != nil {
		d.serverError(w, err)
		return
	}
	if err := d.saveRecordingFile(rec, file); err != nil {
		_ = d.Store.DeleteRecording(rec.ID)
		d.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}

// saveRecordingFile writes the upload atomically: a half-written file is never visible.
func (d Deps) saveRecordingFile(rec store.Recording, src io.Reader) error {
	if err := os.MkdirAll(d.recordingsDir(), 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(d.recordingsDir(), ".part-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := io.Copy(tmp, src); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o640); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), d.recordingPath(rec))
}

// listRecordings returns the chat's recordings, newest first.
func (d Deps) listRecordings(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	list, err := d.Store.ListRecordings(id)
	if err != nil {
		d.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// recordingAudio streams a recording to signed-in staff (supports seeking).
func (d Deps) recordingAudio(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if d.Media == nil {
		writeError(w, http.StatusNotFound, "recording not found")
		return
	}
	rec, err := d.Store.GetRecording(id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "recording not found")
		return
	} else if err != nil {
		d.serverError(w, err)
		return
	}
	f, err := os.Open(d.recordingPath(rec))
	if err != nil {
		writeError(w, http.StatusNotFound, "recording file is missing")
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", recordingTypes[rec.Ext])
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeContent(w, r, "", time.Unix(rec.CreatedAt, 0), f)
}
