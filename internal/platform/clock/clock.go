// Package clock provides a Clock port so that time-dependent logic can be
// tested deterministically. Domain and application code should depend on the
// Clock interface rather than calling time.Now() directly.
package clock

import "time"

// Clock is the port for reading the current time.
type Clock interface {
	Now() time.Time
}

// Real is the production Clock backed by the system clock.
type Real struct{}

// New returns a Clock backed by the system clock.
func New() Real { return Real{} }

// Now reports the current system time, without the monotonic reading: that one
// stops while the computer is suspended, which would hide the time spent asleep.
func (Real) Now() time.Time { return time.Now().Round(0) }

// Fake is a controllable Clock for tests.
type Fake struct {
	current time.Time
}

// NewFake returns a Fake clock set to the given time.
func NewFake(t time.Time) *Fake { return &Fake{current: t} }

// Now reports the fake's current time.
func (f *Fake) Now() time.Time { return f.current }

// Advance moves the fake clock forward by d.
func (f *Fake) Advance(d time.Duration) { f.current = f.current.Add(d) }

// Set moves the fake clock to an absolute time.
func (f *Fake) Set(t time.Time) { f.current = t }
