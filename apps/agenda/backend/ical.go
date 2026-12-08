package main

import (
	"bufio"
	"bytes"
	"errors"
	"strconv"
	"strings"
	"time"
	// Go reads zone rules from the system by default; the tablet only has
	// a few of them, so the whole database is embedded.
	_ "time/tzdata"
)

// vevent is the part of an iCalendar VEVENT the app shows.
type vevent struct {
	UID         string
	Summary     string
	Location    string
	Description string
	Status      string
	Organizer   string
	URL         string
	Attendees   []string
	Start       time.Time
	End         time.Time
	AllDay      bool
	RRule       string
	ExDates     []time.Time
	RDates      []time.Time
	// Start of the occurrence of a recurring event that this one
	// replaces; zero for a master or a single event.
	RecurrenceID time.Time
}

// feed is one parsed iCalendar file.
type feed struct {
	Name   string
	TZ     string
	Events []*vevent
}

type property struct {
	name   string
	params map[string]string
	value  string
}

var errNotCalendar = errors.New("not an iCalendar file")

// unfold joins the continuation lines of RFC 5545 (a line starting with a
// space or a tab continues the previous one).
func unfold(data []byte) []string {
	var lines []string
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		if len(line) > 0 && (line[0] == ' ' || line[0] == '\t') && len(lines) > 0 {
			lines[len(lines)-1] += line[1:]
			continue
		}
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// parseLine splits "NAME;P1=a;P2=\"b:c\":value".
func parseLine(line string) (property, bool) {
	p := property{params: map[string]string{}}
	i := 0
	inQuote := false
	nameEnd := -1
	for ; i < len(line); i++ {
		c := line[i]
		if c == '"' {
			inQuote = !inQuote
			continue
		}
		if inQuote {
			continue
		}
		if c == ';' && nameEnd < 0 {
			nameEnd = i
		}
		if c == ':' {
			break
		}
	}
	if i >= len(line) {
		return p, false
	}
	head := line[:i]
	p.value = line[i+1:]
	if nameEnd < 0 {
		p.name = strings.ToUpper(head)
		return p, true
	}
	p.name = strings.ToUpper(head[:nameEnd])
	for _, part := range splitParams(head[nameEnd+1:]) {
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		p.params[strings.ToUpper(k)] = strings.Trim(v, "\"")
	}
	return p, true
}

func splitParams(s string) []string {
	var out []string
	inQuote := false
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '"':
			inQuote = !inQuote
		case ';':
			if !inQuote {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	return append(out, s[start:])
}

// unescapeText decodes the TEXT escapes of RFC 5545.
func unescapeText(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			switch s[i] {
			case 'n', 'N':
				b.WriteByte('\n')
			default:
				b.WriteByte(s[i])
			}
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// location resolves a TZID. Some producers prefix the IANA name with a path
// ("/mozilla.org/20050126_1/Europe/Paris"); the longest IANA suffix wins.
func location(tzid string, fallback *time.Location) *time.Location {
	if tzid == "" {
		return fallback
	}
	if loc, err := time.LoadLocation(tzid); err == nil {
		return loc
	}
	parts := strings.Split(tzid, "/")
	for i := 1; i < len(parts); i++ {
		if loc, err := time.LoadLocation(strings.Join(parts[i:], "/")); err == nil {
			return loc
		}
	}
	return fallback
}

// parseTime reads a DATE or DATE-TIME value. Dates and floating times are
// placed in the tablet's zone.
func parseTime(value string, params map[string]string, local *time.Location) (time.Time, bool, error) {
	value = strings.TrimSpace(value)
	if params["VALUE"] == "DATE" || len(value) == 8 {
		t, err := time.ParseInLocation("20060102", value[:min(8, len(value))], local)
		return t, true, err
	}
	if strings.HasSuffix(value, "Z") {
		t, err := time.Parse("20060102T150405Z", value)
		return t, false, err
	}
	t, err := time.ParseInLocation("20060102T150405", value, location(params["TZID"], local))
	return t, false, err
}

// parseDuration reads an RFC 5545 duration such as "PT1H30M" or "-P1W".
func parseDuration(s string) (time.Duration, bool) {
	s = strings.TrimSpace(s)
	neg := false
	if strings.HasPrefix(s, "-") {
		neg = true
		s = s[1:]
	}
	s = strings.TrimPrefix(s, "+")
	if !strings.HasPrefix(s, "P") {
		return 0, false
	}
	s = s[1:]
	var d time.Duration
	inTime := false
	num := ""
	for _, c := range s {
		switch {
		case c == 'T':
			inTime = true
		case c >= '0' && c <= '9':
			num += string(c)
		default:
			n, err := strconv.Atoi(num)
			if err != nil {
				return 0, false
			}
			num = ""
			switch {
			case c == 'W':
				d += time.Duration(n) * 7 * 24 * time.Hour
			case c == 'D':
				d += time.Duration(n) * 24 * time.Hour
			case c == 'H' && inTime:
				d += time.Duration(n) * time.Hour
			case c == 'M' && inTime:
				d += time.Duration(n) * time.Minute
			case c == 'S' && inTime:
				d += time.Duration(n) * time.Second
			default:
				return 0, false
			}
		}
	}
	if neg {
		d = -d
	}
	return d, true
}

func addTimes(dst []time.Time, p property, local *time.Location) []time.Time {
	for _, v := range strings.Split(p.value, ",") {
		if t, _, err := parseTime(v, p.params, local); err == nil {
			dst = append(dst, t)
		}
	}
	return dst
}

// parseFeed reads an iCalendar file. Events without a start are dropped;
// components other than VEVENT (VALARM, VTIMEZONE, VTODO) are skipped.
func parseFeed(data []byte, local *time.Location) (*feed, error) {
	lines := unfold(data)
	if len(lines) == 0 || !strings.EqualFold(strings.TrimSpace(strings.TrimPrefix(lines[0], "\ufeff")), "BEGIN:VCALENDAR") {
		return nil, errNotCalendar
	}
	f := &feed{}
	var stack []string
	var ev *vevent
	var duration time.Duration
	hasEnd, hasDuration := false, false
	for _, line := range lines[1:] {
		p, ok := parseLine(line)
		if !ok {
			continue
		}
		switch p.name {
		case "BEGIN":
			comp := strings.ToUpper(p.value)
			stack = append(stack, comp)
			if comp == "VEVENT" && len(stack) == 1 {
				ev = &vevent{}
				hasEnd, hasDuration = false, false
			}
			continue
		case "END":
			if len(stack) == 0 {
				continue
			}
			comp := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if comp == "VEVENT" && len(stack) == 0 && ev != nil {
				if !ev.Start.IsZero() {
					switch {
					case hasEnd:
					case hasDuration:
						ev.End = ev.Start.Add(duration)
					case ev.AllDay:
						ev.End = ev.Start.AddDate(0, 0, 1)
					default:
						ev.End = ev.Start
					}
					if ev.End.Before(ev.Start) {
						ev.End = ev.Start
					}
					f.Events = append(f.Events, ev)
				}
				ev = nil
			}
			continue
		}
		if len(stack) == 0 {
			switch p.name {
			case "X-WR-CALNAME":
				f.Name = unescapeText(p.value)
			case "X-WR-TIMEZONE":
				f.TZ = p.value
			}
			continue
		}
		if ev == nil || len(stack) != 1 {
			continue
		}
		switch p.name {
		case "UID":
			ev.UID = p.value
		case "SUMMARY":
			ev.Summary = unescapeText(p.value)
		case "LOCATION":
			ev.Location = unescapeText(p.value)
		case "DESCRIPTION":
			ev.Description = unescapeText(p.value)
		case "STATUS":
			ev.Status = strings.ToUpper(p.value)
		case "URL":
			ev.URL = p.value
		case "ORGANIZER":
			ev.Organizer = person(p)
		case "ATTENDEE":
			ev.Attendees = append(ev.Attendees, person(p))
		case "DTSTART":
			if t, allDay, err := parseTime(p.value, p.params, local); err == nil {
				ev.Start, ev.AllDay = t, allDay
			}
		case "DTEND":
			if t, _, err := parseTime(p.value, p.params, local); err == nil {
				ev.End, hasEnd = t, true
			}
		case "DURATION":
			duration, hasDuration = parseDuration(p.value)
		case "RRULE":
			ev.RRule = p.value
		case "EXDATE":
			ev.ExDates = addTimes(ev.ExDates, p, local)
		case "RDATE":
			if p.params["VALUE"] != "PERIOD" {
				ev.RDates = addTimes(ev.RDates, p, local)
			}
		case "RECURRENCE-ID":
			if t, _, err := parseTime(p.value, p.params, local); err == nil {
				ev.RecurrenceID = t
			}
		}
	}
	return f, nil
}

// person is the common name of an ORGANIZER or ATTENDEE, else its address.
func person(p property) string {
	if cn := p.params["CN"]; cn != "" {
		return cn
	}
	v := p.value
	if len(v) > 7 && strings.EqualFold(v[:7], "mailto:") {
		v = v[7:]
	}
	return v
}
