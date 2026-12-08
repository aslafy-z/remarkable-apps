package main

import (
	"bytes"
	_ "embed"
	"encoding/xml"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/net/html/charset"
)

// Sections of the edition, in display order.
var sections = []struct{ ID, Name string }{
	{"infra", "Infra · SRE · Kubernetes"},
	{"linux", "Linux · systèmes"},
	{"secu", "Sécurité"},
	{"dev", "Dev · langages"},
	{"ia", "IA"},
	{"hard", "Électronique · hardware"},
	{"sci", "Sciences"},
	{"oss", "Open source"},
}

func sectionName(id string) string {
	for _, s := range sections {
		if s.ID == id {
			return s.Name
		}
	}
	return id
}

func validSection(id string) bool {
	for _, s := range sections {
		if s.ID == id {
			return true
		}
	}
	return false
}

// source is one feed of the configuration.
type source struct {
	Name    string `json:"name"`
	Feed    string `json:"feed"`
	Site    string `json:"site,omitempty"`
	Section string `json:"section"`
	// 1 is a must-read, 3 a high-volume news source.
	Tier int    `json:"tier"`
	Kind string `json:"kind"`
	// Where it came from: "base" (shipped list) or "discovered".
	Origin string `json:"origin,omitempty"`
	// "fr" for French-language sources, which get reserved places in La
	// Une; empty otherwise.
	Lang string `json:"lang,omitempty"`
}

// sourceID identifies a source by its feed address.
func (s source) ID() string { return s.Feed }

//go:embed data/sources.opml
var baseOPML []byte

type opmlDoc struct {
	XMLName xml.Name    `xml:"opml"`
	Version string      `xml:"version,attr"`
	Title   string      `xml:"head>title"`
	Body    []opmlEntry `xml:"body>outline"`
}

type opmlEntry struct {
	Text     string      `xml:"text,attr"`
	Title    string      `xml:"title,attr,omitempty"`
	Type     string      `xml:"type,attr,omitempty"`
	XMLURL   string      `xml:"xmlUrl,attr,omitempty"`
	HTMLURL  string      `xml:"htmlUrl,attr,omitempty"`
	Section  string      `xml:"section,attr,omitempty"`
	Tier     string      `xml:"tier,attr,omitempty"`
	Kind     string      `xml:"kind,attr,omitempty"`
	Lang     string      `xml:"lang,attr,omitempty"`
	Children []opmlEntry `xml:"outline"`
}

// parseOPML reads feeds grouped by section: a top-level outline carries
// the section attribute, its children are the feeds. A feed may override
// the section of its group.
func parseOPML(data []byte) ([]source, error) {
	var doc opmlDoc
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	var out []source
	var walk func(entries []opmlEntry, section string)
	walk = func(entries []opmlEntry, section string) {
		for _, e := range entries {
			sec := section
			if e.Section != "" {
				sec = e.Section
			}
			if e.XMLURL != "" {
				tier, _ := strconv.Atoi(e.Tier)
				if tier < 1 || tier > 3 {
					tier = 2
				}
				name := e.Text
				if name == "" {
					name = e.Title
				}
				out = append(out, source{Name: name, Feed: e.XMLURL, Site: e.HTMLURL,
					Section: sec, Tier: tier, Kind: e.Kind, Origin: "base", Lang: e.Lang})
			}
			walk(e.Children, sec)
		}
	}
	walk(doc.Body, "")
	for _, s := range out {
		if !validSection(s.Section) {
			return nil, fmt.Errorf("source %q: unknown section %q", s.Name, s.Section)
		}
		if u, err := url.Parse(s.Feed); err != nil || (u.Scheme != "https" && u.Scheme != "http") {
			return nil, fmt.Errorf("source %q: bad feed address %q", s.Name, s.Feed)
		}
	}
	return out, nil
}

// writeOPML renders sources grouped by section, in the same shape that
// parseOPML reads.
func writeOPML(title string, list []source) ([]byte, error) {
	doc := opmlDoc{Version: "2.0", Title: title}
	for _, sec := range sections {
		group := opmlEntry{Text: sec.Name, Section: sec.ID}
		var members []source
		for _, s := range list {
			if s.Section == sec.ID {
				members = append(members, s)
			}
		}
		sort.SliceStable(members, func(i, j int) bool {
			if members[i].Tier != members[j].Tier {
				return members[i].Tier < members[j].Tier
			}
			return strings.ToLower(members[i].Name) < strings.ToLower(members[j].Name)
		})
		for _, s := range members {
			group.Children = append(group.Children, opmlEntry{Text: s.Name, Type: "rss",
				XMLURL: s.Feed, HTMLURL: s.Site, Tier: strconv.Itoa(s.Tier), Kind: s.Kind, Lang: s.Lang})
		}
		doc.Body = append(doc.Body, group)
	}
	out, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(append([]byte(xml.Header), out...), '\n'), nil
}

// xmlUnmarshalLoose decodes XML found in the wild: HTML entities and
// unknown charsets are accepted.
func xmlUnmarshalLoose(data []byte, v any) error {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	dec.Entity = xml.HTMLEntity
	dec.CharsetReader = charset.NewReaderLabel
	return dec.Decode(v)
}
