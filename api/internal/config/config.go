package config

import "os"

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
	}
}

func get(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
