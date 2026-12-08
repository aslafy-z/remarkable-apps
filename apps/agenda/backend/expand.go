package main

import (
	"sort"
	"time"

	"github.com/teambition/rrule-go"
)

// occurrence is one instance of an event in time.
type occurrence struct {
	ev        *vevent
	start     time.Time
	end       time.Time
	recurring bool
	// The rule of the series a replaced occurrence belongs to.
	rule string
}

// index groups a feed's events for expansion: masters (single events and
// recurrence rules) and the instances that replace an occurrence of a
// master, keyed by UID and original start.
type index struct {
	masters   []*vevent
	overrides map[string]map[int64]*vevent
	loose     []*vevent
	rules     map[string]string
}

func newIndex(f *feed) *index {
	ix := &index{overrides: map[string]map[int64]*vevent{}, rules: map[string]string{}}
	for _, ev := range f.Events {
		if ev.RecurrenceID.IsZero() {
			ix.masters = append(ix.masters, ev)
			if ev.RRule != "" {
				ix.rules[ev.UID] = ev.RRule
			}
			continue
		}
		m := ix.overrides[ev.UID]
		if m == nil {
			m = map[int64]*vevent{}
			ix.overrides[ev.UID] = m
		}
		m[ev.RecurrenceID.Unix()] = ev
	}
	for _, m := range ix.overrides {
		for _, ev := range m {
			ix.loose = append(ix.loose, ev)
		}
	}
	return ix
}

func overlaps(start, end, from, to time.Time) bool {
	if !start.Before(to) {
		return false
	}
	if end.After(from) {
		return true
	}
	// A zero-length event belongs to the window its start falls in.
	return end.Equal(start) && !start.Before(from)
}

func cancelled(ev *vevent) bool { return ev.Status == "CANCELLED" }

// between returns the occurrences that overlap [from, to), sorted by start.
func (ix *index) between(from, to time.Time) []occurrence {
	var out []occurrence
	for _, ev := range ix.masters {
		if cancelled(ev) {
			continue
		}
		if ev.RRule == "" && len(ev.RDates) == 0 {
			if overlaps(ev.Start, ev.End, from, to) {
				out = append(out, occurrence{ev: ev, start: ev.Start, end: ev.End})
			}
			continue
		}
		out = append(out, ix.expand(ev, from, to)...)
	}
	for _, ev := range ix.loose {
		if !cancelled(ev) && overlaps(ev.Start, ev.End, from, to) {
			out = append(out, occurrence{ev: ev, start: ev.Start, end: ev.End, recurring: true, rule: ix.rules[ev.UID]})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].start.Before(out[j].start) })
	return out
}

func (ix *index) expand(ev *vevent, from, to time.Time) []occurrence {
	dur := ev.End.Sub(ev.Start)
	var starts []time.Time
	if ev.RRule != "" {
		opt, err := rrule.StrToROptionInLocation(ev.RRule, ev.Start.Location())
		if err == nil {
			opt.Dtstart = ev.Start
			if r, err := rrule.NewRRule(*opt); err == nil {
				starts = r.Between(from.Add(-dur), to, true)
			}
		}
		if err != nil && overlaps(ev.Start, ev.End, from, to) {
			// An unreadable rule still shows its first occurrence.
			starts = []time.Time{ev.Start}
		}
	}
	for _, t := range ev.RDates {
		if overlaps(t, t.Add(dur), from, to) {
			starts = append(starts, t)
		}
	}
	excluded := map[int64]bool{}
	for _, t := range ev.ExDates {
		excluded[t.Unix()] = true
	}
	replaced := ix.overrides[ev.UID]
	var out []occurrence
	seen := map[int64]bool{}
	for _, t := range starts {
		k := t.Unix()
		if excluded[k] || seen[k] {
			continue
		}
		seen[k] = true
		if _, ok := replaced[k]; ok {
			continue
		}
		if overlaps(t, t.Add(dur), from, to) {
			out = append(out, occurrence{ev: ev, start: t, end: t.Add(dur), recurring: true, rule: ev.RRule})
		}
	}
	return out
}
