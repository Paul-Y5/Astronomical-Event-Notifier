package scheduler

import (
	"context"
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
	"github.com/paulo5/astro-notifier/internal/platform/bus"
	"github.com/paulo5/astro-notifier/internal/platform/clock"
)

// Scheduler orchestrates periodic data fetching and publishes results to the
// event bus. Each data source has its own poll interval. The scheduler no
// longer knows how notifications are delivered — consumers subscribe to the
// bus for that.
type Scheduler struct {
	cfg     config.Config
	iss     *api.ISSClient
	sun     *api.SunClient
	neo     *api.NEOClient
	meteor  *api.MeteorShowerClient
	artemis *artemis.EventEngine
	bus     bus.Bus
	clock   clock.Clock
	loc     *time.Location

	ctx    context.Context
	cancel context.CancelFunc
	stopCh chan struct{}

	// Last fetch timestamps per source.
	lastISS     time.Time
	lastSun     time.Time
	lastNEO     time.Time
	lastMeteor  time.Time
	lastArtemis time.Time
}

// New creates a Scheduler with the given configuration, publishing to b and
// reading time from clk. Passing the bus and clock in (rather than
// constructing them) keeps the scheduler testable and free of delivery
// concerns.
func New(cfg config.Config, b bus.Bus, clk clock.Clock) *Scheduler {
	loc, err := time.LoadLocation(cfg.Timezone)
	if err != nil {
		log.Printf("Timezone %q not found, using Local", cfg.Timezone)
		loc = time.Local
	}

	ctx, cancel := context.WithCancel(context.Background())
	return &Scheduler{
		cfg:     cfg,
		iss:     api.NewISSClient(),
		sun:     api.NewSunClient(),
		neo:     api.NewNEOClient(),
		meteor:  api.NewMeteorShowerClient(),
		artemis: artemis.NewEventEngine(artemis.CurrentMission(), clk),
		bus:     b,
		clock:   clk,
		loc:     loc,
		ctx:     ctx,
		cancel:  cancel,
		stopCh:  make(chan struct{}),
	}
}

// Start begins the periodic polling loop.
func (s *Scheduler) Start() {
	log.Printf("Scheduler started — tick every %s", s.cfg.TickInterval)
	log.Printf("  ISS: every %s | Sun: every %s | NEO: every %s | Meteor: every %s | Artemis: every %s",
		s.cfg.ISSInterval, s.cfg.SunInterval, s.cfg.NEOInterval,
		s.cfg.MeteorInterval, s.cfg.ArtemisInterval)

	// Run all sources once immediately.
	s.pollAll()

	ticker := time.NewTicker(s.cfg.TickInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			s.pollDue()
		case <-s.stopCh:
			log.Println("Scheduler stopped")
			return
		}
	}
}

// Stop signals the scheduler to shut down gracefully.
func (s *Scheduler) Stop() {
	s.cancel()
	close(s.stopCh)
}

// publish hands a notification to the bus. It never blocks the scheduler.
func (s *Scheduler) publish(n models.Notification) {
	s.bus.Publish(s.ctx, n)
}

// pollAll runs every source (used on startup).
func (s *Scheduler) pollAll() {
	now := s.clock.Now()
	s.lastISS = now
	s.lastSun = now
	s.lastNEO = now
	s.lastMeteor = now
	s.lastArtemis = now

	var wg sync.WaitGroup
	notifications := make(chan models.Notification, 10)
	wg.Add(5)
	go func() { defer wg.Done(); s.fetchISS(notifications) }()
	go func() { defer wg.Done(); s.fetchSun(notifications) }()
	go func() { defer wg.Done(); s.fetchNEO(notifications) }()
	go func() { defer wg.Done(); s.fetchMeteor(notifications) }()
	go func() { defer wg.Done(); s.fetchArtemis(notifications) }()
	go func() { wg.Wait(); close(notifications) }()
	for n := range notifications {
		s.publish(n)
	}
}

