package notifier

import (
	"fmt"
	"strings"
	"time"

	"github.com/paulo5/astro-notifier/internal/models"
)

// Notifier delivers notifications to the user.
// Currently prints to the console; designed to be extended with other
// delivery methods (email, push, webhook, etc.).
type Notifier struct{}

// New returns a new Notifier.
func New() *Notifier {
	return &Notifier{}
}

// Send prints a formatted notification to the console.
func (n *Notifier) Send(notification models.Notification) {
	ts := time.Now().Format("15:04:05")
	separator := strings.Repeat("─", 50)

	fmt.Println(separator)
	fmt.Printf("[%s] %s\n", ts, notification.Title)
	fmt.Printf("Source : %s\n", notification.Source)
	fmt.Printf("Details: %s\n", notification.Message)
	fmt.Println(separator)
	fmt.Println()
}
