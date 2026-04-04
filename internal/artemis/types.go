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
	Timestamp     time.Time `json:"timestamp"`
	DistEarthKM   float64   `json:"distance_earth_km"`
	DistMoonKM    float64   `json:"distance_moon_km"`
	VelocityKMS   float64   `json:"velocity_km_s"`
	PositionX     float64   `json:"position_x_km"`
	PositionY     float64   `json:"position_y_km"`
	PositionZ     float64   `json:"position_z_km"`
	ApproachMoon  bool      `json:"approaching_moon"`
	DataSource    string    `json:"data_source"`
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
	Title     string
	Link      string
	PubDate   time.Time
	Content   string
	Category  string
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

// NAIF spacecraft ID for Artemis II (Orion).
const ArtemisIINAIF = "-1024"
