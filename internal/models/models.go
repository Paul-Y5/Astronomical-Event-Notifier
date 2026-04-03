package models

// SunResponse represents the JSON response from the Sunrise-Sunset API.
type SunResponse struct {
	Results SunData `json:"results"`
	Status  string  `json:"status"`
}

// SunData holds sunrise, sunset, and related time information.
type SunData struct {
	Sunrise     string  `json:"sunrise"`
	Sunset      string  `json:"sunset"`
	SolarNoon   string  `json:"solar_noon"`
	DayLength   float64 `json:"day_length"`
	Twilight    string  `json:"civil_twilight_begin"`
	TwilightEnd string  `json:"civil_twilight_end"`
}

// MeteorShower holds data about an annual meteor shower.
type MeteorShower struct {
	Name       string
	Peak       string // e.g. "Aug 13"
	ActiveFrom string // e.g. "Jul 17"
	ActiveTo   string // e.g. "Aug 24"
	ZHR        int    // Zenithal Hourly Rate at peak
	Hemisphere string // "north", "south", or "both"
}

// MeteorShowerStatus is the result returned by the meteor shower checker.
type MeteorShowerStatus struct {
	Active   []MeteorShower
	Upcoming *MeteorShower // next shower within 30 days, if any
	DaysAway int           // days until upcoming shower peak
}

// Notification represents a message to be delivered to the user.
type Notification struct {
	Title   string
	Message string
	Source  string
}
