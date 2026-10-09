package http

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"whatsapp-api/internal/store"
)

// testStore opens a Postgres store in its own throwaway schema, so tests never touch real data
// and can run in parallel. It needs TEST_DATABASE_URL (any empty, disposable database).
func testStore(t *testing.T) *store.Store {
	t.Helper()
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		t.Skip("set TEST_DATABASE_URL (e.g. postgres://postgres:pw@localhost:55432/test?sslmode=disable) to run DB tests")
	}
	schema := fmt.Sprintf("t_%d", time.Now().UnixNano())

	admin, err := sql.Open("pgx", base)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		admin.Exec("DROP SCHEMA " + schema + " CASCADE")
		admin.Close()
	})

	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()

	st, err := store.Open(u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}
