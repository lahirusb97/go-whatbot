package http

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"whatsapp-api/internal/ai"
	"whatsapp-api/internal/config"
	"whatsapp-api/internal/hub"
	"whatsapp-api/internal/store"
	"whatsapp-api/internal/wa"
)

// lastOpenAIBody holds the most recent request sent to the fake OpenAI server.
var lastOpenAIBody atomic.Value

func autoReplyServer(t *testing.T, mode string) (srv *httptest.Server, st *store.Store, openaiCalls, waCalls *atomic.Int32) {
	t.Helper()
	openaiCalls, waCalls = new(atomic.Int32), new(atomic.Int32)

	oai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		openaiCalls.Add(1)
		b, _ := io.ReadAll(r.Body)
		lastOpenAIBody.Store(string(b))
		io.WriteString(w, `{"choices":[{"message":{"content":"Our SaaS starts at $10."}}],"usage":{"prompt_tokens":900,"completion_tokens":20}}`)
	}))
	t.Cleanup(oai.Close)
	waSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := waCalls.Add(1)
		fmt.Fprintf(w, `{"messages":[{"id":"wamid.OUT%d"}]}`, n)
	}))
	t.Cleanup(waSrv.Close)

	st = testStore(t)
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

func buttonReply(ts int64, id, title string) []byte {
	return []byte(fmt.Sprintf(`{"object":"whatsapp_business_account","entry":[{"changes":[{"field":"messages","value":{
 "metadata":{"phone_number_id":"111"},
 "contacts":[{"wa_id":"94771234567","profile":{"name":"Nimal"}}],
 "messages":[{"from":"94771234567","id":"wamid.IN2","timestamp":"%d","type":"interactive",
   "interactive":{"type":"button_reply","button_reply":{"id":"%s","title":"%s"}}}]}}]}]}`, ts, id, title))
}

func TestAutoReplyAsksLanguageThenAnswers(t *testing.T) {
	srv, st, oaiCalls, waCalls := autoReplyServer(t, "auto")

	// First message: language buttons only, no OpenAI call.
	body := freshInbound(time.Now().Unix())
	if c := post(t, srv.URL+"/webhook", body, sign(body)); c != 200 {
		t.Fatalf("webhook: %d", c)
	}
	if !waitFor(func() bool { return waCalls.Load() == 1 }) {
		t.Fatalf("expected language buttons, wa=%d", waCalls.Load())
	}
	if oaiCalls.Load() != 0 {
		t.Fatalf("language question must not call OpenAI")
	}
	msgs, _ := st.ListMessages(1, 0, 10)
	if len(msgs) != 2 || msgs[1].Type != "interactive" {
		t.Fatalf("want inbound + language question, got %+v", msgs)
	}

	// Customer taps Sinhala: language stored and the original question answered.
	body = buttonReply(time.Now().Unix(), "lang_si", "සිංහල")
	if c := post(t, srv.URL+"/webhook", body, sign(body)); c != 200 {
		t.Fatalf("webhook: %d", c)
	}
	if !waitFor(func() bool { return waCalls.Load() == 2 }) {
		t.Fatalf("expected AI reply, openai=%d wa=%d", oaiCalls.Load(), waCalls.Load())
	}
	if lang, _, _ := st.Language(1); lang != "si" {
		t.Fatalf("language = %q, want si", lang)
	}
	req, _ := lastOpenAIBody.Load().(string)
	if !strings.Contains(req, "Reply in Sinhala script") || !strings.Contains(req, "price?") {
		t.Fatalf("OpenAI request missing Sinhala rule or question: %s", req)
	}
	if strings.Contains(req, "Please choose your language") {
		t.Fatalf("language question should not be sent to OpenAI")
	}

	msgs, _ = st.ListMessages(1, 0, 10)
	var b struct{ Text string }
	json.Unmarshal(msgs[len(msgs)-1].Body, &b)
	if msgs[len(msgs)-1].Direction != "out" || b.Text != "Our SaaS starts at $10." {
		t.Fatalf("last message should be the AI reply, got %+v", msgs[len(msgs)-1])
	}
}

func TestLanguageFromText(t *testing.T) {
	for in, want := range map[string]string{
		"English": "en", " english ": "en", "English please": "en", "ඉංග්‍රීසි": "en",
		"සිංහල": "si", "Sinhala": "si", "sinhala pls": "si",
		"Hi": "", "": "", "I want English documentation for my center": "",
	} {
		if got := languageFromText(in); got != want {
			t.Errorf("languageFromText(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTypedLanguageSwitchesReplyLanguage(t *testing.T) {
	srv, st, oaiCalls, waCalls := autoReplyServer(t, "auto")
	send := func(body []byte) {
		t.Helper()
		if c := post(t, srv.URL+"/webhook", body, sign(body)); c != 200 {
			t.Fatalf("webhook: %d", c)
		}
	}
	now := time.Now().Unix()
	send(freshInbound(now))
	waitFor(func() bool { return waCalls.Load() == 1 })
	send(buttonReply(now, "lang_si", "සිංහල"))
	waitFor(func() bool { return waCalls.Load() == 2 })
	if lang, _, _ := st.Language(1); lang != "si" {
		t.Fatalf("language = %q, want si", lang)
	}

	// The customer now types "English": language switches and the bot answers in English mode.
	typed := []byte(fmt.Sprintf(`{"object":"whatsapp_business_account","entry":[{"changes":[{"field":"messages","value":{
 "metadata":{"phone_number_id":"111"},
 "contacts":[{"wa_id":"94771234567","profile":{"name":"Nimal"}}],
 "messages":[{"from":"94771234567","id":"wamid.IN3","timestamp":"%d","type":"text","text":{"body":"English"}}]}}]}]}`, now))
	send(typed)
	if !waitFor(func() bool { return waCalls.Load() == 3 }) {
		t.Fatalf("expected a third send, openai=%d", oaiCalls.Load())
	}
	if lang, _, _ := st.Language(1); lang != "en" {
		t.Fatalf("language after typing English = %q, want en", lang)
	}
	req, _ := lastOpenAIBody.Load().(string)
	if !strings.Contains(req, "Reply in English") {
		t.Fatalf("OpenAI request should carry the English rule: %s", req)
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
