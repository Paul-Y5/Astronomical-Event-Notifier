package config

import "time"

// Config holds application-wide settings.
type Config struct {
	// TickInterval is the base scheduler loop interval (should be <= shortest source interval).
	TickInterval time.Duration

	// Per-source poll intervals.
	ISSInterval     time.Duration // ISS position updates
	SunInterval     time.Duration // Sunrise/sunset + local time
	NEOInterval     time.Duration // Near-earth asteroids
	MeteorInterval  time.Duration // Meteor shower status
	ArtemisInterval time.Duration // Artemis II telemetry + blog

	// DefaultLatitude and DefaultLongitude are used for location-based queries.
	DefaultLatitude  float64
	DefaultLongitude float64

	// Timezone for displaying local time (IANA name).
	Timezone string

	// City and Country detected from geolocation.
	City    string
	Country string

	// DatabasePath is where the SQLite event store lives.
	DatabasePath string

	// ObservationDemo, when true, runs the capture→detect pipeline against a
	// synthetic moving-object source (no hardware) so the detection path can be
	// exercised end-to-end. Off by default; a real camera adapter replaces the
	// synthetic source later.
	ObservationDemo bool
}

// Default returns a Config with sensible default values.
func Default() Config {
	return Config{
		TickInterval:     1 * time.Minute,
		ISSInterval:      5 * time.Minute,
		SunInterval:      24 * time.Hour,
		NEOInterval:      12 * time.Hour,
		MeteorInterval:   24 * time.Hour,
		ArtemisInterval:  10 * time.Minute,
		DefaultLatitude:  41.1579, // Porto, Portugal
		DefaultLongitude: -8.6291,
		Timezone:         "Europe/Lisbon",
		DatabasePath:     "astro-events.db",
		ObservationDemo:  false,
	}
}
