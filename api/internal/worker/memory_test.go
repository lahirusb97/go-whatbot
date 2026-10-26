package worker

import (
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"whatsapp-api/internal/ai"
	"whatsapp-api/internal/store"
)

func testStore(t *testing.T) *store.Store {
	t.Helper()
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		t.Skip("set TEST_DATABASE_URL to run DB tests")
	}
	schema := fmt.Sprintf("w_%d", time.Now().UnixNano())
	admin, err := sql.Open("pgx", base)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Exec("DROP SCHEMA " + schema + " CASCADE"); admin.Close() })
	u, _ := url.Parse(base)
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	st, err := store.Open(u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func TestTranscript(t *testing.T) {
	msgs := []store.Message{
		{Direction: "in", Type: "text", Body: []byte(`{"text":"call 0771234567 please"}`)},
		{Direction: "out", Type: "interactive", Body: []byte(`{"text":"Pick a language"}`)},
		{Direction: "out", Type: "text", Body: []byte(`{"text":"Sure."}`)},
		{Direction: "in", Type: "image", Body: []byte(`{"mediaId":"m1"}`)},
	}
	got, customer := Transcript(msgs)
	if want := "Customer: call [number] please\nUs: Sure."; got != want || !customer {
		t.Errorf("transcript = %q customer=%v", got, customer)
	}
	if _, customer := Transcript(msgs[1:3]); customer {
		t.Error("no customer text expected")
	}
}

func TestTickSummarisesIdleChatAndBuildsProfile(t *testing.T) {
	var calls atomic.Int32
	oai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), "0771234567") {
			t.Error("phone number reached the model unredacted")
		}
		io.WriteString(w, `{"choices":[{"message":{"content":"{\"summary\":\"Wants an optical trial.\",\"facts\":{\"name\":\"Nimal\",\"town\":\"Kandy\",\"evil\":\"x\"}}"}}],"usage":{"prompt_tokens":50,"completion_tokens":10}}`)
	}))
	defer oai.Close()

	st := testStore(t)
	old := time.Now().Add(-5 * time.Hour).Unix()
	if _, _, err := st.IngestInbound(store.InboundMessage{WAID: "94770000001", Name: "Nimal", WAMID: "wamid.1", Type: "text",
		Body: store.Body{Text: "I want a trial, call 0771234567"}, Timestamp: old}); err != nil {
		t.Fatal(err)
	}
	m := &Memory{Store: st, AI: &ai.Client{BaseURL: oai.URL, APIKey: "k", Model: "m"},
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), IdleFor: time.Hour}

	m.Tick(t.Context())
	m.Tick(t.Context()) // the second pass must find nothing new

	if calls.Load() != 1 {
		t.Fatalf("openai calls = %d, want 1", calls.Load())
	}
	sums, err := st.RecentSummaries(1, 5)
	if err != nil || len(sums) != 1 || sums[0].Text != "Wants an optical trial." {
		t.Fatalf("summaries = %+v err=%v", sums, err)
	}
	contact, _ := st.ContactOf(1)
	facts, _ := st.Profile(contact)
	if facts["name"] != "Nimal" || facts["town"] != "Kandy" || facts["evil"] != nil {
		t.Errorf("facts = %v", facts)
	}
}

func TestTickSkipsRecentChatsAndPurgesOldWebhooks(t *testing.T) {
	var calls atomic.Int32
	oai := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls.Add(1) }))
	defer oai.Close()
	st := testStore(t)
	if _, _, err := st.IngestInbound(store.InboundMessage{WAID: "94770000002", WAMID: "wamid.2", Type: "text",
		Body: store.Body{Text: "hello"}, Timestamp: time.Now().Unix()}); err != nil {
		t.Fatal(err)
	}
	st.DB.Exec(`INSERT INTO webhook_events (payload, received_at) VALUES ('old', $1), ('new', $2)`,
		time.Now().Add(-90*24*time.Hour).Unix(), time.Now().Unix())

	m := &Memory{Store: st, AI: &ai.Client{BaseURL: oai.URL, APIKey: "k", Model: "m"},
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), IdleFor: time.Hour, WebhookRetention: 60 * 24 * time.Hour}
	m.Tick(t.Context())

	if calls.Load() != 0 {
		t.Errorf("a chat active just now must not be summarised")
	}
	var n int
	st.DB.QueryRow(`SELECT count(*) FROM webhook_events`).Scan(&n)
	if n != 1 {
		t.Errorf("webhook_events left = %d, want 1", n)
	}
}
