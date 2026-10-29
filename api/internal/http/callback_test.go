package http

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"whatsapp-api/internal/ai"
	"whatsapp-api/internal/config"
	"whatsapp-api/internal/hub"
	"whatsapp-api/internal/store"
	"whatsapp-api/internal/wa"
)

// TestModelBooksCallbackReminder: when the customer gives a call time the model calls set_reminder;
// the server saves it as a reminder (Sri Lanka time), sends the model's confirmation, and a later
// call from the same chat updates that reminder instead of adding a second one.
func TestModelBooksCallbackReminder(t *testing.T) {
	var oaiCalls atomic.Int32
	var sawNow atomic.Bool
	oai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), "Thursday 2026-10-29 07:00") && strings.Contains(string(b), `"set_reminder"`) {
			sawNow.Store(true)
		}
		note := "Call today 12-2 pm."
		if oaiCalls.Add(1) == 2 {
			note = "Call today 12-2 pm. 1 doctor."
		}
		fmt.Fprintf(w, `{"choices":[{"message":{"content":null,"tool_calls":[{"id":"c1","type":"function","function":{"name":"set_reminder","arguments":"{\"due\":\"2026-10-29 12:00\",\"note\":\"%s\",\"reply\":\"Noted: today 12-2 pm.\"}"}}]}}]}`, note)
	}))
	t.Cleanup(oai.Close)

	typingDelay = func(string) time.Duration { return 0 }
	var waCalls atomic.Int32
	var mu sync.Mutex
	var waBodies []string
	waSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), `"typing_indicator"`) {
			io.WriteString(w, `{"success":true}`)
			return
		}
		mu.Lock()
		waBodies = append(waBodies, string(b))
		mu.Unlock()
		fmt.Fprintf(w, `{"messages":[{"id":"wamid.OUT%d"}]}`, waCalls.Add(1))
	}))
	t.Cleanup(waSrv.Close)

	st := testStore(t)
	clock := time.Date(2026, 10, 29, 7, 0, 0, 0, ai.Location)
	d := Deps{
		Cfg: config.Config{JWTSecret: "j", WAAppSecret: secret, WAPhoneNumberID: "111", AIMode: "auto", OpenAIKey: "k"},
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Store: st, Hub: hub.New(),
		WA: &wa.Client{BaseURL: waSrv.URL, Version: "v25.0", PhoneNumberID: "111", Token: "tok"},
		AI: &ai.Client{BaseURL: oai.URL, APIKey: "k", Model: "m", Now: func() time.Time { return clock }},
	}
	srv := httptest.NewServer(NewRouter(d))
	t.Cleanup(srv.Close)

	now := time.Now().Unix()
	step := func(i int, body []byte) {
		t.Helper()
		post(t, srv.URL+"/webhook", body, sign(body))
		if !waitFor(func() bool { return waCalls.Load() == int32(i) }) {
			t.Fatalf("step %d: wa=%d", i, waCalls.Load())
		}
	}
	step(1, freshInbound(now)) // language buttons
	if err := st.SetProduct(1, productChanneling); err != nil {
		t.Fatal(err)
	}
	step(2, buttonReply(now, "lang_en", "English")) // menu
	step(3, textInbound(now, "wamid.IN3", "Today 12-2 pm"))
	step(4, textInbound(now, "wamid.IN4", "One"))

	if !sawNow.Load() {
		t.Fatal("the model was not told the current date or offered set_reminder")
	}
	rs, err := st.ListReminders(1)
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != 1 {
		t.Fatalf("want one reminder (the second call updates it), got %+v", rs)
	}
	want := time.Date(2026, 10, 29, 12, 0, 0, 0, ai.Location).Unix()
	if r := rs[0]; r.DueAt != want || r.Note != "Call today 12-2 pm. 1 doctor." || r.CreatedBy != store.AIReminderBy {
		t.Fatalf("reminder = %+v, want due %d", r, want)
	}
	mu.Lock()
	sent := waBodies[len(waBodies)-1]
	mu.Unlock()
	if !strings.Contains(sent, "Noted: today 12-2 pm.") {
		t.Fatalf("customer did not get the confirmation: %s", sent)
	}
}
