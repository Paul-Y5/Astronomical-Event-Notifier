package artemis

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/paulo5/astro-notifier/internal/models"
	"github.com/paulo5/astro-notifier/internal/platform/clock"
)

// Reminder cadence for an upcoming mission: monthly while it is far off,
// switching to weekly once launch is near.
const (
	monthlyReminder = 30 * 24 * time.Hour
	weeklyReminder  = 7 * 24 * time.Hour
	// nearLaunchWindow is how close to the target date we switch from monthly
	// to weekly reminders.
	nearLaunchWindow = 56 * 24 * time.Hour // ~8 weeks
)

// EventEngine merges telemetry-derived and blog-parsed events, deduplicates,
// and produces notifications for the existing notifier system. Its behavior is
// driven by the tracked mission's status.
type EventEngine struct {
	mission   Mission
	clock     clock.Clock
	telemetry *TelemetryClient // nil unless the mission is active
	feed      *LiveFeedParser  // nil unless the mission is active

	// lastAnnounced is when the upcoming-mission reminder was last emitted.
	// Zero means "never", so the first poll always announces.
	lastAnnounced time.Time

	// Track recently emitted event titles to avoid duplicates.
	recentTitles map[string]time.Time
}

// NewEventEngine creates an engine for the given mission, reading time from clk.
// Live data clients are only constructed when the mission is active, so an
// upcoming or completed mission performs no network I/O.
func NewEventEngine(m Mission, clk clock.Clock) *EventEngine {
	e := &EventEngine{
		mission:      m,
		clock:        clk,
		recentTitles: make(map[string]time.Time),
	}
	if m.Status == StatusActive {
		e.telemetry = NewTelemetryClient()
		e.feed = NewLiveFeedParser()
	}
	return e
}

// Poll returns notifications ready for delivery. It is the single entry point
// called by the scheduler. For an active mission it fetches live telemetry and
// blog events; for an upcoming mission it emits a "coming soon" reminder on a
// cadence (monthly when far, weekly when near launch); a completed mission
// stays silent.
func (e *EventEngine) Poll() ([]models.Notification, error) {
	if e.mission.Status == StatusActive {
		return e.pollActive()
	}
	if e.mission.Status != StatusUpcoming {
		return nil, nil
	}

	now := e.clock.Now()
	if !e.dueForReminder(now) {
		return nil, nil
	}
	e.lastAnnounced = now
	return []models.Notification{comingSoonNotification(e.mission, now)}, nil
}

// dueForReminder reports whether enough time has passed to re-announce the
// upcoming mission, given the current cadence.
func (e *EventEngine) dueForReminder(now time.Time) bool {
	if e.lastAnnounced.IsZero() {
		return true
	}
	return now.Sub(e.lastAnnounced) >= e.reminderInterval(now)
}

// reminderInterval is monthly while the launch is far off, weekly once it is
// within nearLaunchWindow of the target date.
func (e *EventEngine) reminderInterval(now time.Time) time.Duration {
	if !e.mission.LaunchTarget.IsZero() {
		if e.mission.LaunchTarget.Sub(now) <= nearLaunchWindow {
			return weeklyReminder
		}
	}
	return monthlyReminder
}

// comingSoonNotification announces a mission that has not launched yet,
// including an approximate countdown when a target date is known.
func comingSoonNotification(m Mission, now time.Time) models.Notification {
	when := m.ExpectedLaunch
	if when == "" {
		when = "a future date"
	}
	msg := fmt.Sprintf(
		"Live mission tracking is on standby until %s launches (targeted %s). "+
			"Artemis II has concluded, so its telemetry polling is disabled.",
		m.Name, when)
	if !m.LaunchTarget.IsZero() {
		if left := m.LaunchTarget.Sub(now); left > 0 {
			msg += fmt.Sprintf(" Approximately %s to go.", humanizeCountdown(left))
		}
	}
	return models.Notification{
		Title:   fmt.Sprintf("%s — Coming Soon", m.Name),
		Source:  "NASA Artemis Program",
		Message: msg,
	}
}

// humanizeCountdown renders a coarse, friendly time-remaining string.
func humanizeCountdown(d time.Duration) string {
	days := int(d.Hours() / 24)
	switch {
	case days >= 60:
		return fmt.Sprintf("~%d months", days/30)
	case days >= 14:
		return fmt.Sprintf("~%d weeks", days/7)
	case days >= 1:
		return fmt.Sprintf("~%d days", days)
	default:
		return "less than a day"
	}
}

