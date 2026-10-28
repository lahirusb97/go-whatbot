package http

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"whatsapp-api/internal/config"
	"whatsapp-api/internal/hub"
	"whatsapp-api/internal/media"
	"whatsapp-api/internal/wa"
)

func TestCallRecordings(t *testing.T) {
	st := testStore(t)
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.MinCost)
	if err := st.UpsertUser("a@b.c", string(hash), "admin"); err != nil {
		t.Fatal(err)
	}
	files, err := media.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(NewRouter(Deps{
		Cfg: config.Config{JWTSecret: "j", WAAppSecret: secret, WAVerifyToken: "vt", WAPhoneNumberID: "111"},
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Store: st, Hub: hub.New(), Media: files,
		WA: &wa.Client{BaseURL: "http://127.0.0.1:1", Version: "v25.0", PhoneNumberID: "111", Token: "tok"},
	}))
	t.Cleanup(srv.Close)
	body := []byte(inbound)
	post(t, srv.URL+"/webhook", body, sign(body))
	convs, _ := st.ListConversations("", "")
	base := srv.URL + "/api/v1/conversations/" + itoa(convs[0].ID)

	res, _ := http.Post(srv.URL+"/api/v1/auth/login", "application/json", strings.NewReader(`{"email":"a@b.c","password":"pw"}`))
	cookie := res.Cookies()[0]

	upload := func(url, filename, recordedAt string, data []byte, auth bool) int {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		if filename != "" {
			fw, _ := mw.CreateFormFile("file", filename)
			fw.Write(data)
		}
		if recordedAt != "" {
			mw.WriteField("recordedAt", recordedAt)
		}
		mw.WriteField("durationSec", "75")
		mw.Close()
		req, _ := http.NewRequest("POST", url, &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		if auth {
			req.AddCookie(cookie)
		}
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		io.Copy(io.Discard, r.Body)
		r.Body.Close()
		return r.StatusCode
	}
	audio := []byte("fake-m4a-bytes-0123456789")

	if c := upload(base+"/recordings", "call.m4a", "1900000000", audio, false); c != 401 {
		t.Fatalf("anonymous upload: want 401, got %d", c)
	}
	if c := upload(base+"/recordings", "evil.html", "1900000000", audio, true); c != 400 {
		t.Fatalf("html upload: want 400, got %d", c)
	}
	if c := upload(base+"/recordings", "call.m4a", "", audio, true); c != 400 {
		t.Fatalf("missing recordedAt: want 400, got %d", c)
	}
	if c := upload(srv.URL+"/api/v1/conversations/999999/recordings", "call.m4a", "1900000000", audio, true); c != 404 {
		t.Fatalf("unknown chat: want 404, got %d", c)
	}
	if c := upload(base+"/recordings", "call.m4a", "1900000000", audio, true); c != 201 {
		t.Fatalf("upload: want 201, got %d", c)
	}
	if c := upload(base+"/recordings", "later.amr", "1900000500", audio, true); c != 201 {
		t.Fatalf("upload 2: want 201, got %d", c)
	}

	get := func(url string, hdr map[string]string) (int, http.Header, []byte) {
		req, _ := http.NewRequest("GET", url, nil)
		req.AddCookie(cookie)
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r.StatusCode, r.Header, b
	}
	code, _, b := get(base+"/recordings", nil)
	var list []struct {
		ID          int64
		RecordedAt  int64
		DurationSec int
		CreatedBy   string
	}
	if code != 200 || json.Unmarshal(b, &list) != nil || len(list) != 2 {
		t.Fatalf("list: %d %s", code, b)
	}
	if list[0].RecordedAt != 1900000500 || list[1].RecordedAt != 1900000000 || list[0].DurationSec != 75 || list[0].CreatedBy != "a@b.c" {
		t.Fatalf("newest recording should come first: %+v", list)
	}

	code, hdr, b := get(srv.URL+"/api/v1/recordings/"+itoa(list[1].ID)+"/audio", nil)
	if code != 200 || hdr.Get("Content-Type") != "audio/mp4" || !bytes.Equal(b, audio) {
		t.Fatalf("audio: %d %q %q", code, hdr.Get("Content-Type"), b)
	}
	code, _, b = get(srv.URL+"/api/v1/recordings/"+itoa(list[1].ID)+"/audio", map[string]string{"Range": "bytes=0-3"})
	if code != 206 || string(b) != "fake" {
		t.Fatalf("range: %d %q", code, b)
	}
	if code, _, _ = get(srv.URL+"/api/v1/recordings/999999/audio", nil); code != 404 {
		t.Fatalf("unknown recording: want 404, got %d", code)
	}
}
