package artemis

import (
	"encoding/xml"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const nasaBlogFeedURL = "https://www.nasa.gov/blogs/artemis/feed/"

// RSS feed XML structure.
type rssFeed struct {
	XMLName xml.Name   `xml:"rss"`
	Channel rssChannel `xml:"channel"`
}

type rssChannel struct {
	Items []rssItem `xml:"item"`
}

type rssItem struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	PubDate     string `xml:"pubDate"`
	Description string `xml:"description"`
	Content     string `xml:"encoded"`
}

// Keyword patterns for event classification.
var keywordPatterns = []struct {
	Pattern  *regexp.Regexp
	Category string
	Priority string
}{
	{regexp.MustCompile(`(?i)\b(translunar injection|TLI)\b`), "TLI Burn", PriorityCritical},
	{regexp.MustCompile(`(?i)\b(lunar flyby|closest approach|perisel[eè]ne)\b`), "Lunar Flyby", PriorityCritical},
	{regexp.MustCompile(`(?i)\b(splashdown|reentry|re-entry)\b`), "Reentry/Splashdown", PriorityCritical},
	{regexp.MustCompile(`(?i)\b(engine burn|correction burn|trajectory correction|TCM|MCC)\b`), "Engine Burn", PriorityHigh},
	{regexp.MustCompile(`(?i)\b(separation|stage sep|jettison|ICPS)\b`), "Separation Event", PriorityHigh},
	{regexp.MustCompile(`(?i)\b(abort|anomaly|contingency|safe mode)\b`), "Anomaly", PriorityCritical},
	{regexp.MustCompile(`(?i)\b(go for|poll.{0,10}go|thumbs up)\b`), "Go Decision", PriorityHigh},
	{regexp.MustCompile(`(?i)\b(crew rest|sleep period|wake)\b`), "Crew Status", PriorityLow},
	{regexp.MustCompile(`(?i)\b(EVA|spacewalk|hatch)\b`), "EVA Activity", PriorityHigh},
	{regexp.MustCompile(`(?i)\b(orbit insertion|orbital)\b`), "Orbital Maneuver", PriorityHigh},
	{regexp.MustCompile(`(?i)\b(photo|image|view|earthrise)\b`), "Imagery", PriorityLow},
}

// LiveFeedParser fetches and parses the NASA Artemis blog RSS feed.
type LiveFeedParser struct {
	httpClient *http.Client
	lastSeen   time.Time // only return entries newer than this
}

// NewLiveFeedParser creates a parser that tracks which entries have been seen.
func NewLiveFeedParser() *LiveFeedParser {
	return &LiveFeedParser{
		httpClient: &http.Client{Timeout: 15 * time.Second},
		lastSeen:   time.Now().UTC().Add(-24 * time.Hour), // start with last 24h
	}
}

// FetchNewEntries returns blog entries published since the last fetch.
func (p *LiveFeedParser) FetchNewEntries() ([]BlogEntry, error) {
	req, err := http.NewRequest("GET", nasaBlogFeedURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "AstroNotifier/1.0 (educational project)")

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch Artemis blog: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Artemis blog returned status %d", resp.StatusCode)
	}

	var feed rssFeed
	if err := xml.NewDecoder(resp.Body).Decode(&feed); err != nil {
		return nil, fmt.Errorf("failed to parse RSS: %w", err)
	}

	var entries []BlogEntry
	for _, item := range feed.Channel.Items {
		pubDate, err := parseRSSDate(item.PubDate)
		if err != nil || !pubDate.After(p.lastSeen) {
			continue
		}

		content := item.Content
		if content == "" {
			content = item.Description
		}
		content = stripHTML(content)

		entries = append(entries, BlogEntry{
			Title:    item.Title,
			Link:     item.Link,
			PubDate:  pubDate,
			Content:  content,
			Category: classifyContent(item.Title + " " + content),
		})
	}

	// Update watermark to newest entry.
	if len(entries) > 0 {
		p.lastSeen = entries[0].PubDate
	}

	return entries, nil
}

// ToEvents converts blog entries into structured Artemis events.
func (p *LiveFeedParser) ToEvents(entries []BlogEntry) []Event {
	events := make([]Event, 0, len(entries))
	for _, e := range entries {
		priority := classifyPriority(e.Title + " " + e.Content)
		// Truncate description to a readable length.
		desc := e.Content
		if len(desc) > 300 {
			desc = desc[:300] + "..."
		}

		events = append(events, Event{
			Timestamp:   e.PubDate,
			Title:       e.Title,
			Description: desc,
			Category:    CategoryParsed,
			Priority:    priority,
			Source:      "NASA Artemis Blog",
		})
	}
	return events
}

// classifyContent returns a high-level event type from text content.
func classifyContent(text string) string {
	for _, kw := range keywordPatterns {
		if kw.Pattern.MatchString(text) {
			return kw.Category
		}
	}
	return "Mission Update"
}

// classifyPriority returns the highest-matching priority from text.
func classifyPriority(text string) string {
	best := PriorityLow
	for _, kw := range keywordPatterns {
		if kw.Pattern.MatchString(text) {
			if priorityRank(kw.Priority) > priorityRank(best) {
				best = kw.Priority
			}
		}
	}
	return best
}

func priorityRank(p string) int {
	switch p {
	case PriorityCritical:
		return 4
	case PriorityHigh:
		return 3
	case PriorityMedium:
		return 2
	default:
		return 1
	}
}

// parseRSSDate handles RFC 2822 dates from RSS feeds.
func parseRSSDate(s string) (time.Time, error) {
	formats := []string{
		time.RFC1123Z,                    // "Mon, 02 Jan 2006 15:04:05 -0700"
		time.RFC1123,                     // "Mon, 02 Jan 2006 15:04:05 MST"
		"Mon, 2 Jan 2006 15:04:05 -0700", // single-digit day
		"Mon, 2 Jan 2006 15:04:05 MST",
		"2006-01-02T15:04:05Z07:00",
	}
	for _, f := range formats {
		if t, err := time.Parse(f, s); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("cannot parse date: %s", s)
}

// stripHTML removes HTML tags from a string.
func stripHTML(s string) string {
	re := regexp.MustCompile(`<[^>]*>`)
	s = re.ReplaceAllString(s, " ")
	s = strings.Join(strings.Fields(s), " ")
	return strings.TrimSpace(s)
}
