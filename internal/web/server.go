package web

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/apavanello/guided-project/internal/config"
	"github.com/apavanello/guided-project/internal/flow"
	gpgit "github.com/apavanello/guided-project/internal/git"
	"github.com/apavanello/guided-project/internal/i18n"
	"github.com/apavanello/guided-project/internal/llm"
	gplog "github.com/apavanello/guided-project/internal/log"
	"github.com/apavanello/guided-project/internal/state"
	tpl "github.com/apavanello/guided-project/internal/template"
	tf "github.com/apavanello/guided-project/internal/terraform"
)

//go:embed static/*
var staticFiles embed.FS

// Server is the web UI server.
type Server struct {
	port      string
	version   string
	debug     bool
	cfg       *config.Config
	mu        sync.Mutex
	session   *state.Session
	engine    *flow.Engine
	llmClient llm.Client
	flowCfg   *flow.FlowConfig
	flowDir   string
	outputDir string
	messages  []ChatMessage
	stageInfo StageInfo
	status    string // "idle", "input", "streaming", "completed", "error"
}

func (s *Server) dbg(format string, args ...interface{}) {
	if s.debug {
		msg := fmt.Sprintf(format, args...)
		fmt.Printf("[%s] %s\n", time.Now().Format("15:04:05"), msg)
	}
}

// ChatMessage represents a message in the web chat.
type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
	IsHTML  bool   `json:"is_html"`
}

// StageInfo holds current stage display info.
type StageInfo struct {
	Current int    `json:"current"`
	Total   int    `json:"total"`
	Name    string `json:"name"`
}

// NewServer creates a new web server.
func NewServer(port, version string, debug bool) *Server {
	return &Server{
		port:    port,
		version: version,
		debug:   debug,
		status:  "idle",
	}
}

// Start starts the web server.
func (s *Server) Start() error {
	mux := http.NewServeMux()

	// Static files
	mux.Handle("/static/", http.FileServer(http.FS(staticFiles)))

	// Pages
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/api/start", s.handleStart)
	mux.HandleFunc("/api/send", s.handleSend)
	mux.HandleFunc("/api/status", s.handleStatus)
	mux.HandleFunc("/api/messages", s.handleMessages)

	addr := ":" + s.port
	gplog.Infof("Web UI starting at http://localhost%s", addr)
	fmt.Printf("\n  🌐 Web UI: http://localhost%s\n\n", addr)

	return http.ListenAndServe(addr, mux)
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	tmpl, err := template.ParseFS(staticFiles, "static/index.html")
	if err != nil {
		http.Error(w, "Template error: "+err.Error(), 500)
		return
	}

	data := map[string]interface{}{
		"Version":   s.version,
		"Languages": []string{"Go", "Java 11", "Java 21", "Python"},
	}

	tmpl.Execute(w, data)
}

func (s *Server) handleStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "POST only", 405)
		return
	}

	r.ParseMultipartForm(1 << 20) // 1MB
	projectName := strings.TrimSpace(r.FormValue("project_name"))
	language := r.FormValue("language")
	description := strings.TrimSpace(r.FormValue("description"))
	outputDir := r.FormValue("output_dir")

	if projectName == "" || language == "" || description == "" {
		http.Error(w, "All fields required", 400)
		return
	}

	if outputDir == "" {
		outputDir = "."
	}

	s.mu.Lock()
	s.outputDir = outputDir
	s.messages = nil
	s.status = "loading"
	s.mu.Unlock()

	// Load config
	cfg, err := config.Load()
	if err != nil {
		s.sendError(w, "Config error: "+err.Error())
		return
	}
	if cfg.LLM.APIKey == "" {
		s.sendError(w, "API key not configured. Run: guided-project config set llm.api-key <key>")
		return
	}

	s.mu.Lock()
	s.cfg = cfg
	s.mu.Unlock()

	s.dbg("▶ START project=%s lang=%s output=%s", projectName, language, outputDir)
	s.dbg("  description: %.80s...", description)

	// Sync git repos (async)
	go func() {
		s.syncAndStart(projectName, language, description, outputDir)
	}()

	w.Header().Set("Content-Type", "text/html")
	fmt.Fprint(w, `<div id="chat-area" class="chat-area"><div class="system-msg">⏳ Syncing repositories...</div></div>`)
}

