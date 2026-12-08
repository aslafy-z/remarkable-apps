package main

import (
	"strings"
	"testing"
	"time"
)

// googleFeed looks like what Google Calendar serves on a secret address:
// CRLF line ends, folded lines, a VTIMEZONE, alarms inside events.
const googleFeed = "BEGIN:VCALENDAR\r\n" +
	"PRODID:-//Google Inc//Google Calendar 70.9054//EN\r\n" +
	"VERSION:2.0\r\n" +
	"X-WR-CALNAME:Perso\r\n" +
	"X-WR-TIMEZONE:Europe/Paris\r\n" +
	"BEGIN:VTIMEZONE\r\nTZID:Europe/Paris\r\nBEGIN:STANDARD\r\nTZOFFSETFROM:+0200\r\nTZOFFSETTO:+0100\r\nDTSTART:19701025T030000\r\nEND:STANDARD\r\nEND:VTIMEZONE\r\n" +
	// Weekly meeting on Mondays at 09:30 Paris time, across the DST change.
	"BEGIN:VEVENT\r\n" +
	"DTSTART;TZID=Europe/Paris:20261005T093000\r\n" +
	"DTEND;TZID=Europe/Paris:20261005T103000\r\n" +
	"RRULE:FREQ=WEEKLY;BYDAY=MO\r\n" +
	"EXDATE;TZID=Europe/Paris:20261019T093000\r\n" +
	"UID:weekly@google.com\r\n" +
	"SUMMARY:Point d\\, équipe\r\n" +
	"DESCRIPTION:Ordre du jour :\\n<b>budget</b><br>et&nbsp;planning\r\n" +
	"LOCATION:Salle 2\r\n" +
	"BEGIN:VALARM\r\nACTION:DISPLAY\r\nDESCRIPTION:This is an event reminder\r\nTRIGGER:-P0DT0H10M0S\r\nEND:VALARM\r\n" +
	"END:VEVENT\r\n" +
	// One occurrence moved to the afternoon.
	"BEGIN:VEVENT\r\n" +
	"DTSTART;TZID=Europe/Paris:20261026T140000\r\n" +
	"DTEND;TZID=Europe/Paris:20261026T150000\r\n" +
	"RECURRENCE-ID;TZID=Europe/Paris:20261026T093000\r\n" +
	"UID:weekly@google.com\r\n" +
	"SUMMARY:Point d'équipe (décalé)\r\n" +
	"END:VEVENT\r\n" +
	// One occurrence cancelled.
	"BEGIN:VEVENT\r\n" +
	"DTSTART;TZID=Europe/Paris:20261102T093000\r\n" +
	"DTEND;TZID=Europe/Paris:20261102T103000\r\n" +
	"RECURRENCE-ID;TZID=Europe/Paris:20261102T093000\r\n" +
	"STATUS:CANCELLED\r\n" +
	"UID:weekly@google.com\r\n" +
	"SUMMARY:Point d'équipe\r\n" +
	"END:VEVENT\r\n" +
	// Three-day all-day event.
	"BEGIN:VEVENT\r\n" +
	"DTSTART;VALUE=DATE:20261023\r\n" +
	"DTEND;VALUE=DATE:20261026\r\n" +
	"UID:trip@google.com\r\n" +
	"SUMMARY:Week-end à Lyon avec un titre assez long pour être pl\r\n" +
	" ié sur deux lignes\r\n" +
	"END:VEVENT\r\n" +
	// Overnight event in UTC.
	"BEGIN:VEVENT\r\n" +
	"DTSTART:20261021T210000Z\r\n" +
	"DTEND:20261022T060000Z\r\n" +
	"UID:night@google.com\r\n" +
	"SUMMARY:Train de nuit\r\n" +
	"ORGANIZER;CN=Alice:mailto:alice@example.com\r\n" +
	"ATTENDEE;CN=\"Bob; B.\";PARTSTAT=ACCEPTED:mailto:bob@example.com\r\n" +
	"ATTENDEE;PARTSTAT=NEEDS-ACTION:mailto:carol@example.com\r\n" +
	"END:VEVENT\r\n" +
	// Yearly birthday, all day.
	"BEGIN:VEVENT\r\n" +
	"DTSTART;VALUE=DATE:20001022\r\n" +
	"DTEND;VALUE=DATE:20001023\r\n" +
	"RRULE:FREQ=YEARLY\r\n" +
	"UID:bday@google.com\r\n" +
	"SUMMARY:Anniversaire\r\n" +
	"END:VEVENT\r\n" +
	"END:VCALENDAR\r\n"

