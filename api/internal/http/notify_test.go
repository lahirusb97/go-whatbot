package http

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"whatsapp-api/internal/hub"
	"whatsapp-api/internal/store"
)

func TestNotifyPreview(t *testing.T) {
	for _, c := range []struct{ typ, text, want string }{
		{"text", "  Hello  ", "Hello"},
		{"image", "", "📷 Photo"},
		{"audio", "", "🎤 Voice message"},
		{"image", "my receipt", "my receipt"},
		{"location", "", "New message"},
	} {
		if got := notifyPreview(c.typ, c.text); got != c.want {
			t.Errorf("notifyPreview(%q, %q) = %q, want %q", c.typ, c.text, got, c.want)
		}
	}
}

func TestInboundNotificationTitle(t *testing.T) {
	st := testStore(t)
	h := hub.New()
	d := Deps{Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Store: st, Hub: h}
	msg, _, err := st.IngestInbound(store.InboundMessage{
		WAID: "94771234567", Name: "Amila", WAMID: "wamid.N1", Type: "text", Timestamp: time.Now().Unix(),
		Body: store.Body{Text: "Hello there"},
	})
	if err != nil {
		t.Fatal(err)
	}
	id := msg.ConversationID

	ch, unsub := h.Subscribe()
	defer unsub()
	next := func() hub.Event {
		select {
		case e := <-ch:
			return e
		case <-time.After(2 * time.Second):
			t.Fatal("no event published")
			return hub.Event{}
		}
	}

	d.notifyInbound(id, "text", "Hello there")
	if e := next(); e.Type != "message.inbound" || e.ConversationID != id || e.Title != "Amila" || e.Body != "Hello there" {
		t.Fatalf("unknown product: %+v", e)
	}
	if err := st.SetProduct(id, productHotel); err != nil {
		t.Fatal(err)
	}
	d.notifyInbound(id, "audio", "")
	if e := next(); e.Title != "Amila · Hotel" || e.Body != "🎤 Voice message" {
		t.Fatalf("known product: %+v", e)
	}
}
