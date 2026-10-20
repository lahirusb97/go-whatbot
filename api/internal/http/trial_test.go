package http

import (
	"encoding/json"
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
	"whatsapp-api/internal/provision"
	"whatsapp-api/internal/store"
	"whatsapp-api/internal/wa"
)

const testLoginURL = "https://app.example/#/login-link?token=SECRET123"

// TestModelRegistersTrialAndSendsLink: the model calls register_trial, the server registers the
// account in the product app with the WhatsApp number, and sends the one-time link — while the
// stored copy (dashboard + model history) has the token masked.
func TestModelRegistersTrialAndSendsLink(t *testing.T) {
	oai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(b), `"register_trial"`) {
			t.Errorf("register_trial tool not offered: %s", b)
		}
		io.WriteString(w, `{"choices":[{"message":{"content":null,"tool_calls":[{"id":"c1","type":"function","function":{"name":"register_trial","arguments":"{\"product\":\"optical\",\"name\":\"Amila\",\"business_name\":\"City Opticals\",\"address\":\"\"}"}}]}}]}`)
	}))
	t.Cleanup(oai.Close)

	var provBody map[string]string
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &provBody)
		w.WriteHeader(http.StatusCreated)
		fmt.Fprintf(w, `{"login_url":%q,"created":true,"password":"KQXTRM"}`, testLoginURL)
	}))
	t.Cleanup(app.Close)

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
	prov := &provision.Client{Optical: provision.Target{URL: app.URL, Key: "k"}}
	d := Deps{
		Cfg: config.Config{JWTSecret: "j", WAAppSecret: secret, WAPhoneNumberID: "111", AIMode: "auto", OpenAIKey: "k"},
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Store: st, Hub: hub.New(),
		WA:        &wa.Client{BaseURL: waSrv.URL, Version: "v25.0", PhoneNumberID: "111", Token: "tok"},
		AI:        &ai.Client{BaseURL: oai.URL, APIKey: "k", Model: "m", CanRegister: prov.Enabled},
		Provision: prov,
	}
	srv := httptest.NewServer(NewRouter(d))
	t.Cleanup(srv.Close)

	now := time.Now().Unix()
	for i, body := range [][]byte{
		freshInbound(now),                              // language buttons
		buttonReply(now, "lang_en", "English"),         // menu
		textInbound(now, "wamid.IN9", "City Opticals"), // model -> register_trial -> link
	} {
		post(t, srv.URL+"/webhook", body, sign(body))
		if !waitFor(func() bool { return waCalls.Load() == int32(i+1) }) {
			t.Fatalf("step %d: wa=%d", i+1, waCalls.Load())
		}
	}

	if provBody["mobile"] != "0771234567" || provBody["shop_name"] != "City Opticals" || provBody["name"] != "Amila" {
		t.Fatalf("provision payload = %v", provBody)
	}
	mu.Lock()
	sent := waBodies[len(waBodies)-1]
	mu.Unlock()
	for _, want := range []string{"SECRET123", "Eyevixa Optical", "0771234567", "KQXTRM", "https://app.example/#/login"} {
		if !strings.Contains(sent, want) {
			t.Fatalf("message to the customer is missing %q: %s", want, sent)
		}
	}
	msgs, _ := st.ListMessages(1, 0, 20)
	stored := bodyText(msgs[len(msgs)-1])
	if strings.Contains(stored, "SECRET123") || strings.Contains(stored, "KQXTRM") || !strings.Contains(stored, "token=•••") {
		t.Fatalf("stored copy must mask the token and the password: %q", stored)
	}
	if p, _ := st.Product(1); p != provision.Optical {
		t.Fatalf("product = %q, want optical", p)
	}
}

func TestMaskToken(t *testing.T) {
	in := "Tap: https://x/#/login-link?token=abc.DEF-_1 now\nand https://y/login-link?token=q&x=1"
	want := "Tap: https://x/#/login-link?token=••• now\nand https://y/login-link?token=•••&x=1"
	if got := maskToken(in); got != want {
		t.Fatalf("maskToken = %q", got)
	}
}

