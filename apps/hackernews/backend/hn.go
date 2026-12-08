package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"sync"
	"time"
)

const (
	firebaseURL = "https://hacker-news.firebaseio.com/v0"
	algoliaURL  = "https://hn.algolia.com/api/v1"

	cacheTTL = 5 * time.Minute
	// Parallel requests to the Hacker News API.
	hnConcurrency = 8
	// Comments kept for one story. Larger threads are cut, which is noted at
	// their end.
	maxComments = 1000
	// Cached items before the cache is dropped.
	maxCachedItems = 3000
)

// Feed names accepted from the frontend, mapped to Firebase endpoints.
var feedEndpoints = map[string]string{
	"top":  "topstories",
	"new":  "newstories",
	"best": "beststories",
	"ask":  "askstories",
	"show": "showstories",
}

// item is a story or comment as returned by the Firebase API.
type item struct {
	ID          int    `json:"id"`
	Type        string `json:"type"`
	By          string `json:"by"`
	Time        int64  `json:"time"`
	Title       string `json:"title"`
	URL         string `json:"url"`
	Text        string `json:"text"`
	Score       int    `json:"score"`
	Descendants int    `json:"descendants"`
	Kids        []int  `json:"kids"`
	Deleted     bool   `json:"deleted"`
	Dead        bool   `json:"dead"`
}

// comment is one node of a comment tree. HTML is the body as served by
// Hacker News.
type comment struct {
	ID       int
	By       string
	Time     int64
	HTML     string
	Children []*comment
}

type cachedFeed struct {
	ids     []int
	fetched time.Time
}

type cachedItem struct {
	item    *item
	fetched time.Time
}

type hnClient struct {
	http     *http.Client
	firebase string
	algolia  string

	mu    sync.Mutex
	feeds map[string]cachedFeed
	items map[int]cachedItem
}

func newHNClient(client *http.Client) *hnClient {
	return &hnClient{
		http:     client,
		firebase: firebaseURL,
		algolia:  algoliaURL,
		feeds:    map[string]cachedFeed{},
		items:    map[int]cachedItem{},
	}
}

func (c *hnClient) getJSON(ctx context.Context, url string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: HTTP %d", req.URL.Host, resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(v)
}

// feedIDs returns the story ids of a feed, in ranking order.
func (c *hnClient) feedIDs(ctx context.Context, feed string, refresh bool) ([]int, error) {
	endpoint, ok := feedEndpoints[feed]
	if !ok {
		return nil, fmt.Errorf("unknown feed %q", feed)
	}
	c.mu.Lock()
	cached, hit := c.feeds[feed]
	c.mu.Unlock()
	if hit && !refresh && time.Since(cached.fetched) < cacheTTL {
		return cached.ids, nil
	}
	var ids []int
	if err := c.getJSON(ctx, c.firebase+"/"+endpoint+".json", &ids); err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.feeds[feed] = cachedFeed{ids: ids, fetched: time.Now()}
	if refresh {
		c.items = map[int]cachedItem{}
	}
	c.mu.Unlock()
	return ids, nil
}

// item returns one item, from the cache when it is fresh enough.
func (c *hnClient) item(ctx context.Context, id int) (*item, error) {
	c.mu.Lock()
	cached, hit := c.items[id]
	c.mu.Unlock()
	if hit && time.Since(cached.fetched) < cacheTTL {
		return cached.item, nil
	}
	var it *item
	if err := c.getJSON(ctx, fmt.Sprintf("%s/item/%d.json", c.firebase, id), &it); err != nil {
		return nil, err
	}
	if it == nil {
		return nil, fmt.Errorf("item %d does not exist", id)
	}
	c.mu.Lock()
	if len(c.items) >= maxCachedItems {
		c.items = map[int]cachedItem{}
	}
	c.items[id] = cachedItem{item: it, fetched: time.Now()}
	c.mu.Unlock()
	return it, nil
}

// itemsByID fetches items in parallel and returns them in the order of ids.
// Items that fail to load are left out; an error is returned only when none
// could be loaded.
func (c *hnClient) itemsByID(ctx context.Context, ids []int) ([]*item, error) {
	results := make([]*item, len(ids))
	errs := make([]error, len(ids))
	sem := make(chan struct{}, hnConcurrency)
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			results[i], errs[i] = c.item(ctx, id)
		}()
	}
	wg.Wait()

	var loaded []*item
	for _, it := range results {
		if it != nil {
			loaded = append(loaded, it)
		}
	}
	if len(loaded) == 0 && len(ids) > 0 {
		return nil, errors.Join(errs...)
	}
	return loaded, nil
}

type algoliaNode struct {
	ID        int           `json:"id"`
	Author    string        `json:"author"`
	Text      string        `json:"text"`
	CreatedAt int64         `json:"created_at_i"`
	Children  []algoliaNode `json:"children"`
}

// comments returns the comment tree of a story, and whether it is whole:
// false when some comments could not be loaded. The Algolia API serves the
// whole tree in one request; the Firebase API, one request per comment, is
// the fallback for stories Algolia has not indexed yet.
func (c *hnClient) comments(ctx context.Context, story *item) ([]*comment, bool, error) {
	var root algoliaNode
	err := c.getJSON(ctx, fmt.Sprintf("%s/items/%d", c.algolia, story.ID), &root)
	if err != nil {
		if ctx.Err() != nil {
			return nil, false, err
		}
		budget := maxComments
		whole := true
		tree, err := c.firebaseComments(ctx, story.Kids, &budget, &whole)
		return tree, whole, err
	}
	tree := convertAlgolia(root.Children)
	// Algolia does not keep the Hacker News ranking, the story's kids do.
	rank := make(map[int]int, len(story.Kids))
	for i, id := range story.Kids {
		rank[id] = i
	}
	sort.SliceStable(tree, func(a, b int) bool {
		ra, oka := rank[tree[a].ID]
		rb, okb := rank[tree[b].ID]
		if oka != okb {
			return oka
		}
		return oka && ra < rb
	})
	return tree, true, nil
}

func convertAlgolia(nodes []algoliaNode) []*comment {
	var out []*comment
	for _, n := range nodes {
		children := convertAlgolia(n.Children)
		if n.Text == "" && len(children) == 0 {
			continue
		}
		out = append(out, &comment{
			ID:       n.ID,
			By:       n.Author,
			Time:     n.CreatedAt,
			HTML:     n.Text,
			Children: children,
		})
	}
	return out
}

// firebaseComments loads a comment tree level by level. budget bounds the
// number of comments fetched; whole is cleared when some could not be
// loaded.
func (c *hnClient) firebaseComments(ctx context.Context, ids []int, budget *int, whole *bool) ([]*comment, error) {
	if len(ids) > *budget {
		ids = ids[:*budget]
	}
	if len(ids) == 0 {
		return nil, nil
	}
	*budget -= len(ids)
	items, err := c.itemsByID(ctx, ids)
	if err != nil {
		return nil, err
	}
	if len(items) < len(ids) {
		*whole = false
	}
	var out []*comment
	for _, it := range items {
		children, err := c.firebaseComments(ctx, it.Kids, budget, whole)
		if err != nil {
			*whole = false
		}
		if (it.Deleted || it.Dead || it.Text == "") && len(children) == 0 {
			continue
		}
		out = append(out, &comment{
			ID:       it.ID,
			By:       it.By,
			Time:     it.Time,
			HTML:     it.Text,
			Children: children,
		})
	}
	return out, nil
}
