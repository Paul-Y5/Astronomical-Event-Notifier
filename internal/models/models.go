package models

// ISSResponse represents the JSON response from the ISS location API.
type ISSResponse struct {
	Message   string      `json:"message"`
	Timestamp int64       `json:"timestamp"`
	Position  ISSPosition `json:"iss_position"`
}

// ISSPosition holds the latitude and longitude of the ISS.
type ISSPosition struct {
	Latitude  string `json:"latitude"`
	Longitude string `json:"longitude"`
}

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

// NEOFeedResponse is the top-level response from the NASA NEO API.
type NEOFeedResponse struct {
	NearEarthObjects map[string][]NEORawObject `json:"near_earth_objects"`
}

// NEORawObject represents a single asteroid from the API response.
type NEORawObject struct {
	Name          string `json:"name"`
	Hazardous     bool   `json:"is_potentially_hazardous_asteroid"`
	Diameter      struct {
		Meters struct {
			Min float64 `json:"estimated_diameter_min"`
			Max float64 `json:"estimated_diameter_max"`
		} `json:"meters"`
	} `json:"estimated_diameter"`
	CloseApproach []struct {
		CloseApproachDate string `json:"close_approach_date"`
		RelativeVelocity  struct {
			KmPerHour string `json:"kilometers_per_hour"`
		} `json:"relative_velocity"`
		MissDistance struct {
			Kilometers string `json:"kilometers"`
		} `json:"miss_distance"`
	} `json:"close_approach_data"`
}

// NEObject is a simplified near-earth object for display.
type NEObject struct {
	Name         string
	Hazardous    bool
	DiameterMinM float64
	DiameterMaxM float64
	MissDistKM   string
	Velocity     string
	ApproachDate string
}

// Notification represents a message to be delivered to the user.
type Notification struct {
	Title   string
	Message string
	Source  string
}