func (s *Server) syncAndStart(projectName, language, description, outputDir string) {
	cfg := s.cfg

	// Git sync
	s.dbg("⟳ Syncing git repos...")
	if cfg.Repo.Templates != "" || cfg.Repo.Flow != "" {
		gpgit.SyncAll(cfg.Repo.Templates, cfg.Repo.Flow, gpgit.CachePath(), "")
	}
	s.dbg("✓ Git sync done")

	// Load flow config
	flowDir := filepath.Join(gpgit.CachePath(), "flow")
	if _, err := os.Stat(flowDir); os.IsNotExist(err) {
		if _, err := os.Stat("fluxo"); err == nil {
			flowDir = "fluxo"
		}
	}

	flowCfg, err := flow.ParseFlowConfig(flowDir)
	if err != nil {
		gplog.Warnf("Could not load flow.yaml: %v. Using default.", err)
		flowCfg = defaultWebFlowConfig()
	}

	s.dbg("📦 Flow: %s v%s (%s)", flowCfg.Name, flowCfg.Version, flowCfg.UpdatedAt)

	s.mu.Lock()
	s.addMessage("system", fmt.Sprintf("📦 **Flow**: %s v%s (%s)", flowCfg.Name, flowCfg.Version, flowCfg.UpdatedAt))
	s.mu.Unlock()

	// Create session
	session := state.NewSession(projectName, language, description, outputDir, len(flowCfg.Stages))
	session.Save()

	// Create LLM client
	llmClient := llm.NewOpenRouterClient(cfg.LLM.APIKey, cfg.LLM.Model)

	s.mu.Lock()
	s.session = session
	s.flowCfg = flowCfg
	s.flowDir = flowDir
	s.llmClient = llmClient
	s.stageInfo = StageInfo{Current: 1, Total: len(flowCfg.Stages), Name: flowCfg.Stages[0].ID}
	s.status = "streaming"
	s.mu.Unlock()

	// Start first stage
	s.dbg("▶ Starting stage 1/%d", len(flowCfg.Stages))
	s.runCurrentStage()
}

func (s *Server) runCurrentStage() {
	s.mu.Lock()
	stageIdx := s.session.CurrentStage - 1
	if stageIdx >= len(s.flowCfg.Stages) {
		s.status = "completed"
		s.addMessage("system", "✅ "+i18n.T("boilerplate.done"))
		s.mu.Unlock()
		s.runBoilerplate()
		return
	}

	stage := &s.flowCfg.Stages[stageIdx]
	stageNum := stageIdx + 1

	stageNames := map[int]string{1: "Capturing Context", 2: "Evaluating Requirements", 3: "Defining Architecture"}
	name := stageNames[stageNum]
	if name == "" {
		name = stage.ID
	}
	s.stageInfo = StageInfo{Current: stageNum, Total: len(s.flowCfg.Stages), Name: name}
	s.addMessage("system", fmt.Sprintf("📋 **Etapa %d/%d — %s**", stageNum, s.stageInfo.Total, name))
	s.mu.Unlock()

	s.dbg("📋 STAGE %d/%d: %s", stageNum, s.stageInfo.Total, name)

	// Build messages
	promptContent, err := flow.LoadPrompt(s.flowDir, stage)
	if err != nil {
		gplog.Error("loading prompt", err)
		s.mu.Lock()
		s.status = "error"
		s.addMessage("system", "❌ Error loading prompt: "+err.Error())
		s.mu.Unlock()
		return
	}

	systemMsg := promptContent

	contextFiles, _ := flow.LoadContextFiles(s.flowDir, s.outputDir, stage)
	if len(contextFiles) > 0 {
		systemMsg += "\n\n--- CONTEXT FILES ---\n"
		for name, content := range contextFiles {
			systemMsg += fmt.Sprintf("\n### File: %s\n%s\n", name, content)
		}
	}

	systemMsg += fmt.Sprintf("\n\n--- CONTROL ---\n"+
		"REGRAS CRÍTICAS SOBRE A KEYWORD DE AVANÇO:\n"+
		"1. A keyword '%s' sinaliza ao sistema que esta etapa está CONCLUÍDA.\n"+
		"2. Você NUNCA deve incluir '%s' na sua PRIMEIRA resposta. Sua primeira resposta DEVE conter APENAS perguntas.\n"+
		"3. Você NUNCA deve incluir '%s' na mesma resposta em que faz perguntas.\n"+
		"4. Você SÓ pode incluir '%s' APÓS o usuário ter respondido às suas perguntas.\n"+
		"5. Quando incluir '%s', gere também o conteúdo dos documentos de saída.\n"+
		"6. Se o usuário der respostas vagas ou incompletas, faça perguntas de follow-up. NÃO avance.\n",
		stage.AdvanceKeyword, stage.AdvanceKeyword, stage.AdvanceKeyword, stage.AdvanceKeyword, stage.AdvanceKeyword)

	msgs := []llm.Message{{Role: "system", Content: systemMsg}}

	s.mu.Lock()
	if stageNum == 1 {
		userMsg := fmt.Sprintf("Estou criando o projeto '%s' usando a linguagem %s.\n\nDescrição:\n%s",
			s.session.ProjectName, s.session.Language, s.session.Description)
		msgs = append(msgs, llm.Message{Role: "user", Content: userMsg})
	} else {
		userMsg := fmt.Sprintf("A etapa anterior foi concluída. Agora estamos na etapa %d de %d: '%s'.\n"+
			"Projeto: '%s' | Linguagem: %s\n"+
			"Inicie esta etapa fazendo as perguntas necessárias.",
			stageNum, len(s.flowCfg.Stages), stage.ID,
			s.session.ProjectName, s.session.Language)
		msgs = append(msgs, llm.Message{Role: "user", Content: userMsg})
	}
	s.mu.Unlock()

	s.streamResponse(msgs, stage)
}