// pollActive fetches live telemetry and blog events for an in-flight mission.
func (e *EventEngine) pollActive() ([]models.Notification, error) {
	var allEvents []Event
	var telemetryNote *models.Notification

	// 1. Fetch real telemetry from JPL Horizons.
	state, err := e.telemetry.Fetch()
	if err != nil {
		// Graceful degradation: continue with blog-only data.
		telemetryNote = &models.Notification{
			Title:   "Artemis II Telemetry",
			Source:  "JPL Horizons",
			Message: fmt.Sprintf("Telemetry unavailable: %v", err),
		}
	} else {
		telemetryNote = formatTelemetryNotification(state)
		// Collect derived events from telemetry.
		allEvents = append(allEvents, e.telemetry.DerivedEvents()...)
	}

	// 2. Fetch and parse NASA blog.
	entries, err := e.feed.FetchNewEntries()
	if err == nil && len(entries) > 0 {
		blogEvents := e.feed.ToEvents(entries)
		allEvents = append(allEvents, blogEvents...)
	}

	// 3. Deduplicate events.
	allEvents = e.deduplicate(allEvents)

	// 4. Sort by priority (highest first), then by time (newest first).
	sort.Slice(allEvents, func(i, j int) bool {
		ri := priorityRank(allEvents[i].Priority)
		rj := priorityRank(allEvents[j].Priority)
		if ri != rj {
			return ri > rj
		}
		return allEvents[i].Timestamp.After(allEvents[j].Timestamp)
	})

	// 5. Build notifications.
	notifications := []models.Notification{}

	// Always include telemetry status.
	if telemetryNote != nil {
		notifications = append(notifications, *telemetryNote)
	}

	// Add event notifications (max 3 per poll to avoid spam).
	limit := 3
	if len(allEvents) < limit {
		limit = len(allEvents)
	}
	for _, ev := range allEvents[:limit] {
		notifications = append(notifications, models.Notification{
			Title:   fmt.Sprintf("Artemis II [%s] %s", ev.Priority, ev.Title),
			Source:  fmt.Sprintf("%s (%s)", ev.Source, ev.Category),
			Message: ev.Description,
		})
	}

	return notifications, nil
}

// deduplicate removes events with similar titles within a 30-minute window.
func (e *EventEngine) deduplicate(events []Event) []Event {
	now := time.Now().UTC()

	// Clean old entries from recent cache.
	for title, t := range e.recentTitles {
		if now.Sub(t) > 30*time.Minute {
			delete(e.recentTitles, title)
		}
	}

	var unique []Event
	for _, ev := range events {
		key := normalizeTitle(ev.Title)
		if _, seen := e.recentTitles[key]; seen {
			continue
		}
		e.recentTitles[key] = now
		unique = append(unique, ev)
	}
	return unique
}

// normalizeTitle reduces a title to a dedup-friendly key.
func normalizeTitle(s string) string {
	s = strings.ToLower(s)
	s = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == ' ' {
			return r
		}
		return -1
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

// formatTelemetryNotification builds a human-readable notification from state.
func formatTelemetryNotification(s *TelemetryState) *models.Notification {
	moonDir := "receding from"
	if s.ApproachMoon {
		moonDir = "approaching"
	}

	msg := fmt.Sprintf(
		"Earth: %s km | Moon: %s km (%s) | Speed: %.2f km/s | Pos: [%.0f, %.0f, %.0f] km",
		formatLargeNumber(s.DistEarthKM),
		formatLargeNumber(s.DistMoonKM),
		moonDir,
		s.VelocityKMS,
		s.PositionX, s.PositionY, s.PositionZ,
	)

	return &models.Notification{
		Title:   "Artemis II Telemetry",
		Source:  s.DataSource,
		Message: msg,
	}
}

// formatLargeNumber adds thousand separators.
func formatLargeNumber(n float64) string {
	n = math.Round(n)
	s := fmt.Sprintf("%.0f", n)
	if len(s) <= 3 {
		return s
	}

	var result strings.Builder
	remainder := len(s) % 3
	if remainder > 0 {
		result.WriteString(s[:remainder])
	}
	for i := remainder; i < len(s); i += 3 {
		if result.Len() > 0 {
			result.WriteByte(',')
		}
		result.WriteString(s[i : i+3])
	}
	return result.String()
}
