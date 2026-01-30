package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// RepoConfig defines a single repository to manage
type RepoConfig struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// PeerConfig defines a remote peer
type PeerConfig struct {
	Name    string `json:"name"`
	Host    string `json:"host"` // Tailscale hostname or IP
	SSHUser string `json:"ssh_user"`
	SSHKey  string `json:"ssh_key"` // Path to private key
}

// Config is the main daemon configuration
type Config struct {
	DeviceID        string        `json:"device_id"`
	Repos           []RepoConfig  `json:"repos"`
	Peers           []PeerConfig  `json:"peers"`
	APIPort         int           `json:"api_port"`
	DebounceDuration time.Duration `json:"debounce_ms"`
	SyncIntervalMin  int           `json:"sync_interval_minutes"`
	IgnorePatterns   []string      `json:"ignore_patterns"`
}

// DefaultConfig returns sensible defaults
func DefaultConfig() *Config {
	return &Config{
		DeviceID:        "",
		Repos:           []RepoConfig{},
		Peers:           []PeerConfig{},
		APIPort:         7123,
		DebounceDuration: 2 * time.Second,
		SyncIntervalMin:  15,
		IgnorePatterns: []string{
			".git",
			"*.swp",
			"*.swo",
			"*~",
			".DS_Store",
			"*.tmp",
		},
	}
}

// Load reads configuration from a JSON file
func Load(path string) (*Config, error) {
	cfg := DefaultConfig()

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config: %w", err)
	}

	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}

	if cfg.DeviceID == "" {
		return nil, fmt.Errorf("device_id is required")
	}

	// Expand paths
	for i := range cfg.Repos {
		cfg.Repos[i].Path = expandPath(cfg.Repos[i].Path)
	}
	for i := range cfg.Peers {
		cfg.Peers[i].SSHKey = expandPath(cfg.Peers[i].SSHKey)
	}

	return cfg, nil
}

func expandPath(path string) string {
	if len(path) > 0 && path[0] == '~' {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, path[1:])
	}
	return path
}
