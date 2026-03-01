package git

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/plumbing/transport/http"

	gplog "github.com/apavanello/guided-project/internal/log"
)

const (
	gitTimeout = 30 * time.Second
)

// SyncResult holds the result of a sync operation.
type SyncResult struct {
	Updated bool
	Path    string
	Warning string
}

// Sync clones or pulls a Git repository to a local cache path.
// If the remote is unreachable but a local cache exists, it uses the cache.
func Sync(repoURL, localPath string, auth transport.AuthMethod) (*SyncResult, error) {
	if repoURL == "" {
		return nil, fmt.Errorf("repository URL is empty")
	}

	result := &SyncResult{Path: localPath}

	// Check if local cache exists
	if _, err := os.Stat(filepath.Join(localPath, ".git")); os.IsNotExist(err) {
		// Clone
		gplog.Infof("Cloning %s to %s", repoURL, localPath)

		if err := os.MkdirAll(filepath.Dir(localPath), 0755); err != nil {
			return nil, fmt.Errorf("creating cache directory: %w", err)
		}

		cloneOpts := &git.CloneOptions{
			URL:      repoURL,
			Progress: nil,
			Depth:    1, // Shallow clone for performance
		}
		if auth != nil {
			cloneOpts.Auth = auth
		}

		_, err := git.PlainClone(localPath, false, cloneOpts)
		if err != nil {
			return nil, fmt.Errorf("cloning repository %s: %w", repoURL, err)
		}

		result.Updated = true
		gplog.Info("Clone completed successfully")
		return result, nil
	}

	// Pull (update existing cache)
	gplog.Infof("Pulling updates for %s", localPath)

	repo, err := git.PlainOpen(localPath)
	if err != nil {
		return nil, fmt.Errorf("opening local repository: %w", err)
	}

	wt, err := repo.Worktree()
	if err != nil {
		return nil, fmt.Errorf("getting worktree: %w", err)
	}

	pullOpts := &git.PullOptions{
		Force: true,
	}
	if auth != nil {
		pullOpts.Auth = auth
	}

	err = wt.Pull(pullOpts)
	if err != nil {
		if err == git.NoErrAlreadyUpToDate {
			gplog.Info("Repository already up to date")
			result.Updated = false
			return result, nil
		}
		// Pull failed but we have a local cache
		result.Warning = fmt.Sprintf("Could not update %s: %v (using cached version)", repoURL, err)
		gplog.Warnf(result.Warning)
		return result, nil
	}

	result.Updated = true
	gplog.Info("Pull completed successfully")
	return result, nil
}

// SyncAll synchronizes both templates and flow repositories.
func SyncAll(templatesURL, flowURL, cacheDir string, token string) (templates *SyncResult, flow *SyncResult, err error) {
	templatesCachePath := filepath.Join(cacheDir, "templates")
	flowCachePath := filepath.Join(cacheDir, "flow")

	var auth transport.AuthMethod
	if token != "" {
		auth = &http.BasicAuth{
			Username: "git", // username is irrelevant for token auth
			Password: token,
		}
	}

	// Sync templates
	if templatesURL != "" {
		templates, err = Sync(templatesURL, templatesCachePath, auth)
		if err != nil {
			// Check if we have a cached version
			if _, statErr := os.Stat(templatesCachePath); statErr == nil {
				templates = &SyncResult{
					Path:    templatesCachePath,
					Warning: fmt.Sprintf("Templates sync failed: %v (using cache)", err),
				}
				gplog.Warnf(templates.Warning)
				err = nil
			} else {
				return nil, nil, fmt.Errorf("templates sync failed (no cache): %w", err)
			}
		}
	}

	// Sync flow
	if flowURL != "" {
		flow, err = Sync(flowURL, flowCachePath, auth)
		if err != nil {
			if _, statErr := os.Stat(flowCachePath); statErr == nil {
				flow = &SyncResult{
					Path:    flowCachePath,
					Warning: fmt.Sprintf("Flow sync failed: %v (using cache)", err),
				}
				gplog.Warnf(flow.Warning)
				err = nil
			} else {
				return templates, nil, fmt.Errorf("flow sync failed (no cache): %w", err)
			}
		}
	}

	return templates, flow, nil
}

// CachePath returns the default cache directory path.
func CachePath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".", ".guided-project", "cache")
	}
	return filepath.Join(home, ".guided-project", "cache")
}
