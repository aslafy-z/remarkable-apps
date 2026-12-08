package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

func runCLI(args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	switch args[0] {
	case "mine":
		if len(args) < 2 {
			return errors.New(usage)
		}
		return mineCLI(args[1])
	case "candidates":
		if len(args) < 2 {
			return errors.New(usage)
		}
		return candidatesCLI(args[1])
	case "minelob":
		if len(args) < 3 {
			return errors.New(usage)
		}
		return mineLobstersCLI(args[1], args[2])
	case "edition":
		return editionCLI()
	case "buildopml":
		return buildOPML(args[1:])
	case "checkfeeds":
		if len(args) < 2 {
			return errors.New(usage)
		}
		return checkFeeds(args[1])
	}
	return errors.New(usage)
}

// checkFeeds fetches every feed of a candidates file (section, tier, kind,
// name, feed, optional site, tab separated) and prints one TSV line per
// feed: status, item count, newest item, name, feed. A feed that fails is
// looked up again from its site with discoverFeed.
func checkFeeds(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	type cand struct{ section, tier, kind, name, feed, site, lang string }
	var cands []cand
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "#") || strings.TrimSpace(line) == "" {
			continue
		}
		p := strings.Split(line, "\t")
		if len(p) < 5 {
			continue
		}
		c := cand{section: p[0], tier: p[1], kind: p[2], name: p[3], feed: p[4]}
		// Optional sixth column: the site to look the feed up on, or the
		// language of the source.
		if len(p) > 5 {
			if strings.HasPrefix(p[5], "http") {
				c.site = p[5]
			} else {
				c.lang = p[5]
			}
		}
		cands = append(cands, c)
	}
	client := newHTTPClient(false, "")
	results := make([]string, len(cands))
	sem := make(chan struct{}, 12)
	var wg sync.WaitGroup
	for i, c := range cands {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			ctx, cancel := context.WithTimeout(context.Background(), checkTimeout())
			defer cancel()
			status, feedURL := "ok", c.feed
			pf, _, _, err := fetchFeed(ctx, client, c.feed, feedValidators{})
			if err != nil || len(pf.Items) == 0 {
				status = "FAIL"
				if err != nil {
					status = "FAIL " + oneLine(err.Error())
				} else {
					status = "FAIL empty"
				}
				site := c.site
				if site == "" {
					site = siteOf(c.feed)
				}
				dctx, dcancel := context.WithTimeout(context.Background(), 60*time.Second)
				found, df, derr := discoverFeed(dctx, client, site)
				dcancel()
				if derr == nil {
					status, feedURL, pf = "FOUND", found, df
				}
			}
			n, newest := 0, ""
			if pf != nil {
				n = len(pf.Items)
				var t time.Time
				for _, it := range pf.Items {
					if it.Published.After(t) {
						t = it.Published
					}
				}
				if !t.IsZero() {
					newest = t.Format("2006-01-02")
				}
			}
			results[i] = strings.Join([]string{status, fmt.Sprint(n), newest, c.section, c.tier, c.kind, c.name, feedURL, c.lang}, "\t")
		}()
	}
	wg.Wait()
	sort.Strings(results)
	for _, r := range results {
		fmt.Println(r)
	}
	return nil
}

func siteOf(feed string) string {
	i := strings.Index(feed, "://")
	if i < 0 {
		return feed
	}
	j := strings.IndexByte(feed[i+3:], '/')
	if j < 0 {
		return feed
	}
	return feed[:i+3+j] + "/"
}

func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 80 {
		s = s[:80]
	}
	return s
}

// Curated list of engineering blogs, used to label candidates.
const engineeringBlogsOPML = "https://raw.githubusercontent.com/kilimchoi/engineering-blogs/master/engineering_blogs.opml"

