package http

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"whatsapp-api/internal/ai"
	"whatsapp-api/internal/config"
	"whatsapp-api/internal/hub"
	"whatsapp-api/internal/store"
	"whatsapp-api/internal/wa"
)

func autoReplyServer(t *testing.T, mode string) (srv *httptest.Server, st *store.Store, openaiCalls, waCalls *atomic.Int32) {
	t.Helper()
	openaiCalls, waCalls = new(atomic.Int32), new(atomic.Int32)

	oai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		openaiCalls.Add(1)
		io.WriteString(w, `{"choices":[{"message":{"content":"Our SaaS starts at $10."}}]}`)
	}))
	t.Cleanup(oai.Close)
	waSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		waCalls.Add(1)
		io.WriteString(w, `{"messages":[{"id":"wamid.OUT1"}]}`)
	}))
	t.Cleanup(waSrv.Close)

	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	d := Deps{
		Cfg: config.Config{JWTSecret: "j", WAAppSecret: secret, WAPhoneNumberID: "111", AIMode: mode, OpenAIKey: "k"},
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Store: st, Hub: hub.New(),
		WA: &wa.Client{BaseURL: waSrv.URL, Version: "v25.0", PhoneNumberID: "111", Token: "tok"},
		AI: &ai.Client{BaseURL: oai.URL, APIKey: "k", Model: "m"},
	}
	srv = httptest.NewServer(NewRouter(d))
	t.Cleanup(srv.Close)
	return srv, st, openaiCalls, waCalls
}

func freshInbound(ts int64) []byte {
	return []byte(fmt.Sprintf(`{"object":"whatsapp_business_account","entry":[{"changes":[{"field":"messages","value":{
 "metadata":{"phone_number_id":"111"},
 "contacts":[{"wa_id":"94771234567","profile":{"name":"Nimal"}}],
 "messages":[{"from":"94771234567","id":"wamid.IN1","timestamp":"%d","type":"text","text":{"body":"price?"}}]}}]}]}`, ts))
}

func waitFor(cond func() bool) bool {
	for i := 0; i < 100; i++ {
		if cond() {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

func TestAutoReplyInsideWindow(t *testing.T) {
	srv, st, oaiCalls, waCalls := autoReplyServer(t, "auto")
	body := freshInbound(time.Now().Unix())
	if c := post(t, srv.URL+"/webhook", body, sign(body)); c != 200 {
		t.Fatalf("webhook: %d", c)
	}
	if !waitFor(func() bool { return waCalls.Load() == 1 }) {
		t.Fatalf("expected one WhatsApp send, openai=%d wa=%d", oaiCalls.Load(), waCalls.Load())
	}
	msgs, _ := st.ListMessages(1, 0, 10)
	if len(msgs) != 2 || msgs[1].Direction != "out" {
		t.Fatalf("want inbound + stored reply, got %+v", msgs)
	}
	var b struct{ Text string }
	json.Unmarshal(msgs[1].Body, &b)
	if b.Text != "Our SaaS starts at $10." {
		t.Fatalf("reply text: %q", b.Text)
	}
}

func TestAutoReplySkippedWhenWindowClosedOrNotAuto(t *testing.T) {
	// Old inbound timestamp means the 24h window is already closed.
	srv, _, oaiCalls, waCalls := autoReplyServer(t, "auto")
	body := freshInbound(time.Now().Add(-25 * time.Hour).Unix())
	post(t, srv.URL+"/webhook", body, sign(body))
	time.Sleep(300 * time.Millisecond)
	if oaiCalls.Load() != 0 || waCalls.Load() != 0 {
		t.Fatalf("closed window must not reply: openai=%d wa=%d", oaiCalls.Load(), waCalls.Load())
	}

	srv, _, oaiCalls, waCalls = autoReplyServer(t, "suggest")
	body = freshInbound(time.Now().Unix())
	post(t, srv.URL+"/webhook", body, sign(body))
	time.Sleep(300 * time.Millisecond)
	if oaiCalls.Load() != 0 || waCalls.Load() != 0 {
		t.Fatalf("AI_MODE=suggest must not auto-send: openai=%d wa=%d", oaiCalls.Load(), waCalls.Load())
	}
}
