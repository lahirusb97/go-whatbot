package provision

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLocalMobile(t *testing.T) {
	for in, want := range map[string]string{
		"94771234567":  "0771234567",
		"+94771234567": "0771234567",
		"447700900123": "+447700900123",
		"9477123":      "+9477123",
	} {
		if got := LocalMobile(in); got != want {
			t.Errorf("LocalMobile(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRegisterSendsOpticalShape(t *testing.T) {
	var got map[string]string
	var auth, csrf string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth, csrf = r.Header.Get("Authorization"), r.Header.Get("X-Requested-With")
		b, _ := io.ReadAll(r.Body)
		got = nil
		_ = json.Unmarshal(b, &got)
		w.WriteHeader(http.StatusCreated)
		io.WriteString(w, `{"login_url":"https://app.example/#/login-link?token=c","created":false}`)
	}))
	defer srv.Close()
	c := &Client{Optical: Target{URL: srv.URL, Key: "ok"}}

	res, err := c.Register(context.Background(), Optical, "0771234567", Details{Name: "Amila", BusinessName: "City Opticals"})
	if err != nil {
		t.Fatal(err)
	}
	if res.LoginURL != "https://app.example/#/login-link?token=c" || res.Created ||
		res.Password != "" || res.LoginPage() != "https://app.example/#/login" {
		t.Fatalf("optical result = %+v", res)
	}
	if got["mobile"] != "0771234567" || got["shop_name"] != "City Opticals" || auth != "Bearer ok" || csrf != "fetch" {
		t.Fatalf("optical payload = %v auth=%q csrf=%q", got, auth, csrf)
	}
}

func TestNormalizeMobile(t *testing.T) {
	for in, want := range map[string]string{
		"0771234567": "0771234567", "077-123 4567": "0771234567", "+94 77 123 4567": "0771234567",
		"94771234567": "0771234567", "+44 7700 900123": "+447700900123", "": "", "abc": "",
	} {
		if got := NormalizeMobile(in); got != want {
			t.Errorf("NormalizeMobile(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRegisterNewOnlyTaken(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &got)
		w.WriteHeader(http.StatusConflict)
		io.WriteString(w, `{"error":"this mobile number is already registered"}`)
	}))
	defer srv.Close()
	c := &Client{Optical: Target{URL: srv.URL, Key: "k"}}
	_, err := c.Register(context.Background(), Optical, "0712223334", Details{Name: "A", BusinessName: "B", NewOnly: true})
	if err != ErrTaken || got["new_only"] != true {
		t.Fatalf("err = %v, payload = %v", err, got)
	}
}

func TestRegisterErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		io.WriteString(w, `{"error":"taken"}`)
	}))
	defer srv.Close()
	c := &Client{Optical: Target{URL: srv.URL, Key: "k"}}

	if _, err := c.Register(context.Background(), Optical, "0771234567", Details{Name: "A", BusinessName: "B"}); err == nil {
		t.Fatal("want an error for a 409")
	}
	if _, err := c.Register(context.Background(), "clinic", "0771234567", Details{}); err != ErrNotConfigured {
		t.Fatalf("removed clinic product: err = %v", err)
	}
	if _, err := c.Register(context.Background(), "channeling", "94771234567", Details{}); err != ErrNotConfigured {
		t.Fatalf("channeling: err = %v", err)
	}
	var nilClient *Client
	if nilClient.Enabled(Optical) {
		t.Fatal("nil client must not be enabled")
	}
}
