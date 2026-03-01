package template

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// RootIndex represents the top-level index.yaml in the templates repo.
type RootIndex struct {
	Version   string          `yaml:"version"`
	UpdatedAt string          `yaml:"updated_at"`
	Name      string          `yaml:"name"`
	Languages []LanguageEntry `yaml:"languages"`
}

// LanguageEntry represents a language option in the root index.
type LanguageEntry struct {
	ID             string   `yaml:"id"`
	Name           string   `yaml:"name"`
	Description    string   `yaml:"description"`
	ComputeOptions []string `yaml:"compute_options"`
}

// Manifest represents a boilerplate's manifest.yaml.
type Manifest struct {
	Name        string        `yaml:"name"`
	Description string        `yaml:"description"`
	Language    string        `yaml:"language"`
	Compute     string        `yaml:"compute"`
	Variables   []VariableDef `yaml:"variables"`
	Files       []string      `yaml:"files"`
}

// VariableDef defines a template variable.
type VariableDef struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
}

// TemplateVariables is the AI-generated variable mapping.
type TemplateVariables struct {
	Boilerplate string            `json:"boilerplate" yaml:"boilerplate"`
	Variables   map[string]string `json:"variables" yaml:"variables"`
}

// LoadRootIndex reads and parses the root index.yaml.
func LoadRootIndex(templatesDir string) (*RootIndex, error) {
	path := filepath.Join(templatesDir, "index.yaml")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading root index %s: %w", path, err)
	}

	var index RootIndex
	if err := yaml.Unmarshal(data, &index); err != nil {
		return nil, fmt.Errorf("parsing root index: %w", err)
	}

	if len(index.Languages) == 0 {
		return nil, fmt.Errorf("root index has no languages")
	}

	return &index, nil
}

// FilterByLanguage finds the language entry matching the given language ID.
func (idx *RootIndex) FilterByLanguage(langID string) (*LanguageEntry, error) {
	for _, lang := range idx.Languages {
		if lang.ID == langID {
			return &lang, nil
		}
	}
	return nil, fmt.Errorf("language %q not found in index", langID)
}

// LoadManifest reads and parses a boilerplate's manifest.yaml.
func LoadManifest(boilerplatePath string) (*Manifest, error) {
	path := filepath.Join(boilerplatePath, "manifest.yaml")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading manifest %s: %w", path, err)
	}

	var manifest Manifest
	if err := yaml.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("parsing manifest: %w", err)
	}

	if manifest.Name == "" {
		return nil, fmt.Errorf("manifest has no name")
	}

	return &manifest, nil
}

// LoadFileContents reads the content of all files listed in the manifest.
func LoadFileContents(manifest *Manifest, basePath string) (map[string]string, error) {
	contents := make(map[string]string, len(manifest.Files))

	for _, f := range manifest.Files {
		path := filepath.Join(basePath, f)
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("reading template file %s: %w", path, err)
		}
		contents[f] = string(data)
	}

	return contents, nil
}

// BoilerplatePath returns the path to a specific boilerplate directory.
func BoilerplatePath(templatesDir, langID, compute string) string {
	return filepath.Join(templatesDir, langID, compute)
}
