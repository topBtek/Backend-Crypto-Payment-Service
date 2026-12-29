package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	AppEnv           string
	AppName          string
	HTTPAddr         string
	LogLevel         string
	ShutdownTimeout  time.Duration
	DevSimulator     bool
	DatabaseURL      string
	DBMaxConns       int32
	DBMinConns       int32
	RedisURL         string
	WalletMasterSeed string
	WebhookFallback  string
	AdminAPIKey      string
	RPCs             RPCConfig
	MonitorInterval  time.Duration
	ConfirmInterval  time.Duration
	ExpirerInterval  time.Duration
	WebhookInterval  time.Duration
	WebhookMaxTries  int
	InvoiceTTL       time.Duration
	ToleranceBPS     int64
	CORSOrigins      []string
	RateLimitRPS     int
}

type RPCConfig struct {
	Bitcoin  string
	BTCUser  string
	BTCPass  string
	Ethereum string
	BSC      string
	Polygon  string
	Tron     string
	TronKey  string
}

func Load() (*Config, error) {
	_ = godotenv.Load()

	cfg := &Config{
		AppEnv:           getenv("APP_ENV", "development"),
		AppName:          getenv("APP_NAME", "crypto-payment-service"),
		HTTPAddr:         getenv("HTTP_ADDR", ":8080"),
		LogLevel:         getenv("LOG_LEVEL", "info"),
		ShutdownTimeout:  duration("SHUTDOWN_TIMEOUT", 20*time.Second),
		DevSimulator:     boolenv("DEV_SIMULATOR", true),
		DatabaseURL:      os.Getenv("DATABASE_URL"),
		DBMaxConns:       int32(intenv("DB_MAX_CONNS", 20)),
		DBMinConns:       int32(intenv("DB_MIN_CONNS", 2)),
		RedisURL:         getenv("REDIS_URL", "redis://localhost:6379/0"),
		WalletMasterSeed: os.Getenv("WALLET_MASTER_SEED"),
		WebhookFallback:  os.Getenv("WEBHOOK_FALLBACK_SECRET"),
		AdminAPIKey:      os.Getenv("ADMIN_API_KEY"),
		RPCs: RPCConfig{
			Bitcoin:  os.Getenv("BTC_RPC_URL"),
			BTCUser:  os.Getenv("BTC_RPC_USER"),
			BTCPass:  os.Getenv("BTC_RPC_PASSWORD"),
			Ethereum: os.Getenv("ETH_RPC_URL"),
			BSC:      os.Getenv("BSC_RPC_URL"),
			Polygon:  os.Getenv("POLYGON_RPC_URL"),
			Tron:     os.Getenv("TRON_API_URL"),
			TronKey:  os.Getenv("TRON_API_KEY"),
		},
		MonitorInterval: duration("MONITOR_INTERVAL", 15*time.Second),
		ConfirmInterval: duration("CONFIRMATION_INTERVAL", 20*time.Second),
		ExpirerInterval: duration("EXPIRER_INTERVAL", 30*time.Second),
		WebhookInterval: duration("WEBHOOK_INTERVAL", 5*time.Second),
		WebhookMaxTries: intenv("WEBHOOK_MAX_ATTEMPTS", 8),
		InvoiceTTL:      duration("DEFAULT_INVOICE_TTL", 30*time.Minute),
		ToleranceBPS:    int64(intenv("AMOUNT_TOLERANCE_BPS", 100)),
		CORSOrigins:     split(getenv("CORS_ORIGINS", "*")),
		RateLimitRPS:    intenv("RATE_LIMIT_RPS", 30),
	}

	if cfg.DatabaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}
	if len(cfg.WalletMasterSeed) < 32 {
		return nil, fmt.Errorf("WALLET_MASTER_SEED must be at least 32 characters")
	}
	return cfg, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func intenv(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func boolenv(key string, fallback bool) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	if v == "" {
		return fallback
	}
	return v == "1" || v == "true" || v == "yes"
}

func duration(key string, fallback time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return fallback
	}
	return d
}

func split(v string) []string {
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
