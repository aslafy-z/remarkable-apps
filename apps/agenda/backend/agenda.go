package main

import (
	"encoding/json"
	"fmt"
	"html"
	"regexp"
	"sort"
	"strings"
	"time"
)

// item is one event on one day, as the frontend draws it. An event that
// spans several days gives one item per day.
type item struct {
	Key   string `json:"k"`
	Cal   int    `json:"c"`
	Title string `json:"t"`
	Loc   string `json:"l,omitempty"`
	// AllDay: an all-day event, or a timed one that covers the whole day.
	AllDay bool `json:"ad,omitempty"`
	// Start and end on this day as "15:04"; empty when the event starts
	// on an earlier day or ends on a later one.
	Start string `json:"s,omitempty"`
	End   string `json:"e,omitempty"`
	// Minutes from midnight, clamped to the day, to place it in a grid.
	StartMin int `json:"sm"`
	EndMin   int `json:"em"`
	// The event began on an earlier day / goes on after this one.
	Before bool `json:"b,omitempty"`
	After  bool `json:"a,omitempty"`
}

type day struct {
	Date  string `json:"d"`
	Items []item `json:"i"`
	// Items left out to keep the message within one socket record.
	More int `json:"more,omitempty"`
}

// shown is an occurrence handed to the frontend, kept so that a tap on it
// can open its detail.
type shown struct {
	occ occurrence
	cal int
}

func dayStart(t time.Time, loc *time.Location) time.Time {
	t = t.In(loc)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
}

func occKey(calID string, o occurrence) string {
	return fmt.Sprintf("%s|%s|%d", calID, o.ev.UID, o.start.Unix())
}

func minutesInto(t, day time.Time) int {
	if !t.After(day) {
		return 0
	}
	if !t.Before(day.AddDate(0, 0, 1)) {
		return 1440
	}
	return t.Hour()*60 + t.Minute()
}

// buildDays lays the visible calendars' occurrences out day by day from the
// local midnight of from, for n days. keys collects what was shown.
func buildDays(cals []*calendar, from time.Time, n int, loc *time.Location, keys map[string]shown) []day {
	first := dayStart(from, loc)
	last := first.AddDate(0, 0, n)
	days := make([]day, n)
	starts := make([]time.Time, n+1)
	for i := 0; i <= n; i++ {
		starts[i] = first.AddDate(0, 0, i)
		if i < n {
			days[i] = day{Date: starts[i].Format("2006-01-02"), Items: []item{}}
		}
	}
	// The same event often reaches a calendar several times (one copy per
	// invitation): identical title, place and times are shown once.
	seen := map[string]bool{}
	for ci, cal := range cals {
		if cal.conf.Hidden || cal.ix == nil {
			continue
		}
		for _, o := range cal.ix.between(first, last) {
			same := fmt.Sprintf("%s|%s|%d|%d|%t", o.ev.Summary, o.ev.Location, o.start.Unix(), o.end.Unix(), o.ev.AllDay)
			if seen[same] {
				continue
			}
			seen[same] = true
			key := occKey(cal.conf.ID, o)
			if keys != nil {
				keys[key] = shown{occ: o, cal: ci}
			}
			start, end := o.start.In(loc), o.end.In(loc)
			title := o.ev.Summary
			if title == "" {
				title = "(sans titre)"
			}
			for i := 0; i < n; i++ {
				ds, de := starts[i], starts[i+1]
				if !overlaps(start, end, ds, de) {
					continue
				}
				it := item{Key: key, Cal: ci, Title: title, Loc: o.ev.Location}
				it.Before = start.Before(ds)
				it.After = end.After(de)
				if o.ev.AllDay {
					it.AllDay = true
					it.EndMin = 1440
				} else {
					it.StartMin = minutesInto(start, ds)
					it.EndMin = 1440
					if !it.After {
						it.EndMin = minutesInto(end, ds)
					}
					if !it.Before {
						it.Start = start.Format("15:04")
					}
					if !it.After {
						it.End = end.Format("15:04")
					}
					it.AllDay = it.Before && (it.After || end.Equal(de))
				}
				days[i].Items = append(days[i].Items, it)
			}
		}
	}
	for i := range days {
		its := days[i].Items
		sort.SliceStable(its, func(a, b int) bool {
			if its[a].AllDay != its[b].AllDay {
				return its[a].AllDay
			}
			if its[a].StartMin != its[b].StartMin {
				return its[a].StartMin < its[b].StartMin
			}
			return its[a].EndMin > its[b].EndMin
		})
	}
	return days
}

// fitDays trims the days until their JSON fits in limit bytes: locations
// go first, then items beyond a per-day cap that shrinks.
func fitDays(days []day, limit int) []day {
	size := func() int {
		b, _ := json.Marshal(days)
		return len(b)
	}
	if size() <= limit {
		return days
	}
	for i := range days {
		for j := range days[i].Items {
			days[i].Items[j].Loc = ""
		}
	}
	for limitPerDay := 16; size() > limit && limitPerDay > 0; limitPerDay /= 2 {
		for i := range days {
			if len(days[i].Items) > limitPerDay {
				days[i].More += len(days[i].Items) - limitPerDay
				days[i].Items = days[i].Items[:limitPerDay]
			}
		}
	}
	return days
}

