package http

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestReminders(t *testing.T) {
	srv, st := newTestServer(t, "http://127.0.0.1:1")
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

	if c, _ := http.Get(srv.URL + "/api/v1/reminders"); c.StatusCode != 401 {
		t.Fatalf("anonymous list: want 401, got %d", c.StatusCode)
	}
	if c, _ := do("POST", base+"/reminders", `{"note":"x"}`); c != 400 {
		t.Fatalf("missing dueAt: want 400, got %d", c)
	}
	if c, _ := do("POST", "/api/v1/conversations/999999/reminders", `{"dueAt":1900000000}`); c != 404 {
		t.Fatalf("unknown chat: want 404, got %d", c)
	}
	if c, _ := do("POST", base+"/reminders", `{"dueAt":1900000100,"note":"  call next Monday  "}`); c != 201 {
		t.Fatalf("add: want 201, got %d", c)
	}
	if c, _ := do("POST", base+"/reminders", `{"dueAt":1900000000,"note":"software today 12 pm"}`); c != 201 {
		t.Fatalf("add: want 201, got %d", c)
	}

	list := func(path string) []struct {
		ID            int64
		Note          string
		DueAt, DoneAt int64
		WAID          string `json:"waId"`
	} {
		c, b := do("GET", path, "")
		if c != 200 {
			t.Fatalf("list: %d", c)
		}
		var out []struct {
			ID            int64
			Note          string
			DueAt, DoneAt int64
			WAID          string `json:"waId"`
		}
		if err := json.Unmarshal(b, &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	rs := list("/api/v1/reminders")
	if len(rs) != 2 || rs[0].Note != "software today 12 pm" || rs[1].Note != "call next Monday" || rs[0].WAID == "" {
		t.Fatalf("reminders = %+v", rs)
	}
	if got := list("/api/v1/reminders?conversationId=999999"); len(got) != 0 {
		t.Fatalf("other chat should have none: %+v", got)
	}

	if c, _ := do("POST", "/api/v1/reminders/"+itoa(rs[0].ID)+"/done", `{"done":true}`); c != 204 {
		t.Fatalf("done: want 204, got %d", c)
	}
	if rs = list("/api/v1/reminders"); rs[0].DoneAt == 0 {
		t.Fatalf("reminder should be done: %+v", rs[0])
	}
	if c, _ := do("POST", "/api/v1/reminders/999999/done", `{"done":true}`); c != 404 {
		t.Fatalf("unknown reminder: want 404, got %d", c)
	}
	if c, _ := do("DELETE", "/api/v1/reminders/"+itoa(rs[0].ID), ""); c != 204 {
		t.Fatalf("delete: want 204, got %d", c)
	}
	if rs = list("/api/v1/reminders"); len(rs) != 1 {
		t.Fatalf("after delete: %+v", rs)
	}
}
