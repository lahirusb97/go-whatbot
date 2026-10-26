// Package media keeps customers' images and voice notes on local disk, since Meta deletes
// them after about 30 days. Files are named after the message id, never after anything a customer sends.
package media

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// types maps a message type and mime type to a file extension and the content type served.
// Only these are stored or served: nothing that a browser could run as a page (no SVG, no HTML).
var served = map[string]struct{ ext, contentType string }{
	"audio/ogg":  {".ogg", "audio/ogg; codecs=opus"},
	"audio/mpeg": {".mp3", "audio/mpeg"},
	"audio/mp4":  {".m4a", "audio/mp4"},
	"audio/aac":  {".aac", "audio/aac"},
	"audio/amr":  {".amr", "audio/amr"},
	"image/jpeg": {".jpg", "image/jpeg"},
	"image/png":  {".png", "image/png"},
	"image/webp": {".webp", "image/webp"},
}

// Kind returns the message types whose media is stored and played in the inbox.
func Kind(msgType string) bool { return msgType == "audio" || msgType == "image" }

// Resolve checks a mime type (parameters such as "; codecs=opus" are ignored) and returns the file
// extension and the content type to serve it with. ok is false for anything not allowed.
func Resolve(msgType, mime string) (ext, contentType string, ok bool) {
	base := strings.ToLower(strings.TrimSpace(strings.SplitN(mime, ";", 2)[0]))
	s, found := served[base]
	if !found || !strings.HasPrefix(base, msgType+"/") {
		return "", "", false
	}
	return s.ext, s.contentType, true
}

// ContentTypeFor returns the content type to serve a stored file with, from its extension.
func ContentTypeFor(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	for _, s := range served {
		if s.ext == ext {
			return s.contentType
		}
	}
	return ""
}

// Store is a directory of media files.
type Store struct{ Dir string }

// New creates the directory if needed.
func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, err
	}
	return &Store{Dir: dir}, nil
}

// Save writes the file for a message and returns its name. The write is atomic: a half-written
// file is never visible under the final name.
func (s *Store) Save(msgID int64, ext string, data []byte) (string, error) {
	name := strconv.FormatInt(msgID, 10) + ext
	tmp, err := os.CreateTemp(s.Dir, ".part-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Chmod(tmp.Name(), 0o640); err != nil {
		return "", err
	}
	if err := os.Rename(tmp.Name(), filepath.Join(s.Dir, name)); err != nil {
		return "", err
	}
	return name, nil
}

// Open opens a stored file by the name Save returned. Names with a path in them are refused.
func (s *Store) Open(name string) (*os.File, error) {
	if name == "" || name != filepath.Base(name) || strings.HasPrefix(name, ".") {
		return nil, fmt.Errorf("media: bad file name %q", name)
	}
	return os.Open(filepath.Join(s.Dir, name))
}

// IsNotExist reports whether err means the file is missing.
func IsNotExist(err error) bool { return errors.Is(err, os.ErrNotExist) }
