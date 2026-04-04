package scheduler

import (
	"fmt"
	"log"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/paulo5/astro-notifier/internal/api"
	"github.com/paulo5/astro-notifier/internal/artemis"
	"github.com/paulo5/astro-notifier/internal/config"
	"github.com/paulo5/astro-notifier/internal/models"
	"github.com/paulo5/astro-notifier/internal/notifier"
)

// Scheduler orchestrates periodic data fetching and notification delivery.
type Scheduler struct {
	cfg      config.Config
	iss      *api.ISSClient
	sun      *api.SunClient
	neo      *api.NEOClient
	meteor   *api.MeteorShowerClient
	artemis  *artemis.EventEngine
	notifier *notifier.Notifier
	stopCh   chan struct{}
}

// New creates a Scheduler with the given configuration.
func New(cfg config.Config) *Scheduler {
	return &Scheduler{
		cfg:      cfg,
		iss:      api.NewISSClient(),
		sun:      api.NewSunClient(),
		neo:      api.NewNEOClient(),
		meteor:   api.NewMeteorShowerClient(),
		artemis:  artemis.NewEventEngine(),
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
	notifications := make(chan models.Notification, 8) // extra capacity for Artemis events

	wg.Add(5)

	// Fetch ISS position concurrently.
	go func() {
		defer wg.Done()
		data, err := s.iss.FetchPosition()
		if err != nil {
			log.Printf("ISS fetch error: %v", err)
			return
		}

		issLat, _ := strconv.ParseFloat(data.Position.Latitude, 64)
		issLng, _ := strconv.ParseFloat(data.Position.Longitude, 64)
		dist := haversineKM(s.cfg.DefaultLatitude, s.cfg.DefaultLongitude, issLat, issLng)

		proximity := fmt.Sprintf("%.0f km from you", dist)
		if dist < 500 {
			proximity += " — OVERHEAD NOW! Look up!"
		} else if dist < 2000 {
			proximity += " — nearby, may be visible!"
		}

		// Estimate next pass: ISS orbits at ~7.66 km/s (~27600 km/h), period ~92 min.
		// Rough ETA based on current distance.
		etaMin := dist / (7.66 * 60) // distance / (km/s * 60s)
		var passNote string
		if dist < 2000 {
			passNote = "Passing your area now!"
		} else if etaMin < 92 {
			passNote = fmt.Sprintf("Could be near your area in ~%.0f min (next orbit)", etaMin)
		} else {
			passNote = "Not near your area this orbit"
		}

		notifications <- models.Notification{
			Title:  "ISS Position Update",
			Source: "Open Notify API",
			Message: fmt.Sprintf(
				"Lat: %s | Lng: %s | %s | %s",
				data.Position.Latitude, data.Position.Longitude,
				proximity, passNote,
			),
		}
	}()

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

	// Fetch near-earth asteroids concurrently.
	go func() {
		defer wg.Done()
		objects, err := s.neo.FetchClosestApproaches()
		if err != nil {
			log.Printf("NEO fetch error: %v", err)
			return
		}
		if len(objects) == 0 {
			notifications <- models.Notification{
				Title:   "Near-Earth Asteroids",
				Source:  "NASA NEO API",
				Message: "No close approaches today.",
			}
			return
		}
		parts := make([]string, len(objects))
		for i, o := range objects {
			hazard := ""
			if o.Hazardous {
				hazard = " [HAZARDOUS]"
			}
			parts[i] = fmt.Sprintf("%s%s — %.0f-%.0fm dia, %s km away, %s km/h",
				o.Name, hazard, o.DiameterMinM, o.DiameterMaxM, o.MissDistKM, o.Velocity)
		}
		notifications <- models.Notification{
			Title:   "Near-Earth Asteroids",
			Source:  "NASA NEO API",
			Message: joinStrings(parts),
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

	// Fetch Artemis II mission data (telemetry + blog events).
	go func() {
		defer wg.Done()
		notes, err := s.artemis.Poll()
		if err != nil {
			log.Printf("Artemis II fetch error: %v", err)
			return
		}
		for _, n := range notes {
			notifications <- n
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

// haversineKM returns the great-circle distance in km between two coordinates.
func haversineKM(lat1, lon1, lat2, lon2 float64) float64 {
	const R = 6371.0 // Earth radius in km
	dLat := (lat2 - lat1) * math.Pi / 180
	dLon := (lon2 - lon1) * math.Pi / 180
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*math.Pi/180)*math.Cos(lat2*math.Pi/180)*
			math.Sin(dLon/2)*math.Sin(dLon/2)
	return R * 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}
