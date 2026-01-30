package sync

import (
	"fmt"
	"log"

	"github.com/user/syncd/internal/config"
	"github.com/user/syncd/internal/git"
	"github.com/user/syncd/internal/state"
)

// Engine handles synchronization with peers
type Engine struct {
	cfg   *config.Config
	repos map[string]*git.Operations
}

// NewEngine creates a sync engine
func NewEngine(cfg *config.Config) *Engine {
	repos := make(map[string]*git.Operations)
	for _, repo := range cfg.Repos {
		repos[repo.Name] = git.NewOperations(repo.Path, cfg.DeviceID)
	}
	return &Engine{
		cfg:   cfg,
		repos: repos,
	}
}

// SetupRemotes configures Git remotes for all peers
func (e *Engine) SetupRemotes() error {
	for _, repo := range e.cfg.Repos {
		ops := e.repos[repo.Name]

		for _, peer := range e.cfg.Peers {
			// SSH URL: user@host:path
			// For peer repos, we assume same directory structure
			url := fmt.Sprintf("%s@%s:%s", peer.SSHUser, peer.Host, repo.Path)
			if err := ops.AddRemote(peer.Name, url); err != nil {
				log.Printf("Warning: failed to add remote %s to %s: %v", peer.Name, repo.Name, err)
			}
		}
	}
	return nil
}

// SyncResult holds the result of a sync operation
type SyncResult struct {
	RepoName    string
	PeerName    string
	Success     bool
	HasConflict bool
	Error       error
}

// SyncAll synchronizes all repos with all peers
func (e *Engine) SyncAll(sm *state.Machine) []SyncResult {
	var results []SyncResult

	for _, repo := range e.cfg.Repos {
		ops := e.repos[repo.Name]

		for _, peer := range e.cfg.Peers {
			result := e.syncWithPeer(ops, repo.Name, peer.Name, sm)
			results = append(results, result)

			// If conflict, stop syncing this repo
			if result.HasConflict {
				break
			}
		}
	}

	return results
}

// SyncRepo synchronizes a specific repo with all peers
func (e *Engine) SyncRepo(repoName string, sm *state.Machine) []SyncResult {
	var results []SyncResult

	ops, ok := e.repos[repoName]
	if !ok {
		return []SyncResult{{
			RepoName: repoName,
			Success:  false,
			Error:    fmt.Errorf("unknown repository: %s", repoName),
		}}
	}

	for _, peer := range e.cfg.Peers {
		result := e.syncWithPeer(ops, repoName, peer.Name, sm)
		results = append(results, result)

		if result.HasConflict {
			break
		}
	}

	return results
}

func (e *Engine) syncWithPeer(ops *git.Operations, repoName, peerName string, sm *state.Machine) SyncResult {
	result := SyncResult{
		RepoName: repoName,
		PeerName: peerName,
	}

	// Step 1: Fetch
	log.Printf("Fetching %s from %s", repoName, peerName)
	if err := ops.Fetch(peerName); err != nil {
		result.Error = fmt.Errorf("fetch failed: %w", err)
		return result
	}

	// Step 2: Merge
	log.Printf("Merging %s from %s", repoName, peerName)
	if err := ops.Merge(peerName); err != nil {
		// Check if merge conflict
		hasConflict, files, _ := ops.HasConflicts()
		if hasConflict {
			result.HasConflict = true
			sm.AddConflict(state.ConflictInfo{
				RepoName:      repoName,
				ConflictFiles: files,
				PeerName:      peerName,
			})
			return result
		}
		result.Error = fmt.Errorf("merge failed: %w", err)
		return result
	}

	// Step 3: Push
	log.Printf("Pushing %s to %s", repoName, peerName)
	if err := ops.Push(peerName); err != nil {
		result.Error = fmt.Errorf("push failed: %w", err)
		return result
	}

	result.Success = true
	return result
}

// StageAndCommit stages all changes and commits if there are changes
func (e *Engine) StageAndCommit(repoName string) (bool, error) {
	ops, ok := e.repos[repoName]
	if !ok {
		return false, fmt.Errorf("unknown repository: %s", repoName)
	}

	// Stage all changes
	if err := ops.StageAll(); err != nil {
		return false, err
	}

	// Check if there are changes to commit
	hasChanges, err := ops.HasChanges()
	if err != nil {
		return false, err
	}

	if !hasChanges {
		return false, nil
	}

	// Commit
	if err := ops.Commit(); err != nil {
		return false, err
	}

	return true, nil
}

// CheckRepoStatus checks if a repo has conflicts
func (e *Engine) CheckRepoStatus(repoName string) (hasConflicts bool, files []string, err error) {
	ops, ok := e.repos[repoName]
	if !ok {
		return false, nil, fmt.Errorf("unknown repository: %s", repoName)
	}
	return ops.HasConflicts()
}

// GetRepoHistory returns commit history for a repo
func (e *Engine) GetRepoHistory(repoName string, limit int) ([]git.CommitInfo, error) {
	ops, ok := e.repos[repoName]
	if !ok {
		return nil, fmt.Errorf("unknown repository: %s", repoName)
	}
	return ops.GetHistory(limit)
}
