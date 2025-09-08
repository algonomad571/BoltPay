package config

import (
	"os"
	"strconv"
)

type Config struct {
	Port            string
	DBPath          string
	Workers         int
	MaxRequestSize  int64
	RateLimitRPS    int
	EventQueueSize  int
	RetryAttempts   int
	RetryBackoffMS  int
}

func Load() *Config {
	cfg := &Config{
		Port:            getEnv("PORT", "8080"),
		DBPath:          getEnv("DB_PATH", "payment-gateway.db"),
		Workers:         getEnvInt("WORKERS", 100),
		MaxRequestSize:  getEnvInt64("MAX_REQUEST_SIZE", 1024*1024), // 1MB
		RateLimitRPS:    getEnvInt("RATE_LIMIT_RPS", 1000),
		EventQueueSize:  getEnvInt("EVENT_QUEUE_SIZE", 10000),
		RetryAttempts:   getEnvInt("RETRY_ATTEMPTS", 3),
		RetryBackoffMS:  getEnvInt("RETRY_BACKOFF_MS", 100),
	}
	return cfg
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if i, err := strconv.Atoi(value); err == nil {
			return i
		}
	}
	return defaultValue
}

func getEnvInt64(key string, defaultValue int64) int64 {
	if value := os.Getenv(key); value != "" {
		if i, err := strconv.ParseInt(value, 10, 64); err == nil {
			return i
		}
	}
	return defaultValue
}