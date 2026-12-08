package main

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

var ansiSequence = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)

// cleanText makes text safe to show in a fixed-pitch page: no terminal
// escape sequences, no control characters, tabs as four spaces.
func cleanText(s string) string {
	s = strings.ToValidUTF8(s, "?")
	s = ansiSequence.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "\t", "    ")
	return strings.Map(func(r rune) rune {
		if r < 0x20 && r != '\n' {
			return -1
		}
		return r
	}, s)
}

// wrapLines splits text into lines of at most cols characters. The frontend
// pages through them, so a long line is cut rather than left to the view.
func wrapLines(text string, cols int) []string {
	text = strings.TrimRight(cleanText(text), "\n")
	if text == "" {
		return nil
	}
	var out []string
	for _, line := range strings.Split(text, "\n") {
		runes := []rune(line)
		for len(runes) > cols {
			out = append(out, string(runes[:cols]))
			runes = runes[cols:]
		}
		out = append(out, string(runes))
	}
	return out
}

// shortAge renders a duration the way age columns do, with one unit.
func shortAge(d time.Duration) string {
	switch {
	case d < 0:
		return "0s"
	case d < time.Minute:
		return strconv.Itoa(int(d/time.Second)) + "s"
	case d < time.Hour:
		return strconv.Itoa(int(d/time.Minute)) + "m"
	case d < 48*time.Hour:
		return strconv.Itoa(int(d/time.Hour)) + "h"
	}
	return strconv.Itoa(int(d/(24*time.Hour))) + "d"
}

// stamp renders an RFC 3339 timestamp compactly, or returns it unchanged
// when it does not parse.
func stamp(s string) string {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return s
	}
	return t.UTC().Format("2006-01-02 15:04 UTC")
}
