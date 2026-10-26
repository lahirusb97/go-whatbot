package http

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"whatsapp-api/internal/config"
	"whatsapp-api/internal/hub"
	"whatsapp-api/internal/media"
	"whatsapp-api/internal/wa"

	"whatsapp-api/internal/store"
)

// mediaServer is a signed-in-capable server wired to a fake Meta that serves MEDIA1 (voice) and PIC1 (photo)
// until metaUp is set to false, plus a media directory on disk.
func mediaServer(t *testing.T) (srv *httptest.Server, st *store.Store, dir string, metaUp *bool, cookie *http.Cookie) {
	t.Helper()
	up := true
	var metaSrv *httptest.Server
	metaSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !up || r.Header.Get("Authorization") != "Bearer tok" {
			http.Error(w, "gone", http.StatusNotFound)
			return
		}
		switch r.URL.Path {
		case "/v25.0/MEDIA1":
			fmt.Fprintf(w, `{"url":%q,"mime_type":"audio/ogg; codecs=opus"}`, metaSrv.URL+"/download/MEDIA1")
		case "/download/MEDIA1":
			io.WriteString(w, "0123456789")
		case "/v25.0/PIC1":
			fmt.Fprintf(w, `{"url":%q,"mime_type":"image/jpeg"}`, metaSrv.URL+"/download/PIC1")
		case "/download/PIC1":
			io.WriteString(w, "jpegbytes")
		case "/v25.0/EVIL1":
			fmt.Fprintf(w, `{"url":%q,"mime_type":"image/svg+xml"}`, metaSrv.URL+"/download/EVIL1")
		case "/download/EVIL1":
			io.WriteString(w, "<svg onload=alert(1)>")
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(metaSrv.Close)

	st = testStore(t)
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.MinCost)
	if err := st.UpsertUser("a@b.c", string(hash), "admin"); err != nil {
		t.Fatal(err)
	}
	dir = t.TempDir() + "/media"
	files, err := media.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	d := Deps{
		Cfg: config.Config{JWTSecret: "j", WAAppSecret: secret, WAPhoneNumberID: "111"},
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Store: st, Hub: hub.New(), Media: files,
		WA: &wa.Client{BaseURL: metaSrv.URL, Version: "v25.0", PhoneNumberID: "111", Token: "tok"},
	}
	srv = httptest.NewServer(NewRouter(d))
	t.Cleanup(srv.Close)
	res, _ := http.Post(srv.URL+"/api/v1/auth/login", "application/json", strings.NewReader(`{"email":"a@b.c","password":"pw"}`))
	return srv, st, dir, &up, res.Cookies()[0]
}

func getMedia(t *testing.T, srv *httptest.Server, cookie *http.Cookie, id int64, rng string) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", fmt.Sprintf("%s/api/v1/messages/%d/media", srv.URL, id), nil)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	if rng != "" {
		req.Header.Set("Range", rng)
	}
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(r.Body)
	r.Body.Close()
	return r, string(b)
}

// An incoming voice note is saved to disk at once, and still plays after Meta has deleted it.
func TestVoiceNoteIsSavedAndServed(t *testing.T) {
	srv, st, dir, metaUp, cookie := mediaServer(t)
	body := []byte(fmt.Sprintf(`{"object":"whatsapp_business_account","entry":[{"changes":[{"field":"messages","value":{
 "metadata":{"phone_number_id":"111"},"contacts":[{"wa_id":"94770000001","profile":{"name":"N"}}],
 "messages":[{"from":"94770000001","id":"wamid.V1","timestamp":"%d","type":"audio","audio":{"id":"MEDIA1","mime_type":"audio/ogg; codecs=opus"}}]}}]}]}`, time.Now().Unix()))
	if c := post(t, srv.URL+"/webhook", body, sign(body)); c != 200 {
		t.Fatalf("webhook: %d", c)
	}
	var id int64
	var path string
	if !waitFor(func() bool {
		return st.DB.QueryRow(`SELECT id, COALESCE(media_path, '') FROM messages WHERE wamid = 'wamid.V1'`).Scan(&id, &path) == nil && path != ""
	}) {
		t.Fatalf("voice note was not saved (path %q)", path)
	}
	if b, err := os.ReadFile(dir + "/" + path); err != nil || string(b) != "0123456789" {
		t.Fatalf("file on disk: %q %v", b, err)
	}

	*metaUp = false // Meta no longer has it
	r, b := getMedia(t, srv, cookie, id, "")
	if r.StatusCode != 200 || b != "0123456789" || !strings.HasPrefix(r.Header.Get("Content-Type"), "audio/ogg") {
		t.Errorf("from disk: %d %q %q", r.StatusCode, b, r.Header.Get("Content-Type"))
	}
	if r, b = getMedia(t, srv, cookie, id, "bytes=2-4"); r.StatusCode != 206 || b != "234" {
		t.Errorf("range: %d %q", r.StatusCode, b)
	}
	if r, _ = getMedia(t, srv, nil, id, ""); r.StatusCode != 401 {
		t.Errorf("not signed in: %d, want 401", r.StatusCode)
	}
}

// Media that arrived before disk storage existed is fetched from Meta on first play, then kept.
func TestOldPhotoIsFetchedOnceThenKept(t *testing.T) {
	srv, st, dir, metaUp, cookie := mediaServer(t)
	img, _, err := st.IngestInbound(store.InboundMessage{WAID: "94770000001", WAMID: "wamid.P1", Type: "image", Body: store.Body{MediaID: "PIC1"}})
	if err != nil {
		t.Fatal(err)
	}
	if r, b := getMedia(t, srv, cookie, img.ID, ""); r.StatusCode != 200 || b != "jpegbytes" || r.Header.Get("Content-Type") != "image/jpeg" {
		t.Fatalf("first play: %d %q %q", r.StatusCode, b, r.Header.Get("Content-Type"))
	}
	if _, err := os.Stat(dir + fmt.Sprintf("/%d.jpg", img.ID)); err != nil {
		t.Errorf("not kept on disk: %v", err)
	}
	*metaUp = false
	if r, b := getMedia(t, srv, cookie, img.ID, ""); r.StatusCode != 200 || b != "jpegbytes" {
		t.Errorf("second play without Meta: %d %q", r.StatusCode, b)
	}
}

func TestMediaRefusesUnsafeAndNonMedia(t *testing.T) {
	srv, st, dir, _, cookie := mediaServer(t)
	evil, _, _ := st.IngestInbound(store.InboundMessage{WAID: "94770000001", WAMID: "wamid.E1", Type: "image", Body: store.Body{MediaID: "EVIL1"}})
	text, _, _ := st.IngestInbound(store.InboundMessage{WAID: "94770000001", WAMID: "wamid.T1", Type: "text", Body: store.Body{Text: "hi"}})
	if r, _ := getMedia(t, srv, cookie, evil.ID, ""); r.StatusCode != 502 {
		t.Errorf("svg image: %d, want 502 (refused)", r.StatusCode)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("an unsafe file was stored: %v", entries)
	}
	if r, _ := getMedia(t, srv, cookie, text.ID, ""); r.StatusCode != 404 {
		t.Errorf("text message: %d, want 404", r.StatusCode)
	}
	if r, _ := getMedia(t, srv, cookie, 9999, ""); r.StatusCode != 404 {
		t.Errorf("unknown message: %d, want 404", r.StatusCode)
	}
}
