package api

import (
	"fmt"
	"math"
	"time"

	"github.com/paulo5/astro-notifier/internal/models"
)

// annualShowers is the IMO calendar of major annual meteor showers.
// Dates use the current year; ActiveFrom/To and Peak are parsed with the year injected at runtime.
var annualShowers = []struct {
	Name       string
	FromMD     [2]int // month, day
	ToMD       [2]int
	PeakMD     [2]int
	ZHR        int
	Hemisphere string
}{
	{"Quadrantids", [2]int{1, 1}, [2]int{1, 5}, [2]int{1, 3}, 120, "north"},
	{"Lyrids", [2]int{4, 16}, [2]int{4, 25}, [2]int{4, 22}, 18, "north"},
	{"Eta Aquariids", [2]int{4, 19}, [2]int{5, 28}, [2]int{5, 6}, 50, "south"},
	{"Delta Aquariids", [2]int{7, 12}, [2]int{8, 23}, [2]int{7, 30}, 25, "south"},
	{"Alpha Capricornids", [2]int{7, 3}, [2]int{8, 15}, [2]int{7, 30}, 5, "both"},
	{"Perseids", [2]int{7, 17}, [2]int{8, 24}, [2]int{8, 12}, 100, "north"},
	{"Orionids", [2]int{10, 2}, [2]int{11, 7}, [2]int{10, 21}, 20, "both"},
	{"Leonids", [2]int{11, 6}, [2]int{11, 30}, [2]int{11, 17}, 15, "north"},
	{"Geminids", [2]int{12, 4}, [2]int{12, 17}, [2]int{12, 14}, 150, "both"},
	{"Ursids", [2]int{12, 17}, [2]int{12, 26}, [2]int{12, 22}, 10, "north"},
}

// MeteorShowerClient checks for active and upcoming meteor showers.
type MeteorShowerClient struct{}

// NewMeteorShowerClient returns a MeteorShowerClient.
func NewMeteorShowerClient() *MeteorShowerClient {
	return &MeteorShowerClient{}
}

// FetchStatus returns which showers are currently active and the next upcoming one.
// The latitude is used to note hemisphere visibility.
func (c *MeteorShowerClient) FetchStatus(lat float64) (*models.MeteorShowerStatus, error) {
	now := time.Now().UTC()
	year := now.Year()

	status := &models.MeteorShowerStatus{}
	minDays := math.MaxFloat64

	for _, s := range annualShowers {
		from := date(year, s.FromMD[0], s.FromMD[1])
		to := date(year, s.ToMD[0], s.ToMD[1])
		peak := date(year, s.PeakMD[0], s.PeakMD[1])

		// Handle year-wrap (e.g. Quadrantids span Dec→Jan).
		if to.Before(from) {
			to = to.AddDate(1, 0, 0)
		}

		shower := models.MeteorShower{
			Name:       s.Name,
			Peak:       peak.Format("Jan 2"),
			ActiveFrom: from.Format("Jan 2"),
			ActiveTo:   to.Format("Jan 2"),
			ZHR:        s.ZHR,
			Hemisphere: s.Hemisphere,
		}

		if !now.Before(from) && !now.After(to) {
			// Currently active.
			status.Active = append(status.Active, shower)
			continue
		}

		// Check next occurrence (current year or next year).
		for _, peakYear := range []int{year, year + 1} {
			p := date(peakYear, s.PeakMD[0], s.PeakMD[1])
			days := p.Sub(now).Hours() / 24
			if days > 0 && days < minDays {
				minDays = days
				cp := shower
				cp.Peak = p.Format("Jan 2")
				status.Upcoming = &cp
				status.DaysAway = int(math.Round(days))
			}
		}
	}

	// Filter upcoming by hemisphere relevance.
	if status.Upcoming != nil && !visibleFrom(status.Upcoming.Hemisphere, lat) {
		status.Upcoming = nil
	}

	return status, nil
}

// visibleFrom returns true if the shower is reasonably visible from the given latitude.
func visibleFrom(hemisphere string, lat float64) bool {
	switch hemisphere {
	case "north":
		return lat > -20
	case "south":
		return lat < 20
	default:
		return true
	}
}

// hemisphereNote returns a short visibility note for the user's latitude.
func HemisphereNote(shower models.MeteorShower, lat float64) string {
	if visibleFrom(shower.Hemisphere, lat) {
		return "visible from your location"
	}
	return fmt.Sprintf("best from %s hemisphere", shower.Hemisphere)
}

func date(year, month, day int) time.Time {
	return time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
}
