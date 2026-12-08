package main

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

// Comments kept per discussion.
const maxComments = 600

type comment struct {
	By       string
	Time     int64
	HTML     string
	Children []*comment
}

// hnComments fetches a Hacker News thread in one request through Algolia.
func hnComments(ctx context.Context, client *http.Client, ep endpoints, id string) (title string, points int, tree []*comment, err error) {
	type node struct {
		Author    string  `json:"author"`
		Text      string  `json:"text"`
		CreatedAt int64   `json:"created_at_i"`
		Title     string  `json:"title"`
		Points    int     `json:"points"`
		Children  []*node `json:"children"`
	}
	var root node
	if err := getJSON(ctx, client, ep.Algolia+"/items/"+id, &root); err != nil {
		return "", 0, nil, err
	}
	var convert func([]*node) []*comment
	convert = func(ns []*node) []*comment {
		var out []*comment
		for _, n := range ns {
			if n == nil || (n.Text == "" && len(n.Children) == 0) {
				continue
			}
			out = append(out, &comment{By: n.Author, Time: n.CreatedAt, HTML: n.Text, Children: convert(n.Children)})
		}
		return out
	}
	return root.Title, root.Points, convert(root.Children), nil
}

// lobstersComments fetches a Lobsters thread. Lobsters lists comments in
// thread order with their depth.
func lobstersComments(ctx context.Context, client *http.Client, ep endpoints, shortID string) (title string, points int, tree []*comment, err error) {
	var st struct {
		Title    string `json:"title"`
		Score    int    `json:"score"`
		Comments []struct {
			Comment     string `json:"comment"`
			Depth       int    `json:"depth"`
			IndentLevel int    `json:"indent_level"`
			CreatedAt   string `json:"created_at"`
			User        string `json:"commenting_user"`
			IsDeleted   bool   `json:"is_deleted"`
		} `json:"comments"`
	}
	if err := getJSON(ctx, client, ep.Lobsters+"/s/"+shortID+".json", &st); err != nil {
		return "", 0, nil, err
	}
	// Rebuild the tree from the depths: a stack of the last comment at
	// each level.
	var stack []*comment
	for _, c := range st.Comments {
		depth := c.Depth
		if depth == 0 && c.IndentLevel > 0 {
			depth = c.IndentLevel - 1
		}
		n := &comment{By: c.User, Time: parseDate(c.CreatedAt).Unix(), HTML: c.Comment}
		if c.IsDeleted {
			n.HTML = ""
		}
		if depth > len(stack) {
			depth = len(stack)
		}
		stack = stack[:depth]
		if depth == 0 {
			tree = append(tree, n)
		} else {
			parent := stack[depth-1]
			parent.Children = append(parent.Children, n)
		}
		stack = append(stack, n)
	}
	return st.Title, st.Score, tree, nil
}

// commentBlocks flattens a comment tree depth first. Each comment is a
// header block followed by its text, indented by its nesting level.
func commentBlocks(meta string, tree []*comment, now time.Time) []block {
	blocks := []block{{Kind: kindMeta, Text: meta}}
	shown := 0
	blocks = appendComments(blocks, tree, 0, now, &shown)
	switch {
	case shown == 0:
		blocks = append(blocks, block{Kind: kindMeta, Text: "Aucun commentaire."})
	case shown >= maxComments:
		blocks = append(blocks, block{Kind: kindMeta, Text: fmt.Sprintf("[Commentaires coupés après %d]", maxComments)})
	}
	return blocks
}

func appendComments(blocks []block, tree []*comment, depth int, now time.Time, shown *int) []block {
	for _, c := range tree {
		if *shown >= maxComments {
			break
		}
		*shown++
		by := c.By
		if by == "" {
			by = "[supprimé]"
		}
		blocks = append(blocks, block{Kind: kindComment, Depth: depth, Text: by + " · " + age(c.Time, now), Replies: countReplies(c)})
		body := fragmentToBlocks(c.HTML, depth)
		if len(body) == 0 {
			body = []block{{Kind: kindMeta, Depth: depth, Text: "[supprimé]"}}
		}
		blocks = append(blocks, body...)
		blocks = appendComments(blocks, c.Children, depth+1, now, shown)
	}
	return blocks
}

func countReplies(c *comment) int {
	total := len(c.Children)
	for _, child := range c.Children {
		total += countReplies(child)
	}
	return total
}

// age formats the time elapsed since a Unix timestamp: "5 min", "3 h",
// "2 j".
func age(unix int64, now time.Time) string {
	d := now.Sub(time.Unix(unix, 0))
	switch {
	case d < time.Minute:
		return "à l'instant"
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h", int(d.Hours()))
	case d < 730*24*time.Hour:
		return fmt.Sprintf("%d j", int(d.Hours()/24))
	}
	return fmt.Sprintf("%d ans", int(d.Hours()/24/365))
}
