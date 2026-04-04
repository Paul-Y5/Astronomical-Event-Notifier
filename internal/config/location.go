package config

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

const geoIPURL = "http://ip-api.com/json/?fields=status,message,lat,lon,timezone,city,regionName,country"

// GeoIPResponse is the JSON returned by ip-api.com.
type GeoIPResponse struct {
	Status     string  `json:"status"`
	Message    string  `json:"message"`
	Lat        float64 `json:"lat"`
	Lon        float64 `json:"lon"`
	Timezone   string  `json:"timezone"`
	City       string  `json:"city"`
	Region     string  `json:"regionName"`
	Country    string  `json:"country"`
}

// DetectLocation queries ip-api.com to determine the device's location.
// On success it updates cfg in-place with the detected coordinates,
// timezone, and city. On failure the config keeps its fallback defaults.
func DetectLocation(cfg *Config) error {
	client := &http.Client{Timeout: 5 * time.Second}

	resp, err := client.Get(geoIPURL)
	if err != nil {
		return fmt.Errorf("geolocation request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("geolocation returned status %d", resp.StatusCode)
	}

	var geo GeoIPResponse
	if err := json.NewDecoder(resp.Body).Decode(&geo); err != nil {
		return fmt.Errorf("geolocation decode error: %w", err)
	}

	if geo.Status != "success" {
		return fmt.Errorf("geolocation failed: %s", geo.Message)
	}

	cfg.DefaultLatitude = geo.Lat
	cfg.DefaultLongitude = geo.Lon
	cfg.Timezone = geo.Timezone
	cfg.City = geo.City
	cfg.Country = geo.Country

	return nil
}
