package http

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestCallLogAndClientNote(t *testing.T) {
	srv, st := newTestServer(t, "http://127.0.0.1:1") // Meta is never called here
	body := []byte(inbound)
	post(t, srv.URL+"/webhook", body, sign(body))

	res, _ := http.Post(srv.URL+"/api/v1/auth/login", "application/json", strings.NewReader(`{"email":"a@b.c","password":"pw"}`))
	cookie := res.Cookies()[0]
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
	convs, _ := st.ListConversations("", "")
	base := "/api/v1/conversations/" + itoa(convs[0].ID)

	if c, _ := http.Post(srv.URL+base+"/calls", "application/json", strings.NewReader(`{"outcome":"answered"}`)); c.StatusCode != 401 {
		t.Fatalf("anonymous call log: want 401, got %d", c.StatusCode)
	}
	if c, _ := do("POST", base+"/calls", `{"outcome":"maybe"}`); c != 400 {
		t.Fatalf("bad outcome: want 400, got %d", c)
	}
	if c, _ := do("POST", "/api/v1/conversations/999999/calls", `{"outcome":"answered"}`); c != 404 {
		t.Fatalf("unknown chat: want 404, got %d", c)
	}
	if c, _ := do("POST", base+"/calls", `{"outcome":"not_answered"}`); c != 201 {
		t.Fatalf("log call: want 201, got %d", c)
	}
	if c, _ := do("POST", base+"/calls", `{"outcome":"answered","note":"  wants a demo on Friday  "}`); c != 201 {
		t.Fatalf("log call: want 201, got %d", c)
	}
	if c, _ := do("PUT", base+"/note", `{"note":"Owner is Dr. Silva; call after 5pm"}`); c != 200 {
		t.Fatalf("save note: want 200, got %d", c)
	}

	c, b := do("GET", base, "")
	if c != 200 {
		t.Fatalf("thread: %d", c)
	}
	var th struct {
		Conversation struct{ Note string } `json:"conversation"`
		Calls        []struct {
			Outcome, Note, CreatedBy string
		} `json:"calls"`
	}
	if err := json.Unmarshal(b, &th); err != nil {
		t.Fatal(err)
	}
	if th.Conversation.Note != "Owner is Dr. Silva; call after 5pm" {
		t.Fatalf("note = %q", th.Conversation.Note)
	}
	// Newest first, trimmed, and attributed to the signed-in user.
	if len(th.Calls) != 2 || th.Calls[0].Outcome != "answered" || th.Calls[0].Note != "wants a demo on Friday" ||
		th.Calls[0].CreatedBy != "a@b.c" || th.Calls[1].Outcome != "not_answered" {
		t.Fatalf("calls = %+v", th.Calls)
	}
}