func paris(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func mustFeed(t *testing.T, loc *time.Location) *feed {
	t.Helper()
	f, err := parseFeed([]byte(googleFeed), loc)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestParseFeed(t *testing.T) {
	loc := paris(t)
	f := mustFeed(t, loc)
	if f.Name != "Perso" || f.TZ != "Europe/Paris" {
		t.Fatalf("name %q tz %q", f.Name, f.TZ)
	}
	if len(f.Events) != 6 {
		t.Fatalf("%d events", len(f.Events))
	}
	weekly := f.Events[0]
	if weekly.Summary != "Point d, équipe" {
		t.Errorf("summary %q", weekly.Summary)
	}
	if !strings.HasPrefix(weekly.Description, "Ordre du jour :\n") {
		t.Errorf("description %q (the alarm's must not override it)", weekly.Description)
	}
	if got := weekly.Start.Format(time.RFC3339); got != "2026-10-05T09:30:00+02:00" {
		t.Errorf("start %s", got)
	}
	if len(weekly.ExDates) != 1 {
		t.Errorf("exdates %v", weekly.ExDates)
	}
	trip := f.Events[3]
	if !trip.AllDay || trip.Summary != "Week-end à Lyon avec un titre assez long pour être plié sur deux lignes" {
		t.Errorf("trip %+v", trip)
	}
	night := f.Events[4]
	if night.Organizer != "Alice" || len(night.Attendees) != 2 || night.Attendees[0] != "Bob; B." || night.Attendees[1] != "carol@example.com" {
		t.Errorf("people %q %q", night.Organizer, night.Attendees)
	}
}

func TestParseRejectsHTML(t *testing.T) {
	if _, err := parseFeed([]byte("<!doctype html><html>"), time.UTC); err != errNotCalendar {
		t.Fatalf("err %v", err)
	}
}

func TestDuration(t *testing.T) {
	cases := map[string]time.Duration{
		"PT1H30M":     90 * time.Minute,
		"P1D":         24 * time.Hour,
		"P1W":         7 * 24 * time.Hour,
		"-PT15M":      -15 * time.Minute,
		"P0DT0H10M0S": 10 * time.Minute,
		"P1DT2H3M4S":  26*time.Hour + 3*time.Minute + 4*time.Second,
	}
	for in, want := range cases {
		got, ok := parseDuration(in)
		if !ok || got != want {
			t.Errorf("%s: %v %v", in, got, ok)
		}
	}
	if _, ok := parseDuration("1H"); ok {
		t.Error("accepted a duration without P")
	}
}

func TestLocationWithPrefix(t *testing.T) {
	loc := location("/mozilla.org/20050126_1/Europe/Paris", time.UTC)
	if loc.String() != "Europe/Paris" {
		t.Fatalf("got %s", loc)
	}
	if location("Nowhere/Land", time.UTC) != time.UTC {
		t.Fatal("unknown zone should fall back")
	}
}

func TestExpandRecurrences(t *testing.T) {
	loc := paris(t)
	ix := newIndex(mustFeed(t, loc))
	from := time.Date(2026, 10, 12, 0, 0, 0, 0, loc)
	occ := ix.between(from, from.AddDate(0, 0, 29))
	var got []string
	for _, o := range occ {
		got = append(got, o.start.In(loc).Format("01-02 15:04")+" "+o.ev.Summary)
	}
	want := []string{
		"10-12 09:30 Point d, équipe",
		// 10-19 is excluded.
		"10-21 23:00 Train de nuit",
		"10-22 00:00 Anniversaire",
		"10-23 00:00 Week-end à Lyon avec un titre assez long pour être plié sur deux lignes",
		// Moved occurrence; the original 09:30 is gone. Clocks went back
		// on 10-25, the rule keeps 09:30 local time.
		"10-26 14:00 Point d'équipe (décalé)",
		// 11-02 is cancelled.
		"11-09 09:30 Point d, équipe",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if occ[len(occ)-1].start.Format(time.RFC3339) != "2026-11-09T09:30:00+01:00" {
		t.Errorf("after DST: %s", occ[len(occ)-1].start.Format(time.RFC3339))
	}
}

func TestBuildDays(t *testing.T) {
	loc := paris(t)
	f := mustFeed(t, loc)
	cal := &calendar{conf: calendarConf{ID: "c1"}, ix: newIndex(f)}
	keys := map[string]shown{}
	days := buildDays([]*calendar{cal}, time.Date(2026, 10, 21, 12, 0, 0, 0, loc), 6, loc, keys)
	if len(days) != 6 || days[0].Date != "2026-10-21" {
		t.Fatalf("days %+v", days)
	}
	// Night train: 23:00 on the 21st to 08:00 on the 22nd (UTC+2).
	n1 := days[0].Items[0]
	if n1.Start != "23:00" || n1.End != "" || !n1.After || n1.StartMin != 23*60 || n1.EndMin != 1440 {
		t.Errorf("night day 1 %+v", n1)
	}
	var n2 item
	for _, it := range days[1].Items {
		if it.Title == "Train de nuit" {
			n2 = it
		}
	}
	if n2.Start != "" || n2.End != "08:00" || !n2.Before || n2.StartMin != 0 || n2.EndMin != 480 || n2.AllDay {
		t.Errorf("night day 2 %+v", n2)
	}
	// All-day items come first.
	if !days[1].Items[0].AllDay || days[1].Items[0].Title != "Anniversaire" {
		t.Errorf("day 2 order %+v", days[1].Items)
	}
	// The trip covers the 23rd, 24th and 25th only (DTEND is exclusive).
	for i, want := range []bool{false, false, true, true, true, false} {
		has := false
		for _, it := range days[i].Items {
			if strings.HasPrefix(it.Title, "Week-end") {
				has = true
				if !it.AllDay {
					t.Errorf("trip not all-day on %s", days[i].Date)
				}
			}
		}
		if has != want {
			t.Errorf("%s trip %v", days[i].Date, has)
		}
	}
	if len(keys) != 4 {
		t.Errorf("%d keys", len(keys))
	}
	// Hidden calendars are left out.
	cal.conf.Hidden = true
	for _, d := range buildDays([]*calendar{cal}, time.Date(2026, 10, 21, 0, 0, 0, 0, loc), 6, loc, nil) {
		if len(d.Items) != 0 {
			t.Fatalf("hidden calendar shown on %s", d.Date)
		}
	}
}

func TestFitDays(t *testing.T) {
	days := []day{{Date: "2026-12-01"}}
	for i := 0; i < 400; i++ {
		days[0].Items = append(days[0].Items, item{Key: strings.Repeat("k", 40), Title: strings.Repeat("t", 80), Loc: "somewhere"})
	}
	out := fitDays(days, 20000)
	if len(out[0].Items) == 0 || out[0].More == 0 || out[0].More+len(out[0].Items) != 400 || out[0].Items[0].Loc != "" {
		t.Fatalf("items %d more %d", len(out[0].Items), out[0].More)
	}
}

func TestDetail(t *testing.T) {
	loc := paris(t)
	f := mustFeed(t, loc)
	cal := &calendar{conf: calendarConf{ID: "c1"}, ix: newIndex(f), name: "Perso"}
	keys := map[string]shown{}
	buildDays([]*calendar{cal}, time.Date(2026, 10, 12, 0, 0, 0, 0, loc), 21, loc, keys)
	var d detail
	for k, sh := range keys {
		if sh.occ.ev.UID == "weekly@google.com" && sh.occ.start.Day() == 12 {
			d = makeDetail(k, sh, "Perso", loc)
		}
	}
	if d.When != "lundi 12 octobre 2026, 09:30 – 10:30" || d.Repeat != "Se répète chaque semaine" || d.Calendar != "Perso" {
		t.Errorf("detail %+v", d)
	}
	for k, sh := range keys {
		if sh.occ.ev.Summary == "Point d'équipe (décalé)" {
			if got := makeDetail(k, sh, "Perso", loc).Repeat; got != "Se répète chaque semaine" {
				t.Errorf("moved occurrence repeat %q", got)
			}
		}
	}
	if d.Text != "Ordre du jour :\nbudget\net planning" {
		t.Errorf("text %q", d.Text)
	}
	trip := occurrence{ev: f.Events[3], start: f.Events[3].Start, end: f.Events[3].End}
	if got := frWhen(trip, loc); got != "du vendredi 23 octobre au dimanche 25 octobre 2026" {
		t.Errorf("trip when %q", got)
	}
	night := occurrence{ev: f.Events[4], start: f.Events[4].Start, end: f.Events[4].End}
	if got := frWhen(night, loc); got != "mercredi 21 octobre 23:00 → jeudi 22 octobre 2026 08:00" {
		t.Errorf("night when %q", got)
	}
	if got := frRepeat("FREQ=WEEKLY;INTERVAL=2;BYDAY=TU"); got != "Se répète tous les 2 semaines" {
		t.Errorf("repeat %q", got)
	}
}

func TestDuplicatesShownOnce(t *testing.T) {
	loc := paris(t)
	f := mustFeed(t, loc)
	cal := &calendar{conf: calendarConf{ID: "a"}, ix: newIndex(f)}
	copyCal := &calendar{conf: calendarConf{ID: "b"}, ix: newIndex(f)}
	days := buildDays([]*calendar{cal, copyCal}, time.Date(2026, 10, 12, 0, 0, 0, 0, loc), 1, loc, nil)
	if len(days[0].Items) != 1 {
		t.Fatalf("items %+v", days[0].Items)
	}
}
