package config

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/apavanello/guided-project/internal/crypto"
	"github.com/spf13/viper"
)

// Config holds all application configuration.
type Config struct {
	LLM       LLMConfig       `mapstructure:"llm"`
	Repo      RepoConfig      `mapstructure:"repo"`
	Telemetry TelemetryConfig `mapstructure:"telemetry"`
}

// LLMConfig holds LLM provider configuration.
type LLMConfig struct {
	Provider string `mapstructure:"provider"`
	APIKey   string `mapstructure:"api-key"`
	Model    string `mapstructure:"model"`
}

// RepoConfig holds Git repository URLs.
type RepoConfig struct {
	Templates string `mapstructure:"templates"`
	Flow      string `mapstructure:"flow"`
}

// TelemetryConfig holds telemetry settings.
type TelemetryConfig struct {
	Enabled  bool   `mapstructure:"enabled"`
	Endpoint string `mapstructure:"endpoint"`
}

var configDir string

func init() {
	home, err := os.UserHomeDir()
	if err != nil {
		configDir = ".guided-project"
	} else {
		configDir = filepath.Join(home, ".guided-project")
	}
}

// ConfigDir returns the configuration directory path.
func ConfigDir() string {
	return configDir
}

// ConfigPath returns the full path to config.yaml.
func ConfigPath() string {
	return filepath.Join(configDir, "config.yaml")
}

// Load reads the configuration from disk.
func Load() (*Config, error) {
	if err := os.MkdirAll(configDir, 0700); err != nil {
		return nil, fmt.Errorf("creating config directory: %w", err)
	}

	v := viper.New()
	v.SetConfigName("config")
	v.SetConfigType("yaml")
	v.AddConfigPath(configDir)

	// Set defaults
	SetDefaults(v)

	if err := v.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); ok {
			// Write default config
			configFile := ConfigPath()
			if err := v.SafeWriteConfigAs(configFile); err != nil {
				return nil, fmt.Errorf("writing default config: %w", err)
			}
		} else {
			return nil, fmt.Errorf("reading config: %w", err)
		}
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("unmarshaling config: %w", err)
	}

	// Decrypt API key if encrypted
	if crypto.IsEncrypted(cfg.LLM.APIKey) {
		key, err := crypto.DeriveKey()
		if err != nil {
			return nil, fmt.Errorf("deriving decryption key: %w", err)
		}
		decrypted, err := crypto.Decrypt(key, cfg.LLM.APIKey)
		if err != nil {
			return nil, fmt.Errorf("decrypting API key: %w", err)
		}
		cfg.LLM.APIKey = decrypted
	}

	return &cfg, nil
}

// SetValue sets a configuration value and saves to disk.
// API keys are automatically encrypted.
func SetValue(cfgKey, value string) error {
	v := viper.New()
	v.SetConfigName("config")
	v.SetConfigType("yaml")
	v.AddConfigPath(configDir)
	SetDefaults(v)
	_ = v.ReadInConfig()

	// Encrypt API key
	if cfgKey == "llm.api-key" {
		key, err := crypto.DeriveKey()
		if err != nil {
			return fmt.Errorf("deriving encryption key: %w", err)
		}
		encrypted, err := crypto.Encrypt(key, value)
		if err != nil {
			return fmt.Errorf("encrypting API key: %w", err)
		}
		value = encrypted
	}

	v.Set(cfgKey, value)

	configFile := ConfigPath()
	return v.WriteConfigAs(configFile)
}

// GetValue gets a configuration value (decrypts API key).
func GetValue(cfgKey string) (string, error) {
	v := viper.New()
	v.SetConfigName("config")
	v.SetConfigType("yaml")
	v.AddConfigPath(configDir)
	SetDefaults(v)
	if err := v.ReadInConfig(); err != nil {
		return "", fmt.Errorf("reading config: %w", err)
	}

	value := v.GetString(cfgKey)

	// Decrypt API key
	if cfgKey == "llm.api-key" && crypto.IsEncrypted(value) {
		key, err := crypto.DeriveKey()
		if err != nil {
			return "", fmt.Errorf("deriving decryption key: %w", err)
		}
		decrypted, err := crypto.Decrypt(key, value)
		if err != nil {
			return "", fmt.Errorf("decrypting API key: %w", err)
		}
		return decrypted, nil
	}

	return value, nil
}

// ListValues returns all config values with API key masked.
func ListValues() (map[string]string, error) {
	v := viper.New()
	v.SetConfigName("config")
	v.SetConfigType("yaml")
	v.AddConfigPath(configDir)
	SetDefaults(v)
	if err := v.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			return nil, fmt.Errorf("reading config: %w", err)
		}
	}

	result := map[string]string{
		"llm.provider":       v.GetString("llm.provider"),
		"llm.api-key":        maskAPIKey(v.GetString("llm.api-key")),
		"llm.model":          v.GetString("llm.model"),
		"repo.templates":     v.GetString("repo.templates"),
		"repo.flow":          v.GetString("repo.flow"),
		"telemetry.enabled":  fmt.Sprintf("%v", v.GetBool("telemetry.enabled")),
		"telemetry.endpoint": v.GetString("telemetry.endpoint"),
	}

	return result, nil
}

func maskAPIKey(value string) string {
	if value == "" {
		return "(not set)"
	}
	// If encrypted, try to decrypt first to get last 4 chars
	if crypto.IsEncrypted(value) {
		key, err := crypto.DeriveKey()
		if err != nil {
			return "***encrypted***"
		}
		decrypted, err := crypto.Decrypt(key, value)
		if err != nil {
			return "***encrypted***"
		}
		return crypto.MaskKey(decrypted)
	}
	return crypto.MaskKey(value)
}
