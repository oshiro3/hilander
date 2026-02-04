package config

import (
	"os"
	"testing"
)

func TestLoad_Defaults(t *testing.T) {
	// Clear environment variables
	os.Unsetenv("HOST")
	os.Unsetenv("PORT")
	os.Unsetenv("STATIC_DIR")

	cfg := Load()

	if cfg.Host != "localhost" {
		t.Errorf("Expected Host to be 'localhost', got '%s'", cfg.Host)
	}

	if cfg.Port != 8080 {
		t.Errorf("Expected Port to be 8080, got %d", cfg.Port)
	}

	if cfg.StaticDir != "web/static" {
		t.Errorf("Expected StaticDir to be 'web/static', got '%s'", cfg.StaticDir)
	}

	// Shell should be from $SHELL or /bin/sh
	if cfg.Shell == "" {
		t.Error("Expected Shell to be set")
	}
}

func TestLoad_FromEnvironment(t *testing.T) {
	// Set environment variables
	os.Setenv("HOST", "0.0.0.0")
	os.Setenv("PORT", "3000")
	os.Setenv("STATIC_DIR", "custom/static")
	defer func() {
		os.Unsetenv("HOST")
		os.Unsetenv("PORT")
		os.Unsetenv("STATIC_DIR")
	}()

	cfg := Load()

	if cfg.Host != "0.0.0.0" {
		t.Errorf("Expected Host to be '0.0.0.0', got '%s'", cfg.Host)
	}

	if cfg.Port != 3000 {
		t.Errorf("Expected Port to be 3000, got %d", cfg.Port)
	}

	if cfg.StaticDir != "custom/static" {
		t.Errorf("Expected StaticDir to be 'custom/static', got '%s'", cfg.StaticDir)
	}
}

func TestGetShell(t *testing.T) {
	// Save original SHELL
	originalShell := os.Getenv("SHELL")
	defer func() {
		if originalShell != "" {
			os.Setenv("SHELL", originalShell)
		} else {
			os.Unsetenv("SHELL")
		}
	}()

	// Test with SHELL set
	os.Setenv("SHELL", "/bin/bash")
	shell := getShell()
	if shell != "/bin/bash" {
		t.Errorf("Expected shell to be '/bin/bash', got '%s'", shell)
	}

	// Test with SHELL unset
	os.Unsetenv("SHELL")
	shell = getShell()
	if shell != "/bin/sh" {
		t.Errorf("Expected shell to be '/bin/sh' when SHELL is unset, got '%s'", shell)
	}
}

func TestGetEnv(t *testing.T) {
	tests := []struct {
		name         string
		key          string
		defaultValue string
		envValue     string
		expected     string
	}{
		{
			name:         "Environment variable set",
			key:          "TEST_VAR",
			defaultValue: "default",
			envValue:     "custom",
			expected:     "custom",
		},
		{
			name:         "Environment variable not set",
			key:          "TEST_VAR_UNSET",
			defaultValue: "default",
			envValue:     "",
			expected:     "default",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.envValue != "" {
				os.Setenv(tt.key, tt.envValue)
				defer os.Unsetenv(tt.key)
			} else {
				os.Unsetenv(tt.key)
			}

			result := getEnv(tt.key, tt.defaultValue)
			if result != tt.expected {
				t.Errorf("Expected '%s', got '%s'", tt.expected, result)
			}
		})
	}
}

func TestGetEnvAsInt(t *testing.T) {
	tests := []struct {
		name         string
		key          string
		defaultValue int
		envValue     string
		expected     int
	}{
		{
			name:         "Valid integer",
			key:          "TEST_INT",
			defaultValue: 100,
			envValue:     "200",
			expected:     200,
		},
		{
			name:         "Invalid integer",
			key:          "TEST_INT_INVALID",
			defaultValue: 100,
			envValue:     "not_a_number",
			expected:     100,
		},
		{
			name:         "Environment variable not set",
			key:          "TEST_INT_UNSET",
			defaultValue: 100,
			envValue:     "",
			expected:     100,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.envValue != "" {
				os.Setenv(tt.key, tt.envValue)
				defer os.Unsetenv(tt.key)
			} else {
				os.Unsetenv(tt.key)
			}

			result := getEnvAsInt(tt.key, tt.defaultValue)
			if result != tt.expected {
				t.Errorf("Expected %d, got %d", tt.expected, result)
			}
		})
	}
}
