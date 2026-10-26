package config

import (
	"os"
	"strconv"
)

type Config struct {
	Port            string
	DatabaseURL     string
	JWTSecret       string
	WAPhoneNumberID string
	WAAccessToken   string
	WAAppSecret     string
	WAVerifyToken   string
	WAAPIVersion    string
	KnowledgeDir    string
	OpenAIKey       string
	OpenAIModel     string
	OpenAIModelSI   string
	AIMode          string
	AdminEmail      string
	AdminPassword   string
	// Customer memory: summarise a chat after this many idle minutes (0 turns memory off);
	// delete raw webhook payloads older than this many days (0 keeps them forever).
	// MediaDir holds saved customer images and voice notes. Under systemd it is the unit's state
	// directory, which stays writable although the rest of the disk is read-only to the service.
	MediaDir             string
	MemoryIdleMinutes    int
	WebhookRetentionDays int
	// Trial registration from the chat: each product app's provisioning endpoint and its key.
	// A product with no key keeps sending its registration link instead.
	OpticalProvisionURL string
	OpticalProvisionKey string
	ClinicProvisionURL  string
	ClinicProvisionKey  string
}

func Load() Config {
	return Config{
		Port:            get("PORT", "8090"),
		DatabaseURL:     get("DATABASE_URL", ""),
		JWTSecret:       get("JWT_SECRET", "change-me"),
		WAPhoneNumberID: get("WA_PHONE_NUMBER_ID", ""),
		WAAccessToken:   get("WA_ACCESS_TOKEN", ""),
		WAAppSecret:     get("WA_APP_SECRET", ""),
		WAVerifyToken:   get("WA_VERIFY_TOKEN", ""),
		WAAPIVersion:    get("WA_API_VERSION", "v25.0"),
		KnowledgeDir:    get("KNOWLEDGE_DIR", "knowledge"),
		OpenAIKey:       get("OPENAI_API_KEY", ""),
		OpenAIModel:     get("OPENAI_MODEL", "gpt-4o-mini"),
		OpenAIModelSI:   get("OPENAI_MODEL_SI", ""),
		AIMode:          get("AI_MODE", "suggest"),
		AdminEmail:      get("ADMIN_EMAIL", ""),
		AdminPassword:   get("ADMIN_PASSWORD", ""),

		MediaDir:             mediaDir(),
		MemoryIdleMinutes:    getInt("MEMORY_IDLE_MINUTES", 120),
		WebhookRetentionDays: getInt("WEBHOOK_RETENTION_DAYS", 60),

		OpticalProvisionURL: get("OPTICAL_PROVISION_URL", "https://app.eyevixa.com/api/provision"),
		OpticalProvisionKey: get("OPTICAL_PROVISION_KEY", ""),
		ClinicProvisionURL:  get("CLINIC_PROVISION_URL", "https://myclinic.eyevixa.com/api/provision"),
		ClinicProvisionKey:  get("CLINIC_PROVISION_KEY", ""),
	}
}

func get(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getInt(key string, def int) int {
	if v, err := strconv.Atoi(os.Getenv(key)); err == nil && v >= 0 {
		return v
	}
	return def
}

func mediaDir() string {
	if v := os.Getenv("MEDIA_DIR"); v != "" {
		return v
	}
	if st := os.Getenv("STATE_DIRECTORY"); st != "" { // set by systemd (StateDirectory=)
		return st + "/media"
	}
	return "data/media"
}
