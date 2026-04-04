package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"time"

	"github.com/paulo5/astro-notifier/internal/models"
)

const neoAPIURL = "https://api.nasa.gov/neo/rest/v1/feed"

// NEOClient fetches Near Earth Object data from the NASA API.
type NEOClient struct {
	httpClient *http.Client
	apiKey     string
}

// NewNEOClient returns a NEOClient. Uses DEMO_KEY by default (free, no registration).
func NewNEOClient() *NEOClient {
	return &NEOClient{
		httpClient: &http.Client{Timeout: 15 * time.Second},
		apiKey:     "DEMO_KEY",
	}
}

// FetchClosestApproaches returns the nearest asteroids approaching Earth today.
func (c *NEOClient) FetchClosestApproaches() ([]models.NEObject, error) {
	today := time.Now().UTC().Format("2006-01-02")
	url := fmt.Sprintf("%s?start_date=%s&end_date=%s&api_key=%s", neoAPIURL, today, today, c.apiKey)

	resp, err := c.httpClient.Get(url)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch NEO data: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("NASA NEO API returned status %d", resp.StatusCode)
	}

	var feed models.NEOFeedResponse
	if err := json.NewDecoder(resp.Body).Decode(&feed); err != nil {
		return nil, fmt.Errorf("failed to decode NEO response: %w", err)
	}

	// Collect all objects from today's date bucket.
	var objects []models.NEObject
	for _, dayObjects := range feed.NearEarthObjects {
		for _, raw := range dayObjects {
			if len(raw.CloseApproach) == 0 {
				continue
			}
			ca := raw.CloseApproach[0]
			objects = append(objects, models.NEObject{
				Name:         raw.Name,
				Hazardous:    raw.Hazardous,
				DiameterMinM: raw.Diameter.Meters.Min,
				DiameterMaxM: raw.Diameter.Meters.Max,
				MissDistKM:   ca.MissDistance.Kilometers,
				Velocity:     ca.RelativeVelocity.KmPerHour,
				ApproachDate: ca.CloseApproachDate,
			})
		}
	}

	// Sort by miss distance (closest first).
	sort.Slice(objects, func(i, j int) bool {
		return objects[i].MissDistKM < objects[j].MissDistKM
	})

	// Return top 3 closest.
	if len(objects) > 3 {
		objects = objects[:3]
	}

	return objects, nil
}
