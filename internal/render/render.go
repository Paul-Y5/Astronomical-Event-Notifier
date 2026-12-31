// Package render writes reports as text for the terminal.
package render

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/Paul-Y5/lynceus/internal/neo"
	"github.com/Paul-Y5/lynceus/internal/nightsky"
	"github.com/Paul-Y5/lynceus/internal/store"
)

const (
	clockFormat  = "15:04"
	dayFormat    = "2 Jan"
	momentFormat = "2 Jan 15:04"
)

// Night writes the report for one night. near holds the asteroids passing
// closer than the Moon; neoErr says why they are unknown. bortle is the class
// that the user gave for the place, or 0.
func Night(w io.Writer, r *nightsky.NightReport, near []neo.Asteroid, neoErr error, bortle int) {
	zone := r.Location.Zone()
	in := func(t time.Time, layout string) string { return t.In(zone).Round(time.Minute).Format(layout) }
	period := func(i nightsky.Interval) string {
		return in(i.Start, clockFormat) + "–" + in(i.End, clockFormat)
	}

	fmt.Fprintf(w, "%s, night of %s\n", Place(r.Location), in(r.Night.Start, dayFormat))
	for i, reason := range r.Verdict.Reasons {
		if i > 0 {
			fmt.Fprintf(w, "  %s\n", reason)
			continue
		}
		headline := strings.ToUpper(r.Verdict.Value) + ": " + strings.TrimSuffix(reason, ".")
		if r.Verdict.BestPeriod != nil {
			headline += ", " + period(*r.Verdict.BestPeriod)
		}
		fmt.Fprintln(w, headline)
	}

	var sun []string
	if r.Sun.Sets != nil {
		sun = append(sun, "Sunset "+in(*r.Sun.Sets, clockFormat))
	}
	if r.Sun.Rises != nil {
		sun = append(sun, "sunrise "+in(*r.Sun.Rises, clockFormat))
	}
	if len(sun) > 0 {
		fmt.Fprintf(w, "  %s\n", strings.Join(sun, ", "))
	}
	if len(r.Darkness) > 0 {
		periods := make([]string, len(r.Darkness))
		for i, dark := range r.Darkness {
			periods[i] = period(dark)
		}
		fmt.Fprintf(w, "  Full darkness %s\n", strings.Join(periods, ", "))
	}
	moon := fmt.Sprintf("Moon: %s, %d%% lit", r.Moon.Phase, r.Moon.Illumination)
	if r.Moon.Rises != nil {
		moon += ", rises " + in(*r.Moon.Rises, clockFormat)
	}
	if r.Moon.Sets != nil {
		moon += ", sets " + in(*r.Moon.Sets, clockFormat)
	}
	fmt.Fprintf(w, "  %s\n", moon)
	fmt.Fprintf(w, "  %s\n", hills(r.Horizon))
	fmt.Fprintf(w, "  %s\n", brightness(r.SkyBrightness, bortle))

	type event struct {
		at   time.Time
		text string
	}
	var events []event
	for _, p := range r.ISS.Passes {
		events = append(events, event{p.Start, Pass(p)})
	}
	for _, s := range r.Showers {
		events = append(events, event{s.BestTime, fmt.Sprintf("%s highest (%d°); peak on %s, up to %d/hour in ideal conditions",
			s.Name, s.Altitude, in(s.Peak, dayFormat), s.ZHR)})
	}
	slices.SortStableFunc(events, func(a, b event) int { return a.at.Compare(b.at) })
	if len(events) > 0 {
		fmt.Fprintln(w, "Events")
	}
	for _, e := range events {
		fmt.Fprintf(w, "  %s  %s\n", in(e.at, clockFormat), e.text)
	}

	if !r.ISS.Available() {
		fmt.Fprintf(w, "ISS passes: unavailable (%s)\n", deref(r.ISS.Reason))
	}
	for _, a := range near {
		fmt.Fprintf(w, "Asteroid %s\n", Asteroid(a, zone))
	}
	if neoErr != nil {
		fmt.Fprintf(w, "Asteroids: unavailable (%v)\n", neoErr)
	}
	if r.Clouds.Available() {
		fmt.Fprintln(w, "Weather data by Open-Meteo.com")
	}
}

