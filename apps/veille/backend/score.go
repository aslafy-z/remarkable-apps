package main

import (
	"math"
	"sort"
	"strings"
	"time"
)

// Weights of the score parts. The score is out of 100 before feedback.
const (
	weightVotes = 35.0
	weightCross = 20.0
	weightTier  = 20.0
	weightFresh = 15.0
	// Feedback moves a story by at most this much either way.
	weightFeedback = 20.0
)

// Points at which a vote signal counts fully (log scale).
var voteScale = map[string]float64{
	kindHN:       500,
	kindLobsters: 60,
	kindGitHub:   1500,
	kindPapers:   80,
}

// scoreParts are the normalized parts of a score, each in [0, 1] except
// Feedback, in [-1, 1].
type scoreParts struct {
	Votes    float64 `json:"votes"`
	Cross    float64 `json:"cross"`
	Tier     float64 `json:"tier"`
	Fresh    float64 `json:"fresh"`
	Feedback float64 `json:"feedback"`
}

// feedback is what the reader taught the ranking. Weights are kept in
// [-maxWeight, maxWeight].
type feedback struct {
	Sections map[string]float64 `json:"sections"`
	Sources  map[string]float64 `json:"sources"`
	Topics   map[string]float64 `json:"topics"`
	// Hidden sources, by source id (feed address) or host.
	Hidden map[string]bool `json:"hidden"`
	// Story id → "more", "less" or "hide", for the marks in the lists and
	// for undo.
	Marks map[string]feedbackMark `json:"marks"`
}

type feedbackMark struct {
	Kind    string    `json:"kind"`
	Section string    `json:"section"`
	Sources []string  `json:"sources"`
	Topics  []string  `json:"topics"`
	At      time.Time `json:"at"`
}

const maxWeight = 3.0

func newFeedback() *feedback {
	return &feedback{Sections: map[string]float64{}, Sources: map[string]float64{}, Topics: map[string]float64{},
		Hidden: map[string]bool{}, Marks: map[string]feedbackMark{}}
}

// Steps applied by one "plus" or "moins".
const (
	stepSection = 0.25
	stepSource  = 0.5
	stepTopic   = 0.6
)

// apply records "more", "less" or "hide" on a story, replacing an earlier
// mark of the same story. kind "" removes the mark.
func (f *feedback) apply(s *story, kind string, now time.Time) {
	if old, ok := f.Marks[s.ID]; ok {
		f.adjust(old, -1)
		delete(f.Marks, s.ID)
	}
	if kind == "" {
		return
	}
	m := feedbackMark{Kind: kind, Section: s.Section, Topics: s.Topics, At: now}
	for _, sig := range s.Signals {
		if sig.Kind == kindFeed {
			m.Sources = append(m.Sources, sig.SourceID)
		}
	}
	if kind == "hide" {
		// A story without a feed source is hidden by its host.
		m.Sources = []string{hideKey(s)}
	}
	f.Marks[s.ID] = m
	f.adjust(m, 1)
}

// hideKey is what "masquer la source" hides: the best feed of the story,
// or its host when it only came from vote sources.
func hideKey(s *story) string {
	best := signal{Tier: 99}
	for _, sig := range s.Signals {
		if sig.Kind == kindFeed && sig.Tier < best.Tier {
			best = sig
		}
	}
	if best.SourceID != "" {
		return best.SourceID
	}
	return "host:" + s.Host
}

func (f *feedback) adjust(m feedbackMark, sign float64) {
	switch m.Kind {
	case "hide":
		for _, src := range m.Sources {
			if sign > 0 {
				f.Hidden[src] = true
			} else {
				delete(f.Hidden, src)
			}
		}
		return
	case "less":
		sign = -sign
	}
	add := func(mp map[string]float64, k string, v float64) {
		mp[k] = math.Max(-maxWeight, math.Min(maxWeight, mp[k]+v))
		if math.Abs(mp[k]) < 1e-9 {
			delete(mp, k)
		}
	}
	add(f.Sections, m.Section, sign*stepSection)
	for _, src := range m.Sources {
		add(f.Sources, src, sign*stepSource)
	}
	for _, t := range m.Topics {
		add(f.Topics, t, sign*stepTopic)
	}
}

