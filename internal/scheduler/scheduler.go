package scheduler

import (
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/paulo5/astro-notifier/internal/api"
	"github.com/paulo5/astro-notifier/internal/config"
	"github.com/paulo5/astro-notifier/internal/models"
	"github.com/paulo5/astro-notifier/internal/notifier"
)

// Scheduler orchestrates periodic data fetching and notification delivery.
type Scheduler struct {
	cfg      config.Config
	sun      *api.SunClient
	meteor   *api.MeteorShowerClient
	notifier *notifier.Notifier
	stopCh   chan struct{}
}

// New creates a Scheduler with the given configuration.
func New(cfg config.Config) *Scheduler {
	return &Scheduler{
		cfg:      cfg,
		sun:      api.NewSunClient(),
		meteor:   api.NewMeteorShowerClient(),
		notifier: notifier.New(),
		stopCh:   make(chan struct{}),
	}
}

// Start begins the periodic polling loop. It blocks until Stop is called
// or the stop channel is closed.
func (s *Scheduler) Start() {
	log.Printf("Scheduler started — polling every %s", s.cfg.PollInterval)

	// Run once immediately, then on each tick.
	s.poll()

	ticker := time.NewTicker(s.cfg.PollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			s.poll()
		case <-s.stopCh:
			log.Println("Scheduler stopped")
			return
		}
	}
}

// Stop signals the scheduler to shut down gracefully.
func (s *Scheduler) Stop() {
	close(s.stopCh)
}

// poll fetches all data sources concurrently and delivers notifications.
func (s *Scheduler) poll() {
	var wg sync.WaitGroup
	notifications := make(chan models.Notification, 2)

	wg.Add(2)

	// Fetch sunrise/sunset concurrently.
	go func() {
		defer wg.Done()
		data, err := s.sun.FetchSunTimes(s.cfg.DefaultLatitude, s.cfg.DefaultLongitude)
		if err != nil {
			log.Printf("Sun times fetch error: %v", err)
			return
		}
		sunrise := formatTime(data.Results.Sunrise)
		sunset := formatTime(data.Results.Sunset)
		dayLen := formatDuration(data.Results.DayLength)

		notifications <- models.Notification{
			Title:  "Sunrise & Sunset Times",
			Source: "Sunrise-Sunset API",
			Message: fmt.Sprintf(
				"Sunrise: %s | Sunset: %s | Day length: %s",
				sunrise, sunset, dayLen,
			),
		}
	}()

	// Fetch meteor shower status concurrently.
	go func() {
		defer wg.Done()
		status, err := s.meteor.FetchStatus(s.cfg.DefaultLatitude)
		if err != nil {
			log.Printf("Meteor shower fetch error: %v", err)
			return
		}

		var msg string
		if len(status.Active) > 0 {
			names := make([]string, len(status.Active))
			for i, sh := range status.Active {
				names[i] = fmt.Sprintf("%s (ZHR ~%d, peak %s)", sh.Name, sh.ZHR, sh.Peak)
			}
			msg = fmt.Sprintf("Active: %s", joinStrings(names))
		} else {
			msg = "No active showers right now."
		}
		if status.Upcoming != nil {
			note := api.HemisphereNote(*status.Upcoming, s.cfg.DefaultLatitude)
			msg += fmt.Sprintf(" | Next: %s on %s (%d days away, ZHR ~%d, %s)",
				status.Upcoming.Name, status.Upcoming.Peak,
				status.DaysAway, status.Upcoming.ZHR, note)
		}

		notifications <- models.Notification{
			Title:   "Meteor Shower Status",
			Source:  "IMO Annual Meteor Shower Calendar",
			Message: msg,
		}
	}()

	// Close the channel once all goroutines finish.
	go func() {
		wg.Wait()
		close(notifications)
	}()

	// Deliver all collected notifications.
	for n := range notifications {
		s.notifier.Send(n)
	}
}

func joinStrings(ss []string) string {
	return strings.Join(ss, "; ")
}

// formatTime parses an ISO 8601 timestamp and returns "15:04" in the local timezone.
func formatTime(iso string) string {
	t, err := time.Parse(time.RFC3339, iso)
	if err != nil {
		return iso
	}
	return t.Local().Format("15:04")
}

// formatDuration converts seconds into "Xh Ym" format.
func formatDuration(seconds float64) string {
	d := time.Duration(seconds) * time.Second
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	return fmt.Sprintf("%dh %dm", h, m)
}