// Planets writes the oppositions and best nights of one year.
func Planets(w io.Writer, r *nightsky.PlanetsReport) {
	zone := r.Location.Zone()
	fmt.Fprintf(w, "%s, %d\n", Place(r.Location), r.Year)
	for _, p := range r.Planets {
		opposition := "no opposition"
		if p.Opposition != nil {
			opposition = "opposition " + p.Opposition.In(zone).Format(dayFormat)
		}
		best := "never clears the horizon in a dark sky"
		if p.Best != nil {
			best = fmt.Sprintf("best %s, %d° high, %s, %s",
				p.Best.At.In(zone).Format("_"+momentFormat), p.Best.Altitude, p.Best.Direction, p.Instrument)
		}
		fmt.Fprintf(w, "  %-8s %-17s  %s\n", p.Name, opposition, best)
	}
	fmt.Fprintln(w, hills(r.Horizon))
}

// hills lists the directions where the terrain hides part of the sky.
func hills(h nightsky.Horizon) string {
	if !h.Available() {
		return fmt.Sprintf("Hills: not considered (%s)", deref(h.Reason))
	}
	var high []string
	for _, hill := range h.Hills {
		if hill.Altitude > 0 {
			high = append(high, fmt.Sprintf("%s %d°", hill.Direction, hill.Altitude))
		}
	}
	if len(high) == 0 {
		return "Hills: none in the way"
	}
	return "Hills: " + strings.Join(high, ", ")
}

// brightness never turns the atlas into a Bortle class, as its author asks.
func brightness(b nightsky.SkyBrightness, bortle int) string {
	text := fmt.Sprintf("Sky brightness: unavailable (%s)", deref(b.Reason))
	if b.Magnitude != nil {
		text = fmt.Sprintf("Sky brightness: %.1f mag/arcsec² straight up, %s", *b.Magnitude, deref(b.Description))
	}
	if bortle != 0 {
		text += fmt.Sprintf("; Bortle %d, given by you", bortle)
	}
	return text
}

// History writes past alerts, in the computer's time zone.
func History(w io.Writer, events []store.Event) {
	if len(events) == 0 {
		fmt.Fprintln(w, "No alerts yet.")
	}
	for _, e := range events {
		fmt.Fprintf(w, "%s  %s: %s\n", e.Timestamp.Local().Format("_2 Jan 2006 15:04"), e.Title, e.Message)
	}
}

// Place names a location, saying when it is only an estimate.
func Place(l nightsky.Location) string {
	name := cmp.Or(deref(l.Name), fmt.Sprintf("%.2f, %.2f", l.Latitude, l.Longitude))
	if l.Approximate {
		name += " (approximate location)"
	}
	return name
}

// Pass describes one visible pass of the space station.
func Pass(p nightsky.Pass) string {
	length := "under 1 min"
	if minutes := p.End.Sub(p.Start).Round(time.Minute); minutes >= time.Minute {
		length = fmt.Sprintf("%d min", minutes/time.Minute)
	}
	return fmt.Sprintf("ISS, %s, up to %d°, %s → %s", length, p.Altitude, p.From, p.To)
}

// Asteroid describes one close approach.
func Asteroid(a neo.Asteroid, zone *time.Location) string {
	return fmt.Sprintf("%s, %.0f–%.0f m, passes at %.2f lunar distances on %s; not visible to the naked eye",
		a.Name, a.MinMeters, a.MaxMeters, a.MissKM/neo.LunarDistanceKM, a.At.In(zone).Format(momentFormat))
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
