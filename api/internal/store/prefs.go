package store

import (
	"database/sql"
	"errors"
	"time"
)

// Language returns the conversation's chosen reply language ("en", "si" or "")
// and when we asked the customer to choose (0 = never asked).
func (s *Store) Language(convID int64) (lang string, askedAt int64, err error) {
	err = s.DB.QueryRow(
		`SELECT language, lang_asked_at FROM conversation_prefs WHERE conversation_id = $1`, convID,
	).Scan(&lang, &askedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, nil
	}
	return lang, askedAt, err
}

func (s *Store) SetLanguage(convID int64, lang string) error {
	_, err := s.DB.Exec(
		`INSERT INTO conversation_prefs (conversation_id, language) VALUES ($1, $2)
		 ON CONFLICT(conversation_id) DO UPDATE SET language = excluded.language`, convID, lang)
	return err
}

func (s *Store) MarkLanguageAsked(convID int64) error {
	_, err := s.DB.Exec(
		`INSERT INTO conversation_prefs (conversation_id, lang_asked_at) VALUES ($1, $2)
		 ON CONFLICT(conversation_id) DO UPDATE SET lang_asked_at = excluded.lang_asked_at`, convID, time.Now().Unix())
	return err
}

// Product is the software the customer asked about ("optical", "channeling", "clinic"), or "".
func (s *Store) Product(convID int64) (string, error) {
	var p string
	err := s.DB.QueryRow(`SELECT product FROM conversation_prefs WHERE conversation_id = $1`, convID).Scan(&p)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return p, err
}

func (s *Store) SetProduct(convID int64, product string) error {
	_, err := s.DB.Exec(
		`INSERT INTO conversation_prefs (conversation_id, product) VALUES ($1, $2)
		 ON CONFLICT(conversation_id) DO UPDATE SET product = excluded.product`, convID, product)
	return err
}
