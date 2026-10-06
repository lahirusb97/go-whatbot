package http

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

const cookieName = "session"

type claims struct {
	Email string `json:"email"`
	Role  string `json:"role"`
	jwt.RegisteredClaims
}

type ctxKey struct{}

// dummyHash is compared against when the email is unknown, to keep response time similar.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("dummy"), bcrypt.DefaultCost)

func mountAuth(d Deps) func(chi.Router) {
	return func(r chi.Router) {
		r.Post("/login", d.login)
		r.Post("/logout", d.logout)
		r.With(d.requireAuth).Get("/me", func(w http.ResponseWriter, r *http.Request) {
			c := r.Context().Value(ctxKey{}).(*claims)
			writeJSON(w, http.StatusOK, map[string]string{"email": c.Email, "role": c.Role})
		})
	}
}

func (d Deps) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	u, err := d.Store.UserByEmail(in.Email)
	// Compare even when the user is missing so timing doesn't reveal which emails exist.
	hash := []byte(u.PasswordHash)
	if err != nil {
		hash = dummyHash
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(in.Password)) != nil || err != nil {
		writeError(w, http.StatusUnauthorized, "invalid email or password")
		return
	}

	exp := time.Now().Add(7 * 24 * time.Hour)
	tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims{
		Email: u.Email, Role: u.Role,
		RegisteredClaims: jwt.RegisteredClaims{Subject: u.Email, ExpiresAt: jwt.NewNumericDate(exp)},
	}).SignedString([]byte(d.Cfg.JWTSecret))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not sign session")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: tok, Path: "/", Expires: exp,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: isHTTPS(r),
	})
	writeJSON(w, http.StatusOK, map[string]string{"email": u.Email, "role": u.Role})
}

func (d Deps) logout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: isHTTPS(r),
	})
	w.WriteHeader(http.StatusNoContent)
}

func (d Deps) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ck, err := r.Cookie(cookieName)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "not signed in")
			return
		}
		c := &claims{}
		tok, err := jwt.ParseWithClaims(ck.Value, c, func(*jwt.Token) (any, error) {
			return []byte(d.Cfg.JWTSecret), nil
		}, jwt.WithValidMethods([]string{"HS256"}))
		if err != nil || !tok.Valid {
			writeError(w, http.StatusUnauthorized, "session expired")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, c)))
	})
}

func isHTTPS(r *http.Request) bool {
	return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
}
