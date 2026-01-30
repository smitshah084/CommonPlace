package state

import (
	"fmt"
	"sync"
	"time"
)

// State represents the daemon's current state
type State int

const (
	StateIdle State = iota
	StateStaging
	StateCommitting
	StateSyncing
	StateConflicted
)

func (s State) String() string {
	switch s {
	case StateIdle:
		return "IDLE"
	case StateStaging:
		return "STAGING"
	case StateCommitting:
		return "COMMITTING"
	case StateSyncing:
		return "SYNCING"
	case StateConflicted:
		return "CONFLICTED"
	default:
		return "UNKNOWN"
	}
}

// Event represents a state machine event
type Event int

const (
	EventFSChange Event = iota
	EventNoChanges
	EventChangesDetected
	EventCommitDone
	EventCommitFailed
	EventSyncTrigger
	EventSyncComplete
	EventMergeConflict
	EventNetworkError
	EventConflictResolved
)

func (e Event) String() string {
	names := []string{
		"FS_CHANGE", "NO_CHANGES", "CHANGES_DETECTED",
		"COMMIT_DONE", "COMMIT_FAILED", "SYNC_TRIGGER",
		"SYNC_COMPLETE", "MERGE_CONFLICT", "NETWORK_ERROR",
		"CONFLICT_RESOLVED",
	}
	if int(e) < len(names) {
		return names[e]
	}
	return "UNKNOWN"
}

// ConflictInfo holds details about a merge conflict
type ConflictInfo struct {
	RepoName      string
	ConflictFiles []string
	PeerName      string
	Timestamp     time.Time
}

// Machine is the state machine for the sync daemon
type Machine struct {
	mu            sync.RWMutex
	current       State
	conflicts     []ConflictInfo
	lastTransition time.Time
	transitionLog []TransitionRecord
}

// TransitionRecord logs state transitions for debugging
type TransitionRecord struct {
	From      State
	To        State
	Event     Event
	Timestamp time.Time
}

// NewMachine creates a state machine starting in IDLE
func NewMachine() *Machine {
	return &Machine{
		current:       StateIdle,
		conflicts:     []ConflictInfo{},
		lastTransition: time.Now(),
		transitionLog: []TransitionRecord{},
	}
}

// NewMachineWithState creates a state machine with initial state (for recovery)
func NewMachineWithState(initial State) *Machine {
	m := NewMachine()
	m.current = initial
	return m
}

// Current returns the current state
func (m *Machine) Current() State {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.current
}

// Conflicts returns current conflict information
func (m *Machine) Conflicts() []ConflictInfo {
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]ConflictInfo, len(m.conflicts))
	copy(result, m.conflicts)
	return result
}

// Transition attempts a state transition based on an event
func (m *Machine) Transition(event Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	newState, err := m.nextState(m.current, event)
	if err != nil {
		return err
	}

	record := TransitionRecord{
		From:      m.current,
		To:        newState,
		Event:     event,
		Timestamp: time.Now(),
	}
	m.transitionLog = append(m.transitionLog, record)

	// Keep only last 100 transitions
	if len(m.transitionLog) > 100 {
		m.transitionLog = m.transitionLog[len(m.transitionLog)-100:]
	}

	m.current = newState
	m.lastTransition = time.Now()

	// Clear conflicts when leaving CONFLICTED state
	if event == EventConflictResolved {
		m.conflicts = []ConflictInfo{}
	}

	return nil
}

// AddConflict records a merge conflict
func (m *Machine) AddConflict(info ConflictInfo) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.conflicts = append(m.conflicts, info)
}

// ClearConflicts removes all conflict records
func (m *Machine) ClearConflicts() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.conflicts = []ConflictInfo{}
}

// nextState determines the valid next state given current state and event
func (m *Machine) nextState(current State, event Event) (State, error) {
	// State transition table
	transitions := map[State]map[Event]State{
		StateIdle: {
			EventFSChange:    StateStaging,
			EventSyncTrigger: StateSyncing,
		},
		StateStaging: {
			EventNoChanges:       StateIdle,
			EventChangesDetected: StateCommitting,
		},
		StateCommitting: {
			EventCommitDone:   StateIdle,
			EventCommitFailed: StateIdle,
		},
		StateSyncing: {
			EventSyncComplete:  StateIdle,
			EventMergeConflict: StateConflicted,
			EventNetworkError:  StateIdle,
		},
		StateConflicted: {
			EventConflictResolved: StateSyncing,
		},
	}

	if stateTransitions, ok := transitions[current]; ok {
		if next, ok := stateTransitions[event]; ok {
			return next, nil
		}
	}

	return current, fmt.Errorf("invalid transition: %s + %s", current, event)
}

// CanSync returns true if sync can be triggered
func (m *Machine) CanSync() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.current == StateIdle
}

// CanResolve returns true if conflict resolution can be attempted
func (m *Machine) CanResolve() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.current == StateConflicted
}

// Status returns a status summary
func (m *Machine) Status() StatusInfo {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return StatusInfo{
		State:          m.current.String(),
		HasConflicts:   len(m.conflicts) > 0,
		ConflictCount:  len(m.conflicts),
		LastTransition: m.lastTransition,
	}
}

// StatusInfo is the status response structure
type StatusInfo struct {
	State          string    `json:"state"`
	HasConflicts   bool      `json:"has_conflicts"`
	ConflictCount  int       `json:"conflict_count"`
	LastTransition time.Time `json:"last_transition"`
}