// detail is everything known about one occurrence.
type detail struct {
	Key       string   `json:"k"`
	Title     string   `json:"title"`
	Calendar  string   `json:"cal"`
	CalIndex  int      `json:"c"`
	When      string   `json:"when"`
	Repeat    string   `json:"repeat,omitempty"`
	Location  string   `json:"loc,omitempty"`
	Text      string   `json:"text,omitempty"`
	Organizer string   `json:"org,omitempty"`
	Attendees []string `json:"att,omitempty"`
	More      int      `json:"attMore,omitempty"`
	URL       string   `json:"url,omitempty"`
	Status    string   `json:"status,omitempty"`
	Date      string   `json:"d"`
}

var (
	frDays   = []string{"dimanche", "lundi", "mardi", "mercredi", "jeudi", "vendredi", "samedi"}
	frMonths = []string{"janvier", "février", "mars", "avril", "mai", "juin", "juillet", "août", "septembre", "octobre", "novembre", "décembre"}
)

func frDate(t time.Time, year bool) string {
	s := fmt.Sprintf("%s %d %s", frDays[t.Weekday()], t.Day(), frMonths[t.Month()-1])
	if year {
		s += fmt.Sprintf(" %d", t.Year())
	}
	return s
}

// frWhen describes when an occurrence happens, in French.
func frWhen(o occurrence, loc *time.Location) string {
	start, end := o.start.In(loc), o.end.In(loc)
	if o.ev.AllDay {
		lastDay := end.AddDate(0, 0, -1)
		if !lastDay.After(start) {
			return frDate(start, true) + ", toute la journée"
		}
		return "du " + frDate(start, start.Year() != lastDay.Year()) + " au " + frDate(lastDay, true)
	}
	if start.Year() == end.Year() && start.YearDay() == end.YearDay() {
		if start.Equal(end) {
			return frDate(start, true) + ", " + start.Format("15:04")
		}
		return frDate(start, true) + ", " + start.Format("15:04") + " – " + end.Format("15:04")
	}
	return frDate(start, false) + " " + start.Format("15:04") + " → " + frDate(end, true) + " " + end.Format("15:04")
}

// frRepeat summarises an RRULE in French: frequency and interval only.
func frRepeat(rule string) string {
	if rule == "" {
		return ""
	}
	freq, interval := "", 1
	for _, part := range strings.Split(rule, ";") {
		k, v, _ := strings.Cut(part, "=")
		switch strings.ToUpper(k) {
		case "FREQ":
			freq = strings.ToUpper(v)
		case "INTERVAL":
			fmt.Sscanf(v, "%d", &interval)
		}
	}
	one := map[string]string{"DAILY": "chaque jour", "WEEKLY": "chaque semaine", "MONTHLY": "chaque mois", "YEARLY": "chaque année"}
	many := map[string]string{"DAILY": "jours", "WEEKLY": "semaines", "MONTHLY": "mois", "YEARLY": "ans"}
	if interval > 1 && many[freq] != "" {
		return fmt.Sprintf("Se répète tous les %d %s", interval, many[freq])
	}
	if one[freq] != "" {
		return "Se répète " + one[freq]
	}
	return "Événement récurrent"
}

var (
	breakTags = regexp.MustCompile(`(?i)<\s*(br\s*/?|/p|/div|/li|/h[1-6]|/tr)\s*>`)
	itemTags  = regexp.MustCompile(`(?i)<\s*li[^>]*>`)
	anyTag    = regexp.MustCompile(`<[^>]*>`)
	blankRuns = regexp.MustCompile(`\n[ \t]*\n([ \t]*\n)+`)
)

// plainText turns an event description into plain text. Google Calendar
// stores descriptions as HTML once edited in its web interface.
func plainText(s string) string {
	if strings.Contains(s, "<") {
		s = breakTags.ReplaceAllString(s, "\n")
		s = itemTags.ReplaceAllString(s, "• ")
		s = anyTag.ReplaceAllString(s, "")
	}
	s = html.UnescapeString(s)
	s = strings.ReplaceAll(s, " ", " ")
	s = blankRuns.ReplaceAllString(s, "\n\n")
	s = strings.TrimSpace(s)
	const max = 6000
	if len(s) > max {
		s = s[:max] + "…"
	}
	return s
}

func makeDetail(key string, sh shown, calName string, loc *time.Location) detail {
	ev := sh.occ.ev
	d := detail{
		Key:       key,
		Title:     ev.Summary,
		Calendar:  calName,
		CalIndex:  sh.cal,
		When:      frWhen(sh.occ, loc),
		Location:  ev.Location,
		Text:      plainText(ev.Description),
		Organizer: ev.Organizer,
		URL:       ev.URL,
		Date:      dayStart(sh.occ.start, loc).Format("2006-01-02"),
	}
	if d.Title == "" {
		d.Title = "(sans titre)"
	}
	if sh.occ.recurring {
		d.Repeat = frRepeat(sh.occ.rule)
		if d.Repeat == "" {
			d.Repeat = "Occurrence modifiée d'un événement récurrent"
		}
	}
	switch ev.Status {
	case "TENTATIVE":
		d.Status = "Provisoire"
	}
	const maxAttendees = 40
	d.Attendees = nil
	known := map[string]bool{}
	for _, a := range ev.Attendees {
		if !known[a] {
			known[a] = true
			d.Attendees = append(d.Attendees, a)
		}
	}
	if len(d.Attendees) > maxAttendees {
		d.More = len(d.Attendees) - maxAttendees
		d.Attendees = d.Attendees[:maxAttendees]
	}
	return d
}
