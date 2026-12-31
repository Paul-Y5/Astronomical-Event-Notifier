// Package models holds the types shared by producers and consumers of alerts.
package models

import "time"

// Notification represents a message to be delivered to the user.
type Notification struct {
	Title   string
	Message string
	Source  string

	// Kind, Subject and EventAt identify what the alert is about, so that the
	// same event is not announced twice. Empty for producers that do not need it.
	Kind    string
	Subject string
	EventAt time.Time
	// EndsAt is when the alert stops being useful.
	EndsAt time.Time
}
