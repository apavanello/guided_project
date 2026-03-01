package cli

import (
	"fmt"

	"github.com/apavanello/guided-project/internal/config"
	"github.com/apavanello/guided-project/internal/crypto"
	"github.com/apavanello/guided-project/internal/i18n"
	"github.com/apavanello/guided-project/internal/ui"
	"github.com/spf13/cobra"
)

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Manage configuration (LLM provider, API key, repos)",
}

var configSetCmd = &cobra.Command{
	Use:   "set <key> <value>",
	Short: "Set a configuration value",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		key, value := args[0], args[1]

		if err := config.SetValue(key, value); err != nil {
			return fmt.Errorf("setting config: %w", err)
		}

		displayValue := value
		if key == "llm.api-key" {
			displayValue = crypto.MaskKey(value)
		}

		ui.Success(fmt.Sprintf("%s: %s = %s", i18n.T("config.set_ok"), key, displayValue))
		return nil
	},
}

var configGetCmd = &cobra.Command{
	Use:   "get <key>",
	Short: "Get a configuration value",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		key := args[0]

		value, err := config.GetValue(key)
		if err != nil {
			return fmt.Errorf("getting config: %w", err)
		}

		if value == "" {
			ui.Warning(i18n.T("config.get_not_found"))
			return nil
		}

		displayValue := value
		if key == "llm.api-key" {
			displayValue = crypto.MaskKey(value)
		}

		fmt.Printf("%s = %s\n", key, displayValue)
		return nil
	},
}

var configListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all configuration values",
	RunE: func(cmd *cobra.Command, args []string) error {
		values, err := config.ListValues()
		if err != nil {
			return fmt.Errorf("listing config: %w", err)
		}

		fmt.Printf("\n%s%s%s\n\n", ui.Bold, i18n.T("config.list_header"), ui.Reset)

		keys := []string{
			"llm.provider",
			"llm.api-key",
			"llm.model",
			"repo.templates",
			"repo.flow",
			"telemetry.enabled",
			"telemetry.endpoint",
		}

		for _, key := range keys {
			v := values[key]
			if v == "" {
				v = "(not set)"
			}
			fmt.Printf("  %s%-20s%s %s\n", ui.Dim, key, ui.Reset, v)
		}

		fmt.Println()
		return nil
	},
}

func init() {
	configCmd.AddCommand(configSetCmd)
	configCmd.AddCommand(configGetCmd)
	configCmd.AddCommand(configListCmd)
	rootCmd.AddCommand(configCmd)
}
