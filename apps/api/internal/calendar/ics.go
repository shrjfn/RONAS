package calendar

import (
	"strings"
	"time"

	"github.com/google/uuid"
)

// EventSummary is the title of every event the platform writes, in the ICS feed
// and in a connected Google or Outlook calendar. Calendar backends are third
// parties, so the title is neutral: never a name, a counterpart, or anything
// about why the person is in therapy.
const EventSummary = "RONAS session"

// FeedItem is what the feed needs from a booking: an id, a start, a length.
// There is deliberately nothing else to leak.
type FeedItem struct {
	ID          uuid.UUID
	StartsAt    time.Time
	DurationMin int
}

func icsDate(t time.Time) string { return t.UTC().Format("20060102T150405Z") }

// BuildFeed renders the personal ICS feed. Each event has a UID, a stamp, a
// start, an end, and the neutral summary. There is no description, location,
// organizer, attendee, or link.
func BuildFeed(items []FeedItem, now time.Time) string {
	stamp := icsDate(now)
	lines := []string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//RONAS//Sessions//EN",
		"CALSCALE:GREGORIAN",
		"X-WR-CALNAME:RONAS",
	}
	for _, it := range items {
		end := it.StartsAt.Add(time.Duration(it.DurationMin) * time.Minute)
		lines = append(lines,
			"BEGIN:VEVENT",
			"UID:"+it.ID.String()+"@ronas",
			"DTSTAMP:"+stamp,
			"DTSTART:"+icsDate(it.StartsAt),
			"DTEND:"+icsDate(end),
			"SUMMARY:"+EventSummary,
			"END:VEVENT",
		)
	}
	lines = append(lines, "END:VCALENDAR", "")
	return strings.Join(lines, "\r\n")
}
