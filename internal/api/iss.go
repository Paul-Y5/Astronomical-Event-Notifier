package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/paulo5/astro-notifier/internal/models"
)

const issAPIURL = "http://api.open-notify.org/iss-now.json"

// ISSClient fetches the current position of the International Space Station.
type ISSClient struct {
	httpClient *http.Client
}

// NewISSClient returns an ISSClient with a default timeout.
func NewISSClient() *ISSClient {
	return &ISSClient{
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}
}

// FetchPosition returns the current ISS latitude and longitude.
func (c *ISSClient) FetchPosition() (*models.ISSResponse, error) {
	resp, err := c.httpClient.Get(issAPIURL)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch ISS position: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ISS API returned status %d", resp.StatusCode)
	}

	var result models.ISSResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode ISS response: %w", err)
	}

	return &result, nil
}
