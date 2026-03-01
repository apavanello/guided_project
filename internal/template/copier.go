package template

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	gplog "github.com/apavanello/guided-project/internal/log"
)

// CopyBoilerplate copies a boilerplate directory to the output directory.
// It excludes manifest.yaml and renames .tmpl files (e.g. go.mod.tmpl → go.mod).
func CopyBoilerplate(srcDir, destDir string) error {
	return filepath.WalkDir(srcDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		// Get relative path
		relPath, err := filepath.Rel(srcDir, path)
		if err != nil {
			return fmt.Errorf("getting relative path: %w", err)
		}

		// Skip manifest.yaml
		if d.Name() == "manifest.yaml" {
			return nil
		}

		destPath := filepath.Join(destDir, relPath)

		// Handle .tmpl extension: remove it from destination
		if strings.HasSuffix(destPath, ".tmpl") {
			destPath = strings.TrimSuffix(destPath, ".tmpl")
		}

		if d.IsDir() {
			return os.MkdirAll(destPath, 0755)
		}

		return copyFile(path, destPath)
	})
}

// ReplaceVariables replaces all {{var}} placeholders in files within a directory.
func ReplaceVariables(dir string, variables map[string]string) error {
	return filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() {
			return nil
		}

		// Skip binary files
		if isBinaryFile(path) {
			return nil
		}

		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("reading file %s: %w", path, err)
		}

		content := string(data)
		modified := false

		for key, value := range variables {
			placeholder := "{{" + key + "}}"
			if strings.Contains(content, placeholder) {
				content = strings.ReplaceAll(content, placeholder, value)
				modified = true
				gplog.Debugf("Replaced %s in %s", placeholder, path)
			}
		}

		if modified {
			if err := os.WriteFile(path, []byte(content), 0644); err != nil {
				return fmt.Errorf("writing file %s: %w", path, err)
			}
		}

		return nil
	})
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}

	srcFile, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("opening source %s: %w", src, err)
	}
	defer srcFile.Close()

	srcInfo, err := srcFile.Stat()
	if err != nil {
		return err
	}

	dstFile, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, srcInfo.Mode())
	if err != nil {
		return fmt.Errorf("creating destination %s: %w", dst, err)
	}
	defer dstFile.Close()

	if _, err := io.Copy(dstFile, srcFile); err != nil {
		return fmt.Errorf("copying %s to %s: %w", src, dst, err)
	}

	return nil
}

// isBinaryFile checks if a file is likely binary by examining its extension.
func isBinaryFile(path string) bool {
	binaryExts := map[string]bool{
		".png": true, ".jpg": true, ".jpeg": true, ".gif": true,
		".ico": true, ".bmp": true, ".webp": true, ".svg": true,
		".zip": true, ".tar": true, ".gz": true, ".jar": true,
		".exe": true, ".dll": true, ".so": true, ".dylib": true,
		".woff": true, ".woff2": true, ".ttf": true, ".eot": true,
		".pdf": true, ".class": true, ".pyc": true,
	}
	ext := strings.ToLower(filepath.Ext(path))
	return binaryExts[ext]
}
