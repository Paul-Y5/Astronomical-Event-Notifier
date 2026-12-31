package nightsky

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func readSample(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "contract", "samples", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// roundTrip fails when the contract and the Go types do not have exactly the same fields.
func roundTrip(t *testing.T, name string, report any) {
	t.Helper()
	data := readSample(t, name)
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(report); err != nil {
		t.Fatalf("decode %s: %v", name, err)
	}
	encoded, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := normalize(t, encoded), normalize(t, data); !reflect.DeepEqual(got, want) {
		t.Errorf("%s changed in the round trip:\n got %v\nwant %v", name, got, want)
	}
}

func normalize(t *testing.T, data []byte) any {
	t.Helper()
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		t.Fatal(err)
	}
	return normalizeTimes(value)
}

func normalizeTimes(value any) any {
	switch v := value.(type) {
	case map[string]any:
		for key := range v {
			v[key] = normalizeTimes(v[key])
		}
	case []any:
		for i := range v {
			v[i] = normalizeTimes(v[i])
		}
	case string:
		if parsed, err := time.Parse(time.RFC3339, v); err == nil {
			return parsed.Unix()
		}
	}
	return value
}

func TestSamplesRoundTrip(t *testing.T) {
	roundTrip(t, "night", &NightReport{})
	roundTrip(t, "planets", &PlanetsReport{})
}

func script(t *testing.T, body string) *Client {
	t.Helper()
	path := filepath.Join(t.TempDir(), "nightsky")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return &Client{Path: path, Timeout: 10 * time.Second}
}

func TestClientReadsAReport(t *testing.T) {
	sample, err := filepath.Abs(filepath.Join("..", "..", "contract", "samples", "night.json"))
	if err != nil {
		t.Fatal(err)
	}
	report, err := script(t, "cat '"+sample+"'").Night(context.Background(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if report.Verdict.Value != "good" || len(report.ISS.Passes) != 1 {
		t.Errorf("unexpected report: %+v", report)
	}
}

func TestClientErrors(t *testing.T) {
	tests := []struct{ name, body, want string }{
		{"failure", "echo boom >&2; exit 1", "boom"},
		{"newer contract", `echo '{"schema_version": 2}'`, "schema version 2"},
		{"not JSON", "echo hello", "could not be read"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := script(t, tt.body)
			if _, err := client.Night(context.Background(), Options{}); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Night error = %v, want it to contain %q", err, tt.want)
			}
			if _, err := client.Planets(context.Background(), Options{}, 2027); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Planets error = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestClientStopsWaiting(t *testing.T) {
	client := script(t, "sleep 20")
	client.Timeout = 100 * time.Millisecond
	started := time.Now()
	_, err := client.Night(context.Background(), Options{})
	if err == nil || !strings.Contains(err.Error(), "took longer than") {
		t.Errorf("error = %v", err)
	}
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Errorf("waited %v", elapsed)
	}
}

func TestClientUsesOneThread(t *testing.T) {
	client := script(t, `echo "threads=$OPENBLAS_NUM_THREADS" >&2; exit 1`)
	_, err := client.Night(context.Background(), Options{})
	if err == nil || !strings.Contains(err.Error(), "threads=1") {
		t.Errorf("error = %v", err)
	}
}

func TestFindExplainsInstall(t *testing.T) {
	t.Setenv("PATH", "")
	t.Setenv("LYNCEUS_NIGHTSKY", "")
	if _, err := Find(); err == nil || !strings.Contains(err.Error(), "uv tool install ./nightsky") {
		t.Errorf("error = %v", err)
	}
}

func TestFindPrefersTheVariable(t *testing.T) {
	path := script(t, "true").Path
	t.Setenv("LYNCEUS_NIGHTSKY", path)
	client, err := Find()
	if err != nil {
		t.Fatal(err)
	}
	if client.Path != path || client.Timeout != 2*time.Minute {
		t.Errorf("client = %+v", client)
	}
}

func TestArguments(t *testing.T) {
	lat, lon := 41.15, -8.63
	got := Options{Latitude: &lat, Longitude: &lon, Timezone: "Europe/Lisbon", Date: "2026-12-31", Offline: true}.arguments()
	want := []string{"--json", "--lat=41.15", "--lon=-8.63", "--timezone=Europe/Lisbon", "--date=2026-12-31", "--offline"}
	if !slices.Equal(got, want) {
		t.Errorf("arguments = %q, want %q", got, want)
	}
	if got := (Options{}).arguments(); !slices.Equal(got, []string{"--json"}) {
		t.Errorf("arguments without coordinates = %q", got)
	}
}

func TestCloudsAt(t *testing.T) {
	at := time.Date(2026, 12, 31, 20, 0, 0, 0, time.UTC)
	report := &NightReport{Clouds: Clouds{Status: "ok", Hourly: []CloudHour{{at, 10}, {at.Add(time.Hour), 70}}}}
	if percent, ok := report.CloudsAt(at.Add(40 * time.Minute)); !ok || percent != 70 {
		t.Errorf("nearest hour = %d, %v", percent, ok)
	}
	if _, ok := report.CloudsAt(at.Add(3 * time.Hour)); ok {
		t.Error("two hours after the forecast should be unknown")
	}
	report.Clouds.Status = "unavailable"
	if _, ok := report.CloudsAt(at); ok {
		t.Error("an unavailable forecast should be unknown")
	}
}

func TestWrongArgumentsAreRecognized(t *testing.T) {
	client := script(t, "echo 'usage: nightsky [-h]' >&2; echo 'nightsky: error: unknown time zone: Moon/Sea' >&2; exit 2")
	_, err := client.Night(context.Background(), Options{})
	if !errors.Is(err, ErrArguments) || !strings.Contains(err.Error(), "Moon/Sea") || strings.Contains(err.Error(), "usage:") {
		t.Errorf("error = %v", err)
	}
	_, err = script(t, "exit 1").Night(context.Background(), Options{})
	if errors.Is(err, ErrArguments) {
		t.Error("an ordinary failure looks like wrong arguments")
	}
}
