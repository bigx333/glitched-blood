package harness

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
)

// Times are named by how they relate to the moment of the step that shows
// them, never just masked: a time that is off by a day, or a day taken from
// the wrong time zone, changes the name.
//
//	<time>                          now
//	<time +5m>, <time -30d>         a fixed distance from now
//	<midnight UTC, day -3>          the start of a day
//	<ahead, on the minute>          the next run of a schedule
//	<today UTC>, <today local>      the day of the run
//
// Every world runs in a zone where the local day differs from the UTC day, so
// the two can't be mistaken for each other. When another zone is asked for and
// the days coincide, the name says "UTC or local", which matches both.

const (
	utcOrLocal = "UTC or local"
	// far is the distance beyond which a time is a fixed date of a fixture.
	far = 400 * 24 * time.Hour
)

var (
	dayRE   = regexp.MustCompile(`\b(\d{4}-\d\d-\d\d)\b`)
	whichRE = regexp.MustCompile(`(<[^<>]*?)\b(UTC or local|UTC|local)\b`)
	zoneRE  = regexp.MustCompile(`(<[^<>]*?), zone (UTC or local|local)>`)
)

// clock tells the time as the processes under test see it.
type clock struct {
	shift time.Duration
	loc   *time.Location
	start time.Time // when the world began, on this clock
}

func (c *clock) now() time.Time { return time.Now().Add(c.shift) }

// apartZone returns a zone where it is another day than in UTC.
func apartZone(now time.Time) string {
	if now.UTC().Hour() < 12 {
		return "Etc/GMT+12" // twelve hours behind UTC: still yesterday
	}
	return "Etc/GMT-12" // twelve hours ahead: already tomorrow
}

// describe names t as seen at now, or returns "" for a fixed date. A schedule
// is the next run of an automation.
func (c *clock) describe(t, now time.Time, schedule bool) string {
	d := t.Sub(now)
	recent := func(d time.Duration) bool { return d > -10*time.Minute && d <= 2*time.Minute }
	// Files carry the real time even when the clock is shifted.
	if c.shift != 0 && recent(t.Sub(now.Add(-c.shift))) {
		return "time"
	}
	if d < -far || d > far {
		return ""
	}
	// First, because the next full hour may be near, and is midnight once a day.
	if schedule && t.Second() == 0 && t.Nanosecond() == 0 && d > 0 && d <= 25*time.Hour {
		return "ahead, on the minute"
	}
	if recent(d) {
		return "time"
	}
	utc, local := isMidnight(t.UTC()), isMidnight(t.In(c.loc))
	switch {
	case utc && local:
		return fmt.Sprintf("midnight %s, day %+d", utcOrLocal, dayDiff(t.UTC(), now.UTC()))
	case utc:
		return fmt.Sprintf("midnight UTC, day %+d", dayDiff(t.UTC(), now.UTC()))
	case local:
		return fmt.Sprintf("midnight local, day %+d", dayDiff(t.In(c.loc), now.In(c.loc)))
	}
	abs := time.Duration(math.Abs(float64(d)))
	unit, name := 24*time.Hour, "d"
	switch {
	case abs < 90*time.Minute:
		unit, name = 5*time.Minute, "m"
	case abs < 36*time.Hour:
		unit, name = time.Hour, "h"
	}
	n := int(math.Round(float64(d) / float64(unit)))
	if name == "m" {
		n *= 5
	}
	return fmt.Sprintf("time %+d%s", n, name)
}

func isMidnight(t time.Time) bool {
	return t.Hour() == 0 && t.Minute() == 0 && t.Second() == 0 && t.Nanosecond() == 0
}

func dayDiff(a, b time.Time) int {
	day := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }
	return int(day(a).Sub(day(b)).Hours() / 24)
}

// timeText names an RFC 3339 or SQLite time inside a text.
func (c *clock) timeText(m string, now time.Time, schedule bool) string {
	p := timeRE.FindStringSubmatch(m)
	zone := p[3]
	layout := "2006-01-02" + m[10:11] + "15:04:05"
	t, err := time.Parse(layout+map[bool]string{true: "", false: "Z0700"}[zone == ""], strings.Replace(m[:len(m)-len(zone)]+strings.ReplaceAll(zone, ":", ""), ",", ".", 1))
	if err != nil {
		return m
	}
	name := c.describe(t, now, schedule)
	if name == "" {
		return m
	}
	if m[10] == ' ' {
		name += ", with a space"
	}
	_, want := t.In(c.loc).Zone()
	_, got := t.Zone()
	switch {
	case zone == "":
		name += ", no zone"
	case zone == "Z" && want == 0:
		name += ", zone " + utcOrLocal
	case zone == "Z":
	case got == want:
		name += ", zone local"
	default:
		name += ", zone " + zone
	}
	return "<" + name + ">"
}

// dayText names a date without a time when it is the day of the run.
func (c *clock) dayText(m string, now time.Time) string {
	is := func(loc *time.Location) bool {
		return m == now.In(loc).Format("2006-01-02") || m == c.start.In(loc).Format("2006-01-02")
	}
	if which := which(is(time.UTC), is(c.loc)); which != "" {
		return "<today " + which + ">"
	}
	return m
}

func which(utc, local bool) string {
	switch {
	case utc && local:
		return utcOrLocal
	case utc:
		return "UTC"
	case local:
		return "local"
	}
	return ""
}

// runTitle names the "(Jan 2 15:04)" that ends an automation run's title.
func (c *clock) runTitle(m string, now time.Time) string {
	is := func(loc *time.Location) bool {
		for t := c.start.Add(-time.Minute); !t.After(now.Add(time.Minute)); t = t.Add(30 * time.Second) {
			if m == t.In(loc).Format("(Jan 2 15:04)") {
				return true
			}
		}
		return false
	}
	if which := which(is(time.UTC), is(c.loc)); which != "" {
		return "(<this minute, " + which + ">)"
	}
	return m
}

// sameText compares two normalised texts. A run in which the UTC and the local
// day coincide can't tell them apart.
func sameText(want, got string) bool {
	if want == got {
		return true
	}
	if !strings.Contains(got, utcOrLocal) {
		return false
	}
	blur := func(s string) string {
		return whichRE.ReplaceAllString(zoneRE.ReplaceAllString(s, "${1}>"), "${1}"+utcOrLocal)
	}
	return blur(want) == blur(got)
}

// DaySensitive reports whether a transcript holds the day of the run. Such a
// scenario must not run across midnight.
func (t *Transcript) DaySensitive() bool {
	raw := compact(t)
	return strings.Contains(raw, "<today ") || strings.Contains(raw, "midnight ")
}

// StrayDates lists dates near today that a recording left as they are: it
// would fail on another day.
func (t *Transcript) StrayDates(now time.Time) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range dayRE.FindAllString(compact(t), -1) {
		d, err := time.Parse("2006-01-02", m)
		if err == nil && d.Sub(now) < far && now.Sub(d) < far && !seen[m] {
			seen[m] = true
			out = append(out, m)
		}
	}
	return out
}

// UntilMidnight is the time left to the next midnight, in UTC or the zone.
func UntilMidnight(now time.Time, loc *time.Location) time.Duration {
	left := 24 * time.Hour
	for _, l := range []*time.Location{time.UTC, loc} {
		t := now.In(l)
		next := time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, l)
		left = min(left, next.Sub(now))
	}
	return left
}