// mineCLI mines 12 months of Hacker News and Lobsters into a gzipped
// state file: the seed shipped with the app.
func mineCLI(out string) error {
	client := newHTTPClient(false, "")
	m := &miner{http: client, ep: defaultEndpoints, lobPause: 1200 * time.Millisecond,
		progress: func(done, total int, what string) {
			if done%20 == 0 {
				fmt.Fprintf(os.Stderr, "%s %d/%d\n", what, done, total)
			}
		}}
	st := &mineState{}
	ctx := context.Background()
	if cur, err := curatedOPML(ctx, client, engineeringBlogsOPML, "engineering-blogs"); err == nil {
		st.Curated = cur
		fmt.Fprintf(os.Stderr, "curated: %d hosts\n", len(cur))
	} else {
		fmt.Fprintf(os.Stderr, "curated list: %v\n", err)
	}
	err := m.updateMine(ctx, st, time.Now())
	fmt.Fprintf(os.Stderr, "posts: %d (err %v)\n", len(st.Posts), err)
	data, merr := json.Marshal(st)
	if merr != nil {
		return merr
	}
	var buf bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	zw.Write(data)
	zw.Close()
	return os.WriteFile(out, buf.Bytes(), 0o644)
}

// candidatesCLI ranks the sites of a mined state file, finds the feeds of
// the first 150 and prints them as TSV.
func candidatesCLI(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	var st mineState
	if err := json.NewDecoder(zr).Decode(&st); err != nil {
		return err
	}
	base, _ := parseOPML(baseOPML)
	followed := map[string]bool{}
	for _, s := range base {
		followed[siteKey(s.Feed)] = true
		if s.Site != "" {
			followed[siteKey(s.Site)] = true
		}
	}
	if st.Curated == nil {
		st.Curated = map[string]string{}
	}
	if indie, err := independentHosts(context.Background(), newHTTPClient(false, "")); err == nil {
		present := map[string]bool{}
		for _, p := range st.Posts {
			present[p.Site] = true
		}
		for k, v := range indie {
			if present[k] {
				st.Curated[k] = v
			}
		}
		fmt.Fprintf(os.Stderr, "independent hosts: %d\n", len(indie))
	} else {
		fmt.Fprintf(os.Stderr, "independent lists: %v\n", err)
	}
	cands := rankCandidates(&st, followed)
	for i := range cands {
		if f, ok := st.Feeds[cands[i].Site]; ok {
			cands[i].Feed, cands[i].Name = f.Feed, f.Name
		}
	}
	limit := 150
	if v := os.Getenv("VEILLE_FEED_LOOKUPS"); v != "" {
		fmt.Sscan(v, &limit)
	}
	findFeeds(context.Background(), newHTTPClient(false, ""), cands, limit)
	if st.Feeds == nil {
		st.Feeds = map[string]candFeed{}
	}
	for i, c := range cands {
		if i < limit && c.Feed != "" {
			st.Feeds[c.Site] = candFeed{Feed: c.Feed, Name: c.Name}
		}
	}
	// The ranking shipped with the app, so the tablet never has to parse
	// the whole window to show it.
	r := rankingOf(&st)
	if data, err := json.Marshal(r); err == nil {
		var buf bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
		zw.Write(data)
		zw.Close()
		if err := os.WriteFile(strings.TrimSuffix(path, ".json.gz")+"-ranking.json.gz", buf.Bytes(), 0o644); err != nil {
			return err
		}
	}
	if data, err := json.Marshal(&st); err == nil {
		var buf bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
		zw.Write(data)
		zw.Close()
		if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
			return err
		}
	}
	for i, c := range cands {
		if i >= limit {
			break
		}
		top := ""
		if len(c.Top) > 0 {
			top = c.Top[0].Title
		}
		fmt.Printf("%.1f\t%s\t%s\t%d\t%d\t%d\t%d\t%s\t%s\t%s\t%s\n", c.Score, c.Site, c.Section, c.Posts, c.MedHN, c.MedLob, c.Months, c.Curated, c.Feed, c.Name, top)
	}
	return nil
}

