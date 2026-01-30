package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/user/syncd/internal/config"
	"github.com/user/syncd/internal/daemon"
)

func main() {

	configPath := flag.String("config", "syncd.json", "path to config file")
	flag.Parse()

	// Load configuration
	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	log.Printf("Loaded config for device: %s", cfg.DeviceID)
	log.Printf("Repos: %d, Peers: %d", len(cfg.Repos), len(cfg.Peers))

	// Create daemon
	d, err := daemon.New(cfg)
	if err != nil {
		log.Fatalf("Failed to create daemon: %v", err)
	}

	// Setup signal handling
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigChan
		log.Println("Received shutdown signal")
		cancel()
	}()

	// Run daemon
	if err := d.Run(ctx); err != nil {
		log.Fatalf("Daemon error: %v", err)
	}
}
