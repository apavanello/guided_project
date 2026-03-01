package flow

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/apavanello/guided-project/internal/i18n"
	"github.com/apavanello/guided-project/internal/llm"
	gplog "github.com/apavanello/guided-project/internal/log"
	"github.com/apavanello/guided-project/internal/state"
	"github.com/apavanello/guided-project/internal/ui"
)

// Engine orchestrates the AI flow stages.
type Engine struct {
	config    *FlowConfig
	llmClient llm.Client
	session   *state.Session
	flowDir   string
	outputDir string
}

// NewEngine creates a new flow engine.
func NewEngine(config *FlowConfig, client llm.Client, session *state.Session, flowDir, outputDir string) *Engine {
	return &Engine{
		config:    config,
		llmClient: client,
		session:   session,
		flowDir:   flowDir,
		outputDir: outputDir,
	}
}

// Run executes all stages starting from the session's current stage.
func (e *Engine) Run(ctx context.Context) error {
	startStage := e.session.CurrentStage

	stageNames := map[int]string{
		1: i18n.T("stage.context"),
		2: i18n.T("stage.requirements"),
		3: i18n.T("stage.architecture"),
	}

	for i := startStage - 1; i < len(e.config.Stages); i++ {
		stageNum := i + 1
		stage := &e.config.Stages[i]

		// Get stage display name
		displayName := stageNames[stageNum]
		if displayName == "" {
			displayName = stage.ID
		}

		ui.Stage(stageNum, len(e.config.Stages), displayName)

		// Run the stage
		if err := e.runStage(ctx, stage, stageNum); err != nil {
			e.session.MarkFailed()
			if saveErr := e.session.Save(); saveErr != nil {
				gplog.Error("failed to save session state", saveErr)
			}
			return fmt.Errorf("stage %s failed: %w", stage.ID, err)
		}

		// Mark stage as completed
		e.session.CompleteStage(stage.ID, stage.GetOutputFiles())
		if err := e.session.Save(); err != nil {
			gplog.Error("failed to save session state", err)
		}

		for _, f := range stage.GetOutputFiles() {
			ui.DocSaved(f)
		}

		gplog.Infof("Stage %s completed successfully", stage.ID)
	}

	return nil
}

func (e *Engine) runStage(ctx context.Context, stage *StageConfig, stageNum int) error {
	// Load system prompt
	promptContent, err := LoadPrompt(e.flowDir, stage)
	if err != nil {
		return fmt.Errorf("loading prompt: %w", err)
	}

	// Build system message with context files
	systemMsg := promptContent

	// Load context files (input docs + policies)
	contextFiles, err := LoadContextFiles(e.flowDir, e.outputDir, stage)
	if err != nil {
		// Non-fatal: context files may not exist yet for first stage
		gplog.Warnf("Some context files not loaded: %v", err)
		contextFiles = make(map[string]string)
	}

	if len(contextFiles) > 0 {
		systemMsg += "\n\n--- CONTEXT FILES ---\n"
		for name, content := range contextFiles {
			systemMsg += fmt.Sprintf("\n### File: %s\n%s\n", name, content)
		}
	}

	// Add advance keyword instructions
	systemMsg += fmt.Sprintf("\n\n--- INSTRUÇÕES DE CONTROLE ---\n"+
		"REGRAS CRÍTICAS SOBRE A KEYWORD DE AVANÇO:\n"+
		"1. A keyword '%s' sinaliza ao sistema que esta etapa está CONCLUÍDA.\n"+
		"2. Você NUNCA deve incluir '%s' na sua PRIMEIRA resposta. Sua primeira resposta DEVE conter APENAS perguntas.\n"+
		"3. Você NUNCA deve incluir '%s' na mesma resposta em que faz perguntas.\n"+
		"4. Você SÓ pode incluir '%s' APÓS o usuário ter respondido às suas perguntas.\n"+
		"5. Quando incluir '%s', gere também o conteúdo dos documentos de saída desta etapa.\n"+
		"6. Se o usuário der respostas vagas ou incompletas, faça perguntas de follow-up. NÃO avance.\n",
		stage.AdvanceKeyword, stage.AdvanceKeyword, stage.AdvanceKeyword, stage.AdvanceKeyword, stage.AdvanceKeyword)

	// Build initial conversation
	messages := []llm.Message{
		{Role: "system", Content: systemMsg},
	}

	// If resuming, load conversation history
	if len(e.session.History) > 0 && stageNum == e.session.CurrentStage {
		messages = e.session.History
		gplog.Info("Resumed conversation from saved history")
	} else if stageNum == 1 {
		// First stage: send project context
		userMsg := fmt.Sprintf("Estou criando o projeto '%s' usando a linguagem %s.\n\nDescrição:\n%s",
			e.session.ProjectName, e.session.Language, e.session.Description)
		messages = append(messages, llm.Message{Role: "user", Content: userMsg})
	} else {
		// Stages 2+: send transition message so the AI starts proactively
		userMsg := fmt.Sprintf("A etapa anterior foi concluída com sucesso. "+
			"Agora estamos na etapa %d de %d: '%s'.\n\n"+
			"Projeto: '%s' | Linguagem: %s\n\n"+
			"Por favor, inicie esta etapa fazendo as perguntas necessárias com base nos documentos de contexto já fornecidos no system prompt.",
			stageNum, len(e.config.Stages), stage.ID,
			e.session.ProjectName, e.session.Language)
		messages = append(messages, llm.Message{Role: "user", Content: userMsg})
	}

	scanner := bufio.NewScanner(os.Stdin)

	// Conversation loop
	for {
		select {
		case <-ctx.Done():
			// Save state before timeout
			e.session.SetHistory(messages)
			e.session.Save()
			return ctx.Err()
		default:
		}

		// Call LLM (streaming)
		fmt.Println()
		fmt.Printf("%s🤖 IA:%s ", ui.Blue, ui.Reset)

		chunks, err := e.llmClient.ChatStream(ctx, messages)
		if err != nil {
			return fmt.Errorf("LLM call failed: %w", err)
		}

		// Collect full response while streaming
		var fullResponse strings.Builder
		for chunk := range chunks {
			if chunk.Error != nil {
				return fmt.Errorf("stream error: %w", chunk.Error)
			}
			if chunk.Done {
				break
			}
			fmt.Print(chunk.Content)
			fullResponse.WriteString(chunk.Content)
		}
		fmt.Println()

		responseText := fullResponse.String()

		// Add assistant response to history
		messages = append(messages, llm.Message{
			Role:    "assistant",
			Content: responseText,
		})

		// Save conversation history for resume
		e.session.SetHistory(messages)
		e.session.Save()

		// Check for advance keyword
		cleanedText, shouldAdvance := DetectAdvance(responseText, stage.AdvanceKeyword)
		if shouldAdvance {
			gplog.Infof("Advance keyword detected for stage %s", stage.ID)

			// Save the output documents
			if err := e.saveStageOutput(stage, cleanedText); err != nil {
				gplog.Error("failed to save stage output", err)
				// Non-fatal: continue even if saving fails
			}

			return nil
		}

		// Wait for user input (multi-line: empty line to submit)
		fmt.Println()
		fmt.Printf("%s? %s%s(linha em branco para enviar)%s\n", ui.Green, ui.Reset, ui.Dim, ui.Reset)

		var lines []string
		for scanner.Scan() {
			line := scanner.Text()
			if line == "" {
				break
			}
			lines = append(lines, line)
		}

		userInput := strings.Join(lines, "\n")
		if strings.TrimSpace(userInput) == "" {
			continue
		}

		messages = append(messages, llm.Message{
			Role:    "user",
			Content: userInput,
		})
	}
}

