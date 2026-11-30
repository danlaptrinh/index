package config

import (
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	Host            string
	Port            string
	AppEnv          string
	DatabaseURL     string
	JWTSecret       string
	CORSOrigin      string
	StaticDir       string
	BaseURL         string
	APIToken        string
	MerchantID      string
	MarkupPercent   float64
	OrderMode       string
	WalletMode      string
	StaticOrderPath string
	RotateOrderPath string
	BankCode        string
	BankName        string
	BankAccountNo   string
	BankAccountName string

	OneIndexerBaseURL  string
	OneIndexerEmail    string
	OneIndexerPassword string
	OneIndexerAPIKey   string

	InstantIndexerBaseURL string
	InstantIndexerAPIKey  string
}

func Load() *Config {
	for _, envFile := range []string{".env", "../.env", "../../.env"} {
		_ = godotenv.Load(envFile)
	}

	markup := 0.0
	if raw := strings.TrimSpace(os.Getenv("HOMEPROXY_MARKUP_PERCENT")); raw != "" {
		if parsed, err := strconv.ParseFloat(raw, 64); err == nil && parsed >= 0 {
			markup = parsed
		}
	}

	orderMode := strings.ToLower(strings.TrimSpace(getEnv("HOMEPROXY_ORDER_MODE", "sandbox")))
	if orderMode != "live" {
		orderMode = "sandbox"
	}

	walletMode := strings.ToLower(strings.TrimSpace(getEnv("WALLET_MODE", "homeproxy")))
	if walletMode != "local" {
		walletMode = "homeproxy"
	}

	return &Config{
		Host:            getEnv("HOST", "127.0.0.1"),
		Port:            getEnv("PORT", "8095"),
		AppEnv:          strings.ToLower(getEnv("APP_ENV", "development")),
		DatabaseURL:     getEnv("DATABASE_URL", "postgres://proxy_app@127.0.0.1:5433/proxy_reseller?sslmode=disable"),
		JWTSecret:       getEnv("JWT_SECRET", "dev-change-this-secret-key-at-least-32-chars"),
		CORSOrigin:      getEnv("CORS_ORIGIN", "http://localhost:5174"),
		StaticDir:       getEnv("STATIC_DIR", "../frontend/dist"),
		BaseURL:         strings.TrimRight(getEnv("HOMEPROXY_BASE_URL", "https://app.homeproxy.vn"), "/"),
		APIToken:        strings.TrimSpace(os.Getenv("HOMEPROXY_API_TOKEN")),
		MerchantID:      strings.TrimSpace(os.Getenv("HOMEPROXY_MERCHANT_ID")),
		MarkupPercent:   markup,
		OrderMode:       orderMode,
		WalletMode:      walletMode,
		StaticOrderPath: strings.TrimSpace(os.Getenv("HOMEPROXY_STATIC_ORDER_PATH")),
		RotateOrderPath: strings.TrimSpace(os.Getenv("HOMEPROXY_ROTATE_ORDER_PATH")),
		BankCode:        getEnv("BANK_CODE", "MB"),
		BankName:        getEnv("BANK_NAME", "MB Bank"),
		BankAccountNo:   getEnv("BANK_ACCOUNT_NO", "0123456789"),
		BankAccountName: getEnv("BANK_ACCOUNT_NAME", "DAI LY HOMEPROXY"),

		OneIndexerBaseURL:  strings.TrimRight(getEnv("ONEINDEXER_BASE_URL", "https://m.1indexer.com"), "/"),
		OneIndexerEmail:    strings.TrimSpace(os.Getenv("ONEINDEXER_EMAIL")),
		OneIndexerPassword: os.Getenv("ONEINDEXER_PASSWORD"),
		OneIndexerAPIKey:   strings.TrimSpace(os.Getenv("ONEINDEXER_API_KEY")),

		InstantIndexerBaseURL: strings.TrimRight(getEnv("INSTANTINDEXER_BASE_URL", "https://instantindexer.org"), "/"),
		InstantIndexerAPIKey:  strings.TrimSpace(os.Getenv("INSTANTINDEXER_API_KEY")),
	}
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