// buildOPML writes the OPML of the feeds that passed checkFeeds: status ok
// or FOUND, at least one item, and a post in the last 18 months (or no
// dates at all). Later files override earlier ones for the same name. An
// optional ninth column carries the language of the source.
func buildOPML(files []string) error {
	cutoff := time.Now().AddDate(0, -18, 0).Format("2006-01-02")
	byName := map[string]source{}
	var order []string
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, line := range strings.Split(string(data), "\n") {
			p := strings.Split(line, "\t")
			if len(p) < 8 {
				continue
			}
			status, n, newest, section, tier, kind, name, feed := p[0], p[1], p[2], p[3], p[4], p[5], p[6], p[7]
			if (status != "ok" && status != "FOUND") || n == "0" || (newest != "" && newest < cutoff) {
				continue
			}
			t := 2
			fmt.Sscan(tier, &t)
			if _, ok := byName[name]; !ok {
				order = append(order, name)
			}
			src := source{Name: name, Feed: feed, Section: section, Tier: t, Kind: kind}
			if len(p) > 8 {
				src.Lang = strings.TrimSpace(p[8])
			}
			byName[name] = src
		}
	}
	var list []source
	for _, name := range order {
		list = append(list, byName[name])
	}
	out, err := writeOPML("Veille : sources vérifiées", list)
	if err != nil {
		return err
	}
	_, err = os.Stdout.Write(out)
	return err
}

// checkTimeout is the time allowed per feed by checkfeeds:
// VEILLE_CHECK_TIMEOUT seconds, 40 by default.
func checkTimeout() time.Duration {
	secs := 40
	if v := os.Getenv("VEILLE_CHECK_TIMEOUT"); v != "" {
		fmt.Sscan(v, &secs)
	}
	return time.Duration(secs) * time.Second
}

// mineLobstersCLI continues the Lobsters part of a seed from a page, two
// seconds between pages, and merges the posts into the seed.
func mineLobstersCLI(path, firstPage string) error {
	first := 1
	fmt.Sscan(firstPage, &first)
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	var st mineState
	if err := json.NewDecoder(zr).Decode(&st); err != nil {
		return err
	}
	m := &miner{http: newHTTPClient(false, ""), ep: defaultEndpoints, lobPause: 2 * time.Second,
		progress: func(done, total int, what string) {
			if done%20 == 0 {
				fmt.Fprintf(os.Stderr, "%s %d/%d\n", what, done, total)
			}
		}}
	now := time.Now()
	posts, err := m.mineLobstersFrom(context.Background(), now.AddDate(-1, 0, 0), first, 700)
	st.Posts = mergePosts(append(st.Posts, posts...), now.AddDate(-1, 0, 0))
	if err == nil {
		st.LobUntil = now.Unix()
	}
	fmt.Fprintf(os.Stderr, "lobsters posts: %d, total %d (err %v)\n", len(posts), len(st.Posts), err)
	data, merr := json.Marshal(&st)
	if merr != nil {
		return merr
	}
	var buf bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	zw.Write(data)
	zw.Close()
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

// editionCLI runs one refresh with the backend's own state files and
// prints La Une, to check the network path and the ranking without the
// frontend (on the tablet over SSH, or on a computer).
func editionCLI() error {
	a := newApp(defaultPaths())
	start := time.Now()
	err := a.refresh(context.Background())
	st := a.statusEvent()
	fmt.Printf("refresh %s: %d/%d sources, offline %v, err %v\n", time.Since(start).Round(time.Second), st.SourcesOK, st.Sources, st.Offline, err)
	for _, v := range st.VoteErrors {
		fmt.Println("vote source:", v)
	}
	ev := a.editionEvent(0)
	section := ""
	for _, r := range ev.Stories {
		if r.Section != section {
			section = r.Section
			fmt.Printf("\n== %s\n", sectionName(section))
		}
		why := r.Why
		if why == "" {
			why = "« " + r.Excerpt + " »"
		}
		fmt.Printf("%3d  %s\n     %s | %s | HN %d Lob %d GH %d HF %d · %d src\n", r.Score, r.Title, why, r.Source, r.HN, r.Lob, r.GH, r.Papers, r.NSrc)
	}
	return err
}
