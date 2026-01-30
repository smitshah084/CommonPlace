package watcher

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

// ChangeHandler is called when file changes are detected (after debounce)
type ChangeHandler func(repoName string)

// Watcher monitors filesystem changes across multiple repositories
type Watcher struct {
	watcher        *fsnotify.Watcher
	repos          map[string]string // name -> path
	ignorePatterns []string
	debounce       time.Duration
	handler        ChangeHandler

	mu             sync.Mutex
	pendingChanges map[string]time.Time
	timers         map[string]*time.Timer
	done           chan struct{}
}

// NewWatcher creates a filesystem watcher
func NewWatcher(ignorePatterns []string, debounce time.Duration, handler ChangeHandler) (*Watcher, error) {
	fsWatcher, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}

	w := &Watcher{
		watcher:        fsWatcher,
		repos:          make(map[string]string),
		ignorePatterns: ignorePatterns,
		debounce:       debounce,
		handler:        handler,
		pendingChanges: make(map[string]time.Time),
		timers:         make(map[string]*time.Timer),
		done:           make(chan struct{}),
	}

	return w, nil
}

// AddRepo adds a repository to watch
func (w *Watcher) AddRepo(name, path string) error {
	w.repos[name] = path

	// Walk directory and add all subdirs
	return filepath.Walk(path, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return nil // Skip errors
		}

		// Skip .git directory
		if info.IsDir() && info.Name() == ".git" {
			return filepath.SkipDir
		}

		if info.IsDir() {
			if err := w.watcher.Add(p); err != nil {
				log.Printf("Warning: cannot watch %s: %v", p, err)
			}
		}
		return nil
	})
}

// Start begins watching for changes
func (w *Watcher) Start() {
	go w.eventLoop()
}

// Stop stops the watcher
func (w *Watcher) Stop() error {
	close(w.done)
	return w.watcher.Close()
}

func (w *Watcher) eventLoop() {
	for {
		select {
		case <-w.done:
			return
		case event, ok := <-w.watcher.Events:
			if !ok {
				return
			}
			w.handleEvent(event)
		case err, ok := <-w.watcher.Errors:
			if !ok {
				return
			}
			log.Printf("Watcher error: %v", err)
		}
	}
}

func (w *Watcher) handleEvent(event fsnotify.Event) {
	// Only handle write/create/remove events
	if event.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Remove|fsnotify.Rename) == 0 {
		return
	}

	// Check ignore patterns
	if w.shouldIgnore(event.Name) {
		return
	}

	// Find which repo this belongs to
	repoName := w.findRepo(event.Name)
	if repoName == "" {
		return
	}

	// Handle new directories
	if event.Op&fsnotify.Create != 0 {
		if info, err := os.Stat(event.Name); err == nil && info.IsDir() {
			w.watcher.Add(event.Name)
		}
	}

	// Debounce: schedule handler call
	w.scheduleHandler(repoName)
}

func (w *Watcher) shouldIgnore(path string) bool {
	name := filepath.Base(path)

	// Always ignore .git
	if strings.Contains(path, "/.git/") || strings.Contains(path, "\\.git\\") {
		return true
	}

	for _, pattern := range w.ignorePatterns {
		if matched, _ := filepath.Match(pattern, name); matched {
			return true
		}
	}
	return false
}

func (w *Watcher) findRepo(path string) string {
	for name, repoPath := range w.repos {
		if strings.HasPrefix(path, repoPath) {
			return name
		}
	}
	return ""
}

func (w *Watcher) scheduleHandler(repoName string) {
	w.mu.Lock()
	defer w.mu.Unlock()

	// Cancel existing timer
	if timer, ok := w.timers[repoName]; ok {
		timer.Stop()
	}

	// Schedule new callback
	w.timers[repoName] = time.AfterFunc(w.debounce, func() {
		w.mu.Lock()
		delete(w.timers, repoName)
		w.mu.Unlock()
		w.handler(repoName)
	})
}
