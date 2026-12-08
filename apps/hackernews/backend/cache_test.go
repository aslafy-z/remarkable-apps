package main

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestStoriesServedFromCacheWhenOffline(t *testing.T) {
	f := newFakeHN(t)
	a, events := newTestApp(t, f)
	before := time.Now().Unix()
	if err := a.run(context.Background(), request{Op: "stories", Req: 1, Feed: "top", Count: 10}); err != nil {
		t.Fatal(err)
	}
	online := (*events)[0].(storiesEvent)
	if online.Offline || online.SyncedAt < before {
		t.Fatalf("online answer: offline=%v syncedAt=%d", online.Offline, online.SyncedAt)
	}

	f.server.Close()
	// A fresh client, so that the in-memory caches do not answer.
	b, events2 := newTestApp(t, f)
	b.cache, b.store, b.pack = a.cache, a.store, a.pack
	if err := b.run(context.Background(), request{Op: "stories", Req: 2, Feed: "top", Count: 10}); err != nil {
		t.Fatalf("offline: %v", err)
	}
	offline := (*events2)[0].(storiesEvent)
	if !offline.Offline || offline.Req != 2 || offline.SyncedAt != online.SyncedAt {
		t.Errorf("offline answer: offline=%v req=%d syncedAt=%d, want true 2 %d",
			offline.Offline, offline.Req, offline.SyncedAt, online.SyncedAt)
	}
	if fmt.Sprint(offline.Items) != fmt.Sprint(online.Items) || offline.Total != online.Total {
		t.Errorf("offline items differ:\n%+v\n%+v", offline.Items, online.Items)
	}

	// Another feed was never fetched: the error stays.
	if err := b.run(context.Background(), request{Op: "stories", Feed: "new"}); err == nil {
		t.Error("want an error for a feed without cache")
	}
}

func TestDocsServedFromCacheWhenOffline(t *testing.T) {
	for _, op := range []string{"article", "comments"} {
		t.Run(op, func(t *testing.T) {
			f := newFakeHN(t)
			a, events := newTestApp(t, f)
			if err := a.run(context.Background(), request{Op: op, ID: 1}); err != nil {
				t.Fatal(err)
			}
			online, onlineLines := docText(t, *events)
			if online.Offline || online.SyncedAt == 0 {
				t.Fatalf("online: offline=%v syncedAt=%d", online.Offline, online.SyncedAt)
			}

			f.server.Close()
			b, events2 := newTestApp(t, f)
			b.cache, b.store, b.pack = a.cache, a.store, a.pack
			if err := b.run(context.Background(), request{Op: op, Req: 5, ID: 1}); err != nil {
				t.Fatalf("offline: %v", err)
			}
			offline, offlineLines := docText(t, *events2)
			if !offline.Offline || offline.Req != 5 || offline.SyncedAt != online.SyncedAt ||
				offline.Title != online.Title {
				t.Errorf("offline header: %+v", offline)
			}
			if fmt.Sprint(offlineLines) != fmt.Sprint(onlineLines) {
				t.Errorf("got %q, want %q", offlineLines, onlineLines)
			}
		})
	}
}

func TestCacheKeysStayInTheDirectory(t *testing.T) {
	if got := storiesKey("../../etc", 0); got != "stories-______etc-0" {
		t.Errorf("got %q", got)
	}
}
