package template

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReplaceVariables(t *testing.T) {
	// Create temp dir with a test file
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "main.go")

	content := `package main

import "fmt"

// {{project_name}} - built with {{language}}
func main() {
    fmt.Println("Hello from {{project_name}}")
}
`
	if err := os.WriteFile(testFile, []byte(content), 0644); err != nil {
		t.Fatalf("writing test file: %v", err)
	}

	vars := map[string]string{
		"project_name": "my-service",
		"language":     "Go",
	}

	if err := ReplaceVariables(tmpDir, vars); err != nil {
		t.Fatalf("ReplaceVariables() error: %v", err)
	}

	result, err := os.ReadFile(testFile)
	if err != nil {
		t.Fatalf("reading result: %v", err)
	}

	expected := `package main

import "fmt"

// my-service - built with Go
func main() {
    fmt.Println("Hello from my-service")
}
`
	if string(result) != expected {
		t.Errorf("ReplaceVariables() result:\n%s\nwant:\n%s", string(result), expected)
	}
}

func TestCopyBoilerplate(t *testing.T) {
	// Create source structure
	srcDir := t.TempDir()
	os.MkdirAll(filepath.Join(srcDir, "internal"), 0755)
	os.WriteFile(filepath.Join(srcDir, "main.go"), []byte("package main"), 0644)
	os.WriteFile(filepath.Join(srcDir, "go.mod.tmpl"), []byte("module {{module_path}}"), 0644)
	os.WriteFile(filepath.Join(srcDir, "manifest.yaml"), []byte("name: test"), 0644)
	os.WriteFile(filepath.Join(srcDir, "internal", "handler.go"), []byte("package internal"), 0644)

	// Copy to dest
	destDir := t.TempDir()
	if err := CopyBoilerplate(srcDir, destDir); err != nil {
		t.Fatalf("CopyBoilerplate() error: %v", err)
	}

	// Check main.go was copied
	if _, err := os.Stat(filepath.Join(destDir, "main.go")); err != nil {
		t.Error("main.go was not copied")
	}

	// Check go.mod.tmpl was renamed to go.mod
	if _, err := os.Stat(filepath.Join(destDir, "go.mod")); err != nil {
		t.Error("go.mod.tmpl was not renamed to go.mod")
	}
	if _, err := os.Stat(filepath.Join(destDir, "go.mod.tmpl")); err == nil {
		t.Error("go.mod.tmpl should not exist in dest")
	}

	// Check manifest.yaml was excluded
	if _, err := os.Stat(filepath.Join(destDir, "manifest.yaml")); err == nil {
		t.Error("manifest.yaml should not be copied")
	}

	// Check subdirectory was copied
	if _, err := os.Stat(filepath.Join(destDir, "internal", "handler.go")); err != nil {
		t.Error("internal/handler.go was not copied")
	}
}

func TestIsBinaryFile(t *testing.T) {
	tests := []struct {
		path   string
		binary bool
	}{
		{"file.go", false},
		{"file.py", false},
		{"file.tf", false},
		{"file.yaml", false},
		{"file.png", true},
		{"file.exe", true},
		{"file.jar", true},
	}

	for _, tt := range tests {
		got := isBinaryFile(tt.path)
		if got != tt.binary {
			t.Errorf("isBinaryFile(%q) = %v, want %v", tt.path, got, tt.binary)
		}
	}
}