// hidden reports whether a story comes only from hidden sources.
func (f *feedback) hidden(s *story) bool {
	if f == nil {
		return false
	}
	if f.Hidden["host:"+s.Host] {
		return true
	}
	feeds := 0
	for _, sig := range s.Signals {
		if sig.Kind == kindFeed {
			feeds++
			if !f.Hidden[sig.SourceID] {
				return false
			}
		}
	}
	return feeds > 0
}

// value is the feedback part of a story's score, in [-1, 1].
func (f *feedback) value(s *story) float64 {
	if f == nil {
		return 0
	}
	sum := f.Sections[s.Section]
	for _, sig := range s.Signals {
		sum += f.Sources[sig.SourceID]
	}
	for _, t := range s.Topics {
		sum += f.Topics[t]
	}
	return math.Tanh(sum / 2)
}

// scoreStory computes the score of a story at time now.
func scoreStory(s *story, fb *feedback, now time.Time) {
	var p scoreParts
	ageH := now.Sub(s.Published).Hours()
	if s.Published.IsZero() || ageH < 0 {
		ageH = 0
	}
	// Votes: the best normalized vote signal plus a third of the others.
	// Young stories have not collected their votes yet: under 12 hours,
	// points are extrapolated, at most tripled.
	var votes []float64
	independent := map[string]bool{}
	bestTier := 0
	for _, sig := range s.Signals {
		if sig.Kind == kindFeed {
			independent["feed|"+hostOf(sig.SourceID)] = true
			if bestTier == 0 || sig.Tier < bestTier {
				bestTier = sig.Tier
			}
			continue
		}
		independent[sig.Kind] = true
		scale := voteScale[sig.Kind]
		if scale == 0 || sig.Points <= 0 {
			continue
		}
		pts := float64(sig.Points)
		if ageH < 12 && sig.Kind != kindGitHub {
			pts *= math.Min(3, 12/math.Max(ageH, 4))
		}
		votes = append(votes, math.Min(1, math.Log1p(pts)/math.Log1p(scale)))
	}
	sort.Sort(sort.Reverse(sort.Float64Slice(votes)))
	for i, v := range votes {
		if i == 0 {
			p.Votes = v
		} else {
			p.Votes += v / 3
		}
	}
	p.Votes = math.Min(1, p.Votes)
	// Cross-source: each independent source after the first adds a third.
	p.Cross = math.Min(1, float64(len(independent)-1)/3)
	switch bestTier {
	case 1:
		p.Tier = 1
	case 2:
		p.Tier = 0.6
	case 3:
		p.Tier = 0.25
	default:
		// Vote sources only: their votes speak for them, except for a
		// link to big media or a vendor, which is news, not insight.
		p.Tier = 0.4
		if onlyDiscussed(s) && denied(siteKey(s.URL)) {
			p.Tier = 0.1
		}
	}
	// Freshness halves every 18 hours.
	p.Fresh = math.Pow(0.5, ageH/18)
	p.Feedback = fb.value(s)
	s.Parts = p
	s.Score = weightVotes*p.Votes + weightCross*p.Cross + weightTier*p.Tier + weightFresh*p.Fresh + weightFeedback*p.Feedback
}

// Edition shape.
const (
	editionSize      = 25
	maxPerSection    = 6
	minPerSection    = 2
	// Places of La Une kept for French-language sources, whose stories
	// rarely collect HN or Lobsters votes, and the lower floor they need.
	frenchSlots    = 3
	minFrenchScore = 15.0
	maxPerSource     = 2
	editionMaxAgeH   = 48
	sectionListAgeH  = 72
	// A story from a tier 3 source alone, without votes or a second
	// source, never reaches La Une.
	minUneScore = 25.0
)

