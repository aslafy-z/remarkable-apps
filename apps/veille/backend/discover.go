package main

import (
	"bytes"
	"compress/gzip"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

// minedPost is one link submitted to Hacker News or Lobsters, reduced to
// what the source ranking needs.
type minedPost struct {
	Site   string `json:"s"`
	Month  string `json:"m"`
	HN     int    `json:"h,omitempty"`
	Lob    int    `json:"l,omitempty"`
	Title  string `json:"t"`
	URL    string `json:"u"`
	Tags   []string `json:"g,omitempty"`
	At     int64  `json:"a"`
}

// mineState is the 12-month window of mined posts and how far each
// source was read.
type mineState struct {
	Posts []minedPost `json:"posts"`
	// Unix time up to which each source is mined.
	HNUntil  int64 `json:"hnUntil"`
	LobUntil int64 `json:"lobUntil"`
	// Hosts found in curated lists (engineering blog OPML).
	Curated map[string]string `json:"curated,omitempty"`
	// Feeds found for the best candidates.
	Feeds map[string]candFeed `json:"feeds,omitempty"`
	At    int64               `json:"at"`
}

// candidate is a site proposed in "Découvrir des sources".
type candidate struct {
	Site    string  `json:"site"`
	Name    string  `json:"name"`
	Kind    string  `json:"kind"`
	Section string  `json:"section"`
	Posts   int     `json:"posts"`
	HNPosts int     `json:"hnPosts"`
	LobPosts int    `json:"lobPosts"`
	MedHN   int     `json:"medHN"`
	MedLob  int     `json:"medLob"`
	Months  int     `json:"months"`
	Score   float64 `json:"score"`
	Curated string  `json:"curated,omitempty"`
	Feed    string  `json:"feed,omitempty"`
	// Best titles with their points (HN, or Lobsters when larger after
	// scaling).
	Top []topPost `json:"top"`
}

type topPost struct {
	Title  string `json:"title"`
	URL    string `json:"url"`
	Points int    `json:"points"`
	Where  string `json:"where"`
	Month  string `json:"month"`
}

//go:embed data/discover-seed.json.gz
var discoverSeed []byte

// Hosts that publish under one user per subdomain or path: the site key
// keeps the subdomain or the first path segment.
var platformHosts = []string{"substack.com", "github.io", "blogspot.com", "wordpress.com", "medium.com",
	"bearblog.dev", "micro.blog", "tumblr.com", "dreamwidth.org", "ghost.io", "netlify.app", "pages.dev",
	"gitlab.io", "neocities.org", "svbtle.com", "posthaven.com", "hashnode.dev", "beehiiv.com", "vercel.app",
	"sourcehut.org", "srht.site", "codeberg.page", "prose.sh", "mataroa.blog", "writeas.com", "write.as"}

// Path-based platforms: the first path segment names the author.
var pathPlatforms = map[string]bool{"medium.com": true, "dev.to": true, "buttondown.com": true, "buttondown.email": true,
	"write.as": true, "hachyderm.io": false}

// Big media, platforms, vendors and aggregators: never proposed. They
// are either already covered by the base list or not "people".
var discoverDeny = map[string]bool{}

func init() {
	for _, h := range strings.Fields(`
		github.com gitlab.com codeberg.org sr.ht bitbucket.org gist.github.com raw.githubusercontent.com
		youtube.com youtu.be vimeo.com twitter.com x.com mastodon.social bsky.app threads.net facebook.com linkedin.com instagram.com tiktok.com reddit.com old.reddit.com
		news.ycombinator.com lobste.rs wikipedia.org en.wikipedia.org web.archive.org archive.org archive.ph archive.is docs.google.com drive.google.com
		arxiv.org doi.org dl.acm.org ieeexplore.ieee.org pubmed.ncbi.nlm.nih.gov ncbi.nlm.nih.gov biorxiv.org medrxiv.org researchgate.net ssrn.com papers.ssrn.com openreview.net
		nytimes.com theverge.com arstechnica.com bloomberg.com reuters.com wsj.com ft.com theguardian.com bbc.co.uk bbc.com cnn.com washingtonpost.com
		techcrunch.com wired.com theregister.com zdnet.com engadget.com gizmodo.com vice.com theatlantic.com newyorker.com economist.com axios.com apnews.com
		cnbc.com forbes.com businessinsider.com npr.org politico.com latimes.com nbcnews.com cbsnews.com abcnews.go.com usatoday.com time.com fortune.com
		theinformation.com semafor.com 404media.co restofworld.org propublica.org theintercept.com vox.com slate.com salon.com newsweek.com independent.co.uk
		telegraph.co.uk spiegel.de lemonde.fr nature.com science.org scientificamerican.com newscientist.com phys.org sciencedaily.com sciencealert.com livescience.com
		smithsonianmag.com nationalgeographic.com space.com tomshardware.com anandtech.com pcworld.com pcmag.com macrumors.com 9to5mac.com 9to5google.com
		appleinsider.com theverge.com venturebeat.com siliconangle.com infoq.com thenewstack.io bleepingcomputer.com securityweek.com thehackernews.com
		darkreading.com therecord.media cyberscoop.com techradar.com tomsguide.com digitaltrends.com androidauthority.com xda-developers.com howtogeek.com
		phoronix.com lwn.net hackaday.com quantamagazine.org spectrum.ieee.org technologyreview.com nautil.us aeon.co
		apple.com developer.apple.com google.com blog.google developers.googleblog.com cloud.google.com research.google microsoft.com devblogs.microsoft.com
		aws.amazon.com amazon.com openai.com anthropic.com ai.meta.com engineering.fb.com nvidia.com developer.nvidia.com mozilla.org blog.mozilla.org
		blog.cloudflare.com cloudflare.com github.blog stackoverflow.blog netflixtechblog.com uber.com stripe.com shopify.engineering dropbox.tech
		huggingface.co deepmind.google mistral.ai x.ai ibm.com intel.com amd.com arm.com oracle.com redhat.com canonical.com ubuntu.com
		substack.com medium.com dev.to hashnode.com notion.site notion.so twitch.tv spotify.com podcasts.apple.com apps.apple.com play.google.com
		npmjs.com pypi.org crates.io pkg.go.dev docs.rs readthedocs.io gnu.org kernel.org python.org go.dev rust-lang.org blog.rust-lang.org
		ycombinator.com paulgraham.com techmeme.com producthunt.com indiehackers.com hn.algolia.com
		sourceforge.net hub.docker.com discord.com t.me sciencedirect.com acm.org ieee.org stackoverflow.com stackexchange.com
		lore.kernel.org lists.debian.org mail-archive.com marc.info cnet.com techrepublic.com hackernoon.com dzone.com freecodecamp.org
		geeksforgeeks.org towardsdatascience.com lefigaro.fr liberation.fr numerama.com 01net.com clubic.com zdnet.fr lesnumeriques.com
		frandroid.com korben.info next.ink lemondeinformatique.fr vercel.com docker.com hashicorp.com datadoghq.com elastic.co mongodb.com
		confluent.io databricks.com snowflake.com about.gitlab.com atlassian.com jetbrains.com airbnb.io medium.com suse.com vmware.com
		cisco.com paloaltonetworks.com crowdstrike.com sentinelone.com kaspersky.com eset.com sophos.com trendmicro.com checkpoint.com
		qualys.com rapid7.com tenable.com snyk.io sonatype.com jfrog.com wiz.io aquasec.com sysdig.com chainguard.dev digitalocean.com
		akamai.com supabase.com planetscale.com neon.tech clickhouse.com timescale.com cockroachlabs.com grafana.com honeycomb.io sentry.io
		euronews.com techspot.com pcgamer.com thedrive.com claude.com cursor.com zed.dev qwen.ai githubstatus.com status.cloud.google.com
		infosec.exchange mathstodon.xyz grapheneos.social hachyderm.io fosstodon.org mastodon.online chaos.social mstdn.social social.coop
		media.ccc.de developer.chrome.com chromium.org the-decoder.com omgubuntu.co.uk osnews.com cbc.ca abc.net.au aljazeera.com dw.com
		france24.com rfi.fr francetvinfo.fr lesechos.fr ouest-france.fr heise.de golem.de spiegel.de zeit.de nzz.ch elpais.com
		macrumors.com theverge.com cnet.com mashable.com fastcompany.com inc.com hbr.org nymag.com rollingstone.com
		pulumi.com rfc-editor.org datatracker.ietf.org w3.org europa.eu gov.uk whitehouse.gov congress.gov sec.gov
	`) {
		discoverDeny[h] = true
	}
}

// siteKey reduces a link to the site that publishes it.
func siteKey(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	host := strings.ToLower(strings.TrimPrefix(u.Hostname(), "www."))
	// A Mastodon-style post (/@user/123) is a social post, not a site.
	if strings.HasPrefix(u.Path, "/@") && !pathPlatforms[host] {
		return ""
	}
	if pathPlatforms[host] {
		seg := strings.SplitN(strings.Trim(u.Path, "/"), "/", 2)[0]
		if seg == "" || seg == "p" || seg == "feed" {
			return ""
		}
		return host + "/" + seg
	}
	return host
}

// denied reports whether a site key is a medium, platform or vendor.
func denied(key string) bool {
	host := key
	if i := strings.IndexByte(host, '/'); i >= 0 {
		return false
	}
	for h := host; h != ""; {
		if discoverDeny[h] {
			// A subdomain of a blog platform is a person, not the
			// platform.
			if h != host && isPlatform(h) {
				return false
			}
			return true
		}
		i := strings.IndexByte(h, '.')
		if i < 0 {
			break
		}
		h = h[i+1:]
	}
	return false
}

func isPlatform(host string) bool {
	for _, p := range platformHosts {
		if host == p {
			return true
		}
	}
	return false
}

// rankCandidates aggregates mined posts by site and ranks the sites by
// quality (median points), volume and consistency. followed lists the
// hosts already in the sources; they are left out.
func rankCandidates(st *mineState, followed map[string]bool) []candidate {
	type agg struct {
		hn, lob   []int
		months    map[string]bool
		top       []topPost
		sections  map[string]int
	}
	sites := map[string]*agg{}
	for _, p := range st.Posts {
		if p.Site == "" || denied(p.Site) || followed[p.Site] {
			continue
		}
		a := sites[p.Site]
		if a == nil {
			a = &agg{months: map[string]bool{}, sections: map[string]int{}}
			sites[p.Site] = a
		}
		if p.HN > 0 {
			a.hn = append(a.hn, p.HN)
		}
		if p.Lob > 0 {
			a.lob = append(a.lob, p.Lob)
		}
		a.months[p.Month] = true
		if sec := classify(p.Title, p.Tags); sec != "" {
			a.sections[sec]++
		}
		pts, where := p.HN, "HN"
		if p.Lob*8 > p.HN {
			pts, where = p.Lob, "Lobsters"
		}
		a.top = append(a.top, topPost{Title: p.Title, URL: p.URL, Points: pts, Where: where, Month: p.Month})
	}
	var out []candidate
	for key, a := range sites {
		posts := len(a.hn) + len(a.lob)
		if posts < 3 || len(a.months) < 2 {
			continue
		}
		// A site posting more than this is a publication.
		if posts > 200 {
			continue
		}
		c := candidate{Site: key, Name: key, Posts: posts, HNPosts: len(a.hn), LobPosts: len(a.lob),
			MedHN: median(a.hn), MedLob: median(a.lob), Months: len(a.months), Curated: st.Curated[key]}
		c.Kind = siteKind(key)
		best := 0
		for sec, n := range a.sections {
			if n > best || (n == best && sec < c.Section) {
				c.Section, best = sec, n
			}
		}
		hnPart := math.Log1p(float64(c.MedHN)) / math.Log1p(300)
		lobPart := math.Log1p(float64(c.MedLob)) / math.Log1p(30)
		quality := math.Max(hnPart, lobPart) + 0.4*math.Min(hnPart, lobPart)
		volume := math.Min(1.2, math.Log2(1+float64(posts))/math.Log2(25))
		consistency := math.Sqrt(math.Min(12, float64(c.Months)) / 12)
		c.Score = 100 * quality * volume * consistency
		if len(a.hn) > 0 && len(a.lob) > 0 {
			c.Score *= 1.15
		}
		switch c.Curated {
		case "smallweb", "hn-popularity":
			// Listed as a personal or small independent site.
			c.Score *= 1.4
		case "":
		default:
			c.Score *= 1.05
		}
		c.Score = math.Round(c.Score*10) / 10
		sort.Slice(a.top, func(i, j int) bool {
			pi, pj := a.top[i].Points, a.top[j].Points
			if a.top[i].Where == "Lobsters" {
				pi *= 8
			}
			if a.top[j].Where == "Lobsters" {
				pj *= 8
			}
			return pi > pj
		})
		seen := map[string]bool{}
		for _, t := range a.top {
			if len(c.Top) == 5 {
				break
			}
			if seen[t.Title] {
				continue
			}
			seen[t.Title] = true
			c.Top = append(c.Top, t)
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Site < out[j].Site
	})
	return out
}

func siteKind(key string) string {
	switch {
	case strings.Contains(key, "substack.com"), strings.HasPrefix(key, "buttondown."), strings.Contains(key, "beehiiv.com"), strings.Contains(key, "ghost.io"):
		return "newsletter"
	case strings.HasPrefix(key, "medium.com/"), strings.HasPrefix(key, "dev.to/"):
		return "blog"
	}
	return "blog"
}

func median(v []int) int {
	if len(v) == 0 {
		return 0
	}
	s := append([]int(nil), v...)
	sort.Ints(s)
	return s[len(s)/2]
}

// Miner reads Hacker News and Lobsters history.
type miner struct {
	http *http.Client
	ep   endpoints
	// Pause between two Lobsters pages: the site asks clients to be
	// gentle.
	lobPause time.Duration
	progress func(done, total int, what string)
}

// mineHN reads the stories with at least 20 points between from and to,
// in windows of 3.5 days (Algolia returns 1000 hits per query at most).
func (m *miner) mineHN(ctx context.Context, from, to time.Time) ([]minedPost, error) {
	var out []minedPost
	step := 84 * time.Hour
	total := int(to.Sub(from)/step) + 1
	n := 0
	for start := from; start.Before(to); start = start.Add(step) {
		end := start.Add(step)
		if end.After(to) {
			end = to
		}
		q := fmt.Sprintf("%s/search_by_date?tags=story&hitsPerPage=1000&attributesToRetrieve=title,url,points,created_at_i&numericFilters=points%%3E%%3D20,created_at_i%%3E%%3D%d,created_at_i%%3C%d",
			m.ep.Algolia, start.Unix(), end.Unix())
		var page algoliaPage
		var err error
		for attempt := 0; attempt < 3; attempt++ {
			if err = getJSON(ctx, m.http, q, &page); err == nil {
				break
			}
			if ctx.Err() != nil {
				return out, ctx.Err()
			}
			time.Sleep(2 * time.Second)
		}
		if err != nil {
			return out, err
		}
		for _, h := range page.Hits {
			key := siteKey(h.URL)
			if key == "" {
				continue
			}
			t := time.Unix(h.CreatedAtI, 0).UTC()
			out = append(out, minedPost{Site: key, Month: t.Format("2006-01"), HN: h.Points, Title: h.Title, URL: h.URL, At: h.CreatedAtI})
		}
		n++
		if m.progress != nil {
			m.progress(n, total, "Hacker News")
		}
	}
	return out, nil
}

// mineLobsters walks the newest pages back until it reaches stories older
// than since, or maxPages.
func (m *miner) mineLobsters(ctx context.Context, since time.Time, maxPages int) ([]minedPost, error) {
	return m.mineLobstersFrom(ctx, since, 1, maxPages)
}

// mineLobstersFrom is mineLobsters starting at a given page. A 429 answer
// waits a minute, five times at most.
func (m *miner) mineLobstersFrom(ctx context.Context, since time.Time, first, maxPages int) ([]minedPost, error) {
	var out []minedPost
	for page := first; page <= maxPages; page++ {
		var stories []lobstersStory
		u := fmt.Sprintf("%s/newest/page/%d.json", m.ep.Lobsters, page)
		var err error
		for attempt := 0; attempt < 5; attempt++ {
			if err = getJSON(ctx, m.http, u, &stories); err == nil {
				break
			}
			if ctx.Err() != nil {
				return out, ctx.Err()
			}
			wait := 5 * time.Second
			if strings.Contains(err.Error(), "HTTP 429") {
				wait = time.Minute
			}
			select {
			case <-ctx.Done():
				return out, ctx.Err()
			case <-time.After(wait):
			}
		}
		if err != nil {
			return out, err
		}
		if len(stories) == 0 {
			break
		}
		oldest := time.Now()
		for _, s := range stories {
			t := parseDate(s.CreatedAt)
			if t.Before(oldest) {
				oldest = t
			}
			if t.Before(since) || s.URL == "" {
				continue
			}
			key := siteKey(s.URL)
			if key == "" {
				continue
			}
			out = append(out, minedPost{Site: key, Month: t.Format("2006-01"), Lob: max(s.Score, 1), Title: s.Title,
				URL: s.URL, Tags: s.Tags, At: t.Unix()})
		}
		if m.progress != nil {
			m.progress(page, maxPages, "Lobsters")
		}
		if oldest.Before(since) {
			break
		}
		select {
		case <-ctx.Done():
			return out, ctx.Err()
		case <-time.After(m.lobPause):
		}
	}
	return out, nil
}

// mergePosts joins posts of the same URL seen on both sites, and drops
// those older than the window.
func mergePosts(posts []minedPost, notBefore time.Time) []minedPost {
	byURL := map[string]int{}
	var out []minedPost
	for _, p := range posts {
		if p.At < notBefore.Unix() {
			continue
		}
		k := canonicalURL(p.URL)
		if i, ok := byURL[k]; ok {
			q := &out[i]
			q.HN = max(q.HN, p.HN)
			q.Lob = max(q.Lob, p.Lob)
			if len(q.Tags) == 0 {
				q.Tags = p.Tags
			}
			continue
		}
		byURL[k] = len(out)
		out = append(out, p)
	}
	return out
}

// loadSeed reads the mined posts shipped with the app.
func loadSeed() (*mineState, error) {
	zr, err := gzip.NewReader(bytes.NewReader(discoverSeed))
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(zr)
	if err != nil {
		return nil, err
	}
	var st mineState
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, err
	}
	return &st, nil
}

