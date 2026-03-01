package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/AlecAivazis/survey/v2"
	"github.com/apavanello/guided-project/internal/config"
	"github.com/apavanello/guided-project/internal/flow"
	gpgit "github.com/apavanello/guided-project/internal/git"
	"github.com/apavanello/guided-project/internal/i18n"
	"github.com/apavanello/guided-project/internal/llm"
	gplog "github.com/apavanello/guided-project/internal/log"
	"github.com/apavanello/guided-project/internal/state"
	tpl "github.com/apavanello/guided-project/internal/template"
	tf "github.com/apavanello/guided-project/internal/terraform"
	"github.com/apavanello/guided-project/internal/ui"
	"github.com/spf13/cobra"
)

var outputDir string

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Start the interactive project creation flow",
	Long: `Starts the guided AI flow to define architecture and generate
a project boilerplate with Terraform infrastructure.`,
	RunE: runInit,
}

func init() {
	initCmd.Flags().StringVarP(&outputDir, "output", "o", ".", "Output directory for the generated project")
	rootCmd.AddCommand(initCmd)
}

// ProjectInput holds the initial user input.
type ProjectInput struct {
	Name        string
	Language    string
	Description string
}

// AllowedLanguages are the languages permitted by guardrails.
var AllowedLanguages = []string{"Go", "Java 11", "Java 21", "Python"}

const globalTimeout = 15 * time.Minute

