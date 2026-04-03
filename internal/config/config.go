package config

import "time"

// Config holds application-wide settings.
type Config struct {
	// PollInterval controls how often data sources are queried.
	PollInterval time.Duration

	// DefaultLatitude and DefaultLongitude are used for location-based queries.
	DefaultLatitude  float64
	DefaultLongitude float64
}

// Default returns a Config with sensible default values.
func Default() Config {
	return Config{
		PollInterval:     10 * time.Second,
		DefaultLatitude: 41.1579, // Portugal's latitude (Porto)
		DefaultLongitude: -8.6291, // Portugal's longitude (Porto)
	}
}
