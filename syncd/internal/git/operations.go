package git

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Operations provides Git operations for a repository
type Operations struct {
	repoPath string
	deviceID string
}

// NewOperations creates a Git operations handler
func NewOperations(repoPath, deviceID string) *Operations {
	return &Operations{
		repoPath: repoPath,
		deviceID: deviceID,
	}
}

// git runs a git command in the repository
func (o *Operations) git(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = o.repoPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return string(output), fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, output)
	}
	return strings.TrimSpace(string(output)), nil
}

// HasChanges checks if there are uncommitted changes
func (o *Operations) HasChanges() (bool, error) {
	// Check for staged and unstaged changes
	output, err := o.git("status", "--porcelain")
	if err != nil {
		return false, err
	}
	return len(output) > 0, nil
}

// StageAll stages all changes (git add -A)
func (o *Operations) StageAll() error {
	_, err := o.git("add", "-A")
	return err
}

// Commit creates a commit with device ID and timestamp
func (o *Operations) Commit() error {
	timestamp := time.Now().UTC().Format(time.RFC3339)
	message := fmt.Sprintf("auto:%s:%s", o.deviceID, timestamp)
	_, err := o.git("commit", "-m", message)
	return err
}

// HasConflicts checks if there are merge conflicts
func (o *Operations) HasConflicts() (bool, []string, error) {
	output, err := o.git("diff", "--name-only", "--diff-filter=U")
	if err != nil {
		// If error but empty output, no conflicts
		if strings.Contains(err.Error(), "exit status") && output == "" {
			return false, nil, nil
		}
		return false, nil, err
	}

	if output == "" {
		return false, nil, nil
	}

	files := strings.Split(output, "\n")
	return true, files, nil
}

// Fetch fetches from a peer
func (o *Operations) Fetch(remoteName string) error {
	_, err := o.git("fetch", remoteName)
	return err
}

// Merge merges a remote branch
func (o *Operations) Merge(remoteName string) error {
	branch := fmt.Sprintf("%s/main", remoteName)
	_, err := o.git("merge", branch, "--no-edit")
	return err
}

// Push pushes to a peer
func (o *Operations) Push(remoteName string) error {
	_, err := o.git("push", remoteName, "main")
	return err
}

// AddRemote adds a remote peer if it doesn't exist
func (o *Operations) AddRemote(name, url string) error {
	// Check if remote exists
	remotes, err := o.git("remote")
	if err != nil {
		return err
	}

	for _, r := range strings.Split(remotes, "\n") {
		if r == name {
			// Update URL instead
			_, err := o.git("remote", "set-url", name, url)
			return err
		}
	}

	_, err = o.git("remote", "add", name, url)
	return err
}

// AbortMerge aborts an in-progress merge
func (o *Operations) AbortMerge() error {
	_, err := o.git("merge", "--abort")
	return err
}

// GetHistory returns recent commit history
func (o *Operations) GetHistory(limit int) ([]CommitInfo, error) {
	format := "%H|%an|%ae|%at|%s"
	output, err := o.git("log", fmt.Sprintf("-n%d", limit), fmt.Sprintf("--format=%s", format))
	if err != nil {
		return nil, err
	}

	if output == "" {
		return []CommitInfo{}, nil
	}

	lines := strings.Split(output, "\n")
	commits := make([]CommitInfo, 0, len(lines))

	for _, line := range lines {
		parts := strings.SplitN(line, "|", 5)
		if len(parts) < 5 {
			continue
		}

		var timestamp int64
		fmt.Sscanf(parts[3], "%d", &timestamp)

		commits = append(commits, CommitInfo{
			Hash:      parts[0],
			Author:    parts[1],
			Email:     parts[2],
			Timestamp: time.Unix(timestamp, 0),
			Message:   parts[4],
		})
	}

	return commits, nil
}

// CommitInfo holds commit metadata
type CommitInfo struct {
	Hash      string    `json:"hash"`
	Author    string    `json:"author"`
	Email     string    `json:"email"`
	Timestamp time.Time `json:"timestamp"`
	Message   string    `json:"message"`
}

// IsGitRepo checks if the path is a valid Git repository
func IsGitRepo(path string) bool {
	gitDir := filepath.Join(path, ".git")
	info, err := os.Stat(gitDir)
	return err == nil && info.IsDir()
}

// InitRepo initializes a new Git repository
func InitRepo(path, deviceID string) error {
	if err := os.MkdirAll(path, 0755); err != nil {
		return err
	}

	cmd := exec.Command("git", "init")
	cmd.Dir = path
	if err := cmd.Run(); err != nil {
		return err
	}

	// Set identity
	cmd = exec.Command("git", "config", "user.name", deviceID)
	cmd.Dir = path
	if err := cmd.Run(); err != nil {
		return err
	}

	cmd = exec.Command("git", "config", "user.email", fmt.Sprintf("%s@syncd.local", deviceID))
	cmd.Dir = path
	if err := cmd.Run(); err != nil {
		return err
	}

	// Set default branch to main
	cmd = exec.Command("git", "config", "init.defaultBranch", "main")
	cmd.Dir = path
	cmd.Run() // Ignore error, not critical

	return nil
}