func runInit(cmd *cobra.Command, args []string) error {
	// Setup graceful shutdown
	ctx, cancel := context.WithTimeout(context.Background(), globalTimeout)
	defer cancel()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		gplog.Info("Received interrupt signal, saving state...")
		cancel()
	}()

	// Show banner
	ui.ShowBanner(Version)

	// Load config
	cfg, err := config.Load()
	if err != nil {
		ui.ErrorMsg(i18n.T("error.config_missing"))
		return fmt.Errorf("loading config: %w", err)
	}

	if cfg.LLM.APIKey == "" {
		ui.ErrorMsg(i18n.T("error.config_missing"))
		return fmt.Errorf("API key not configured. Run: guided-project config set llm.api-key <your-key>")
	}

	gplog.Info("Init command started")

	// --- Step 1: Sync Git repos ---
	syncSpinner := ui.NewSpinner(i18n.T("app.updating_repos"))

	if cfg.Repo.Templates != "" || cfg.Repo.Flow != "" {
		syncSpinner.Start()
		tplResult, flowResult, err := gpgit.SyncAll(
			cfg.Repo.Templates, cfg.Repo.Flow,
			gpgit.CachePath(), "",
		)
		if err != nil {
			syncSpinner.Stop(false)
			ui.ErrorMsg(i18n.T("app.no_cache"))
			return fmt.Errorf("syncing repos: %w", err)
		}
		syncSpinner.Stop(true)

		if tplResult != nil && tplResult.Warning != "" {
			ui.Warning(tplResult.Warning)
		}
		if flowResult != nil && flowResult.Warning != "" {
			ui.Warning(flowResult.Warning)
		}
	} else {
		ui.Warning("Repository URLs not configured. Run: guided-project config set repo.flow <url>")
	}

	fmt.Println()

	// --- Step 2: Collect user input ---
	input, err := collectInput()
	if err != nil {
		return fmt.Errorf("collecting input: %w", err)
	}

	gplog.Infof("Project: %s, Language: %s", input.Name, input.Language)

	// --- Step 3: Check for existing session ---
	existingSession, err := state.Load(input.Name)
	if err != nil {
		gplog.Error("loading session state", err)
	}

	var session *state.Session

	if existingSession != nil && existingSession.Status == "in_progress" {
		resumeMsg := i18n.Tf("input.resume", existingSession.CurrentStage, existingSession.TotalStages)
		fmt.Printf("\n%s%s%s\n", ui.Yellow, resumeMsg, ui.Reset)

		var resume bool
		survey.AskOne(&survey.Confirm{Message: "Resume?"}, &resume)

		if resume {
			session = existingSession
			gplog.Infof("Resuming session from stage %d", session.CurrentStage)
		} else {
			// Delete old session and start fresh
			state.Delete(input.Name)
		}
	}

	// --- Step 4: Load flow config ---
	flowDir := gpgit.CachePath() + string(os.PathSeparator) + "flow"

	// Check if flow dir exists (might be using local files if no git repo configured)
	if _, err := os.Stat(flowDir); os.IsNotExist(err) {
		// Try using local fluxo/ directory as fallback
		if _, localErr := os.Stat("fluxo"); localErr == nil {
			flowDir = "fluxo"
			gplog.Info("Using local fluxo/ directory for flow files")
		}
	}

	flowConfig, err := flow.ParseFlowConfig(flowDir)
	if err != nil {
		// If no flow.yaml exists, create a default one in memory
		gplog.Warnf("Could not load flow.yaml: %v. Using default flow.", err)
		flowConfig = defaultFlowConfig()
	}

	// Display flow version
	ui.Info(fmt.Sprintf("Flow: %s v%s (%s)", flowConfig.Name, flowConfig.Version, flowConfig.UpdatedAt))

	// --- Step 5: Create session if not resuming ---
	if session == nil {
		session = state.NewSession(input.Name, input.Language, input.Description, outputDir, len(flowConfig.Stages))
		if err := session.Save(); err != nil {
			gplog.Error("saving initial session state", err)
		}
	}

	// --- Step 6: Create LLM client ---
	llmClient := llm.NewOpenRouterClient(cfg.LLM.APIKey, cfg.LLM.Model)

	// --- Step 7: Run flow engine ---
	engine := flow.NewEngine(flowConfig, llmClient, session, flowDir, outputDir)

	if err := engine.Run(ctx); err != nil {
		if ctx.Err() != nil {
			timeoutMin := int(globalTimeout.Minutes())
			ui.ErrorMsg(i18n.Tf("error.timeout", timeoutMin))
			return nil // Not an error, just timeout with saved state
		}
		ui.ErrorMsg(i18n.T("error.api_unavailable"))
		return fmt.Errorf("flow engine: %w", err)
	}

	// --- Step 8: Boilerplate selection and generation ---
	templatesDir := gpgit.CachePath() + string(os.PathSeparator) + "templates"

	// Load root index
	rootIndex, err := tpl.LoadRootIndex(templatesDir)
	if err != nil {
		gplog.Warnf("Could not load templates index: %v", err)
		ui.Warning("Templates index not available. Skipping boilerplate generation.")
		session.MarkCompleted()
		session.Save()
		ui.Success(i18n.T("boilerplate.done"))
		return nil
	}

	// Read architecture description from generated docs (for AI context)
	archDesc := ""
	archPath := filepath.Join(outputDir, "docs", "aws-arquitetura-componentes.md")
	if data, err := os.ReadFile(archPath); err == nil {
		archDesc = string(data)
	}

	// AI selects the boilerplate
	langID, computeType, err := tpl.SelectBoilerplate(ctx, llmClient, rootIndex, input.Language, archDesc)
	if err != nil {
		gplog.Error("boilerplate selection failed", err)
		ui.Warning(fmt.Sprintf("Boilerplate selection failed: %v. Skipping.", err))
		session.MarkCompleted()
		session.Save()
		ui.Success(i18n.T("boilerplate.done"))
		return nil
	}

	ui.Success(fmt.Sprintf("Selected: %s/%s", langID, computeType))

	// Load manifest for the selected boilerplate
	bpPath := tpl.BoilerplatePath(templatesDir, langID, computeType)
	manifest, err := tpl.LoadManifest(bpPath)
	if err != nil {
		gplog.Error("loading manifest", err)
		ui.Warning(fmt.Sprintf("Manifest not found for %s/%s. Skipping boilerplate.", langID, computeType))
		session.MarkCompleted()
		session.Save()
		return nil
	}

	// Read boilerplate file contents (for AI to see but NOT modify)
	fileContents, err := tpl.LoadFileContents(manifest, bpPath)
	if err != nil {
		return fmt.Errorf("loading boilerplate files: %w", err)
	}

	// AI generates template variables
	templateVars, err := tpl.GenerateVariables(ctx, llmClient, manifest, fileContents, input.Name, input.Language, "us-east-1")
	if err != nil {
		return fmt.Errorf("generating template variables: %w", err)
	}

	// Save template-variables.json
	varsJSON, _ := json.MarshalIndent(templateVars, "", "  ")
	varsPath := filepath.Join(outputDir, "template-variables.json")
	os.WriteFile(varsPath, varsJSON, 0644)
	ui.DocSaved("template-variables.json")

	// --- Step 9: Copy boilerplate and replace variables ---
	copySpinner := ui.NewSpinner(i18n.Tf("boilerplate.copying", langID+"/"+computeType))
	copySpinner.Start()

	if err := tpl.CopyBoilerplate(bpPath, outputDir); err != nil {
		copySpinner.Stop(false)
		return fmt.Errorf("copying boilerplate: %w", err)
	}

	if err := tpl.ReplaceVariables(outputDir, templateVars.Variables); err != nil {
		copySpinner.Stop(false)
		return fmt.Errorf("replacing variables: %w", err)
	}

	copySpinner.Stop(true)

	// --- Step 10: Generate Terraform ---
	infraPath := filepath.Join(outputDir, "docs", "aws-infra-resources.json")
	if _, err := os.Stat(infraPath); err == nil {
		tfSpinner := ui.NewSpinner(i18n.Tf("boilerplate.terraform", input.Name))
		tfSpinner.Start()

		resources, err := tf.LoadInfraResources(infraPath)
		if err != nil {
			tfSpinner.Stop(false)
			gplog.Error("loading infra resources", err)
			ui.Warning("Could not generate Terraform: " + err.Error())
		} else {
			if err := tf.Generate(resources, templatesDir, outputDir, input.Name, "us-east-1"); err != nil {
				tfSpinner.Stop(false)
				gplog.Error("generating terraform", err)
				ui.Warning("Terraform generation had issues: " + err.Error())
			} else {
				tfSpinner.Stop(true)
			}
		}
	} else {
		gplog.Warn("No aws-infra-resources.json found, skipping Terraform generation")
	}

	// --- Done ---
	session.MarkCompleted()
	session.Save()

	fmt.Println()
	ui.Success(i18n.T("boilerplate.done"))

	return nil
}

