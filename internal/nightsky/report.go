// Package nightsky runs the Python program of the same name, which does every
// astronomical calculation, and reads its reports. The shape of the reports is
// fixed by the schemas in contract/.
package nightsky

import "time"

// SchemaVersion is the version of the contract these types follow.
const SchemaVersion = 1

// Interval is a period of time.
type Interval struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

// Contains reports whether t is within the interval, excluding its end.
func (i Interval) Contains(t time.Time) bool {
	return !t.Before(i.Start) && t.Before(i.End)
}

// Location is where a report was calculated for.
type Location struct {
	Latitude    float64 `json:"latitude"`
	Longitude   float64 `json:"longitude"`
	Timezone    string  `json:"timezone"`
	Name        *string `json:"name"`
	Approximate bool    `json:"approximate"`
}

// Zone returns the time zone of the place.
func (l Location) Zone() *time.Location {
	if zone, err := time.LoadLocation(l.Timezone); err == nil {
		return zone
	}
	return time.Local
}

// NightReport describes one night, from solar noon to solar noon.
type NightReport struct {
	SchemaVersion int           `json:"schema_version"`
	GeneratedAt   time.Time     `json:"generated_at"`
	NightOf       string        `json:"night_of"`
	Night         Interval      `json:"night"`
	Location      Location      `json:"location"`
	Sun           Sun           `json:"sun"`
	Darkness      []Interval    `json:"darkness"`
	Moon          Moon          `json:"moon"`
	Moonless      []Interval    `json:"moonless"`
	Clouds        Clouds        `json:"clouds"`
	Verdict       Verdict       `json:"verdict"`
	ISS           ISS           `json:"iss"`
	Horizon       Horizon       `json:"horizon"`
	SkyBrightness SkyBrightness `json:"sky_brightness"`
	Showers       []Shower      `json:"showers"`
}

// Sun holds sunset and sunrise; nil when they do not happen.
type Sun struct {
	Sets  *time.Time `json:"sets"`
	Rises *time.Time `json:"rises"`
}

// Moon describes the Moon during the night.
type Moon struct {
	Phase        string     `json:"phase"`
	Illumination int        `json:"illumination"`
	Rises        *time.Time `json:"rises"`
	Sets         *time.Time `json:"sets"`
}

// Clouds is the hourly forecast, or the reason there is none.
type Clouds struct {
	Status string      `json:"status"`
	Reason *string     `json:"reason"`
	Hourly []CloudHour `json:"hourly"`
}

// Available reports whether there is a forecast.
func (c Clouds) Available() bool { return c.Status == "ok" }

// CloudHour is the cloud cover at one moment.
type CloudHour struct {
	At      time.Time `json:"at"`
	Percent int       `json:"percent"`
}

// Verdict says whether the night is worth it: good, fair, poor or unknown.
type Verdict struct {
	Value      string    `json:"value"`
	BestPeriod *Interval `json:"best_period"`
	Reasons    []string  `json:"reasons"`
}

// ISS holds the visible passes of the space station, or why they are unknown.
type ISS struct {
	Status string  `json:"status"`
	Reason *string `json:"reason"`
	Passes []Pass  `json:"passes"`
}

// Available reports whether passes could be predicted.
func (i ISS) Available() bool { return i.Status == "ok" }

// Pass is one visible pass.
type Pass struct {
	Start    time.Time `json:"start"`
	Highest  time.Time `json:"highest"`
	End      time.Time `json:"end"`
	Altitude int       `json:"altitude"`
	From     string    `json:"from"`
	To       string    `json:"to"`
}

// Horizon says how high the hills rise around the place, or why that is unknown.
type Horizon struct {
	Status string  `json:"status"`
	Reason *string `json:"reason"`
	Hills  []Hill  `json:"hills"`
}

// Available reports whether hills were taken into account.
func (h Horizon) Available() bool { return h.Status == "ok" }

// Hill is the highest terrain around one compass direction, in degrees.
type Hill struct {
	Direction string `json:"direction"`
	Altitude  int    `json:"altitude"`
}

// SkyBrightness is how bright the sky is straight up, by the light pollution
// atlas, in magnitudes per square arcsecond. Higher is darker.
type SkyBrightness struct {
	Status      string   `json:"status"`
	Reason      *string  `json:"reason"`
	Magnitude   *float64 `json:"magnitude"`
	Description *string  `json:"description"`
}

// Shower is a meteor shower active during the night.
type Shower struct {
	Name     string    `json:"name"`
	Peak     time.Time `json:"peak"`
	ZHR      int       `json:"zhr"`
	BestTime time.Time `json:"best_time"`
	Altitude int       `json:"altitude"`
}

// CloudsAt returns the forecast for the hour nearest to t. It reports false
// when there is no forecast within an hour of t.
func (r *NightReport) CloudsAt(t time.Time) (percent int, ok bool) {
	if !r.Clouds.Available() {
		return 0, false
	}
	nearest := time.Hour + 1
	for _, hour := range r.Clouds.Hourly {
		if gap := hour.At.Sub(t).Abs(); gap < nearest {
			nearest, percent, ok = gap, hour.Percent, true
		}
	}
	return percent, ok
}

// PlanetsReport lists the planets of one calendar year.
type PlanetsReport struct {
	SchemaVersion int       `json:"schema_version"`
	GeneratedAt   time.Time `json:"generated_at"`
	Year          int       `json:"year"`
	Location      Location  `json:"location"`
	Horizon       Horizon   `json:"horizon"`
	Planets       []Planet  `json:"planets"`
}

// Planet has the opposition and best night of a planet; nil when it has none.
type Planet struct {
	Name       string     `json:"name"`
	Opposition *time.Time `json:"opposition"`
	Best       *Best      `json:"best"`
	Instrument string     `json:"instrument"`
}

// Best is the best moment of the year to see a planet.
type Best struct {
	At        time.Time `json:"at"`
	Altitude  int       `json:"altitude"`
	Direction string    `json:"direction"`
	Magnitude float64   `json:"magnitude"`
}
