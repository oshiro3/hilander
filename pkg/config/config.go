package config

import (
	"os"
	"strconv"
)

// Config holds the application configuration
type Config struct {
	Host      string
	Port      int
	Shell     string
	StaticDir string
}

// Load creates a new Config with values from environment variables or defaults
func Load() *Config {
	return &Config{
		Host:      getEnv("HOST", "localhost"),
		Port:      getEnvAsInt("PORT", 8080),
		Shell:     getShell(),
		StaticDir: getEnv("STATIC_DIR", "web/static"),
	}
}

// getEnv retrieves an environment variable or returns a default value
func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// getEnvAsInt retrieves an environment variable as an integer or returns a default value
func getEnvAsInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if intValue, err := strconv.Atoi(value); err == nil {
			return intValue
		}
	}
	return defaultValue
}

// getShell returns the user's default shell from SHELL environment variable
// Falls back to /bin/sh if SHELL is not set
func getShell() string {
	shell := os.Getenv("SHELL")
	if shell == "" {
		return "/bin/sh"
	}
	return shell
}
