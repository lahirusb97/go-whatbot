package ai

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestKnowledgeSinhalaFilesOnlyForSinhala(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "00-main.md"), []byte("MAIN"), 0o644)
	os.WriteFile(filepath.Join(dir, "01-style.si.md"), []byte("SINHALA-GUIDE"), 0o644)
	c := &Client{KnowledgeDir: dir}

	if k := c.knowledge("en", ""); !strings.Contains(k, "MAIN") || strings.Contains(k, "SINHALA-GUIDE") {
		t.Fatalf("english knowledge = %q", k)
	}
	if k := c.knowledge("", ""); strings.Contains(k, "SINHALA-GUIDE") {
		t.Fatalf("unknown-language knowledge must skip sinhala files: %q", k)
	}
	if k := c.knowledge("si", ""); !strings.Contains(k, "MAIN") || !strings.Contains(k, "SINHALA-GUIDE") {
		t.Fatalf("sinhala knowledge = %q", k)
	}
}

func TestKnowledgeOnlyKnownProduct(t *testing.T) {
	dir := t.TempDir()
	os.Mkdir(filepath.Join(dir, "products"), 0o755)
	os.WriteFile(filepath.Join(dir, "00-main.md"), []byte("MAIN"), 0o644)
	os.WriteFile(filepath.Join(dir, "products", "optical.md"), []byte("OPTICAL"), 0o644)
	os.WriteFile(filepath.Join(dir, "products", "channeling.md"), []byte("CHANNELING"), 0o644)
	c := &Client{KnowledgeDir: dir}

	if k := c.knowledge("en", "channeling"); !strings.Contains(k, "MAIN") || !strings.Contains(k, "CHANNELING") || strings.Contains(k, "OPTICAL") {
		t.Fatalf("channeling knowledge = %q", k)
	}
	if k := c.knowledge("en", ""); !strings.Contains(k, "OPTICAL") || !strings.Contains(k, "CHANNELING") {
		t.Fatalf("unknown product should get every product file: %q", k)
	}
}

func TestReplyUsesSinhalaModelAndRule(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = string(b)
		io.WriteString(w, `{"choices":[{"message":{"content":"ok"}}],"usage":{"prompt_tokens":10,"completion_tokens":2,"prompt_tokens_details":{"cached_tokens":4}}}`)
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, APIKey: "k", Model: "small", ModelSI: "big"}

	_, u, err := c.Reply(context.Background(), []Turn{{Role: "user", Text: "Hi"}}, "si", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, `"model":"big"`) || !strings.Contains(got, "Sinhala script") {
		t.Fatalf("sinhala chat should use ModelSI and the Sinhala rule: %s", got)
	}
	if u.Prompt != 10 || u.Cached != 4 || u.Completion != 2 {
		t.Fatalf("usage = %+v", u)
	}

	c.Reply(context.Background(), []Turn{{Role: "user", Text: "Hi"}}, "en", "")
	if !strings.Contains(got, `"model":"small"`) {
		t.Fatalf("english chat should use Model: %s", got)
	}
}

func TestSinhalaModelFailureFallsBack(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), `"model":"big"`) {
			w.WriteHeader(500)
			io.WriteString(w, `{"error":{"message":"boom"}}`)
			return
		}
		io.WriteString(w, `{"choices":[{"message":{"content":"from small"}}]}`)
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, APIKey: "k", Model: "small", ModelSI: "big"}

	ans, _, err := c.Reply(context.Background(), []Turn{{Role: "user", Text: "Hi"}}, "si", "")
	if err != nil || ans.Text != "from small" {
		t.Fatalf("want fallback reply, got %q, %v", ans.Text, err)
	}
}

func TestRegisterToolOfferedOnlyForTrialProducts(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = string(b)
		io.WriteString(w, `{"choices":[{"message":{"content":"ok"}}]}`)
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, APIKey: "k", Model: "m", CanRegister: func(p string) bool { return p == "clinic" }}

	for product, want := range map[string]bool{"clinic": true, "": true, "optical": false, "channeling": false} {
		if _, _, err := c.Reply(context.Background(), []Turn{{Role: "user", Text: "Hi"}}, "en", product); err != nil {
			t.Fatal(err)
		}
		if has := strings.Contains(got, `"register_trial"`); has != want {
			t.Errorf("product %q: tool offered = %v, want %v", product, has, want)
		}
	}
	c.CanRegister = nil
	c.Reply(context.Background(), []Turn{{Role: "user", Text: "Hi"}}, "en", "clinic")
	if strings.Contains(got, `"register_trial"`) {
		t.Error("no CanRegister: register tool must not be offered")
	}
	if !strings.Contains(got, `"ask_product"`) {
		t.Error("ask_product must always be offered")
	}
}

func TestReplyReturnsAskProduct(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"choices":[{"message":{"content":null,"tool_calls":[{"id":"c1","type":"function","function":{"name":"ask_product","arguments":"{}"}}]}}]}`)
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, APIKey: "k", Model: "m"}

	ans, _, err := c.Reply(context.Background(), []Turn{{Role: "user", Text: "channeling"}}, "en", "")
	if err != nil || !ans.AskProduct || ans.Text != "" {
		t.Fatalf("answer = %+v, err = %v", ans, err)
	}
}

func TestReplyReturnsRegistration(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"choices":[{"message":{"content":null,"tool_calls":[{"id":"c1","type":"function","function":{"name":"register_trial","arguments":"{\"product\":\"clinic\",\"name\":\"Dr Nimal\",\"business_name\":\"Nimal Clinic\",\"address\":\"Kandy\"}"}}]}}]}`)
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, APIKey: "k", Model: "m", CanRegister: func(string) bool { return true }}

	ans, _, err := c.Reply(context.Background(), []Turn{{Role: "user", Text: "Kandy"}}, "en", "clinic")
	if err != nil {
		t.Fatal(err)
	}
	want := Registration{Product: "clinic", Name: "Dr Nimal", BusinessName: "Nimal Clinic", Address: "Kandy"}
	if ans.Register == nil || *ans.Register != want || ans.Text != "" {
		t.Fatalf("answer = %+v", ans)
	}
}

func TestReplyReturnsAskLanguage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"choices":[{"message":{"content":null,"tool_calls":[{"id":"c1","type":"function","function":{"name":"ask_language","arguments":"{}"}}]}}]}`)
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, APIKey: "k", Model: "m"}

	ans, _, err := c.Reply(context.Background(), []Turn{{Role: "user", Text: "Change alnguage"}}, "si", "")
	if err != nil || !ans.AskLanguage || ans.Text != "" {
		t.Fatalf("answer = %+v, err = %v", ans, err)
	}
}
