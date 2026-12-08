package main

import (
	"context"
	"net/http"
	"regexp"
	"time"
)

// The app shows a catalog as one flat list of books, so the companion walks
// every feed reachable from the root and returns each book once. Every feed
// goes through the offline cache, so the whole list survives a lost network.

// maxFeeds bounds the walk on a large catalog.
const maxFeeds = 150

// recentFeed matches the navigation entries that list the newest books. They
// are read first, so the order of the list is "most recently added first".
var recentFeed = regexp.MustCompile(`(?i)recent|latest|newest|new |nouveau|récent`)

func (s *server) allBooks(ctx context.Context, c Catalog) (*Feed, error) {
	out := &Feed{Entries: []Entry{}}
	seen := map[string]bool{}
	queued := map[string]bool{"": true}
	queue := []string{""}
	feeds := 0
	for len(queue) > 0 && feeds < maxFeeds {
		target := queue[0]
		queue = queue[1:]
		feeds++
		f, err := s.store.cached(ctx, c, "feed:"+target, func(ctx context.Context) (*Feed, error) {
			return fetchFeed(ctx, c, target)
		})
		if err != nil {
			if target == "" {
				return nil, err
			}
			out.Problem = shortError(err)
			continue
		}
		if target == "" {
			out.Title = f.Title
		}
		if f.Synced > 0 && (out.Synced == 0 || f.Synced < out.Synced) {
			out.Synced = f.Synced
		}
		if f.Offline {
			out.Offline = true
			out.Problem = f.Problem
		}
		var first, rest []string
		for _, e := range f.Entries {
			switch {
			case e.Kind == "book" && !seen[e.ID]:
				seen[e.ID] = true
				out.Entries = append(out.Entries, e)
			case e.Kind == "nav" && e.Href != "" && !queued[e.Href] && sameOrigin(c.URL, e.Href):
				queued[e.Href] = true
				if recentFeed.MatchString(e.Title + " " + e.ID) {
					first = append(first, e.Href)
				} else {
					rest = append(rest, e.Href)
				}
			}
		}
		// The next page of a feed comes before anything else, so that the
		// recent feed is read to its end first.
		var front []string
		if f.Next != "" && !queued[f.Next] {
			queued[f.Next] = true
			front = append(front, f.Next)
		}
		front = append(front, first...)
		queue = append(append(front, queue...), rest...)
	}
	if len(queue) > 0 {
		out.Problem = "the catalog is larger than the tablet reads at once"
	}
	out.Total = len(out.Entries)
	return out, nil
}

func (s *server) handleBooks(w http.ResponseWriter, r *http.Request) {
	c, ok := s.catalogParam(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancel()
	f, err := s.allBooks(ctx, c)
	if err != nil {
		writeError(w, err)
		return
	}
	s.markHave(c, f)
	writeJSON(w, http.StatusOK, f)
}
