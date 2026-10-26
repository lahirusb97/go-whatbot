package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/crypto/bcrypt"

	"whatsapp-api/internal/ai"
	"whatsapp-api/internal/config"
	apphttp "whatsapp-api/internal/http"
	"whatsapp-api/internal/hub"
	"whatsapp-api/internal/media"
	"whatsapp-api/internal/provision"
	"whatsapp-api/internal/store"
	"whatsapp-api/internal/wa"
	"whatsapp-api/internal/worker"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	config.LoadDotEnv(".env", "../.env")
	cfg := config.Load()

	if cfg.JWTSecret == "change-me" {
		log.Warn("JWT_SECRET is the default value; set a real one")
	}
	if cfg.AIMode == "auto" && cfg.OpenAIKey == "" {
		log.Warn("AI_MODE=auto but OPENAI_API_KEY is empty: auto-reply is off")
	}
	if cfg.WAAppSecret == "" {
		log.Warn("WA_APP_SECRET is empty: every webhook POST will be rejected")
	}

	if cfg.DatabaseURL == "" {
		log.Error("DATABASE_URL is not set, e.g. postgres://user:password@localhost:5432/whatsapp?sslmode=disable")
		os.Exit(1)
	}
	st, err := store.Open(cfg.DatabaseURL)
	if err != nil {
		log.Error("open store", "err", err)
		os.Exit(1)
	}
	defer st.Close()

	if cfg.AdminEmail != "" && cfg.AdminPassword != "" {
		hash, err := bcrypt.GenerateFromPassword([]byte(cfg.AdminPassword), bcrypt.DefaultCost)
		if err == nil {
			err = st.UpsertUser(cfg.AdminEmail, string(hash), "admin")
		}
		if err != nil {
			log.Error("seed admin", "err", err)
			os.Exit(1)
		}
	} else {
		log.Warn("ADMIN_EMAIL / ADMIN_PASSWORD not set: no one can sign in unless a user already exists")
	}

	files, err := media.New(cfg.MediaDir)
	if err != nil {
		log.Error("media dir: images and voice notes will be fetched from Meta each time", "dir", cfg.MediaDir, "err", err)
		files = nil
	}

	prov := &provision.Client{
		Optical: provision.Target{URL: cfg.OpticalProvisionURL, Key: cfg.OpticalProvisionKey},
		Clinic:  provision.Target{URL: cfg.ClinicProvisionURL, Key: cfg.ClinicProvisionKey},
	}
	deps := apphttp.Deps{
		Cfg: cfg, Log: log, Store: st, Hub: hub.New(),
		AI: &ai.Client{APIKey: cfg.OpenAIKey, Model: cfg.OpenAIModel, ModelSI: cfg.OpenAIModelSI, KnowledgeDir: cfg.KnowledgeDir,
			CanRegister: prov.Enabled},
		WA:        &wa.Client{Version: cfg.WAAPIVersion, PhoneNumberID: cfg.WAPhoneNumberID, Token: cfg.WAAccessToken},
		Provision: prov, Media: files,
	}

	workerCtx, stopWorker := context.WithCancel(context.Background())
	defer stopWorker()
	if cfg.MemoryIdleMinutes > 0 || cfg.WebhookRetentionDays > 0 {
		mem := &worker.Memory{
			Store: st, Log: log, AI: deps.AI,
			IdleFor:          time.Duration(cfg.MemoryIdleMinutes) * time.Minute,
			WebhookRetention: time.Duration(cfg.WebhookRetentionDays) * 24 * time.Hour,
		}
		if cfg.MemoryIdleMinutes == 0 {
			mem.AI = nil // memory off: only the cleanup runs
		}
		go mem.Run(workerCtx)
	}

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           apphttp.NewRouter(deps),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Info("listening", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("server", "err", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}