// selectEdition picks La Une: the best stories of the last 48 hours, each
// section first given its two best stories, then by score, at most 6 per section
// and 2 per source. keep lists ids of the previous edition of the same
// day: they keep their place while they still qualify, so the edition
// does not reshuffle at every refresh.
func selectEdition(pool []*story, fb *feedback, now time.Time, keep map[string]bool) []*story {
	var cands []*story
	for _, s := range pool {
		if s.Section == "" || fb.hidden(s) {
			continue
		}
		if now.Sub(s.Published).Hours() > editionMaxAgeH && !keep[s.ID] {
			continue
		}
		if s.Score < minUneScore && !keep[s.ID] && !(s.Lang == "fr" && s.Score >= minFrenchScore) {
			continue
		}
		cands = append(cands, s)
	}
	sort.SliceStable(cands, func(i, j int) bool {
		ki, kj := keep[cands[i].ID], keep[cands[j].ID]
		if ki != kj {
			return ki
		}
		return cands[i].Score > cands[j].Score
	})
	perSection := map[string]int{}
	perSource := map[string]int{}
	chosen := map[string]bool{}
	var out []*story
	take := func(s *story) bool {
		if chosen[s.ID] || perSection[s.Section] >= maxPerSection {
			return false
		}
		src := leadSource(s)
		limit := maxPerSource
		// High-volume news sources get one story per edition.
		if leadTier(s) == 3 {
			limit = 1
		}
		if perSource[src] >= limit {
			return false
		}
		chosen[s.ID] = true
		perSection[s.Section]++
		perSource[src]++
		out = append(out, s)
		return true
	}
	for _, s := range cands {
		if keep[s.ID] && len(out) < editionSize {
			take(s)
		}
	}
	// Each section first gets its best stories, so quiet sections (a
	// physics result, a chip teardown) are not crowded out by the
	// sections that collect votes.
	for round := 1; round <= minPerSection; round++ {
		for _, sec := range sections {
			if perSection[sec.ID] >= round {
				continue
			}
			for _, s := range cands {
				if s.Section == sec.ID && take(s) {
					break
				}
			}
		}
	}
	french := 0
	for _, s := range out {
		if s.Lang == "fr" {
			french++
		}
	}
	for _, s := range cands {
		if french >= frenchSlots || len(out) >= editionSize {
			break
		}
		if s.Lang == "fr" && take(s) {
			french++
		}
	}
	for _, s := range cands {
		if len(out) >= editionSize {
			break
		}
		// Below the common floor, a French story only enters through its
		// reserved places.
		if s.Score < minUneScore && !keep[s.ID] {
			continue
		}
		take(s)
	}
	sortBySection(out)
	return out
}

// leadSource names the source a story is attributed to, for the per-source
// cap.
func leadSource(s *story) string {
	for _, sig := range s.Signals {
		if sig.Kind == kindFeed {
			return sig.SourceID
		}
	}
	if s.Host != "" {
		return "host:" + s.Host
	}
	return s.Signals[0].Kind
}

// onlyDiscussed reports whether a story came from HN or Lobsters alone.
func onlyDiscussed(s *story) bool {
	for _, sig := range s.Signals {
		if sig.Kind != kindHN && sig.Kind != kindLobsters {
			return false
		}
	}
	return true
}

// leadTier is the best tier among a story's feeds, 0 without feeds.
func leadTier(s *story) int {
	best := 0
	for _, sig := range s.Signals {
		if sig.Kind == kindFeed && (best == 0 || sig.Tier < best) {
			best = sig.Tier
		}
	}
	return best
}

// sortBySection orders stories by section order, then by score.
func sortBySection(list []*story) {
	order := map[string]int{}
	for i, sec := range sections {
		order[sec.ID] = i
	}
	sort.SliceStable(list, func(i, j int) bool {
		oi, oj := order[list[i].Section], order[list[j].Section]
		if oi != oj {
			return oi < oj
		}
		return list[i].Score > list[j].Score
	})
}

// sectionStories lists the stories of one section from the last 3 days,
// by score.
func sectionStories(pool []*story, section string, fb *feedback, now time.Time) []*story {
	var out []*story
	for _, s := range pool {
		if s.Section != section || now.Sub(s.Published).Hours() > sectionListAgeH {
			continue
		}
		out = append(out, s)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	return out
}

// badges summarizes the vote signals of a story: "HN 412 · Lob 58 · 3 src".
func badges(s *story) (hn, lob, gh, papers, nsrc int) {
	seen := map[string]bool{}
	for _, sig := range s.Signals {
		switch sig.Kind {
		case kindHN:
			hn = max(hn, sig.Points)
		case kindLobsters:
			lob = max(lob, sig.Points)
		case kindGitHub:
			gh = max(gh, sig.Points)
		case kindPapers:
			papers = max(papers, sig.Points)
		}
		key := sig.Kind
		if sig.Kind == kindFeed {
			key = "feed|" + strings.ToLower(sig.SourceID)
		}
		seen[key] = true
	}
	return hn, lob, gh, papers, len(seen)
}