// updateMine extends a mined window to now: Hacker News from where it
// stopped, Lobsters back to where it stopped (at most 60 pages), and
// drops posts older than 12 months.
func (m *miner) updateMine(ctx context.Context, st *mineState, now time.Time) error {
	window := now.AddDate(-1, 0, 0)
	hnFrom := time.Unix(st.HNUntil, 0)
	if hnFrom.Before(window) {
		hnFrom = window
	}
	posts, err := m.mineHN(ctx, hnFrom, now)
	st.Posts = append(st.Posts, posts...)
	if err == nil {
		st.HNUntil = now.Unix()
	}
	lobFrom := time.Unix(st.LobUntil, 0)
	if lobFrom.Before(window) {
		lobFrom = window
	}
	pages := 60
	if st.LobUntil == 0 {
		pages = 700
	}
	lob, lerr := m.mineLobsters(ctx, lobFrom, pages)
	st.Posts = append(st.Posts, lob...)
	if lerr == nil {
		st.LobUntil = now.Unix()
	}
	st.Posts = mergePosts(st.Posts, window)
	st.At = now.Unix()
	if err != nil {
		return err
	}
	return lerr
}

// findFeeds looks up the feed of the best candidates without one, six at
// a time.
func findFeeds(ctx context.Context, client *http.Client, cands []candidate, limit int) {
	var wg sync.WaitGroup
	sem := make(chan struct{}, 6)
	for i := range cands {
		if i >= limit {
			break
		}
		if cands[i].Feed != "" {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			c := &cands[i]
			site := "https://" + c.Site + "/"
			fctx, cancel := context.WithTimeout(ctx, 45*time.Second)
			defer cancel()
			feed, f, err := discoverFeed(fctx, client, site)
			if err != nil {
				log.Printf("discover %s: %v", c.Site, oneLine(err.Error()))
				return
			}
			c.Feed = feed
			if f.Title != "" {
				c.Name = truncateRunes(f.Title, 60)
			}
		}()
	}
	wg.Wait()
}