func (s *Server) streamResponse(msgs []llm.Message, stage *flow.StageConfig) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()

	s.dbg("🤖 LLM call (%d messages, system=%d chars)", len(msgs), len(msgs[0].Content))
	chunks, err := s.llmClient.ChatStream(ctx, msgs)
	if err != nil {
		s.mu.Lock()
		s.status = "error"
		s.addMessage("system", "❌ LLM error: "+err.Error())
		s.mu.Unlock()
		return
	}

	var fullResponse strings.Builder
	for chunk := range chunks {
		if chunk.Error != nil {
			s.mu.Lock()
			s.addMessage("system", "❌ Stream error: "+chunk.Error.Error())
			s.status = "error"
			s.mu.Unlock()
			return
		}
		if chunk.Done {
			break
		}
		fullResponse.WriteString(chunk.Content)
	}

	responseText := fullResponse.String()
	s.dbg("📝 LLM response: %d chars", len(responseText))
	hasAdvance := strings.Contains(responseText, "[ADVANCE]")
	s.dbg("   contains [ADVANCE]: %v", hasAdvance)

	s.mu.Lock()
	s.addMessage("assistant", responseText)

	// Save to conversation for future LLM calls
	msgs = append(msgs, llm.Message{Role: "assistant", Content: responseText})
	s.session.SetHistory(msgs)
	s.session.Save()

	// Check advance
	cleanedText, shouldAdvance := flow.DetectAdvance(responseText, stage.AdvanceKeyword)
	if shouldAdvance {
		s.dbg("✅ ADVANCE detected → saving output and moving to next stage")
		gplog.Infof("Advance detected for stage %s", stage.ID)
		// Save output docs
		s.saveStageOutputWeb(stage, cleanedText)
		s.session.CompleteStage(stage.ID, stage.GetOutputFiles())
		s.session.Save()

		for _, f := range stage.GetOutputFiles() {
			s.addMessage("system", fmt.Sprintf("📄 Saved: %s", f))
		}

		s.status = "streaming"
		s.mu.Unlock()

		// Auto advance to next stage
		s.runCurrentStage()
		return
	}

	s.status = "input"
	s.mu.Unlock()
	s.dbg("⏳ Waiting for user input...")
}

func (s *Server) handleSend(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "POST only", 405)
		return
	}

	r.ParseMultipartForm(1 << 20)
	userInput := strings.TrimSpace(r.FormValue("message"))
	if userInput == "" {
		w.WriteHeader(200)
		return
	}

	s.dbg("💬 User: %.100s", userInput)

	s.mu.Lock()
	s.addMessage("user", userInput)

	// Rebuild messages from session history and add user input
	history := s.session.History
	history = append(history, llm.Message{Role: "user", Content: userInput})
	s.session.SetHistory(history)

	stageIdx := s.session.CurrentStage - 1
	stage := &s.flowCfg.Stages[stageIdx]
	s.status = "streaming"
	s.mu.Unlock()

	// Stream response in background
	go s.streamResponse(history, stage)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()

	data := map[string]interface{}{
		"status": s.status,
		"stage":  s.stageInfo,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(data)
}

func (s *Server) handleMessages(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	msgs := make([]ChatMessage, len(s.messages))
	copy(msgs, s.messages)
	s.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(msgs)
}

