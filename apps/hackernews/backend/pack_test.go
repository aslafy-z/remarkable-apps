package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// runPackSync starts a pack and waits for it to stop. It returns the last
// pack event.
func runPackSync(t *testing.T, a *app, _ *[]any, manual bool) packEvent {
	t.Helper()
	final := make(chan packEvent, 1)
	a.pack.mu.Lock()
	emit := a.emit
	a.emit = func(v any) error {
		err := emit(v)
		if pe, ok := v.(packEvent); ok && pe.State != "running" {
			select {
			case final <- pe:
			default:
			}
		}
		return err
	}
	a.pack.mu.Unlock()
	defer func() {
		a.pack.mu.Lock()
		a.emit = emit
		a.pack.mu.Unlock()
	}()
	a.startPack(manual)
	select {
	case ev := <-final:
		return ev
	case <-time.After(20 * time.Second):
		t.Fatal("pack still running")
	}
	return packEvent{}
}

func packedApp(t *testing.T) (*app, *[]any, *fakeHN) {
	t.Helper()
	f := newFakeHN(t)
	a, events := newTestApp(t, f)
	a.imgW, a.imgH = 600, 900
	return a, events, f
}

func TestPackStoresStoriesCommentsAndImages(t *testing.T) {
	a, events, _ := packedApp(t)
	ev := runPackSync(t, a, events, true)

	// top is [1 2 3] with 3 dead, best is [4 5 3]: four stories.
	if ev.State != "done" || ev.Done != 4 || ev.Total != 4 || ev.NoArticle != 1 || ev.Bytes == 0 {
		t.Fatalf("final event: %+v", ev)
	}
	for _, id := range []int{1, 2, 4} {
		if got := a.store.availability(id); got != "full" {
			t.Errorf("story %d: availability %q, want full", id, got)
		}
	}
	// The PDF cannot be read: its comments are kept anyway.
	if got := a.store.availability(5); got != "comments" {
		t.Errorf("story 5: availability %q, want comments", got)
	}
	var comments storedDoc
	if !a.store.load(5, commentsFile, &comments) || !strings.Contains(blocksText(comments.Blocks), "Comment on a PDF") {
		t.Errorf("comments of the PDF story: %+v", comments)
	}

	var article storedDoc
	if !a.store.load(4, articleFile, &article) || !article.Complete || len(article.Images) != 1 {
		t.Fatalf("article 4: complete=%v images=%v", article.Complete, article.Images)
	}
	for n, name := range article.Images {
		if _, err := os.Stat(filepath.Join(a.store.storyDir(4), name)); err != nil {
			t.Errorf("image %d: %v", n, err)
		}
	}
	if images, _ := filepath.Glob(filepath.Join(a.store.storyDir(4), "*.jpg")); len(images) != 1 {
		t.Errorf("image files: %v", images)
	}

	var state packState
	if !a.cache.load(packStateKey, &state) || !state.Finished || state.FinishedAt == 0 ||
		len(state.Feeds["top"]) != 2 || len(state.Feeds["best"]) != 2 {
		t.Errorf("saved state: %+v", state)
	}
}

func TestPackSkipsFreshStories(t *testing.T) {
	a, events, f := packedApp(t)
	runPackSync(t, a, events, true)
	pages, comments := f.hitCount("/illustrated"), f.hitCount("/fb/item/14.json")
	if pages != 1 {
		t.Fatalf("page fetched %d times by the first pack", pages)
	}

	ev := runPackSync(t, a, events, true)
	if ev.State != "done" || ev.Done != 4 {
		t.Fatalf("second pack: %+v", ev)
	}
	if got := f.hitCount("/illustrated"); got != pages {
		t.Errorf("a fresh article was fetched again (%d times)", got)
	}
	if got := f.hitCount("/fb/item/14.json"); got != comments {
		t.Errorf("fresh comments were fetched again (%d times)", got)
	}

	// Older than freshFor: fetched again.
	var article storedDoc
	a.store.load(4, articleFile, &article)
	article.SyncedAt -= int64(freshFor/time.Second) + 1
	a.store.save(4, articleFile, article)
	runPackSync(t, a, events, true)
	if got := f.hitCount("/illustrated"); got != pages+1 {
		t.Errorf("a stale article was fetched %d times, want %d", got, pages+1)
	}
}

