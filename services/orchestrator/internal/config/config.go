package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	HTTPAddr          string
	DatabaseURL       string
	ProxySharedSecret string
	NodeSharedSecret  string
	DefaultTemplate   string
	IdleTimeout       time.Duration
	DataDir           string
	PublicBaseURL     string
}

func Load() (Config, error) {
	idleMinutes := readInt("DCS_MIN_IDLE_MINUTES", 5)
	cfg := Config{
		HTTPAddr:          readString("DCS_HTTP_ADDR", ":8080"),
		DatabaseURL:       readString("DCS_DATABASE_URL", "postgres://postgres:postgres@localhost:5432/dcs?sslmode=disable"),
		ProxySharedSecret: readString("DCS_PROXY_SHARED_SECRET", "change-me"),
		NodeSharedSecret:  readString("DCS_NODE_SHARED_SECRET", "change-me"),
		DefaultTemplate:   readString("DCS_DEFAULT_PLOT_TEMPLATE", "default"),
		IdleTimeout:       time.Duration(idleMinutes) * time.Minute,
		DataDir:           readString("DCS_DATA_DIR", "./storage"),
		PublicBaseURL:     readString("DCS_PUBLIC_BASE_URL", "http://localhost:8080"),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DCS_DATABASE_URL is required")
	}
	return cfg, nil
}

func readString(key string, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}

func readInt(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}