func collectInput() (*ProjectInput, error) {
	input := &ProjectInput{}

	// Project name
	prompt := &survey.Input{
		Message: i18n.T("input.project_name") + ":",
	}
	if err := survey.AskOne(prompt, &input.Name, survey.WithValidator(survey.Required)); err != nil {
		return nil, err
	}

	// Language selection
	langPrompt := &survey.Select{
		Message: i18n.T("input.language") + ":",
		Options: AllowedLanguages,
	}
	if err := survey.AskOne(langPrompt, &input.Language); err != nil {
		return nil, err
	}

	// Description (multi-line)
	fmt.Printf("\n%s? %s%s\n", ui.Blue, i18n.T("input.description"), ui.Reset)
	input.Description = readMultiLine()

	return input, nil
}

func readMultiLine() string {
	scanner := bufio.NewScanner(os.Stdin)
	var lines []string

	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			break
		}
		lines = append(lines, line)
	}

	return strings.Join(lines, "\n")
}

// defaultFlowConfig returns a hardcoded default flow for when flow.yaml is not available.
func defaultFlowConfig() *flow.FlowConfig {
	return &flow.FlowConfig{
		Version: "1.0",
		Name:    "AWS Architecture Flow (Default)",
		Stages: []flow.StageConfig{
			{
				ID:             "capturar-contexto",
				PromptFile:     "stages/aws-01-capturar-contexto.md",
				OutputFile:     "docs/aws-contexto-negocio.md",
				AdvanceKeyword: "[ADVANCE]",
			},
			{
				ID:             "avaliar-necessidades",
				PromptFile:     "stages/aws-02-avaliar-necessidades.md",
				OutputFile:     "docs/aws-requisitos-nao-funcionais.md",
				AdvanceKeyword: "[ADVANCE]",
				InputFiles:     []string{"docs/aws-contexto-negocio.md"},
			},
			{
				ID:         "definir-arquitetura",
				PromptFile: "stages/aws-03-definir-arquitetura.md",
				OutputFiles: []string{
					"docs/aws-arquitetura-componentes.md",
					"docs/aws-diagrama-arquitetura.md",
					"docs/aws-estimativa-custo.md",
					"docs/aws-infra-resources.json",
				},
				AdvanceKeyword: "[ADVANCE]",
				InputFiles: []string{
					"docs/aws-contexto-negocio.md",
					"docs/aws-requisitos-nao-funcionais.md",
				},
				PolicyFiles: []string{
					"policies/aws-guardrails.md",
					"policies/aws-enterprise-standards.md",
				},
			},
		},
	}
}
