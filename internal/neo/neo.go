// Package neo reads close approaches of near-Earth asteroids from NASA.
package neo

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"
)

// LunarDistanceKM is the mean distance from the Earth to the Moon.
const LunarDistanceKM = 384400

const feedURL = "https://api.nasa.gov/neo/rest/v1/feed"

// Asteroid is one close approach.
type Asteroid struct {
	Name                 string
	Hazardous            bool
	MinMeters, MaxMeters float64
	MissKM, SpeedKMH     float64
	At                   time.Time
}

// Client reads the NASA feed.
type Client struct {
	http   *http.Client
	url    string
	apiKey string
}

// New returns a Client. An empty key means NASA's shared DEMO_KEY, which
// allows only a few requests per hour.
func New(apiKey string) *Client {
	if apiKey == "" {
		apiKey = "DEMO_KEY"
	}
	return &Client{http: &http.Client{Timeout: 15 * time.Second}, url: feedURL, apiKey: apiKey}
}

type feed struct {
	Objects map[string][]struct {
		Name      string `json:"name"`
		Hazardous bool   `json:"is_potentially_hazardous_asteroid"`
		Diameter  struct {
			Meters struct {
				Min float64 `json:"estimated_diameter_min"`
				Max float64 `json:"estimated_diameter_max"`
			} `json:"meters"`
		} `json:"estimated_diameter"`
		Approaches []struct {
			Epoch    int64 `json:"epoch_date_close_approach"`
			Velocity struct {
				KMH string `json:"kilometers_per_hour"`
			} `json:"relative_velocity"`
			Miss struct {
				KM string `json:"kilometers"`
			} `json:"miss_distance"`
		} `json:"close_approach_data"`
	} `json:"near_earth_objects"`
}

// Approaches returns the asteroids passing on the day of from and the next
// one, in UTC, closest first.
func (c *Client) Approaches(ctx context.Context, from time.Time) ([]Asteroid, error) {
	day := from.UTC()
	query := url.Values{
		"start_date": {day.Format(time.DateOnly)},
		"end_date":   {day.AddDate(0, 0, 1).Format(time.DateOnly)},
		"api_key":    {c.apiKey},
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url+"?"+query.Encode(), nil)
	if err != nil {
		return nil, errors.New("could not build the NASA request")
	}
	response, err := c.http.Do(request)
	if err != nil {
		// The outer error repeats the address, which includes the key.
		var withURL *url.Error
		if errors.As(err, &withURL) {
			err = withURL.Err
		}
		return nil, fmt.Errorf("could not reach NASA: %w", err)
	}
	defer response.Body.Close()

	switch response.StatusCode {
	case http.StatusOK:
	case http.StatusTooManyRequests:
		return nil, errors.New("NASA's request limit was reached; set NASA_API_KEY to a free key from api.nasa.gov")
	default:
		return nil, fmt.Errorf("NASA answered with status %d", response.StatusCode)
	}

	var data feed
	if err := json.NewDecoder(response.Body).Decode(&data); err != nil {
		return nil, fmt.Errorf("could not read NASA's answer: %w", err)
	}

	var found []Asteroid
	for _, objects := range data.Objects {
		for _, o := range objects {
			if len(o.Approaches) == 0 {
				continue
			}
			approach := o.Approaches[0]
			// NASA sends these numbers as text.
			miss, missErr := strconv.ParseFloat(approach.Miss.KM, 64)
			speed, speedErr := strconv.ParseFloat(approach.Velocity.KMH, 64)
			if missErr != nil || speedErr != nil {
				continue
			}
			found = append(found, Asteroid{
				Name:      o.Name,
				Hazardous: o.Hazardous,
				MinMeters: o.Diameter.Meters.Min,
				MaxMeters: o.Diameter.Meters.Max,
				MissKM:    miss,
				SpeedKMH:  speed,
				At:        time.UnixMilli(approach.Epoch),
			})
		}
	}
	slices.SortFunc(found, func(a, b Asteroid) int { return cmp.Compare(a.MissKM, b.MissKM) })
	return found, nil
}

// Near keeps the asteroids that pass no farther than the Moon.
func Near(all []Asteroid) []Asteroid {
	var near []Asteroid
	for _, a := range all {
		if a.MissKM <= LunarDistanceKM {
			near = append(near, a)
		}
	}
	return near
}
