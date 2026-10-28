package http

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"whatsapp-api/internal/store"
)

func TestConversationAndMessagePaging(t *testing.T) {
	srv, st := newTestServer(t, "http://127.0.0.1:1")
	// Five chats; two share the same last-message time, to prove the cursor never skips or repeats.
	now := time.Now().Unix()
	for i, ts := range []int64{now - 50, now - 40, now - 30, now - 30, now - 10} {
		if _, _, err := st.IngestInbound(store.InboundMessage{
			WAID: fmt.Sprintf("9477000000%d", i), Name: fmt.Sprintf("C%d", i), WAMID: fmt.Sprintf("wamid.P%d", i),
			Type: "text", Timestamp: ts, Body: store.Body{Text: "hi"},
		}); err != nil {
			t.Fatal(err)
		}
	}
	// Twelve messages in the first chat, to page through.
	first, _ := st.ListConversations("", "")
	var chatID int64
	for _, c := range first {
		if c.ContactName == "C0" {
			chatID = c.ID
		}
	}
	for i := 0; i < 11; i++ {
		if _, _, err := st.IngestInbound(store.InboundMessage{
			WAID: "94770000000", Name: "C0", WAMID: fmt.Sprintf("wamid.M%d", i), Type: "text", Timestamp: now - 49 + int64(i),
			Body: store.Body{Text: fmt.Sprintf("m%d", i)},
		}); err != nil {
			t.Fatal(err)
		}
	}

	res, _ := http.Post(srv.URL+"/api/v1/auth/login", "application/json", strings.NewReader(`{"email":"a@b.c","password":"pw"}`))
	cookie := res.Cookies()[0]
	get := func(path string, out any) int {
		req, _ := http.NewRequest("GET", srv.URL+path, nil)
		req.AddCookie(cookie)
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		if r.StatusCode == 200 {
			if err := json.Unmarshal(b, out); err != nil {
				t.Fatal(err)
			}
		}
		return r.StatusCode
	}

	type chat struct {
		ID            int64
		ContactName   string
		LastMessageAt int64
	}
	var all []chat
	cursor := ""
	for page := 0; page < 10; page++ {
		var list []chat
		if c := get("/api/v1/conversations?limit=2"+cursor, &list); c != 200 {
			t.Fatalf("page %d: %d", page, c)
		}
		if len(list) == 0 {
			break
		}
		if len(list) > 2 {
			t.Fatalf("page %d has %d chats, limit is 2", page, len(list))
		}
		all = append(all, list...)
		last := list[len(list)-1]
		cursor = fmt.Sprintf("&beforeAt=%d&beforeId=%d", last.LastMessageAt, last.ID)
	}
	seen := map[int64]bool{}
	for _, c := range all {
		if seen[c.ID] {
			t.Fatalf("chat %s appeared on two pages", c.ContactName)
		}
		seen[c.ID] = true
	}
	if len(all) != 5 {
		t.Fatalf("paging returned %d chats, want 5", len(all))
	}
	var full []chat
	get("/api/v1/conversations", &full)
	for i := range all {
		if all[i].ID != full[i].ID {
			t.Fatalf("paged order differs from the full list at %d", i)
		}
	}
	if c := get("/api/v1/conversations?limit=0", &full); c != 400 {
		t.Fatalf("limit=0: want 400, got %d", c)
	}
	if c := get("/api/v1/conversations?limit=1000", &full); c != 400 {
		t.Fatalf("limit=1000: want 400, got %d", c)
	}

	// Messages: newest page first, then older ones with ?before=.
	type thread struct {
		Messages []struct {
			ID   int64
			Body struct{ Text string }
		}
	}
	var t1, t2 thread
	base := fmt.Sprintf("/api/v1/conversations/%d", chatID)
	if c := get(base+"?limit=5", &t1); c != 200 || len(t1.Messages) != 5 {
		t.Fatalf("first page: %d, %d messages", c, len(t1.Messages))
	}
	if t1.Messages[len(t1.Messages)-1].Body.Text != "m10" {
		t.Fatalf("newest page should end with the newest message: %+v", t1.Messages)
	}
	oldest := t1.Messages[0].ID
	if c := get(fmt.Sprintf("%s?limit=5&before=%d", base, oldest), &t2); c != 200 || len(t2.Messages) != 5 {
		t.Fatalf("older page: %d, %d messages", c, len(t2.Messages))
	}
	if t2.Messages[len(t2.Messages)-1].ID >= oldest {
		t.Fatal("older page must only hold messages older than the cursor")
	}
}
