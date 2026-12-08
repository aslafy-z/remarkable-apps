package main

import (
	"testing"
	"time"
)

func TestCanonicalURL(t *testing.T) {
	cases := map[string]string{
		"https://www.example.com/post/?utm_source=hn&id=3": "example.com/post?id=3",
		"http://example.com/post/index.html":               "example.com/post",
		"https://arxiv.org/pdf/2512.01234v2":               "arxiv:2512.01234",
		"https://huggingface.co/papers/2512.01234":         "arxiv:2512.01234",
		"https://arxiv.org/abs/2512.01234":                 "arxiv:2512.01234",
		"https://www.youtube.com/watch?v=abc&t=10":         "youtube:abc",
		"https://youtu.be/abc":                             "youtube:abc",
		"https://m.example.com/A?ref=rss":                  "example.com/a",
	}
	for in, want := range cases {
		if got := canonicalURL(in); got != want {
			t.Errorf("canonicalURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestReleaseKeyAndTitles(t *testing.T) {
	if k := releaseKey("Talos 1.12 is out with TPM disk encryption"); k != "release:talos 1.12" {
		t.Errorf("releaseKey = %q", k)
	}
	if k := releaseKey("Announcing Kubernetes v1.35.0"); k != "release:kubernetes 1.35.0" {
		t.Errorf("releaseKey = %q", k)
	}
	if k := releaseKey("Why we moved off Postgres"); k != "" {
		t.Errorf("releaseKey = %q", k)
	}
	a := titleTokens("Critical runc container escape vulnerability disclosed (CVE-2026-41120)")
	b := titleTokens("runc container escape: CVE-2026-41120 vulnerability")
	if !sameTitle(a, b) {
		t.Errorf("titles not matched: %v / %v", a, b)
	}
	if sameTitle(titleTokens("Rust in the Linux kernel"), titleTokens("Go in the Linux kernel scheduler")) {
		t.Error("different titles matched")
	}
}

func item(kind, title, link string, pts int, tier int, section string, age time.Duration, now time.Time) rawItem {
	it := rawItem{Title: title, URL: link, Kind: kind, SourceID: kind, SourceName: kind, Points: pts, Tier: tier,
		Section: section, Published: now.Add(-age)}
	if kind == kindFeed {
		it.SourceID = "https://" + hostOf(link) + "/feed"
		it.SourceName = hostOf(link)
	}
	if kind == kindHN {
		it.DiscussID = "123"
	}
	return it
}

func TestClusterMergesSources(t *testing.T) {
	now := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	items := []rawItem{
		item(kindHN, "Cloudflare outage of December 2", "https://blog.cloudflare.com/dec-2-outage/?utm_source=hn", 900, 0, "", 5*time.Hour, now),
		item(kindLobsters, "Cloudflare outage of December 2", "https://blog.cloudflare.com/dec-2-outage/", 70, 0, "", 4*time.Hour, now),
		item(kindFeed, "The Cloudflare outage of December 2, 2026", "https://blog.cloudflare.com/dec-2-outage", 0, 1, "infra", 6*time.Hour, now),
		item(kindFeed, "Talos 1.12 released", "https://www.siderolabs.com/blog/talos-1-12/", 0, 2, "infra", 3*time.Hour, now),
		item(kindFeed, "Talos 1.12", "https://github.com/siderolabs/talos/releases/tag/v1.12.0", 0, 2, "oss", 3*time.Hour, now),
		item(kindFeed, "Unrelated post", "https://jvns.ca/blog/x", 0, 1, "linux", 2*time.Hour, now),
	}
	stories := clusterItems(items)
	if len(stories) != 3 {
		for _, s := range stories {
			t.Logf("%s %v", s.Title, s.Keys)
		}
		t.Fatalf("stories = %d, want 3", len(stories))
	}
	var cf *story
	for _, s := range stories {
		if s.Host == "blog.cloudflare.com" {
			cf = s
		}
	}
	if cf == nil || len(cf.Signals) != 3 {
		t.Fatalf("cloudflare story = %+v", cf)
	}
	if cf.Title != "The Cloudflare outage of December 2, 2026" || cf.Section != "infra" {
		t.Errorf("lead = %q %q", cf.Title, cf.Section)
	}
	hn, lob, _, _, n := badges(cf)
	if hn != 900 || lob != 70 || n != 3 {
		t.Errorf("badges = %d %d %d", hn, lob, n)
	}
}

func TestScoreOrder(t *testing.T) {
	now := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	mk := func(items ...rawItem) *story {
		s := clusterItems(items)[0]
		scoreStory(s, nil, now)
		return s
	}
	multi := mk(item(kindHN, "A big thing", "https://a.example/x", 600, 0, "", 8*time.Hour, now),
		item(kindLobsters, "A big thing", "https://a.example/x", 60, 0, "", 8*time.Hour, now),
		item(kindFeed, "A big thing", "https://a.example/x", 0, 1, "infra", 8*time.Hour, now))
	tier1 := mk(item(kindFeed, "Quiet post by a great author", "https://b.example/y", 0, 1, "dev", 2*time.Hour, now))
	tier3 := mk(item(kindFeed, "Some press release", "https://c.example/z", 0, 3, "dev", 2*time.Hour, now))
	old := mk(item(kindFeed, "Old tier one post", "https://d.example/w", 0, 1, "dev", 70*time.Hour, now))
	if !(multi.Score > tier1.Score && tier1.Score > tier3.Score && tier1.Score > old.Score) {
		t.Errorf("scores multi %.1f tier1 %.1f tier3 %.1f old %.1f", multi.Score, tier1.Score, tier3.Score, old.Score)
	}
	if tier3.Score >= minUneScore {
		t.Errorf("a lone tier 3 story reaches La Une: %.1f", tier3.Score)
	}
	// A young HN story is extrapolated: 100 points in 2 hours beats 100
	// points in a day.
	young := mk(item(kindHN, "Fresh", "https://e.example/1", 100, 0, "dev", 2*time.Hour, now))
	day := mk(item(kindHN, "Day old", "https://f.example/2", 100, 0, "dev", 24*time.Hour, now))
	if young.Parts.Votes <= day.Parts.Votes {
		t.Errorf("votes young %.2f day %.2f", young.Parts.Votes, day.Parts.Votes)
	}
}

func TestFeedbackChangesWeights(t *testing.T) {
	now := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	fb := newFeedback()
	s := clusterItems([]rawItem{item(kindFeed, "eBPF scheduler tricks in practice", "https://g.example/ebpf", 0, 2, "linux", time.Hour, now)})[0]
	other := clusterItems([]rawItem{item(kindFeed, "More eBPF scheduler stories", "https://h.example/other", 0, 2, "linux", time.Hour, now)})[0]
	scoreStory(other, fb, now)
	before := other.Score
	fb.apply(s, "more", now)
	scoreStory(other, fb, now)
	if other.Score <= before {
		t.Errorf("plus de ce genre did not raise a similar story: %.1f -> %.1f", before, other.Score)
	}
	fb.apply(s, "less", now)
	scoreStory(other, fb, now)
	if other.Score >= before {
		t.Errorf("moins de ce genre did not lower a similar story: %.1f -> %.1f", before, other.Score)
	}
	fb.apply(s, "", now)
	scoreStory(other, fb, now)
	if other.Score != before || len(fb.Topics) != 0 || len(fb.Sources) != 0 {
		t.Errorf("undo left weights: %.1f vs %.1f, %v %v", other.Score, before, fb.Topics, fb.Sources)
	}
	fb.apply(s, "hide", now)
	if !fb.hidden(s) {
		t.Error("hidden source not hidden")
	}
	voteOnly := clusterItems([]rawItem{item(kindHN, "Vote only", "https://i.example/v", 200, 0, "dev", time.Hour, now)})[0]
	fb.apply(voteOnly, "hide", now)
	if !fb.hidden(voteOnly) || !fb.Hidden["host:i.example"] {
		t.Errorf("vote-only story hidden by host: %v", fb.Hidden)
	}
}

func TestSelectEditionQuotas(t *testing.T) {
	now := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	var items []rawItem
	// 12 strong security stories from one source and one weak sciences
	// story.
	for i := 0; i < 12; i++ {
		items = append(items, item(kindFeed, "Security story number "+itoa(i)+" about something", "https://sec.example/"+itoa(i), 0, 1, "secu", time.Hour, now),
			item(kindHN, "Security story number "+itoa(i)+" about something", "https://sec.example/"+itoa(i), 500, 0, "", time.Hour, now))
	}
	for i := 0; i < 8; i++ {
		items = append(items, item(kindFeed, "Kernel news item "+itoa(i)+" with details", "https://k"+itoa(i)+".example/n", 0, 1, "linux", 2*time.Hour, now))
	}
	items = append(items, item(kindFeed, "A quiet physics result", "https://sci.example/p", 0, 1, "sci", 10*time.Hour, now))
	stories := clusterItems(items)
	for _, s := range stories {
		scoreStory(s, nil, now)
	}
	ed := selectEdition(stories, nil, now, nil)
	perSection := map[string]int{}
	perSource := map[string]int{}
	for _, s := range ed {
		perSection[s.Section]++
		perSource[leadSource(s)]++
	}
	if perSection["sci"] != 1 {
		t.Errorf("the only sciences story is missing: %v", perSection)
	}
	if perSection["secu"] > maxPerSource {
		t.Errorf("one source took %d security slots", perSection["secu"])
	}
	for src, n := range perSource {
		if n > maxPerSource {
			t.Errorf("source %s has %d stories", src, n)
		}
	}
	if perSection["linux"] > maxPerSection {
		t.Errorf("linux has %d stories", perSection["linux"])
	}
	// Sorted by section order.
	order := map[string]int{}
	for i, s := range sections {
		order[s.ID] = i
	}
	for i := 1; i < len(ed); i++ {
		if order[ed[i-1].Section] > order[ed[i].Section] {
			t.Fatalf("edition not grouped by section at %d", i)
		}
	}
	// Stories kept from the morning edition stay.
	keep := map[string]bool{ed[len(ed)-1].ID: true}
	again := selectEdition(stories, nil, now.Add(5*time.Hour), keep)
	found := false
	for _, s := range again {
		found = found || keep[s.ID]
	}
	if !found {
		t.Error("kept story dropped from the edition")
	}
}

func TestClassify(t *testing.T) {
	cases := map[string]string{
		"Kubernetes 1.35: sidecar containers go GA": "infra",
		"A new io_uring bug in the Linux kernel":    "linux",
		"Ransomware gang exploits Citrix zero-day":  "secu",
		"Fine-tuning small LLM agents with RL":      "ia",
		"Building a RISC-V board with an FPGA":      "hard",
		"Physicists observe a new quantum effect":   "sci",
	}
	for title, want := range cases {
		if got := classify(title, nil); got != want {
			t.Errorf("classify(%q) = %q, want %q", title, got, want)
		}
	}
	if got := classify("Something vague", []string{"security"}); got != "secu" {
		t.Errorf("lobsters tag ignored: %q", got)
	}
}

func TestGitHubFilters(t *testing.T) {
	lic := func(s string) *struct {
		SPDX string `json:"spdx_id"`
	} {
		return &struct {
			SPDX string `json:"spdx_id"`
		}{s}
	}
	base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	good := ghRepo{FullName: "a/kubetui", Description: "A TUI for Kubernetes", Language: "Go", License: lic("MIT"), Stars: 900, CreatedAt: base}
	if !acceptRepo(good) || tasteBoost(good) < 1.5 {
		t.Errorf("good repo rejected: %v %.1f", acceptRepo(good), tasteBoost(good))
	}
	for _, r := range []ghRepo{
		{FullName: "b/x", Description: "thing", License: lic("NOASSERTION")},
		{FullName: "c/awesome-k8s", Description: "list", License: lic("MIT")},
		{FullName: "d/y", Description: "", License: lic("MIT")},
		{FullName: "e/z", Description: "src avail", License: lic("BUSL-1.1")},
		{FullName: "f/z", Description: "no license"},
	} {
		if acceptRepo(r) {
			t.Errorf("accepted %s", r.FullName)
		}
	}
	farm := []ghRepo{
		{FullName: "x/1", Stars: 223, CreatedAt: base},
		{FullName: "x/2", Stars: 224, CreatedAt: base.Add(30 * time.Second)},
		{FullName: "x/3", Stars: 225, CreatedAt: base.Add(90 * time.Second)},
		good,
	}
	f := starFarm(farm)
	if !f["x/1"] || !f["x/2"] || !f["x/3"] || f["a/kubetui"] {
		t.Errorf("star farm = %v", f)
	}
}

func TestFrenchSlots(t *testing.T) {
	now := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	var items []rawItem
	for i := 0; i < 40; i++ {
		items = append(items, item(kindHN, "Strong english story number "+itoa(i)+" about kubernetes", "https://en"+itoa(i)+".example/x", 600, 0, "infra", time.Hour, now))
	}
	titles := []string{"Btrfs sous Proxmox, retour d'expérience", "Déboguer systemd-resolved pas à pas", "Les nouveautés de nftables 1.2",
		"Un cluster Talos chez soi", "Chiffrer ses sauvegardes avec restic"}
	for i, title := range titles {
		it := item(kindFeed, title, "https://fr"+itoa(i)+".example/a", 0, 2, "linux", 20*time.Hour, now)
		it.Lang = "fr"
		items = append(items, it)
	}
	stories := clusterItems(items)
	for _, s := range stories {
		scoreStory(s, nil, now)
	}
	french := 0
	for _, s := range selectEdition(stories, nil, now, nil) {
		if s.Lang == "fr" {
			french++
		}
	}
	if french != frenchSlots {
		t.Errorf("French stories in La Une = %d, want %d", french, frenchSlots)
	}
}
