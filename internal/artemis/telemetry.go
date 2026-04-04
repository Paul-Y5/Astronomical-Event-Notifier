package artemis

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// TelemetryClient fetches real telemetry from JPL Horizons for Artemis II.
type TelemetryClient struct {
	httpClient *http.Client

	mu    sync.RWMutex
	cache *TelemetryState // latest cached state
	prev  *TelemetryState // previous state for derived events

	// Derived tracking.
	maxDistEarth float64
	minDistMoon  float64
}

// NewTelemetryClient returns a client configured for Artemis II.
func NewTelemetryClient() *TelemetryClient {
	return &TelemetryClient{
		httpClient:   &http.Client{Timeout: 30 * time.Second},
		minDistMoon:  math.MaxFloat64,
		maxDistEarth: 0,
	}
}

// Fetch queries JPL Horizons for the latest Artemis II state vectors and
// distances. It makes two requests: one Earth-centered (position/velocity)
// and one Moon-centered (distance to Moon).
func (tc *TelemetryClient) Fetch() (*TelemetryState, error) {
	now := time.Now().UTC()
	// Query a 2-hour window ending now so Horizons has data to interpolate.
	start := now.Add(-1 * time.Hour).Format("2006-01-02 15:04")
	stop := now.Format("2006-01-02 15:04")

	type result struct {
		state *TelemetryState
		err   error
	}

	earthCh := make(chan result, 1)
	moonCh := make(chan result, 1)

	// Earth-centered vectors (position, velocity, range).
	go func() {
		s, err := tc.fetchEarthVectors(start, stop)
		earthCh <- result{s, err}
	}()

	// Moon-centered observer distance.
	go func() {
		dist, approaching, err := tc.fetchMoonDistance(start, stop)
		moonCh <- result{&TelemetryState{DistMoonKM: dist, ApproachMoon: approaching}, err}
	}()

	earthRes := <-earthCh
	moonRes := <-moonCh

	if earthRes.err != nil {
		return nil, fmt.Errorf("earth vectors: %w", earthRes.err)
	}

	state := earthRes.state
	state.DataSource = "JPL Horizons (NAIF " + ArtemisIINAIF + ")"

	if moonRes.err == nil {
		state.DistMoonKM = moonRes.state.DistMoonKM
		state.ApproachMoon = moonRes.state.ApproachMoon
	}

	// Update cache.
	tc.mu.Lock()
	tc.prev = tc.cache
	tc.cache = state
	if state.DistEarthKM > tc.maxDistEarth {
		tc.maxDistEarth = state.DistEarthKM
	}
	if state.DistMoonKM > 0 && state.DistMoonKM < tc.minDistMoon {
		tc.minDistMoon = state.DistMoonKM
	}
	tc.mu.Unlock()

	return state, nil
}

// Latest returns the most recently cached telemetry state.
func (tc *TelemetryClient) Latest() *TelemetryState {
	tc.mu.RLock()
	defer tc.mu.RUnlock()
	return tc.cache
}

