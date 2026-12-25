package harness

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func at(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func normalizerAt(t *testing.T, now, zone string) *normalizer {
	t.Helper()
	c := &clock{start: at(t, now)}
	if zone == "" {
		zone = apartZone(c.start)
	}
	var err error
	if c.loc, err = time.LoadLocation(zone); err != nil {
		t.Fatal(err)
	}
	return newNormalizer("/root-x", "/root-y", c)
}

func TestTheDefaultZoneIsAlwaysOnAnotherDay(t *testing.T) {
	for h := range 48 {
		now := at(t, "2026-12-31T00:00:00Z").Add(time.Duration(h) * 30 * time.Minute)
		loc, err := time.LoadLocation(apartZone(now))
		if err != nil {
			t.Fatal(err)
		}
		if now.Format("2006-01-02") == now.In(loc).Format("2006-01-02") {
			t.Errorf("%s is the same day in %s", now, loc)
		}
	}
}

func TestDatesAreNamedNotMasked(t *testing.T) {
	// 02:00 UTC on New Year's Day; in the default zone it is still 14:00 the day before.
	n := normalizerAt(t, "2027-01-01T02:00:00Z", "")
	for in, want := range map[string]string{
		"2027-01-01":                "<today UTC>",
		"2026-12-31":                "<today local>",
		"2026-12-30":                "2026-12-30", // wrong in both zones: stays visible
		"2027-01-02":                "2027-01-02",
		"superseded 2027-01-01.":    "superseded <today UTC>.",
		"2027-01-01T01:59:58.5Z":    "<time>",
		"2026-12-31T13:59:58-12:00": "<time, zone local>",
		"2027-01-01T03:59:58+02:00": "<time, zone +02:00>",
		"2027-01-01 01:59:58":       "<time, with a space, no zone>",
		"2026-12-31T01:59:58Z":      "<time -24h>", // a day off
		"2027-01-01T02:05:00Z":      "<time +5m>",
		"2026-12-02T01:59:58Z":      "<time -30d>",
		"2027-01-01T00:00:00Z":      "<midnight UTC, day +0>",
		"2026-12-31T12:00:00Z":      "<midnight local, day +0>",
		"2020-01-02T03:04:05Z":      "2020-01-02T03:04:05Z",
		"2099-02-03T00:00:00Z":      "2099-02-03T00:00:00Z",
		"Nightly (Jan 1 02:00)":     "Nightly (<this minute, UTC>)",
		"Nightly (Dec 31 14:00)":    "Nightly (<this minute, local>)",
		"Nightly (Dec 31 02:00)":    "Nightly (Dec 31 02:00)",
	} {
		if got := n.text(in); got != want {
			t.Errorf("%q became %q, want %q", in, got, want)
		}
	}
	if got := n.valueAt("2027-01-01T03:00:00Z", "nextRunAt"); got != "<ahead, on the minute>" {
		t.Errorf("next run became %q", got)
	}
}

func TestComparingDays(t *testing.T) {
	for _, c := range []struct {
		want, got string
		same      bool
	}{
		{"<today UTC>", "<today UTC>", true},
		{"<today UTC>", "<today local>", false}, // the wrong zone
		{"<today UTC>", "2026-12-24", false},    // the wrong day
		{"<today UTC>", "<today UTC or local>", true},
		{"at <time, zone local> on <today local>", "at <time, zone UTC or local> on <today UTC or local>", true},
		{"<time, zone local>", "<time>", false},
		{"<time>", "<time, zone UTC or local>", true},
		{"<time -30d>", "<time -29d>", false},
	} {
		if sameText(c.want, c.got) != c.same {
			t.Errorf("sameText(%q, %q) is %v", c.want, c.got, !c.same)
		}
	}
}

func TestOpenAddressesAreRefused(t *testing.T) {
	fresh, used := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(used, "nova.sqlite"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args    []string
		env     map[string]string
		refused bool
	}{
		{[]string{"daemon", "--data-dir", fresh, "--port", "0"}, nil, false},
		{[]string{"daemon", "--data-dir", used, "--listen", "127.0.0.1:0", "--remote-token-file", "t"}, nil, false},
		{[]string{"daemon", "--data-dir", used, "--listen", "[::1]:0"}, nil, false},
		{[]string{"daemon", "--data-dir", fresh, "--listen", "0.0.0.0:0"}, nil, false}, // the daemon refuses this itself
		{[]string{"daemon", "--data-dir", fresh, "--listen", "0.0.0.0:0", "--remote-token-file", "t"}, nil, true},
		{[]string{"daemon", "--data-dir=" + fresh, "-listen=:0", "--remote-token-env=T"}, nil, true},
		{[]string{"daemon", "--data-dir", fresh, "--listen", "192.168.1.5:0"}, map[string]string{"NOVA_REMOTE_TOKEN": "x"}, true},
		{[]string{"daemon", "--data-dir", used, "--listen", "0.0.0.0:0"}, nil, true},
		{[]string{"daemon", "--listen", "0.0.0.0:0"}, nil, true},
	} {
		if why := opensToNetwork(c.args, c.env); (why != "") != c.refused {
			t.Errorf("%v: refusal is %q", c.args, why)
		}
	}
}
