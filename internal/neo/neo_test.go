package neo

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

var from = time.Date(2026, 12, 31, 15, 0, 0, 0, time.UTC)

func object(name, missKM string, at time.Time) string {
	return fmt.Sprintf(`{"name": %q, "is_potentially_hazardous_asteroid": true,
		"estimated_diameter": {"meters": {"estimated_diameter_min": 10, "estimated_diameter_max": 20}},
		"close_approach_data": [{"epoch_date_close_approach": %d,
			"relative_velocity": {"kilometers_per_hour": "36000.5"},
			"miss_distance": {"kilometers": %q}}]}`, name, at.UnixMilli(), missKM)
}

func serve(t *testing.T, status int, body string) (*Client, *http.Request) {
	t.Helper()
	received := &http.Request{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*received = *r
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	}))
	t.Cleanup(server.Close)
	client := New("secret-key")
	client.url = server.URL
	return client, received
}

func TestApproachesAreSortedByNumber(t *testing.T) {
	at := from.Add(2 * time.Hour)
	client, request := serve(t, 200, `{"near_earth_objects": {
		"2026-12-31": [`+object("far", "1000000.5", at)+`,`+object("near", "99999.1", at)+`],
		"2027-01-01": [`+object("moon", "384400", at)+`,`+object("broken", "unknown", at)+`]}}`)

	found, err := client.Approaches(context.Background(), from)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, a := range found {
		names = append(names, a.Name)
	}
	if got := strings.Join(names, " "); got != "near moon far" {
		t.Fatalf("order = %q", got)
	}
	want := Asteroid{Name: "near", Hazardous: true, MinMeters: 10, MaxMeters: 20, MissKM: 99999.1, SpeedKMH: 36000.5, At: at}
	if got := found[0]; !got.At.Equal(want.At) || got.MissKM != want.MissKM || got.SpeedKMH != want.SpeedKMH ||
		got.MinMeters != want.MinMeters || got.MaxMeters != want.MaxMeters || !got.Hazardous {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if near := Near(found); len(near) != 2 || near[1].Name != "moon" {
		t.Errorf("Near = %+v", near)
	}
	query := request.URL.Query()
	if query.Get("start_date") != "2026-12-31" || query.Get("end_date") != "2027-01-01" {
		t.Errorf("query = %v", query)
	}
}

func TestTooManyRequestsNamesTheVariable(t *testing.T) {
	client, _ := serve(t, http.StatusTooManyRequests, "")
	if _, err := client.Approaches(context.Background(), from); err == nil || !strings.Contains(err.Error(), "NASA_API_KEY") {
		t.Errorf("error = %v", err)
	}
}

func TestErrorsNeverShowTheKey(t *testing.T) {
	client := New("secret-key")
	client.url = "http://127.0.0.1:1"
	_, err := client.Approaches(context.Background(), from)
	if err == nil || strings.Contains(err.Error(), "secret-key") {
		t.Errorf("error = %v", err)
	}
	client, _ = serve(t, http.StatusForbidden, "bad key secret-key")
	if _, err := client.Approaches(context.Background(), from); err == nil || strings.Contains(err.Error(), "secret-key") {
		t.Errorf("error = %v", err)
	}
}

func TestWithoutAKeyItUsesTheSharedOne(t *testing.T) {
	if got := New("").apiKey; got != "DEMO_KEY" {
		t.Errorf("key = %q", got)
	}
}