// DerivedEvents returns events derived from telemetry changes.
func (tc *TelemetryClient) DerivedEvents() []Event {
	tc.mu.RLock()
	cur := tc.cache
	prev := tc.prev
	maxEarth := tc.maxDistEarth
	minMoon := tc.minDistMoon
	tc.mu.RUnlock()

	if cur == nil {
		return nil
	}

	var events []Event
	now := time.Now().UTC()

	// Distance milestones from Earth (every 50,000 km).
	if prev != nil {
		curBucket := int(cur.DistEarthKM / 50000)
		prevBucket := int(prev.DistEarthKM / 50000)
		if curBucket != prevBucket && curBucket > 0 {
			events = append(events, Event{
				Timestamp:   now,
				Title:       fmt.Sprintf("Distance Milestone: %d,000 km from Earth", curBucket*50),
				Description: fmt.Sprintf("Orion has passed %.0f km from Earth", cur.DistEarthKM),
				Category:    CategoryDerived,
				Priority:    PriorityMedium,
				Source:      "Telemetry derivation",
			})
		}
	}

	// Farthest point from Earth (new record).
	if cur.DistEarthKM >= maxEarth && maxEarth > 0 {
		events = append(events, Event{
			Timestamp:   now,
			Title:       "Farthest Point from Earth",
			Description: fmt.Sprintf("Orion is at its maximum distance: %.0f km from Earth", cur.DistEarthKM),
			Category:    CategoryDerived,
			Priority:    PriorityHigh,
			Source:      "Telemetry derivation",
		})
	}

	// Closest approach to Moon (new record).
	if cur.DistMoonKM > 0 && cur.DistMoonKM <= minMoon {
		events = append(events, Event{
			Timestamp:   now,
			Title:       "Closest Approach to Moon",
			Description: fmt.Sprintf("Orion is at its closest to the Moon: %.0f km", cur.DistMoonKM),
			Category:    CategoryDerived,
			Priority:    PriorityCritical,
			Source:      "Telemetry derivation",
		})
	}

	// Velocity change detection (>0.5 km/s shift = possible burn).
	if prev != nil {
		dv := math.Abs(cur.VelocityKMS - prev.VelocityKMS)
		if dv > 0.5 {
			events = append(events, Event{
				Timestamp:   now,
				Title:       "Significant Velocity Change Detected",
				Description: fmt.Sprintf("Delta-V: %.2f km/s (%.2f -> %.2f km/s) — possible engine burn", dv, prev.VelocityKMS, cur.VelocityKMS),
				Category:    CategoryDerived,
				Priority:    PriorityHigh,
				Source:      "Telemetry derivation",
			})
		}
	}

	return events
}

// fetchEarthVectors fetches Earth-centered state vectors from Horizons.
func (tc *TelemetryClient) fetchEarthVectors(start, stop string) (*TelemetryState, error) {
	url := fmt.Sprintf(
		"https://ssd.jpl.nasa.gov/api/horizons.api?format=json"+
			"&COMMAND='%s'"+
			"&EPHEM_TYPE=VECTORS"+
			"&CENTER='500@399'"+ // Earth geocenter
			"&START_TIME='%s'"+
			"&STOP_TIME='%s'"+
			"&STEP_SIZE='1h'",
		ArtemisIINAIF, start, stop,
	)

	resp, err := tc.httpClient.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("horizons returned status %d", resp.StatusCode)
	}

	var raw HorizonsVectorResponse
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, err
	}

	return parseVectorEphemeris(raw.Result)
}

// fetchMoonDistance fetches observer-table distance from Moon center.
func (tc *TelemetryClient) fetchMoonDistance(start, stop string) (float64, bool, error) {
	url := fmt.Sprintf(
		"https://ssd.jpl.nasa.gov/api/horizons.api?format=json"+
			"&COMMAND='%s'"+
			"&EPHEM_TYPE=OBSERVER"+
			"&CENTER='500@301'"+ // Moon center
			"&START_TIME='%s'"+
			"&STOP_TIME='%s'"+
			"&STEP_SIZE='1h'"+
			"&QUANTITIES='20'",
		ArtemisIINAIF, start, stop,
	)

	resp, err := tc.httpClient.Get(url)
	if err != nil {
		return 0, false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return 0, false, fmt.Errorf("horizons returned status %d", resp.StatusCode)
	}

	var raw HorizonsObserverResponse
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return 0, false, err
	}

	return parseObserverDistance(raw.Result)
}

