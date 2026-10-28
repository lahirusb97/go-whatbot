package http

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"whatsapp-api/internal/ai"
	"whatsapp-api/internal/config"
	"whatsapp-api/internal/hub"
	"whatsapp-api/internal/media"
	"whatsapp-api/internal/provision"
	"whatsapp-api/internal/store"
	"whatsapp-api/internal/wa"
)

// Deps is everything handlers need. Feature modules take what they use from here.
type Deps struct {
	Cfg   config.Config
	Log   *slog.Logger
	Store *store.Store
	Hub   *hub.Hub
	WA    *wa.Client
	AI    *ai.Client
	// Provision registers trial accounts in the product apps; nil means trials use the registration link.
	Provision *provision.Client
	// Media saves customers' images and voice notes to disk; nil means they are only fetched from Meta on demand.
	Media *media.Store
}

// NewRouter is the ONE place that registers every route.
// To add a module: write its Mount function and add one line below.
func NewRouter(d Deps) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.RealIP, middleware.Recoverer)

	r.Get("/healthz", d.health)

	// Public: Meta calls this. Protected by signature check, not by login.
	r.Route("/webhook", mountWebhook(d))

	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/ping", func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, http.StatusOK, map[string]string{"message": "pong"})
		})
		r.Route("/auth", mountAuth(d))

		// Everything below needs a signed-in user.
		r.Group(func(r chi.Router) {
			r.Use(d.requireAuth)
			r.Route("/conversations", mountConversations(d))
			r.Route("/messages", mountMessages(d))
			r.Route("/reminders", mountReminders(d))
			r.Route("/recordings", mountRecordings(d))
			r.Get("/events", d.events)
		})
	})

	return r
}

func (d Deps) health(w http.ResponseWriter, _ *http.Request) {
	if err := d.Store.Ping(); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "db_down"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (d Deps) serverError(w http.ResponseWriter, err error) {
	d.Log.Error("request failed", "err", err)
	writeError(w, http.StatusInternalServerError, "internal error")
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}
