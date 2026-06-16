package artemis

import "time"

// Priority levels for Artemis events.
const (
	PriorityCritical = "CRITICAL"
	PriorityHigh     = "HIGH"
	PriorityMedium   = "MEDIUM"
	PriorityLow      = "LOW"
)

// Event categories.
const (
	CategoryTelemetry = "TELEMETRY"
	CategoryParsed    = "PARSED"
	CategoryDerived   = "DERIVED"
)

// TelemetryState represents normalized real-time telemetry from JPL Horizons.
type TelemetryState struct {
	Timestamp    time.Time `json:"timestamp"`
	DistEarthKM  float64   `json:"distance_earth_km"`
	DistMoonKM   float64   `json:"distance_moon_km"`
	VelocityKMS  float64   `json:"velocity_km_s"`
	PositionX    float64   `json:"position_x_km"`
	PositionY    float64   `json:"position_y_km"`
	PositionZ    float64   `json:"position_z_km"`
	ApproachMoon bool      `json:"approaching_moon"`
	DataSource   string    `json:"data_source"`
}

// Event represents a structured Artemis II mission event.
type Event struct {
	Timestamp   time.Time `json:"timestamp"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Category    string    `json:"category"`
	Priority    string    `json:"priority"`
	Source      string    `json:"source"`
}

// BlogEntry represents a parsed NASA blog post.
type BlogEntry struct {
	Title    string
	Link     string
	PubDate  time.Time
	Content  string
	Category string
}

// HorizonsVectorResponse is the raw JSON from JPL Horizons VECTORS endpoint.
type HorizonsVectorResponse struct {
	Result    string `json:"result"`
	Signature struct {
		Version string `json:"version"`
		Source  string `json:"source"`
	} `json:"signature"`
}

// HorizonsObserverResponse is the raw JSON from JPL Horizons OBSERVER endpoint.
type HorizonsObserverResponse struct {
	Result    string `json:"result"`
	Signature struct {
		Version string `json:"version"`
		Source  string `json:"source"`
	} `json:"signature"`
}

// AU in kilometers.
const AUtoKM = 149597870.7

// NAIF spacecraft ID for Artemis II (Orion). Retained for when live tracking
// is reactivated; Artemis III will receive its own NAIF id once assigned.
const ArtemisIINAIF = "-1024"

// MissionStatus describes where a mission is in its lifecycle.
type MissionStatus int

const (
	// StatusUpcoming means the mission has not launched yet — show "coming soon".
	StatusUpcoming MissionStatus = iota
	// StatusActive means the mission is in flight — poll live telemetry + blog.
	StatusActive
	// StatusCompleted means the mission has ended — tracking disabled.
	StatusCompleted
)

// Mission describes the spaceflight mission the EventEngine tracks. Switching
// the tracked mission (e.g. from Artemis II to Artemis III) is a data change
// here, not a code change in the engine.
type Mission struct {
	Name           string        // e.g. "Artemis III"
	NAIF           string        // spacecraft id, assigned once in flight
	Status         MissionStatus // drives engine behavior
	ExpectedLaunch string        // human-readable launch window, e.g. "2027"
	LaunchTarget   time.Time     // approximate target date, drives reminder cadence
}

// CurrentMission returns the mission the engine currently tracks.
//
// Artemis II has concluded, so live telemetry polling is disabled. The engine
// now stands by for Artemis III (targeted 2027). When it launches, set
// Status to StatusActive and fill in NAIF to re-enable live tracking.
func CurrentMission() Mission {
	return Mission{
		Name:           "Artemis III",
		NAIF:           "", // assigned once the spacecraft is on its way
		Status:         StatusUpcoming,
		ExpectedLaunch: "2027",
		// Approximate target; refine as NASA firms up the date. Used only to
		// decide reminder cadence (monthly when far, weekly when near).
		LaunchTarget: time.Date(2027, time.June, 1, 0, 0, 0, 0, time.UTC),
	}
}
