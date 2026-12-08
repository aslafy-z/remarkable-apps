package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// rowView is one line of a resource list.
type rowView struct {
	NS   string `json:"ns,omitempty"`
	Name string `json:"name"`
	// Title is what the list shows in large type: the name, or for an event
	// the object it is about.
	Title string   `json:"title"`
	Cells []string `json:"cells"`
	// Bad marks a row that looks unhealthy, see rowIsBad.
	Bad bool `json:"bad,omitempty"`
	// Diag says why an unhealthy row is unhealthy, see diagnose.
	Diag string `json:"diag,omitempty"`

	// obj is the whole object when the list asked for it.
	obj json.RawMessage
	// since is when the object became unhealthy, when known.
	since time.Time
}

// table is a server-side printed list: the columns "kubectl get" would show,
// minus the name, and one rowView per object.
type table struct {
	columns []string
	rows    []rowView
}

// parseTable decodes a meta.k8s.io/v1 Table. resource is the plural name of
// the listed kind and selects the kind-specific rules.
func parseTable(resource string, body []byte) (*table, error) {
	var raw struct {
		Columns []struct {
			Name     string `json:"name"`
			Format   string `json:"format"`
			Priority int    `json:"priority"`
		} `json:"columnDefinitions"`
		Rows []struct {
			Cells  []any           `json:"cells"`
			Object json.RawMessage `json:"object"`
		} `json:"rows"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(&raw); err != nil {
		return nil, fmt.Errorf("decode table: %w", err)
	}

	isEvents := resource == "events"
	all := make([]string, len(raw.Columns))
	var shown []int
	objectCol, seenCol := -1, -1
	for i, c := range raw.Columns {
		all[i] = c.Name
		switch {
		case isEvents && c.Name == "Object":
			objectCol = i
			continue
		case isEvents && c.Name == "Last Seen":
			seenCol = i
		}
		if c.Priority == 0 && c.Format != "name" {
			shown = append(shown, i)
		}
	}

	t := &table{}
	for _, i := range shown {
		t.columns = append(t.columns, all[i])
	}
	ages := make(map[string]time.Duration)
	for _, r := range raw.Rows {
		cells := make([]string, len(all))
		for i := range cells {
			if i < len(r.Cells) {
				cells[i] = cellText(r.Cells[i])
			}
		}
		var meta struct {
			Kind     string `json:"kind"`
			Metadata struct {
				Name      string `json:"name"`
				Namespace string `json:"namespace"`
			} `json:"metadata"`
		}
		_ = json.Unmarshal(r.Object, &meta)
		row := rowView{
			NS:    meta.Metadata.Namespace,
			Name:  meta.Metadata.Name,
			Title: meta.Metadata.Name,
			Bad:   rowIsBad(resource, all, cells),
		}
		if meta.Kind != "PartialObjectMetadata" && row.Bad {
			row.obj = r.Object
		}
		if objectCol >= 0 && cells[objectCol] != "" {
			row.Title = cells[objectCol]
		}
		for _, i := range shown {
			row.Cells = append(row.Cells, cells[i])
		}
		if seenCol >= 0 {
			if age, ok := parseAge(cells[seenCol]); ok {
				ages[row.NS+"/"+row.Name] = age
			}
		}
		t.rows = append(t.rows, row)
	}
	if isEvents {
		// Most recent first; events without a usable age go last.
		sort.SliceStable(t.rows, func(i, j int) bool {
			a, aok := ages[t.rows[i].NS+"/"+t.rows[i].Name]
			b, bok := ages[t.rows[j].NS+"/"+t.rows[j].Name]
			if aok != bok {
				return aok
			}
			return a < b
		})
	}
	return t, nil
}

func cellText(v any) string {
	switch c := v.(type) {
	case nil:
		return ""
	case string:
		return c
	case json.Number:
		return c.String()
	case bool:
		return strconv.FormatBool(c)
	}
	return fmt.Sprint(v)
}

// Fragments of a Status cell that mean trouble, whatever the kind.
var badStatusWords = []string{
	"Error", "Fail", "BackOff", "Pending", "NotReady", "Unknown", "Evicted",
	"OOMKilled", "Terminating", "Degraded", "OutOfSync", "Missing", "Lost",
	"SchedulingDisabled", "ImagePull", "Invalid", "Init:", "ContainerCreating",
	"PodInitializing",
}

// rowIsBad guesses from the printed columns whether an object needs
// attention. columns and cells cover every column of the table, including
// the ones the list does not show.
func rowIsBad(resource string, columns, cells []string) bool {
	get := func(name string) string {
		for i, c := range columns {
			if strings.EqualFold(c, name) && i < len(cells) {
				return cells[i]
			}
		}
		return ""
	}
	status := get("Status")
	if resource == "pods" {
		switch status {
		case "Completed", "Succeeded":
			return false
		case "Running":
		default:
			return true
		}
	}
	ready := get("Ready")
	if have, want, ok := strings.Cut(ready, "/"); ok && have != want {
		return true
	}
	if desired := get("Desired"); desired != "" && ready != "" && desired != ready {
		return true
	}
	for _, name := range []string{"Ready", "Synced", "Available", "Healthy"} {
		if get(name) == "False" {
			return true
		}
	}
	for _, word := range badStatusWords {
		if strings.Contains(status, word) {
			return true
		}
	}
	if resource == "events" && get("Type") == "Warning" {
		return true
	}
	if v := get("Sync Status"); v != "" && v != "Synced" {
		return true
	}
	if v := get("Health Status"); v != "" && v != "Healthy" {
		return true
	}
	return false
}

// parseAge reads a duration as the API server prints it in age columns,
// such as "3m12s" or "2d3h".
func parseAge(s string) (time.Duration, bool) {
	units := map[byte]time.Duration{
		's': time.Second,
		'm': time.Minute,
		'h': time.Hour,
		'd': 24 * time.Hour,
		'y': 365 * 24 * time.Hour,
	}
	var total time.Duration
	digits := 0
	n := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= '0' && c <= '9' {
			n = n*10 + int(c-'0')
			digits++
			continue
		}
		unit, ok := units[c]
		if !ok || digits == 0 {
			return 0, false
		}
		total += time.Duration(n) * unit
		n, digits = 0, 0
	}
	if digits != 0 || len(s) == 0 {
		return 0, false
	}
	return total, true
}
