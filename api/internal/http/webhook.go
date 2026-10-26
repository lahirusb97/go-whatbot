package http

import (
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"whatsapp-api/internal/hub"
	"whatsapp-api/internal/media"
	"whatsapp-api/internal/store"
	"whatsapp-api/internal/wa"
)

func mountWebhook(d Deps) func(chi.Router) {
	return func(r chi.Router) {
		r.Get("/", d.webhookVerify)
		r.Post("/", d.webhookReceive)
	}
}

// webhookVerify answers Meta's one-time subscription handshake.
func (d Deps) webhookVerify(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	d.Log.Info("webhook: verify request", "mode", q.Get("hub.mode"), "remote", r.RemoteAddr)
	token := q.Get("hub.verify_token")
	ok := d.Cfg.WAVerifyToken != "" &&
		subtle.ConstantTimeCompare([]byte(token), []byte(d.Cfg.WAVerifyToken)) == 1
	if q.Get("hub.mode") != "subscribe" || !ok {
		d.Log.Warn("webhook: verify rejected", "mode", q.Get("hub.mode"), "tokenMatches", ok)
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	_, _ = w.Write([]byte(q.Get("hub.challenge")))
}

// webhookReceive stores inbound messages and delivery statuses.
func (d Deps) webhookReceive(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 2<<20))
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	d.Log.Info("webhook: received", "bytes", len(body), "hasSignature", r.Header.Get("X-Hub-Signature-256") != "")
	if !wa.VerifySignature(d.Cfg.WAAppSecret, body, r.Header.Get("X-Hub-Signature-256")) {
		d.Log.Warn("webhook: bad signature")
		http.Error(w, "invalid signature", http.StatusUnauthorized)
		return
	}

	// Keep the raw payload so anything can be replayed or re-parsed later.
	if err := d.Store.SaveWebhookEvent(body); err != nil {
		d.Log.Error("webhook: save event", "err", err)
		http.Error(w, "server error", http.StatusInternalServerError) // Meta will retry
		return
	}

	var p wa.Payload
	if err := json.Unmarshal(body, &p); err != nil {
		d.Log.Warn("webhook: unparsable payload", "err", err)
		w.WriteHeader(http.StatusOK) // retrying won't help
		return
	}

	for _, e := range p.Entry {
		for _, ch := range e.Changes {
			if ch.Field != "messages" {
				continue
			}
			if err := d.processValue(ch.Value); err != nil {
				d.Log.Error("webhook: process", "err", err)
				http.Error(w, "server error", http.StatusInternalServerError)
				return
			}
		}
	}
	w.WriteHeader(http.StatusOK)
}

func (d Deps) processValue(v wa.Value) error {
	// Ignore events for other numbers subscribed on the same app.
	if id := d.Cfg.WAPhoneNumberID; id != "" && v.Metadata.PhoneNumberID != "" && v.Metadata.PhoneNumberID != id {
		return nil
	}

	names := map[string]string{}
	for _, c := range v.Contacts {
		names[c.WAID] = c.Profile.Name
	}

	for _, m := range v.Messages {
		c := m.Content()
		ts, _ := strconv.ParseInt(m.Timestamp, 10, 64)
		msg, inserted, err := d.Store.IngestInbound(store.InboundMessage{
			WAID: m.From, Name: names[m.From], WAMID: m.ID, Type: c.Type, Timestamp: ts,
			Body: store.Body{Text: c.Text, MediaID: c.MediaID, Mime: c.Mime, Filename: c.Filename},
		})
		if err != nil {
			return err
		}
		if inserted {
			d.Hub.Publish(hub.Event{Type: "message.new", ConversationID: msg.ConversationID})
			if media.Kind(c.Type) && c.MediaID != "" {
				go d.saveMedia(msg.ID, c.Type, c.MediaID, c.Mime) // Meta needs a fast 200
			}
			lang, ok := langByButton[c.ReplyID]
			if !ok && c.Type == "text" {
				lang = languageFromText(c.Text)
				ok = lang != ""
			}
			if ok {
				if err := d.Store.SetLanguage(msg.ConversationID, lang); err != nil {
					return err
				}
			}
			if product := productByButton[c.ReplyID]; product != "" {
				if err := d.Store.SetProduct(msg.ConversationID, product); err != nil {
					return err
				}
			}
			if c.Type == "text" {
				product := productFromText(c.Text)
				if ambiguousChanneling(c.Text) {
					product = "" // forget an earlier guess: the picker asks which software they mean
				}
				if product != "" || ambiguousChanneling(c.Text) {
					if err := d.Store.SetProduct(msg.ConversationID, product); err != nil {
						return err
					}
				}
			}
			if c.Type == "text" || c.Type == "interactive" || c.Type == "button" {
				go d.autoReply(msg.ConversationID, msg.ID) // Meta needs a fast 200
			}
		}
	}

	for _, s := range v.Statuses {
		errText := ""
		if len(s.Errors) > 0 {
			errText = s.Errors[0].Title
		}
		convID, err := d.Store.UpdateStatus(s.ID, s.Status, errText)
		if err != nil {
			return err
		}
		if convID != 0 {
			d.Hub.Publish(hub.Event{Type: "message.status", ConversationID: convID})
		}
	}
	return nil
}