func TestPackPausesWithoutNetworkAndResumes(t *testing.T) {
	a, events, f := packedApp(t)
	// Lists answer, items do not: the network went away after the start.
	f.setItemsFail(true)
	ev := runPackSync(t, a, events, true)
	if ev.State != "paused" || ev.Error == "" {
		t.Fatalf("got %+v, want paused with an error", ev)
	}

	// Resumed by the next list fetched online, once the delay is over.
	f.setItemsFail(false)
	a.pack.mu.Lock()
	a.pack.state.PausedAt -= int64(packResumeDelay / time.Second)
	a.pack.mu.Unlock()
	a.networkUp()
	ev = runPackSync(t, a, events, false)
	if ev.State != "done" || ev.Done != 4 {
		t.Fatalf("after resume: %+v", ev)
	}
}

func TestPackResumesAfterRestartWithTheSameStories(t *testing.T) {
	a, events, f := packedApp(t)
	runPackSync(t, a, events, true)
	// Interrupted by a UI restart: the state says unfinished, and one
	// story is missing its comments.
	var state packState
	a.cache.load(packStateKey, &state)
	state.Finished = false
	a.cache.save(packStateKey, state)
	os.Remove(filepath.Join(a.store.storyDir(5), commentsFile))
	lists, comments := f.hitCount("/fb/topstories.json"), f.hitCount("/fb/item/14.json")

	// A new process: the pack's state comes from pack.json only.
	b, events2 := newTestApp(t, f)
	b.cache, b.store, b.pack = a.cache, a.store, newPacker(a.cache)
	b.imgW, b.imgH = 600, 900
	ev := runPackSync(t, b, events2, true)
	if ev.State != "done" || ev.Total != 4 {
		t.Fatalf("resumed pack: %+v", ev)
	}
	if got := f.hitCount("/fb/topstories.json"); got != lists {
		t.Errorf("the feed was listed again on resume (%d, was %d)", got, lists)
	}
	if got := f.hitCount("/fb/item/14.json"); got != comments+1 {
		t.Errorf("missing comments fetched %d times, want 1", got-comments)
	}
	if b.store.availability(5) != "comments" {
		t.Errorf("story 5 after resume: %q", b.store.availability(5))
	}
}

func TestPackCancelledStaysCancelled(t *testing.T) {
	a, events, _ := packedApp(t)
	a.startPack(true)
	a.cancelPack()
	ev := runPackSync(t, a, events, false)
	// The cancel may land after the end on a fast machine.
	if ev.State != "cancelled" && ev.State != "done" {
		t.Fatalf("got %+v", ev)
	}
	if ev.State == "cancelled" {
		a.mu.Lock()
		a.autoArmed = true
		a.mu.Unlock()
		a.networkUp()
		a.pack.mu.Lock()
		running := a.pack.running
		a.pack.mu.Unlock()
		if running {
			t.Error("a cancelled pack started again on its own")
		}
	}
}

func TestAutoPackOncePerOpenWhenStale(t *testing.T) {
	a, events, _ := packedApp(t)
	isRunning := func() bool {
		a.pack.mu.Lock()
		defer a.pack.mu.Unlock()
		return a.pack.running
	}

	// Never packed: nothing starts on its own.
	a.frontendAppeared()
	a.networkUp()
	if isRunning() {
		t.Fatal("a first pack started without the user")
	}

	runPackSync(t, a, events, true)
	a.pack.mu.Lock()
	a.pack.state.FinishedAt -= int64(freshFor/time.Second) + 1
	a.pack.mu.Unlock()

	// Stale, but the app was not opened again since the last check.
	a.networkUp()
	if isRunning() {
		t.Fatal("started on a page turn")
	}
	a.frontendAppeared()
	ev := runPackSync(t, a, events, false)
	_ = ev
	a.networkUp()
	ev = runPackSync(t, a, events, false)
	if ev.State != "done" {
		t.Fatalf("auto pack: %+v", ev)
	}
	var state packState
	a.cache.load(packStateKey, &state)
	if time.Since(time.Unix(state.FinishedAt, 0)) > time.Minute {
		t.Errorf("the stale pack was not refreshed: finished at %v", time.Unix(state.FinishedAt, 0))
	}
}

