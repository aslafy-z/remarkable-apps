package main

import (
	"testing"
	"time"
)

func TestSiteKeyAndDeny(t *testing.T) {
	cases := map[string]string{
		"https://www.jvns.ca/blog/x":                 "jvns.ca",
		"https://lcamtuf.substack.com/p/something":   "lcamtuf.substack.com",
		"https://medium.com/@someone/a-post-1234":    "medium.com/@someone",
		"https://dev.to/alice/my-post":               "dev.to/alice",
		"https://buttondown.com/hillelwayne/archive": "buttondown.com/hillelwayne",
		"https://medium.com/p/1234":                  "",
	}
	for in, want := range cases {
		if got := siteKey(in); got != want {
			t.Errorf("siteKey(%q) = %q, want %q", in, got, want)
		}
	}
	for _, k := range []string{"github.com", "nytimes.com", "edition.cnn.com", "en.wikipedia.org", "arstechnica.com"} {
		if !denied(k) {
			t.Errorf("%s not denied", k)
		}
	}
	for _, k := range []string{"jvns.ca", "lcamtuf.substack.com", "someone.github.io", "medium.com/@someone"} {
		if denied(k) {
			t.Errorf("%s denied", k)
		}
	}
}

func TestRankCandidates(t *testing.T) {
	var posts []minedPost
	add := func(site string, month string, hn, lob int, title string) {
		posts = append(posts, minedPost{Site: site, Month: month, HN: hn, Lob: lob, Title: title, URL: "https://" + site + "/" + title})
	}
	// Steady independent blog: 10 posts over 10 months, ~300 points.
	for i := 0; i < 10; i++ {
		add("steady.example", "2026-0"+itoa(i%9+1), 300, 0, "Kubernetes deep dive "+itoa(i))
	}
	add("steady.example", "2026-03", 0, 40, "Lobsters only post")
	// One viral hit plus two small posts.
	add("viral.example", "2026-05", 2000, 0, "The viral post")
	add("viral.example", "2026-06", 25, 0, "small")
	add("viral.example", "2026-07", 30, 0, "small two")
	// High volume, low points: a publication.
	for i := 0; i < 210; i++ {
		add("press.example", "2026-0"+itoa(i%9+1), 40, 0, "news "+itoa(i))
	}
	// Two posts only: too few.
	add("rare.example", "2026-01", 900, 0, "a")
	add("rare.example", "2026-02", 900, 0, "b")
	// Denied and followed.
	for i := 0; i < 5; i++ {
		add("nytimes.com", "2026-0"+itoa(i+1), 500, 0, "x"+itoa(i))
		add("followed.example", "2026-0"+itoa(i+1), 500, 0, "y"+itoa(i))
	}
	st := &mineState{Posts: posts, Curated: map[string]string{"steady.example": "engineering-blogs"}}
	cands := rankCandidates(st, map[string]bool{"followed.example": true})
	got := map[string]candidate{}
	for _, c := range cands {
		got[c.Site] = c
	}
	for _, s := range []string{"press.example", "rare.example", "nytimes.com", "followed.example"} {
		if _, ok := got[s]; ok {
			t.Errorf("%s should not be a candidate", s)
		}
	}
	if len(cands) < 2 || cands[0].Site != "steady.example" {
		t.Fatalf("ranking = %+v", cands)
	}
	steady := got["steady.example"]
	if steady.Posts != 11 || steady.MedHN != 300 || steady.LobPosts != 1 || steady.Section != "infra" || steady.Curated == "" {
		t.Errorf("steady = %+v", steady)
	}
	if len(steady.Top) == 0 || len(steady.Top) > 5 {
		t.Errorf("top = %+v", steady.Top)
	}
	if got["viral.example"].Score >= steady.Score {
		t.Errorf("one viral post outranks a steady blog: %.1f >= %.1f", got["viral.example"].Score, steady.Score)
	}
}

func TestMergePosts(t *testing.T) {
	posts := mergePosts([]minedPost{
		{Site: "a.example", URL: "https://a.example/x", HN: 100, At: 2000},
		{Site: "a.example", URL: "https://a.example/x/", Lob: 20, Tags: []string{"go"}, At: 2000},
		{Site: "a.example", URL: "https://a.example/old", HN: 50, At: 10},
	}, time.Unix(1000, 0))
	if len(posts) != 1 || posts[0].HN != 100 || posts[0].Lob != 20 || len(posts[0].Tags) != 1 {
		t.Errorf("merged = %+v", posts)
	}
}

func TestSeedLoads(t *testing.T) {
	st, err := loadSeed()
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Posts) < 10000 {
		t.Errorf("seed has %d posts", len(st.Posts))
	}
}

func TestShippedRankingLoads(t *testing.T) {
	a := newApp(paths{Data: t.TempDir(), Cache: t.TempDir()})
	r := a.loadRanking()
	if len(r.Candidates) < 100 || r.Posts < 10000 {
		t.Fatalf("shipped ranking: %d candidates from %d posts", len(r.Candidates), r.Posts)
	}
	withFeed := 0
	for _, c := range r.Candidates {
		if c.Feed != "" {
			withFeed++
		}
		if denied(c.Site) {
			t.Errorf("denied site %s in the ranking", c.Site)
		}
	}
	if withFeed < len(r.Candidates)/4 {
		t.Errorf("only %d candidates have a feed", withFeed)
	}
}