func TestProfileName(t *testing.T) {
	for in, want := range map[string]string{
		"Nimal 🙂": "Nimal", "  Dr.  Kamal  Perera ": "Dr. Kamal Perera", "අමිල": "අමිල",
		"~ N ~": "", "🙂🙂": "", "": "", "O'Neil-Silva": "O'Neil-Silva",
	} {
		if got := profileName(in); got != want {
			t.Errorf("profileName(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestConfirmDetailsThenRegister: tapping the trial button offers the WhatsApp name and number;
// "Yes" asks only for the shop name (no OpenAI call), and the model then registers.
func TestConfirmDetailsThenRegister(t *testing.T) {
	var oaiCalls, waCalls atomic.Int32
	oai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		oaiCalls.Add(1)
		b, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(b), "register it for *Nimal* with *0771234567*") {
			t.Errorf("model should see the confirmed details: %s", b)
		}
		io.WriteString(w, `{"choices":[{"message":{"tool_calls":[{"id":"c1","type":"function","function":{"name":"register_trial","arguments":"{\"product\":\"optical\",\"name\":\"Nimal\",\"business_name\":\"City Opticals\",\"address\":\"\",\"mobile\":\"\"}"}}]}}]}`)
	}))
	t.Cleanup(oai.Close)
	var provBody map[string]any
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &provBody)
		w.WriteHeader(http.StatusCreated)
		fmt.Fprintf(w, `{"login_url":%q,"created":true,"password":"KQXTRM"}`, testLoginURL)
	}))
	t.Cleanup(app.Close)
	typingDelay = func(string) time.Duration { return 0 }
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
	prov := &provision.Client{Optical: provision.Target{URL: app.URL, Key: "k"}}
	d := Deps{
		Cfg: config.Config{JWTSecret: "j", WAAppSecret: secret, WAPhoneNumberID: "111", AIMode: "auto", OpenAIKey: "k"},
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Store: st, Hub: hub.New(),
		WA:        &wa.Client{BaseURL: waSrv.URL, Version: "v25.0", PhoneNumberID: "111", Token: "tok"},
		AI:        &ai.Client{BaseURL: oai.URL, APIKey: "k", Model: "m", CanRegister: prov.Enabled},
		Provision: prov,
	}
	srv := httptest.NewServer(NewRouter(d))
	t.Cleanup(srv.Close)

	now := time.Now().Unix()
	step := func(n int32, body []byte) string {
		t.Helper()
		post(t, srv.URL+"/webhook", body, sign(body))
		if !waitFor(func() bool { return waCalls.Load() == n }) {
			t.Fatalf("step %d: wa=%d openai=%d", n, waCalls.Load(), oaiCalls.Load())
		}
		mu.Lock()
		defer mu.Unlock()
		return waBodies[len(waBodies)-1]
	}
	step(1, freshInbound(now))
	if err := st.SetProduct(1, provision.Optical); err != nil {
		t.Fatal(err)
	}
	step(2, buttonReply(now, "lang_en", "English"))
	confirm := step(3, buttonReply(now, menuButtonTrial, menus["en"].trialBtn))
	if !strings.Contains(confirm, "*Nimal*") || !strings.Contains(confirm, "*0771234567*") || !strings.Contains(confirm, "Yes, register") {
		t.Fatalf("confirm question = %s", confirm)
	}
	asked := step(4, buttonReply(now, confirmYes, "Yes, register"))
	if !strings.Contains(asked, "name of your optical shop") || oaiCalls.Load() != 0 {
		t.Fatalf("after yes: %s (openai=%d)", asked, oaiCalls.Load())
	}
	sent := step(5, textInbound(now, "wamid.IN10", "City Opticals"))
	if !strings.Contains(sent, "SECRET123") || provBody["mobile"] != "0771234567" || provBody["new_only"] != false {
		t.Fatalf("link message = %s, provision = %v", sent, provBody)
	}
}

func TestConfirmAnswer(t *testing.T) {
	asked := []store.Message{
		{Direction: "out", Type: "interactive", Body: json.RawMessage(`{"text":"Wonderful! 🎉 Shall I register your free 30-day trial with these details?\nName: *N*"}`)},
		{Direction: "in", Type: "text"},
	}
	other := []store.Message{{Direction: "out", Type: "text", Body: json.RawMessage(`{"text":"hi"}`)}, {Direction: "in", Type: "text"}}
	for _, c := range []struct {
		text string
		msgs []store.Message
		want string
	}{
		{"Yes, register", other, "yes"}, {"No, change", other, "no"}, {"ඔව්, register කරන්න", nil, "yes"},
		{"yes", asked, "yes"}, {"ඔව්", asked, "yes"}, {"no", asked, "no"}, {"yes", other, ""}, {"City Opticals", asked, ""},
	} {
		if got := confirmAnswer(c.text, c.msgs); got != c.want {
			t.Errorf("confirmAnswer(%q) = %q, want %q", c.text, got, c.want)
		}
	}
}
