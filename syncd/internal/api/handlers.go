package api

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/user/syncd/internal/state"
	"github.com/user/syncd/internal/sync"
)

// Handlers provides HTTP handlers for the API
type Handlers struct {
	sm          *state.Machine
	engine      *sync.Engine
	syncTrigger chan struct{}
}

// NewHandlers creates API handlers
func NewHandlers(sm *state.Machine, engine *sync.Engine, syncTrigger chan struct{}) *Handlers {
	return &Handlers{
		sm:          sm,
		engine:      engine,
		syncTrigger: syncTrigger,
	}
}

// respondJSON writes a JSON response
func respondJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

// respondError writes an error response
func respondError(w http.ResponseWriter, status int, message string) {
	respondJSON(w, status, map[string]string{"error": message})
}

// HandleStatus returns current daemon status
// GET /status
func (h *Handlers) HandleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	status := h.sm.Status()
	respondJSON(w, http.StatusOK, status)
}

// HandleSync triggers a sync operation
// POST /sync
func (h *Handlers) HandleSync(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	if !h.sm.CanSync() {
		respondError(w, http.StatusConflict, "cannot sync: daemon not in IDLE state")
		return
	}

	// Trigger sync (non-blocking)
	select {
	case h.syncTrigger <- struct{}{}:
		respondJSON(w, http.StatusAccepted, map[string]string{
			"message": "sync triggered",
		})
	default:
		respondError(w, http.StatusTooManyRequests, "sync already pending")
	}
}

// HandleConflicts returns current conflicts
// GET /conflicts
func (h *Handlers) HandleConflicts(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	conflicts := h.sm.Conflicts()
	respondJSON(w, http.StatusOK, map[string]interface{}{
		"conflicts": conflicts,
		"count":     len(conflicts),
	})
}

// HandleResolve marks conflicts as resolved and retries sync
// POST /resolve
func (h *Handlers) HandleResolve(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	if !h.sm.CanResolve() {
		respondError(w, http.StatusConflict, "no conflicts to resolve")
		return
	}

	// Transition out of CONFLICTED
	if err := h.sm.Transition(state.EventConflictResolved); err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// Trigger sync
	select {
	case h.syncTrigger <- struct{}{}:
		respondJSON(w, http.StatusAccepted, map[string]string{
			"message": "resolution accepted, sync triggered",
		})
	default:
		respondJSON(w, http.StatusAccepted, map[string]string{
			"message": "resolution accepted",
		})
	}
}

// HandleHistory returns commit history
// GET /history?repo=name&limit=20
func (h *Handlers) HandleHistory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	repoName := r.URL.Query().Get("repo")
	if repoName == "" {
		respondError(w, http.StatusBadRequest, "repo parameter required")
		return
	}

	limit := 20
	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 {
			limit = parsed
		}
	}

	history, err := h.engine.GetRepoHistory(repoName, limit)
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"repo":    repoName,
		"commits": history,
	})
}

// HandleHealth is a simple health check
// GET /health
func (h *Handlers) HandleHealth(w http.ResponseWriter, r *http.Request) {
	respondJSON(w, http.StatusOK, map[string]string{
		"status": "ok",
	})
}
