package artemis

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/paulo5/astro-notifier/internal/models"
)

// EventEngine merges telemetry-derived and blog-parsed events, deduplicates,
// and produces notifications for the existing notifier system.
type EventEngine struct {
	telemetry *TelemetryClient
	feed      *LiveFeedParser

	// Track recently emitted event titles to avoid duplicates.
	recentTitles map[string]time.Time
}

// NewEventEngine creates an engine wired to the given data sources.
func NewEventEngine() *EventEngine {
	return &EventEngine{
		telemetry:    NewTelemetryClient(),
		feed:         NewLiveFeedParser(),
		recentTitles: make(map[string]time.Time),
	}
}

// Poll fetches all data sources and returns notifications ready for delivery.
// This is the single entry point called by the scheduler.
func (e *EventEngine) Poll() ([]models.Notification, error) {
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
