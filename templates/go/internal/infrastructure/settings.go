// Package infrastructure holds Settings: loaded once by cmd/app/main.go, read only here (this
// file), by providers, and by the composition root (CA-08). No other ring imports this package —
// the layers contract enforces it.
package infrastructure

import (
	"os"
	"strconv"
)

// Settings is the one place environment variables are read into typed values.
type Settings struct {
	Port     int
	LogLevel string

	StoreCapacity         int
	GreetingMaxNameLength int
	NotificationsEnabled  bool
	NotifierURL           string
}

// NewSettingsFromEnv reads every APP_* variable once. Called only from cmd/app/main.go.
//
// CA-06: the env-parsing helpers below are METHODS on envReader, not package-level functions —
// a package-level `func envInt(...)` outside internal/utils would itself be a CA-06 violation.
func NewSettingsFromEnv() Settings {
	var e envReader
	return Settings{
		Port:                  e.int("APP_PORT", 8000),
		LogLevel:              e.str("APP_LOG_LEVEL", "info"),
		StoreCapacity:         e.int("APP_STORE_CAPACITY", 1000),
		GreetingMaxNameLength: e.int("APP_GREETING_MAX_NAME_LENGTH", 80),
		NotificationsEnabled:  e.enabled("APP_NOTIFICATIONS_ENABLED"),
		NotifierURL:           e.str("APP_NOTIFIER_URL", "http://localhost:9999"),
	}
}

// envReader is a zero-size receiver for the three env-parsing methods NewSettingsFromEnv uses —
// declarative under CA-05 (nothing to inject into a thing with no collaborators).
type envReader struct{}

func (envReader) str(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return fallback
}

func (envReader) int(key string, fallback int) int {
	if v, ok := os.LookupEnv(key); ok {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}

// enabled reads a switch: off unless the variable is set and parses as true.
func (envReader) enabled(key string) bool {
	if v, ok := os.LookupEnv(key); ok {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return false
}