func TestOfflineLookupAfterPack(t *testing.T) {
	a, events, f := packedApp(t)
	runPackSync(t, a, events, true)
	f.server.Close()

	b, out := newTestApp(t, f)
	b.cache, b.store, b.pack = a.cache, a.store, a.pack
	ctx := context.Background()

	// The packed feed is listed from the store, every row readable.
	if err := b.run(ctx, request{Op: "stories", Req: 1, Feed: "best", Count: 10}); err != nil {
		t.Fatal(err)
	}
	list := (*out)[0].(storiesEvent)
	if !list.Offline || len(list.Items) != 2 || list.Items[0].ID != 4 || list.Items[0].Off != "full" ||
		list.Items[1].Off != "comments" || list.Items[1].Rank != 2 {
		t.Fatalf("offline list: %+v", list)
	}

	// An article with its image, from the store.
	*out = nil
	if err := b.run(ctx, request{Op: "article", Req: 2, ID: 4, ImgW: 600, ImgH: 900}); err != nil {
		t.Fatal(err)
	}
	var doc docEvent
	var image imageEvent
	for _, ev := range *out {
		switch ev := ev.(type) {
		case docEvent:
			if ev.Seq == 0 {
				doc = ev
			}
		case imageEvent:
			image = ev
		}
	}
	if !doc.Offline || !strings.Contains(blocksText(doc.Blocks), "This sentence is part") {
		t.Errorf("offline article: %+v", doc)
	}
	if image.Failed || image.Req != 2 || !strings.HasPrefix(image.Path, a.store.storyDir(4)) {
		t.Errorf("offline image: %+v", image)
	}

	// The PDF story: its comments, and a page saying why there is no article.
	*out = nil
	if err := b.run(ctx, request{Op: "comments", Req: 3, ID: 5}); err != nil {
		t.Fatal(err)
	}
	if text := blocksText((*out)[0].(docEvent).Blocks); !strings.Contains(text, "Comment on a PDF") {
		t.Errorf("offline comments: %s", text)
	}
	*out = nil
	if err := b.run(ctx, request{Op: "article", Req: 4, ID: 5}); err != nil {
		t.Fatal(err)
	}
	if text := blocksText((*out)[0].(docEvent).Blocks); !strings.Contains(text, "pas pu être lu") {
		t.Errorf("offline failed article: %s", text)
	}

	// The "cached" feed lists every stored story.
	*out = nil
	if err := b.run(ctx, request{Op: "stories", Req: 5, Feed: storedFeedName, Count: 10}); err != nil {
		t.Fatal(err)
	}
	if got := (*out)[0].(storiesEvent); len(got.Items) != 4 {
		t.Errorf("cached feed: %+v", got)
	}
}

func TestOfflineRequestsUseTheStoreFirst(t *testing.T) {
	a, events, f := packedApp(t)
	runPackSync(t, a, events, true)
	before := f.hitCount("/fb/item/1.json")
	*events = nil
	if err := a.run(context.Background(), request{Op: "comments", Req: 9, ID: 1, Offline: true}); err != nil {
		t.Fatal(err)
	}
	if got := f.hitCount("/fb/item/1.json"); got != before {
		t.Errorf("the network was asked first")
	}
	if doc := (*events)[0].(docEvent); !doc.Offline {
		t.Errorf("not served from the store: %+v", doc)
	}
}

func TestFailedPageNeverReplacesAStoredArticle(t *testing.T) {
	a, _, _ := packedApp(t)
	story := &item{ID: 7, Title: "T", URL: "https://example.test/"}
	good := storedDoc{Title: "good", Complete: true, SyncedAt: time.Now().Unix()}
	a.store.save(7, articleFile, good)
	a.storeFailedArticle(story, "HTTP 403")
	if a.store.has(7, failedFile) {
		t.Error("a failed page was recorded over a readable article")
	}
	var kept storedDoc
	if !a.store.load(7, articleFile, &kept) || kept.Title != "good" {
		t.Errorf("article replaced: %+v", kept)
	}
}