// pollDue runs only the sources whose interval has elapsed.
func (s *Scheduler) pollDue() {
	now := s.clock.Now()

	type fetchFunc func(chan<- models.Notification)
	var tasks []fetchFunc

	if now.Sub(s.lastISS) >= s.cfg.ISSInterval {
		s.lastISS = now
		tasks = append(tasks, s.fetchISS)
	}
	if now.Sub(s.lastSun) >= s.cfg.SunInterval {
		s.lastSun = now
		tasks = append(tasks, s.fetchSun)
	}
	if now.Sub(s.lastNEO) >= s.cfg.NEOInterval {
		s.lastNEO = now
		tasks = append(tasks, s.fetchNEO)
	}
	if now.Sub(s.lastMeteor) >= s.cfg.MeteorInterval {
		s.lastMeteor = now
		tasks = append(tasks, s.fetchMeteor)
	}
	if now.Sub(s.lastArtemis) >= s.cfg.ArtemisInterval {
		s.lastArtemis = now
		tasks = append(tasks, s.fetchArtemis)
	}

	if len(tasks) == 0 {
		return
	}

	var wg sync.WaitGroup
	notifications := make(chan models.Notification, 10)
	wg.Add(len(tasks))
	for _, fn := range tasks {
		go func(f fetchFunc) {
			defer wg.Done()
			f(notifications)
		}(fn)
	}
	go func() { wg.Wait(); close(notifications) }()
	for n := range notifications {
		s.publish(n)
	}
}

// --- Individual fetch functions ---

func (s *Scheduler) fetchISS(ch chan<- models.Notification) {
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

	// ISS orbits at ~7.66 km/s, period ~92 min.
	etaMin := dist / (7.66 * 60)
	var passNote string
	if dist < 2000 {
		passNote = "Passing your area now!"
	} else if etaMin < 92 {
		passNote = fmt.Sprintf("Could be near your area in ~%.0f min (next orbit)", etaMin)
	} else {
		passNote = "Not near your area this orbit"
	}

	ch <- models.Notification{
		Title:  "ISS Position Update",
		Source: "Open Notify API (every 5 min)",
		Message: fmt.Sprintf("Lat: %s | Lng: %s | %s | %s",
			data.Position.Latitude, data.Position.Longitude,
			proximity, passNote),
	}
}

func (s *Scheduler) fetchSun(ch chan<- models.Notification) {
	data, err := s.sun.FetchSunTimes(s.cfg.DefaultLatitude, s.cfg.DefaultLongitude)
	if err != nil {
		log.Printf("Sun times fetch error: %v", err)
		return
	}

	sunrise := formatTime(data.Results.Sunrise, s.loc)
	sunset := formatTime(data.Results.Sunset, s.loc)
	dayLen := formatDuration(data.Results.DayLength)
	localNow := time.Now().In(s.loc).Format("15:04 (MST)")

	ch <- models.Notification{
		Title:  "Sunrise & Sunset Times",
		Source: "Sunrise-Sunset API (daily)",
		Message: fmt.Sprintf("Local time: %s | Sunrise: %s | Sunset: %s | Day length: %s",
			localNow, sunrise, sunset, dayLen),
	}
}

func (s *Scheduler) fetchNEO(ch chan<- models.Notification) {
	objects, err := s.neo.FetchClosestApproaches()
	if err != nil {
		log.Printf("NEO fetch error: %v", err)
		return
	}
	if len(objects) == 0 {
		ch <- models.Notification{
			Title:   "Near-Earth Asteroids",
			Source:  "NASA NEO API (every 12h)",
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
	ch <- models.Notification{
		Title:   "Near-Earth Asteroids",
		Source:  "NASA NEO API (every 12h)",
		Message: joinStrings(parts),
	}
}

func (s *Scheduler) fetchMeteor(ch chan<- models.Notification) {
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

	ch <- models.Notification{
		Title:   "Meteor Shower Status",
		Source:  "IMO Calendar (daily)",
		Message: msg,
	}
}

func (s *Scheduler) fetchArtemis(ch chan<- models.Notification) {
	notes, err := s.artemis.Poll()
	if err != nil {
		log.Printf("Artemis II fetch error: %v", err)
		return
	}
	for _, n := range notes {
		ch <- n
	}
}

// --- Helpers ---

func joinStrings(ss []string) string {
	return strings.Join(ss, "; ")
}

func formatTime(iso string, loc *time.Location) string {
	t, err := time.Parse(time.RFC3339, iso)
	if err != nil {
		return iso
	}
	return t.In(loc).Format("15:04")
}

func formatDuration(seconds float64) string {
	d := time.Duration(seconds) * time.Second
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	return fmt.Sprintf("%dh %dm", h, m)
}

func haversineKM(lat1, lon1, lat2, lon2 float64) float64 {
	const R = 6371.0
	dLat := (lat2 - lat1) * math.Pi / 180
	dLon := (lon2 - lon1) * math.Pi / 180
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*math.Pi/180)*math.Cos(lat2*math.Pi/180)*
			math.Sin(dLon/2)*math.Sin(dLon/2)
	return R * 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}
