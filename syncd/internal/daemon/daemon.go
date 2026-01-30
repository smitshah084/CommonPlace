package daemon

import (
	"context"
	"log"
	"time"

	"github.com/user/syncd/internal/api"
	"github.com/user/syncd/internal/config"
	"github.com/user/syncd/internal/git"
	"github.com/user/syncd/internal/state"
	"github.com/user/syncd/internal/sync"
	"github.com/user/syncd/internal/watcher"
)

// Daemon is the main sync daemon
type Daemon struct {
	cfg         *config.Config
	sm          *state.Machine
	engine      *sync.Engine
	watcher     *watcher.Watcher
	apiServer   *api.Server
	syncTrigger chan struct{}
	fsChange    chan string
	done        chan struct{}
}

// New creates a new daemon
func New(cfg *config.Config) (*Daemon, error) {
	// Determine initial state by checking for conflicts
	initialState := state.StateIdle
	for _, repo := range cfg.Repos {
		ops := git.NewOperations(repo.Path, cfg.DeviceID)
		if hasConflict, _, _ := ops.HasConflicts(); hasConflict {
			initialState = state.StateConflicted
			log.Printf("Detected existing conflicts in %s, starting in CONFLICTED state", repo.Name)
			break
		}
	}

	sm := state.NewMachineWithState(initialState)
	engine := sync.NewEngine(cfg)

	syncTrigger := make(chan struct{}, 1)
	fsChange := make(chan string, 10)

	handlers := api.NewHandlers(sm, engine, syncTrigger)
	apiServer := api.NewServer(cfg.APIPort, handlers)

	// Create file watcher
	fsWatcher, err := watcher.NewWatcher(cfg.IgnorePatterns, cfg.DebounceDuration, func(repoName string) {
		select {
		case fsChange <- repoName:
		default:
			// Channel full, change already pending
		}
	})
	if err != nil {
		return nil, err
	}

	// Add repos to watcher
	for _, repo := range cfg.Repos {
		if !git.IsGitRepo(repo.Path) {
			log.Printf("Initializing git repo at %s", repo.Path)
			if err := git.InitRepo(repo.Path, cfg.DeviceID); err != nil {
				return nil, err
			}
		}
		if err := fsWatcher.AddRepo(repo.Name, repo.Path); err != nil {
			return nil, err
		}
	}

	return &Daemon{
		cfg:         cfg,
		sm:          sm,
		engine:      engine,
		watcher:     fsWatcher,
		apiServer:   apiServer,
		syncTrigger: syncTrigger,
		fsChange:    fsChange,
		done:        make(chan struct{}),
	}, nil
}

// Run starts the daemon
func (d *Daemon) Run(ctx context.Context) error {
	// Setup remotes
	if err := d.engine.SetupRemotes(); err != nil {
		log.Printf("Warning: failed to setup some remotes: %v", err)
	}

	// Start file watcher
	d.watcher.Start()
	defer d.watcher.Stop()

	// Start API server
	go func() {
		if err := d.apiServer.Start(); err != nil {
			log.Printf("API server error: %v", err)
		}
	}()
	defer d.apiServer.Shutdown(ctx)

	// Start scheduled sync timer
	syncInterval := time.Duration(d.cfg.SyncIntervalMin) * time.Minute
	syncTimer := time.NewTicker(syncInterval)
	defer syncTimer.Stop()

	log.Printf("Daemon started. Device: %s, API: http://localhost:%d", d.cfg.DeviceID, d.cfg.APIPort)
	log.Printf("Current state: %s", d.sm.Current())

	// Main event loop
	for {
		select {
		case <-ctx.Done():
			log.Println("Shutting down daemon...")
			return nil

		case repoName := <-d.fsChange:
			d.handleFSChange(repoName)

		case <-d.syncTrigger:
			d.handleSyncTrigger()

		case <-syncTimer.C:
			// Scheduled sync
			if d.sm.CanSync() {
				d.handleSyncTrigger()
			}
		}
	}
}

func (d *Daemon) handleFSChange(repoName string) {
	log.Printf("File change detected in %s", repoName)

	// Transition: IDLE -> STAGING
	if err := d.sm.Transition(state.EventFSChange); err != nil {
		log.Printf("Cannot process change: %v", err)
		return
	}

	// Stage and check for changes
	hasChanges, err := d.engine.StageAndCommit(repoName)
	if err != nil {
		log.Printf("Stage/commit error: %v", err)
		d.sm.Transition(state.EventNoChanges)
		return
	}

	if !hasChanges {
		log.Printf("No changes to commit in %s", repoName)
		d.sm.Transition(state.EventNoChanges)
		return
	}

	// Transition: STAGING -> COMMITTING
	if err := d.sm.Transition(state.EventChangesDetected); err != nil {
		log.Printf("State error: %v", err)
		return
	}

	// Commit already happened in StageAndCommit
	log.Printf("Committed changes in %s", repoName)

	// Transition: COMMITTING -> IDLE
	d.sm.Transition(state.EventCommitDone)
}

func (d *Daemon) handleSyncTrigger() {
	log.Println("Sync triggered")

	// Transition: IDLE -> SYNCING
	if err := d.sm.Transition(state.EventSyncTrigger); err != nil {
		log.Printf("Cannot sync: %v", err)
		return
	}

	// Perform sync with all peers
	results := d.engine.SyncAll(d.sm)

	// Check results
	hasConflict := false
	hasError := false
	for _, r := range results {
		if r.HasConflict {
			hasConflict = true
			log.Printf("Conflict in %s from %s", r.RepoName, r.PeerName)
		} else if r.Error != nil {
			hasError = true
			log.Printf("Sync error %s/%s: %v", r.RepoName, r.PeerName, r.Error)
		} else if r.Success {
			log.Printf("Synced %s with %s", r.RepoName, r.PeerName)
		}
	}

	// Transition based on result
	if hasConflict {
		d.sm.Transition(state.EventMergeConflict)
		log.Println("State: CONFLICTED - manual resolution required")
	} else if hasError {
		d.sm.Transition(state.EventNetworkError)
		log.Println("State: IDLE (sync had errors, will retry)")
	} else {
		d.sm.Transition(state.EventSyncComplete)
		log.Println("Sync complete")
	}
}
