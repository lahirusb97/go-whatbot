package http

import (
	"strings"
	"testing"
	"time"

	"whatsapp-api/internal/store"
)

func TestFormatMemoryEmpty(t *testing.T) {
	if got := formatMemory(map[string]any{"junk": "x"}, nil); got != "" {
		t.Errorf("want empty, got %q", got)
	}
}

func TestFormatMemory(t *testing.T) {
	got := formatMemory(
		map[string]any{"name": "Nimal", "business_name": "Vision Optical", "town": ""},
		[]store.Summary{{Text: "Asked about pricing.", CreatedAt: time.Date(2026, 10, 20, 8, 0, 0, 0, time.UTC).Unix()}},
	)
	for _, want := range []string{"name: Nimal", "business name: Vision Optical", "- 2026-10-20: Asked about pricing."} {
		if !strings.Contains(got, want) {
			t.Errorf("memory block missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "town") {
		t.Errorf("empty fact should be left out:\n%s", got)
	}
}

// A returning customer's memory reaches the model as a system message; sender and run are recorded.
func TestAutoReplyUsesMemoryAndRecordsRun(t *testing.T) {
	srv, st, oaiCalls, waCalls := autoReplyServer(t, "auto")
	now := time.Now().Unix()
	body := freshInbound(now) // creates the contact and gets the language buttons back
	post(t, srv.URL+"/webhook", body, sign(body))
	if !waitFor(func() bool { return waCalls.Load() == 1 }) {
		t.Fatalf("expected language buttons, wa=%d", waCalls.Load())
	}
	if err := st.SetLanguage(1, "en"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetProduct(1, productOptical); err != nil {
		t.Fatal(err)
	}
	contact, err := st.ContactOf(1)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SaveProfile(contact, map[string]any{"name": "Nimal", "business_name": "Vision Optical"}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSummary(1, 1, 2, "Asked about the optical trial."); err != nil {
		t.Fatal(err)
	}

	body = textInbound(now, "wamid.IN3", "how much is it?")
	post(t, srv.URL+"/webhook", body, sign(body))
	if !waitFor(func() bool { return oaiCalls.Load() == 1 && waCalls.Load() == 2 }) {
		t.Fatalf("expected an AI reply, openai=%d wa=%d", oaiCalls.Load(), waCalls.Load())
	}

	sent, _ := lastOpenAIBody.Load().(string)
	if !strings.Contains(sent, "Vision Optical") || !strings.Contains(sent, "Asked about the optical trial.") {
		t.Errorf("memory not sent to the model:\n%s", sent)
	}

	var sender, outcome string
	if !waitFor(func() bool {
		return st.DB.QueryRow(`SELECT COALESCE(sender, '') FROM messages WHERE direction = 'out' AND body LIKE '%SaaS%'`).Scan(&sender) == nil
	}) || sender != "ai" {
		t.Errorf("sender = %q, want ai", sender)
	}
	if !waitFor(func() bool {
		return st.DB.QueryRow(`SELECT outcome FROM ai_runs WHERE kind = 'reply'`).Scan(&outcome) == nil
	}) || outcome != "text" {
		t.Errorf("ai_runs outcome = %q, want text", outcome)
	}
}

func TestStatusTimestamps(t *testing.T) {
	st := testStore(t)
	if _, _, err := st.IngestInbound(store.InboundMessage{WAID: "94770000009", WAMID: "wamid.A", Type: "text", Body: store.Body{Text: "hi"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SaveOutboundAs(1, "wamid.OUT", "text", store.Body{Text: "x"}, "sent", "", store.SenderAgent, "staff@example.com"); err != nil {
		t.Fatal(err)
	}
	for _, status := range []string{"delivered", "read"} {
		if _, err := st.UpdateStatus("wamid.OUT", status, ""); err != nil {
			t.Fatal(err)
		}
	}
	var agent string
	var delivered, read *int64
	if err := st.DB.QueryRow(`SELECT agent, delivered_at, read_at FROM messages WHERE wamid = 'wamid.OUT'`).Scan(&agent, &delivered, &read); err != nil {
		t.Fatal(err)
	}
	if agent != "staff@example.com" || delivered == nil || read == nil {
		t.Errorf("agent=%q delivered=%v read=%v", agent, delivered, read)
	}
}
