package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/paulo5/astro-notifier/internal/config"
	"github.com/paulo5/astro-notifier/internal/detection"
	"github.com/paulo5/astro-notifier/internal/models"
	"github.com/paulo5/astro-notifier/internal/notifier"
	"github.com/paulo5/astro-notifier/internal/observation"
	"github.com/paulo5/astro-notifier/internal/pipeline"
	"github.com/paulo5/astro-notifier/internal/platform/bus"
	"github.com/paulo5/astro-notifier/internal/platform/clock"
	"github.com/paulo5/astro-notifier/internal/scheduler"
	"github.com/paulo5/astro-notifier/internal/store"
	"github.com/paulo5/astro-notifier/internal/store/sqlite"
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

	// --- Composition root: construct adapters and inject dependencies. ---
	//
	// Producers publish to the bus; consumers subscribe. Delivery prints
	// notifications; the recorder persists them. Adding channels or producers
	// later means adding adapters here, not changing existing components.
	clk := clock.New()
	eventBus := bus.New()

	// Event store (best-effort: the app still runs if persistence is down).
	var repo store.Repository
	if r, err := sqlite.Open(cfg.DatabasePath); err != nil {
		log.Printf("event store unavailable, continuing without history: %v", err)
	} else {
		repo = r
		log.Printf("event store: %s", cfg.DatabasePath)
	}

	var consumers sync.WaitGroup

	// Delivery consumer: subscribe to the bus and forward to the notifier.
	deliver := notifier.NewConsole()
	deliveries, unsubDeliver := eventBus.Subscribe(64)
	consumers.Add(1)
	go func() {
		defer consumers.Done()
		for n := range deliveries {
			if err := deliver.Send(n); err != nil {
				log.Printf("notification delivery error: %v", err)
			}
		}
	}()

	// Recorder consumer: persist every notification as an event.
	var unsubRecord func()
	if repo != nil {
		var records <-chan models.Notification
		records, unsubRecord = eventBus.Subscribe(64)
		consumers.Add(1)
		go func() {
			defer consumers.Done()
			for n := range records {
				if _, err := repo.Save(context.Background(), store.EventFromNotification(n, clk.Now())); err != nil {
					log.Printf("event store write error: %v", err)
				}
			}
		}()
	}

	sched := scheduler.New(cfg, eventBus, clk)

	// Observation pipeline (capture → detect → publish). Off by default; when
	// enabled it runs against a synthetic moving-object source until a real
	// camera adapter exists. It publishes candidates onto the same bus, so they
	// flow to the delivery and recording consumers like any other source.
	pipeCtx, stopPipe := context.WithCancel(context.Background())
	var pipe sync.WaitGroup
	if cfg.ObservationDemo {
		src := observation.NewSyntheticSource(observation.SyntheticConfig{
			Name: "demo-cam", Width: 320, Height: 240, ObjectValue: 255, ObjectSize: 3,
			Background: 6, StartX: 10, StartY: 120, StepX: 12, Interval: 2 * time.Second,
		})
		det := detection.NewMotionDetector()
		p := pipeline.New(src, det, eventBus, 8)
		log.Printf("observation: demo pipeline enabled (%s)", src.Info().Name)
		pipe.Add(1)
		go func() {
			defer pipe.Done()
			if err := p.Run(pipeCtx); err != nil && err != context.Canceled {
				log.Printf("observation pipeline stopped: %v", err)
			}
		}()
	}

	// Handle graceful shutdown on SIGINT / SIGTERM.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigCh
		fmt.Println("\nShutting down gracefully...")
		stopPipe()
		sched.Stop()
	}()

	sched.Start()

	// Scheduler has returned (shutdown): stop the pipeline and consumers, then
	// close resources.
	stopPipe()
	pipe.Wait()
	unsubDeliver()
	if unsubRecord != nil {
		unsubRecord()
	}
	consumers.Wait()
	eventBus.Close()
	if repo != nil {
		if err := repo.Close(); err != nil {
			log.Printf("event store close error: %v", err)
		}
	}
}