func (e *Engine) saveStageOutput(stage *StageConfig, content string) error {
	outputFiles := stage.GetOutputFiles()
	if len(outputFiles) == 0 {
		return nil
	}

	// For stages with a single output file, save the full response
	if len(outputFiles) == 1 {
		outPath := filepath.Join(e.outputDir, outputFiles[0])
		if err := os.MkdirAll(filepath.Dir(outPath), 0755); err != nil {
			return fmt.Errorf("creating output directory: %w", err)
		}
		if err := os.WriteFile(outPath, []byte(content), 0644); err != nil {
			return fmt.Errorf("writing output file %s: %w", outPath, err)
		}
		return nil
	}

	// For stages with multiple output files, try to split by file markers
	// The AI should output files separated by "### File: <filename>" markers
	fileSections := splitByFileMarkers(content, outputFiles)
	for filename, fileContent := range fileSections {
		outPath := filepath.Join(e.outputDir, filename)
		if err := os.MkdirAll(filepath.Dir(outPath), 0755); err != nil {
			return fmt.Errorf("creating output directory: %w", err)
		}
		if err := os.WriteFile(outPath, []byte(fileContent), 0644); err != nil {
			return fmt.Errorf("writing output file %s: %w", outPath, err)
		}
	}

	return nil
}

// splitByFileMarkers splits content by ### File: markers or saves entire content.
func splitByFileMarkers(content string, expectedFiles []string) map[string]string {
	result := make(map[string]string)

	// Try to find file markers
	for _, filename := range expectedFiles {
		markers := []string{
			fmt.Sprintf("### File: %s", filename),
			fmt.Sprintf("## %s", filepath.Base(filename)),
			fmt.Sprintf("# %s", filepath.Base(filename)),
		}

		for _, marker := range markers {
			idx := strings.Index(content, marker)
			if idx >= 0 {
				// Find the start of content after the marker
				start := idx + len(marker)
				// Find the next marker (or end of string)
				end := len(content)
				for _, otherFile := range expectedFiles {
					for _, otherMarker := range []string{
						fmt.Sprintf("### File: %s", otherFile),
						fmt.Sprintf("## %s", filepath.Base(otherFile)),
					} {
						if otherFile != filename {
							nextIdx := strings.Index(content[start:], otherMarker)
							if nextIdx >= 0 && start+nextIdx < end {
								end = start + nextIdx
							}
						}
					}
				}
				result[filename] = strings.TrimSpace(content[start:end])
				break
			}
		}
	}

	// If no markers found, save entire content to the first expected file
	if len(result) == 0 && len(expectedFiles) > 0 {
		result[expectedFiles[0]] = content
	}

	return result
}
