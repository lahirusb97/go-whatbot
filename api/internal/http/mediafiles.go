package http

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"whatsapp-api/internal/media"
	"whatsapp-api/internal/store"
)

// saveMedia downloads a customer's image or voice note from Meta and keeps it on disk, because Meta
// deletes media after about 30 days. A failure only means the file is fetched from Meta when someone plays it.
func (d Deps) saveMedia(msgID int64, msgType, mediaID, mime string) {
	if d.Media == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if _, err := d.fetchAndKeep(ctx, msgID, msgType, mediaID, mime); err != nil {
		d.Log.Warn("media: save", "message", msgID, "err", err)
	}
}

// fetchAndKeep downloads the media and stores it (when a media store is set). It returns the bytes and content type.
func (d Deps) fetchAndKeep(ctx context.Context, msgID int64, msgType, mediaID, mime string) (mediaFile, error) {
	data, metaMime, err := d.WA.Media(ctx, mediaID)
	if err != nil {
		return mediaFile{}, err
	}
	if metaMime != "" {
		mime = metaMime
	}
	ext, contentType, ok := media.Resolve(msgType, mime)
	if !ok {
		return mediaFile{}, errors.New("media type not supported: " + mime)
	}
	if d.Media != nil {
		name, err := d.Media.Save(msgID, ext, data)
		if err == nil {
			err = d.Store.SetMediaPath(msgID, name)
		}
		if err != nil {
			d.Log.Warn("media: keep on disk", "message", msgID, "err", err) // still served from memory below
		}
	}
	return mediaFile{data: data, contentType: contentType}, nil
}

type mediaFile struct {
	data        []byte
	contentType string
}

// messageMedia serves a customer's image or voice note to signed-in staff. It uses the copy on disk
// when there is one; otherwise it fetches from Meta (and keeps the result), so media from before
// disk storage was turned on still opens until Meta drops it.
// ServeContent answers Range requests, which browsers need to seek within audio.
func (d Deps) messageMedia(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad id")
		return
	}
	m, err := d.Store.GetMessage(id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "message not found")
		return
	} else if err != nil {
		d.serverError(w, err)
		return
	}
	var body store.Body
	_ = json.Unmarshal(m.Body, &body)
	if !media.Kind(m.Type) || body.MediaID == "" {
		writeError(w, http.StatusNotFound, "no image or audio on this message")
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=3600")

	if d.Media != nil {
		if name, _ := d.Store.MediaPath(id); name != "" {
			f, err := d.Media.Open(name)
			if err == nil {
				defer f.Close()
				if ct := media.ContentTypeFor(name); ct != "" {
					w.Header().Set("Content-Type", ct)
					http.ServeContent(w, r, name, time.Unix(m.CreatedAt, 0), f)
					return
				}
			} else if !media.IsNotExist(err) {
				d.Log.Warn("media: open", "message", id, "err", err)
			}
		}
	}

	file, err := d.fetchAndKeep(r.Context(), id, m.Type, body.MediaID, body.Mime)
	if err != nil {
		d.Log.Warn("media: download", "message", id, "err", err)
		writeError(w, http.StatusBadGateway, "media is no longer available")
		return
	}
	w.Header().Set("Content-Type", file.contentType)
	http.ServeContent(w, r, "", time.Unix(m.CreatedAt, 0), bytes.NewReader(file.data))
}
