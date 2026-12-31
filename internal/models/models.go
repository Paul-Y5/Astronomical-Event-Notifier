// Package models holds the types shared by producers and consumers of alerts.
package models

// Notification represents a message to be delivered to the user.
type Notification struct {
	Title   string
	Message string
	Source  string
}