// parseVectorEphemeris extracts the last state vector from Horizons output.
// Format between $$SOE and $$EOE:
//
//	2461133.500000000 = A.D. 2026-Apr-03 00:00:00.0000 TDB
//	 X = ... Y = ... Z = ...
//	 VX= ... VY= ... VZ= ...
//	 LT= ... RG= ... RR= ...
func parseVectorEphemeris(result string) (*TelemetryState, error) {
	soeIdx := strings.Index(result, "$$SOE")
	eoeIdx := strings.Index(result, "$$EOE")
	if soeIdx < 0 || eoeIdx < 0 {
		return nil, fmt.Errorf("no ephemeris data in response (mission may not be active)")
	}

	block := result[soeIdx+5 : eoeIdx]
	// Split into record blocks. Each record is 4 lines.
	lines := strings.Split(strings.TrimSpace(block), "\n")

	// Take the last complete record (4 lines per record).
	if len(lines) < 4 {
		return nil, fmt.Errorf("insufficient ephemeris lines")
	}
	recordStart := len(lines) - (len(lines) % 4)
	if recordStart >= 4 {
		recordStart -= 4
	} else {
		recordStart = 0
	}
	record := strings.Join(lines[recordStart:recordStart+4], " ")

	// Parse timestamp from "A.D. 2026-Apr-03 12:00:00.0000 TDB".
	tsRe := regexp.MustCompile(`A\.D\.\s+(\d{4})-(\w{3})-(\d{2})\s+(\d{2}:\d{2}:\d{2})`)
	tsMatch := tsRe.FindStringSubmatch(record)

	var ts time.Time
	if len(tsMatch) >= 5 {
		tsStr := fmt.Sprintf("%s-%s-%s %s", tsMatch[1], tsMatch[2], tsMatch[3], tsMatch[4])
		ts, _ = time.Parse("2006-Jan-02 15:04:05", tsStr)
	}

	// Parse X, Y, Z, VX, VY, VZ, RG (range in km).
	valRe := regexp.MustCompile(`([XYZ]|V[XYZ]|RG)\s*=\s*([+-]?\d+\.\d+E[+-]?\d+)`)
	vals := map[string]float64{}
	for _, m := range valRe.FindAllStringSubmatch(record, -1) {
		v, err := strconv.ParseFloat(m[2], 64)
		if err == nil {
			vals[m[1]] = v
		}
	}

	speed := math.Sqrt(vals["VX"]*vals["VX"] + vals["VY"]*vals["VY"] + vals["VZ"]*vals["VZ"])

	return &TelemetryState{
		Timestamp:   ts,
		PositionX:   vals["X"],
		PositionY:   vals["Y"],
		PositionZ:   vals["Z"],
		VelocityKMS: speed,
		DistEarthKM: vals["RG"], // geocentric range in km
	}, nil
}

// parseObserverDistance extracts distance (AU) and range-rate from observer table.
// The last data line contains "delta" in AU and "deldot" in km/s.
func parseObserverDistance(result string) (float64, bool, error) {
	soeIdx := strings.Index(result, "$$SOE")
	eoeIdx := strings.Index(result, "$$EOE")
	if soeIdx < 0 || eoeIdx < 0 {
		return 0, false, fmt.Errorf("no observer data in response")
	}

	block := strings.TrimSpace(result[soeIdx+5 : eoeIdx])
	lines := strings.Split(block, "\n")
	if len(lines) == 0 {
		return 0, false, fmt.Errorf("empty observer data")
	}

	// Take last data line. Fields are whitespace-separated.
	// Typical: "2026-Apr-03 12:00  ...  0.00190262745040  -1.3772902  ..."
	lastLine := lines[len(lines)-1]
	fields := strings.Fields(lastLine)

	// Find the field that looks like an AU distance (small decimal < 0.01 for lunar missions).
	for i, f := range fields {
		val, err := strconv.ParseFloat(f, 64)
		if err != nil {
			continue
		}
		if val > 0 && val < 0.01 {
			distKM := val * AUtoKM
			approaching := false
			// Next numeric field is deldot (range-rate).
			if i+1 < len(fields) {
				rr, err := strconv.ParseFloat(fields[i+1], 64)
				if err == nil {
					approaching = rr < 0
				}
			}
			return distKM, approaching, nil
		}
	}

	return 0, false, fmt.Errorf("could not parse distance from observer data")
}
