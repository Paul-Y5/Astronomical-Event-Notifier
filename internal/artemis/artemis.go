// Package artemis reminds about the next Artemis mission: monthly while the
// launch is far off, weekly once it is near.
package artemis

import (
	"fmt"
	"time"

	"github.com/Paul-Y5/lynceus/internal/models"
)

// Kind identifies these reminders in the history.
const Kind = "artemis"

const (
	monthlyReminder = 30 * 24 * time.Hour
	weeklyReminder  = 7 * 24 * time.Hour
	// nearLaunchWindow is how close to the target date reminders become weekly.
	nearLaunchWindow = 56 * 24 * time.Hour
)

// Mission is the mission being awaited.
type Mission struct {
	Name           string
	ExpectedLaunch string    // for people, such as "2027"
	LaunchTarget   time.Time // approximate, only sets the rhythm
}

// CurrentMission returns the next mission. Update it as NASA firms up dates.
func CurrentMission() Mission {
	return Mission{
		Name:           "Artemis III",
		ExpectedLaunch: "2027",
		LaunchTarget:   time.Date(2027, time.June, 1, 0, 0, 0, 0, time.UTC),
	}
}

// Reminder returns the reminder due at now, given when the last one was sent
// (zero for never).
func Reminder(m Mission, last, now time.Time) (models.Notification, bool) {
	interval := monthlyReminder
	if m.LaunchTarget.Sub(now) <= nearLaunchWindow {
		interval = weeklyReminder
	}
	if !last.IsZero() && now.Sub(last) < interval {
		return models.Notification{}, false
	}
	message := fmt.Sprintf("%s is expected to launch in %s.", m.Name, m.ExpectedLaunch)
	if left := m.LaunchTarget.Sub(now); left > 0 {
		message += fmt.Sprintf(" Approximately %s to go.", humanizeCountdown(left))
	}
	return models.Notification{
		Title:   m.Name + " is coming",
		Source:  "NASA Artemis program",
		Message: message,
		Kind:    Kind,
		Subject: m.Name,
		EventAt: now,
		EndsAt:  now.Add(24 * time.Hour),
	}, true
}

// humanizeCountdown renders a coarse time remaining.
func humanizeCountdown(d time.Duration) string {
	days := int(d.Hours() / 24)
	switch {
	case days >= 60:
		return fmt.Sprintf("~%d months", days/30)
	case days >= 14:
		return fmt.Sprintf("~%d weeks", days/7)
	case days >= 1:
		return fmt.Sprintf("~%d days", days)
	default:
		return "less than a day"
	}
}
