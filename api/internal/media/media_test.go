package media

import (
	"io"
	"testing"
)

func TestResolve(t *testing.T) {
	for _, c := range []struct {
		typ, mime, ext string
		ok             bool
	}{
		{"audio", "audio/ogg; codecs=opus", ".ogg", true},
		{"audio", "AUDIO/MPEG", ".mp3", true},
		{"image", "image/jpeg", ".jpg", true},
		{"image", "image/svg+xml", "", false},
		{"image", "text/html", "", false},
		{"audio", "image/png", "", false}, // type and mime must agree
	} {
		ext, _, ok := Resolve(c.typ, c.mime)
		if ok != c.ok || ext != c.ext {
			t.Errorf("Resolve(%q, %q) = %q, %v", c.typ, c.mime, ext, ok)
		}
	}
}

func TestSaveOpenAndPathSafety(t *testing.T) {
	s, err := New(t.TempDir() + "/nested/media")
	if err != nil {
		t.Fatal(err)
	}
	name, err := s.Save(42, ".ogg", []byte("voice"))
	if err != nil || name != "42.ogg" {
		t.Fatalf("save = %q, %v", name, err)
	}
	f, err := s.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(f)
	f.Close()
	if string(b) != "voice" {
		t.Errorf("content = %q", b)
	}
	if ContentTypeFor(name) != "audio/ogg; codecs=opus" {
		t.Errorf("content type = %q", ContentTypeFor(name))
	}
	for _, bad := range []string{"../x", "a/b", "", ".part-1", "/etc/passwd"} {
		if _, err := s.Open(bad); err == nil {
			t.Errorf("Open(%q) should fail", bad)
		}
	}
	if _, err := s.Open("7.ogg"); !IsNotExist(err) {
		t.Errorf("missing file: %v", err)
	}
}
