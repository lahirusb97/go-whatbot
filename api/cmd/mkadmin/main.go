// Command mkadmin creates (or resets the password of) a dashboard admin user.
//
//	go run ./cmd/mkadmin [email] [password]
//
// Defaults to admin@gmail.com / admin123. Reads DATABASE_URL from .env.
package main

import (
	"fmt"
	"os"

	"golang.org/x/crypto/bcrypt"

	"whatsapp-api/internal/config"
	"whatsapp-api/internal/store"
)

func main() {
	email, password := "admin@gmail.com", "admin123"
	if len(os.Args) > 1 {
		email = os.Args[1]
	}
	if len(os.Args) > 2 {
		password = os.Args[2]
	}

	config.LoadDotEnv(".env", "../.env")
	cfg := config.Load()
	if cfg.DatabaseURL == "" {
		fmt.Fprintln(os.Stderr, "DATABASE_URL is not set in .env")
		os.Exit(1)
	}
	st, err := store.Open(cfg.DatabaseURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer st.Close()

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err == nil {
		err = st.UpsertUser(email, string(hash), "admin")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("admin ready: %s / %s\n", email, password)
}
