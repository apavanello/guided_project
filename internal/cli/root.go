package cli

import (
	"fmt"
	"os"

	"github.com/apavanello/guided-project/internal/i18n"
	gplog "github.com/apavanello/guided-project/internal/log"
	"github.com/spf13/cobra"
)

var (
	verbose bool
	lang    string
)

// Version is set via ldflags at build time.
var Version = "dev"

var rootCmd = &cobra.Command{
	Use:   "guided-project",
	Short: "AI-guided software project creation tool",
	Long: `Guided Project is a CLI tool that uses AI to guide you through
the process of defining and creating software project boilerplates.

It conducts a structured discovery flow to:
1. Understand your business context
2. Evaluate non-functional requirements
3. Define AWS architecture (respecting organizational guardrails)
4. Generate project boilerplate and Terraform infrastructure`,
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		// Initialize logger
		if err := gplog.Init(verbose); err != nil {
			return fmt.Errorf("initializing logger: %w", err)
		}

		// Initialize i18n
		if err := i18n.Load(lang); err != nil {
			return fmt.Errorf("initializing i18n: %w", err)
		}

		return nil
	},
	SilenceUsage:  true,
	SilenceErrors: true,
}

func init() {
	rootCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "Enable verbose/debug output")
	rootCmd.PersistentFlags().StringVar(&lang, "lang", "", "Language for UI (en, pt-BR). Auto-detected if not set")
}

// Execute runs the root command.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
