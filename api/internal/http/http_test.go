package http

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"whatsapp-api/internal/config"
	"whatsapp-api/internal/hub"
	"whatsapp-api/internal/store"
	"whatsapp-api/internal/wa"
)

const secret = "app-secret"

func newTestServer(t *testing.T, waBase string) (*httptest.Server, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.MinCost)
	if err := st.UpsertUser("a@b.c", string(hash), "admin"); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{JWTSecret: "j", WAAppSecret: secret, WAVerifyToken: "vt", WAPhoneNumberID: "111"}
	d := Deps{
		Cfg: cfg, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Store: st, Hub: hub.New(),
		WA: &wa.Client{BaseURL: waBase, Version: "v25.0", PhoneNumberID: "111", Token: "tok"},
	}
	srv := httptest.NewServer(NewRouter(d))
	t.Cleanup(srv.Close)
	return srv, st
}

func sign(body []byte) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write(body)
	return "sha256=" + hex.EncodeToString(m.Sum(nil))
}

func post(t *testing.T, url string, body []byte, sig string) int {
	t.Helper()
	req, _ := http.NewRequest("POST", url, bytes.NewReader(body))
	if sig != "" {
		req.Header.Set("X-Hub-Signature-256", sig)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return res.StatusCode
}

const inbound = `{"object":"whatsapp_business_account","entry":[{"changes":[{"field":"messages","value":{
 "metadata":{"phone_number_id":"111"},
 "contacts":[{"wa_id":"94771234567","profile":{"name":"Nimal"}}],
 "messages":[{"from":"94771234567","id":"wamid.IN1","timestamp":"1760000000","type":"text","text":{"body":"Hi, tell me about your SaaS"}}]}}]}]}`

func TestWebhookVerify(t *testing.T) {
	srv, _ := newTestServer(t, "")
	get := func(q string) (int, string) {
		res, _ := http.Get(srv.URL + "/webhook?" + q)
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		return res.StatusCode, string(b)
	}
	if c, b := get("hub.mode=subscribe&hub.verify_token=vt&hub.challenge=abc"); c != 200 || b != "abc" {
		t.Fatalf("valid verify: %d %q", c, b)
	}
	if c, _ := get("hub.mode=subscribe&hub.verify_token=nope&hub.challenge=abc"); c != 403 {
		t.Fatalf("bad token should be 403, got %d", c)
	}
}

func TestWebhookSignatureAndDedupe(t *testing.T) {
	srv, st := newTestServer(t, "")
	body := []byte(inbound)

	if c := post(t, srv.URL+"/webhook", body, "sha256=deadbeef"); c != 401 {
		t.Fatalf("bad signature: want 401, got %d", c)
	}
	if c := post(t, srv.URL+"/webhook", body, ""); c != 401 {
		t.Fatalf("missing signature: want 401, got %d", c)
	}
	for i := 0; i < 2; i++ { // Meta retry must not duplicate
		if c := post(t, srv.URL+"/webhook", body, sign(body)); c != 200 {
			t.Fatalf("signed post: want 200, got %d", c)
		}
	}

	convs, _ := st.ListConversations("")
	if len(convs) != 1 || convs[0].ContactName != "Nimal" || convs[0].UnreadCount != 1 {
		t.Fatalf("unexpected conversations: %+v", convs)
	}
	msgs, _ := st.ListMessages(convs[0].ID, 0, 10)
	if len(msgs) != 1 || !strings.Contains(string(msgs[0].Body), "tell me about") {
		t.Fatalf("unexpected messages: %+v", msgs)
	}
}

func TestStatusNeverGoesBackwards(t *testing.T) {
	_, st := newTestServer(t, "")
	in, _, _ := st.IngestInbound(store.InboundMessage{WAID: "1", WAMID: "wamid.IN", Type: "text"})
	if _, err := st.SaveOutbound(in.ConversationID, "wamid.OUT", "text", store.Body{Text: "x"}, "sent", ""); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"read", "delivered"} {
		st.UpdateStatus("wamid.OUT", s, "")
	}
	msgs, _ := st.ListMessages(in.ConversationID, 0, 10)
	if got := msgs[len(msgs)-1].Status; got != "read" {
		t.Fatalf("status regressed to %q", got)
	}
}

func TestAuthAndSend(t *testing.T) {
	// Fake Meta Graph API.
	meta := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v25.0/111/messages" || r.Header.Get("Authorization") != "Bearer tok" {
			http.Error(w, "bad", 400)
			return
		}
		w.Write([]byte(`{"messages":[{"id":"wamid.OUT1"}]}`))
	}))
	defer meta.Close()

	srv, st := newTestServer(t, meta.URL)
	body := []byte(inbound)
	post(t, srv.URL+"/webhook", body, sign(body))

	// Protected routes reject anonymous callers.
	if res, _ := http.Get(srv.URL + "/api/v1/conversations"); res.StatusCode != 401 {
		t.Fatalf("anonymous: want 401, got %d", res.StatusCode)
	}

	// Log in.
	jar := &http.Client{}
	res, _ := jar.Post(srv.URL+"/api/v1/auth/login", "application/json", strings.NewReader(`{"email":"a@b.c","password":"pw"}`))
	if res.StatusCode != 200 {
		t.Fatalf("login: %d", res.StatusCode)
	}
	cookie := res.Cookies()[0]
	if res, _ := jar.Post(srv.URL+"/api/v1/auth/login", "application/json", strings.NewReader(`{"email":"a@b.c","password":"bad"}`)); res.StatusCode != 401 {
		t.Fatalf("bad password: %d", res.StatusCode)
	}

	do := func(method, path, payload string) (int, []byte) {
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(payload))
		req.AddCookie(cookie)
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r.StatusCode, b
	}

	convs, _ := st.ListConversations("")
	// The sample payload is from 2025, so the 24h window is closed: sending must be refused.
	if c, _ := do("POST", "/api/v1/messages", `{"conversationId":`+itoa(convs[0].ID)+`,"text":"hello"}`); c != 422 {
		t.Fatalf("closed window: want 422, got %d", c)
	}

	// Fresh inbound message opens the window.
	fresh := strings.Replace(inbound, "1760000000", itoa(nowUnix()), 1)
	fresh = strings.Replace(fresh, "wamid.IN1", "wamid.IN2", 1)
	post(t, srv.URL+"/webhook", []byte(fresh), sign([]byte(fresh)))

	c, b := do("POST", "/api/v1/messages", `{"conversationId":`+itoa(convs[0].ID)+`,"text":"hello"}`)
	if c != 201 {
		t.Fatalf("send: want 201, got %d %s", c, b)
	}
	var sent store.Message
	json.Unmarshal(b, &sent)
	if sent.WAMID != "wamid.OUT1" || sent.Status != "sent" {
		t.Fatalf("unexpected sent message: %+v", sent)
	}

	// Delivery status webhook advances the tick.
	statusPayload := `{"object":"whatsapp_business_account","entry":[{"changes":[{"field":"messages","value":{"metadata":{"phone_number_id":"111"},"statuses":[{"id":"wamid.OUT1","status":"delivered","timestamp":"1","recipient_id":"94771234567"}]}}]}]}`
	post(t, srv.URL+"/webhook", []byte(statusPayload), sign([]byte(statusPayload)))
	_, b = do("GET", "/api/v1/conversations/"+itoa(convs[0].ID), "")
	if !strings.Contains(string(b), `"status":"delivered"`) {
		t.Fatalf("status not updated: %s", b)
	}
}
