package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/paulo5/astro-notifier/internal/models"
)

const sunAPIURL = "https://api.sunrise-sunset.org/json"

// SunClient fetches sunrise and sunset data for a given location.
type SunClient struct {
	httpClient *http.Client
}

// NewSunClient returns a SunClient with a default timeout.
func NewSunClient() *SunClient {
	return &SunClient{
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}
}

// FetchSunTimes returns sunrise/sunset data for the given coordinates.
func (c *SunClient) FetchSunTimes(lat, lng float64) (*models.SunResponse, error) {
	url := fmt.Sprintf("%s?lat=%f&lng=%f&formatted=0", sunAPIURL, lat, lng)

	resp, err := c.httpClient.Get(url)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch sun times: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("sun API returned status %d", resp.StatusCode)
	}

	var result models.SunResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode sun response: %w", err)
	}

	if result.Status != "OK" {
		return nil, fmt.Errorf("sun API returned status: %s", result.Status)
	}

	return &result, nil
}
