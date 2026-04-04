package main

import (
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/paulo5/astro-notifier/internal/config"
	"github.com/paulo5/astro-notifier/internal/scheduler"
)

func main() {
	fmt.Println("===========================================")
	fmt.Println("       Astronomy Event Notifier")
	fmt.Println("===========================================")
	fmt.Println()

	cfg := config.Default()

	// Detect location dynamically via IP geolocation.
	if err := config.DetectLocation(&cfg); err != nil {
		log.Printf("Geolocation failed, using defaults: %v", err)
	} else {
		log.Printf("Location detected: %s, %s", cfg.City, cfg.Country)
	}

	log.Printf("Coordinates: %.4f, %.4f | Timezone: %s",
		cfg.DefaultLatitude, cfg.DefaultLongitude, cfg.Timezone)

	sched := scheduler.New(cfg)

	// Handle graceful shutdown on SIGINT / SIGTERM.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigCh
		fmt.Println("\nShutting down gracefully...")
		sched.Stop()
	}()

	sched.Start()
}
