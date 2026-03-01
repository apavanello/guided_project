package config

import "github.com/spf13/viper"

// SetDefaults configures default values for the application.
func SetDefaults(v *viper.Viper) {
	v.SetDefault("llm.provider", "openrouter")
	v.SetDefault("llm.api-key", "")
	v.SetDefault("llm.model", "anthropic/claude-sonnet-4")
	v.SetDefault("repo.templates", "")
	v.SetDefault("repo.flow", "")
	v.SetDefault("telemetry.enabled", false)
	v.SetDefault("telemetry.endpoint", "")
}