func TestSideRequestsDoNotCancelTheOpenDocument(t *testing.T) {
	a, _, _ := packedApp(t)
	var mu sync.Mutex
	cancelled := false
	a.cancel = func() {
		mu.Lock()
		cancelled = true
		mu.Unlock()
	}
	for _, body := range []string{`{"op":"packStatus"}`, `{"op":"pin","id":1,"on":false}`, `{"op":"packCancel"}`} {
		a.handle([]byte(body))
	}
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if cancelled {
		t.Error("a side request cancelled the request in flight")
	}
}

func TestStorePruneKeepsPinnedProtectedAndNewest(t *testing.T) {
	s := newStoryStore(t.TempDir())
	s.maxStories, s.maxBytes = 3, 1000
	write := func(id, size int, age time.Duration) {
		dir := s.storyDir(id)
		os.MkdirAll(dir, 0o700)
		os.WriteFile(filepath.Join(dir, commentsFile), make([]byte, size), 0o600)
		at := time.Now().Add(-age)
		os.Chtimes(dir, at, at)
	}
	write(1, 100, 6*time.Hour) // oldest, pinned
	write(2, 100, 5*time.Hour) // protected (open)
	write(3, 100, 4*time.Hour)
	write(4, 100, 3*time.Hour)
	write(5, 100, 2*time.Hour)
	write(6, 100, time.Hour) // newest
	if err := s.setPinned(1, true); err != nil {
		t.Fatal(err)
	}
	s.prune(map[int]bool{2: true})
	for id, want := range map[int]bool{1: true, 2: true, 3: false, 4: false, 5: false, 6: true} {
		if _, err := os.Stat(s.storyDir(id)); (err == nil) != want {
			t.Errorf("story %d kept=%v, want %v", id, err == nil, want)
		}
	}

	// Bytes: pinned stories count but stay.
	s = newStoryStore(t.TempDir())
	s.maxStories, s.maxBytes = 100, 250
	write(1, 200, 3*time.Hour)
	write(2, 100, 2*time.Hour)
	write(3, 100, time.Hour)
	s.setPinned(1, true)
	s.prune(nil)
	for id, want := range map[int]bool{1: true, 2: false, 3: true} {
		if _, err := os.Stat(s.storyDir(id)); (err == nil) != want {
			t.Errorf("bytes: story %d kept=%v, want %v", id, err == nil, want)
		}
	}
}

func TestPinsAreCappedAtHalfTheStore(t *testing.T) {
	s := newStoryStore(t.TempDir())
	s.maxBytes = 1000
	os.MkdirAll(s.storyDir(1), 0o700)
	os.WriteFile(filepath.Join(s.storyDir(1), commentsFile), make([]byte, 600), 0o600)
	if err := s.setPinned(1, true); err != nil {
		t.Fatal(err)
	}
	if err := s.setPinned(2, true); err == nil {
		t.Error("pinned past half of the store")
	}
	if err := s.setPinned(1, false); err != nil || s.pinned(1) {
		t.Errorf("unpin: %v", err)
	}
	// Pins survive a restart.
	if err := s.setPinned(3, true); err != nil {
		t.Fatal(err)
	}
	if !newStoryStore(filepath.Dir(s.dir)).pinned(3) {
		t.Error("pin lost on reload")
	}
}

func TestPinFetchesTheMissingDocuments(t *testing.T) {
	a, events, _ := packedApp(t)
	a.pin(1, true)
	if got := a.store.availability(1); got != "full" {
		t.Errorf("availability after pin: %q", got)
	}
	var last storyEvent
	for _, ev := range *events {
		if se, ok := ev.(storyEvent); ok {
			last = se
		}
	}
	if last.ID != 1 || !last.Pinned || last.Off != "full" {
		t.Errorf("story event: %+v", last)
	}
}

func blocksText(blocks []block) string {
	var b strings.Builder
	for _, bl := range blocks {
		b.WriteString(bl.Text)
		b.WriteByte('\n')
	}
	return b.String()
}