func (s *Server) addMessage(role, content string) {
	s.messages = append(s.messages, ChatMessage{Role: role, Content: content})
}

func (s *Server) sendError(w http.ResponseWriter, msg string) {
	s.mu.Lock()
	s.status = "error"
	s.addMessage("system", "❌ "+msg)
	s.mu.Unlock()
	w.Header().Set("Content-Type", "text/html")
	fmt.Fprintf(w, `<div class="system-msg error">❌ %s</div>`, msg)
}

func (s *Server) saveStageOutputWeb(stage *flow.StageConfig, content string) {
	outputFiles := stage.GetOutputFiles()
	if len(outputFiles) == 0 {
		return
	}

	if len(outputFiles) == 1 {
		outPath := filepath.Join(s.outputDir, outputFiles[0])
		os.MkdirAll(filepath.Dir(outPath), 0755)
		os.WriteFile(outPath, []byte(content), 0644)
		return
	}

	// Multi-file: save full content to first file
	outPath := filepath.Join(s.outputDir, outputFiles[0])
	os.MkdirAll(filepath.Dir(outPath), 0755)
	os.WriteFile(outPath, []byte(content), 0644)
}

func (s *Server) runBoilerplate() {
	s.mu.Lock()
	cfg := s.cfg
	outputDir := s.outputDir
	session := s.session
	llmClient := s.llmClient
	s.mu.Unlock()

	templatesDir := filepath.Join(gpgit.CachePath(), "templates")

	rootIndex, err := tpl.LoadRootIndex(templatesDir)
	if err != nil {
		gplog.Warnf("Templates not available: %v", err)
		s.mu.Lock()
		s.addMessage("system", "⚠️ Templates not available. Skipping boilerplate.")
		s.status = "completed"
		s.mu.Unlock()
		return
	}

	archDesc := ""
	if data, err := os.ReadFile(filepath.Join(outputDir, "docs", "aws-arquitetura-componentes.md")); err == nil {
		archDesc = string(data)
	}

	ctx := context.Background()
	langID, computeType, err := tpl.SelectBoilerplate(ctx, llmClient, rootIndex, session.Language, archDesc)
	if err != nil {
		s.mu.Lock()
		s.addMessage("system", "⚠️ Boilerplate selection failed: "+err.Error())
		s.status = "completed"
		s.mu.Unlock()
		return
	}

	s.mu.Lock()
	s.addMessage("system", fmt.Sprintf("✅ Selected boilerplate: %s/%s", langID, computeType))
	s.mu.Unlock()

	bpPath := tpl.BoilerplatePath(templatesDir, langID, computeType)
	manifest, err := tpl.LoadManifest(bpPath)
	if err != nil {
		s.mu.Lock()
		s.addMessage("system", "⚠️ Manifest not found. Skipping.")
		s.status = "completed"
		s.mu.Unlock()
		return
	}

	fileContents, _ := tpl.LoadFileContents(manifest, bpPath)
	templateVars, err := tpl.GenerateVariables(ctx, llmClient, manifest, fileContents, session.ProjectName, session.Language, "us-east-1")
	if err != nil {
		s.mu.Lock()
		s.addMessage("system", "⚠️ Variable generation failed: "+err.Error())
		s.status = "completed"
		s.mu.Unlock()
		return
	}

	varsJSON, _ := json.MarshalIndent(templateVars, "", "  ")
	os.WriteFile(filepath.Join(outputDir, "template-variables.json"), varsJSON, 0644)

	tpl.CopyBoilerplate(bpPath, outputDir)
	tpl.ReplaceVariables(outputDir, templateVars.Variables)

	// Terraform
	infraPath := filepath.Join(outputDir, "docs", "aws-infra-resources.json")
	if _, err := os.Stat(infraPath); err == nil {
		resources, err := tf.LoadInfraResources(infraPath)
		if err == nil {
			tf.Generate(resources, templatesDir, outputDir, session.ProjectName, "us-east-1")
		}
	}

	_ = cfg // keep reference

	session.MarkCompleted()
	session.Save()

	s.mu.Lock()
	s.addMessage("system", "✅ Project generated successfully!")
	s.status = "completed"
	s.mu.Unlock()
}

func defaultWebFlowConfig() *flow.FlowConfig {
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
				InputFiles:     []string{"docs/aws-contexto-negocio.md", "docs/aws-requisitos-nao-funcionais.md"},
				PolicyFiles:    []string{"policies/aws-guardrails.md", "policies/aws-enterprise-standards.md"},
			},
		},
	}
}