// curatedOPML reads an OPML list of blogs and returns their hosts with the
// list's name.
func curatedOPML(ctx context.Context, client *http.Client, listURL, label string) (map[string]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, listURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, &pageError{fmt.Sprintf("HTTP %d", resp.StatusCode)}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	var doc opmlDoc
	if err := xmlUnmarshalLoose(data, &doc); err != nil {
		return nil, err
	}
	out := map[string]string{}
	var walk func([]opmlEntry)
	walk = func(es []opmlEntry) {
		for _, e := range es {
			for _, u := range []string{e.HTMLURL, e.XMLURL} {
				if k := siteKey(u); k != "" && !strings.Contains(k, "/") {
					out[k] = label
					break
				}
			}
			walk(e.Children)
		}
	}
	walk(doc.Body)
	return out, nil
}

// Lists that mark a host as an independent site.
const (
	kagiSmallWeb = "https://raw.githubusercontent.com/kagisearch/smallweb/main/smallweb.txt"
	hnPopularity = "https://raw.githubusercontent.com/mtlynch/hn-popularity-contest-data/master/data/domains-meta.csv"
)

// independentHosts reads Kagi's Small Web list (one feed URL per line) and
// the HN Popularity Contest domains (CSV, domain first) into site keys.
func independentHosts(ctx context.Context, client *http.Client) (map[string]string, error) {
	out := map[string]string{}
	for _, src := range []struct{ url, label string }{{kagiSmallWeb, "smallweb"}, {hnPopularity, "hn-popularity"}} {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, src.url, nil)
		if err != nil {
			return out, err
		}
		req.Header.Set("User-Agent", userAgent)
		resp, err := client.Do(req)
		if err != nil {
			return out, err
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		if err != nil {
			return out, err
		}
		for i, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			if src.label == "hn-popularity" {
				if i == 0 {
					continue
				}
				line = "https://" + strings.SplitN(line, ",", 2)[0] + "/"
			}
			if k := siteKey(line); k != "" {
				out[k] = src.label
			}
		}
	}
	return out, nil
}