func TestIncompleteCopyNeverReplacesACompleteOne(t *testing.T) {
	a, _, _ := packedApp(t)
	a.storeDoc(8, commentsFile, storedDoc{Title: "whole", Complete: true, SyncedAt: time.Now().Unix()})
	a.storeDoc(8, commentsFile, storedDoc{Title: "partial", SyncedAt: time.Now().Unix()})
	var kept storedDoc
	if !a.store.load(8, commentsFile, &kept) || kept.Title != "whole" {
		t.Errorf("kept %+v", kept)
	}
	// With nothing stored, an incomplete copy is better than none.
	a.storeDoc(9, commentsFile, storedDoc{Title: "partial"})
	if !a.store.has(9, commentsFile) {
		t.Error("incomplete copy not stored")
	}
}

func TestPartialCommentTreeIsNotComplete(t *testing.T) {
	a, _, f := packedApp(t)
	story, err := a.hn.item(context.Background(), 5)
	if err != nil {
		t.Fatal(err)
	}
	// Algolia does not know story 5; its comment fails on Firebase.
	f.setItemsFail(true)
	d, err := a.commentsDoc(context.Background(), story)
	if err == nil && d.Complete {
		t.Errorf("a tree missing its comments is marked complete")
	}
}

func TestSideEventsWaitForAFrontend(t *testing.T) {
	a, events, _ := packedApp(t)
	a.frontendGone()
	a.emitSide(packEvent{Ev: "pack"})
	if len(*events) != 0 {
		t.Fatalf("sent with no frontend: %v", *events)
	}
	a.frontendAppeared()
	// ready, then the pack's state.
	if len(*events) != 2 {
		t.Fatalf("on open: %v", *events)
	}
	if _, ok := (*events)[1].(packEvent); !ok {
		t.Errorf("second event %T, want the pack state", (*events)[1])
	}
}

func TestPackDoesNotChangeTheCachedFeed(t *testing.T) {
	a, events, _ := packedApp(t)
	ids, err := a.hn.feedIDs(context.Background(), "top", false)
	if err != nil {
		t.Fatal(err)
	}
	before := append([]int(nil), ids...)
	runPackSync(t, a, events, true)
	ids, _ = a.hn.feedIDs(context.Background(), "top", false)
	if len(ids) != len(before) || ids[0] != before[0] || ids[2] != before[2] {
		t.Errorf("cached feed changed from %v to %v", before, ids)
	}
}

func TestNothingLargeIsWrittenBelowTheFreeSpaceFloor(t *testing.T) {
	a, events, _ := packedApp(t)
	// As if /home had less free space than the floor.
	a.store.minFree = 1 << 62

	ev := runPackSync(t, a, events, true)
	if ev.State != "paused" || !strings.Contains(ev.Error, "1,5 Go") {
		t.Errorf("pack: %+v", ev)
	}

	*events = nil
	a.pin(1, true)
	var pinEv storyEvent
	for _, e := range *events {
		if se, ok := e.(storyEvent); ok {
			pinEv = se
		}
	}
	if pinEv.Pinned || !strings.Contains(pinEv.Error, "Espace disque") || a.store.pinned(1) {
		t.Errorf("pin: %+v", pinEv)
	}

	// Reading still works; nothing is stored and images go to a
	// temporary directory.
	*events = nil
	if err := a.run(context.Background(), request{Op: "article", Req: 3, ID: 4, ImgW: 600, ImgH: 900}); err != nil {
		t.Fatal(err)
	}
	if a.store.has(4, articleFile) {
		t.Error("article stored below the floor")
	}
	for _, e := range *events {
		if img, ok := e.(imageEvent); ok {
			if img.Failed || strings.HasPrefix(img.Path, a.store.dir) {
				t.Errorf("image: %+v", img)
			}
			os.Remove(img.Path)
		}
	}
}

func TestStoreBoundIsTheAppShare(t *testing.T) {
	s := newStoryStore(t.TempDir())
	if s.maxBytes+maxCardBytes != 300<<20 || s.minFree != 1536<<20 {
		t.Errorf("bounds: %d bytes, %d free", s.maxBytes, s.minFree)
	}
}
