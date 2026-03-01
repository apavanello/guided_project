package state

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/apavanello/guided-project/internal/llm"
)

// Session represents the state of a project creation session.
type Session struct {
	ProjectName  string        `json:"project_name"`
	Language     string        `json:"language"`
	Description  string        `json:"description"`
	CurrentStage int           `json:"current_stage"`
	TotalStages  int           `json:"total_stages"`
	Status       string        `json:"status"` // "in_progress", "completed", "failed"
	StartedAt    time.Time     `json:"started_at"`
	UpdatedAt    time.Time     `json:"updated_at"`
	OutputDir    string        `json:"output_dir"`
	Stages       []StageResult `json:"stages"`
	History      []llm.Message `json:"conversation_history,omitempty"`
}

// StageResult holds the result of a completed stage.
type StageResult struct {
	StageNumber int       `json:"stage_number"`
	StageName   string    `json:"stage_name"`
	OutputFiles []string  `json:"output_files"`
	Status      string    `json:"status"` // "completed", "in_progress", "pending"
	CompletedAt time.Time `json:"completed_at,omitempty"`
}

// NewSession creates a new session.
func NewSession(projectName, language, description, outputDir string, totalStages int) *Session {
	now := time.Now()
	stages := make([]StageResult, totalStages)
	for i := range stages {
		stages[i] = StageResult{
			StageNumber: i + 1,
			Status:      "pending",
		}
	}

	return &Session{
		ProjectName:  projectName,
		Language:     language,
		Description:  description,
		CurrentStage: 1,
		TotalStages:  totalStages,
		Status:       "in_progress",
		StartedAt:    now,
		UpdatedAt:    now,
		OutputDir:    outputDir,
		Stages:       stages,
	}
}

// Save persists the session to disk.
func (s *Session) Save() error {
	s.UpdatedAt = time.Now()

	dir := stateDir()
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("creating state directory: %w", err)
	}

	path := filepath.Join(dir, s.ProjectName+".json")
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("marshaling session: %w", err)
	}

	if err := os.WriteFile(path, data, 0600); err != nil {
		return fmt.Errorf("writing session file: %w", err)
	}

	return nil
}

// CompleteStage marks a stage as completed and advances to the next.
func (s *Session) CompleteStage(stageName string, outputFiles []string) {
	idx := s.CurrentStage - 1
	if idx >= 0 && idx < len(s.Stages) {
		s.Stages[idx] = StageResult{
			StageNumber: s.CurrentStage,
			StageName:   stageName,
			OutputFiles: outputFiles,
			Status:      "completed",
			CompletedAt: time.Now(),
		}
	}
	s.CurrentStage++
	s.UpdatedAt = time.Now()
}

// MarkFailed marks the session as failed.
func (s *Session) MarkFailed() {
	s.Status = "failed"
	s.UpdatedAt = time.Now()
}

// MarkCompleted marks the session as completed.
func (s *Session) MarkCompleted() {
	s.Status = "completed"
	s.UpdatedAt = time.Now()
}

// SetHistory sets the conversation history for resume.
func (s *Session) SetHistory(history []llm.Message) {
	s.History = history
}

// Load loads an existing session from disk.
func Load(projectName string) (*Session, error) {
	path := filepath.Join(stateDir(), projectName+".json")

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil // No existing session
		}
		return nil, fmt.Errorf("reading session file: %w", err)
	}

	var session Session
	if err := json.Unmarshal(data, &session); err != nil {
		return nil, fmt.Errorf("parsing session file: %w", err)
	}

	return &session, nil
}

// Delete removes a session file.
func Delete(projectName string) error {
	path := filepath.Join(stateDir(), projectName+".json")
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("removing session file: %w", err)
	}
	return nil
}

func stateDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".", ".guided-project", "state")
	}
	return filepath.Join(home, ".guided-project", "state")
}
