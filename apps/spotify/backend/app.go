package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// request is a frontend message. Every request carries a number that the
// answer echoes.
type request struct {
	Op     string `json:"op"`
	Req    int    `json:"req"`
	ID     string `json:"id,omitempty"`
	Kind   string `json:"kind,omitempty"`
	Offset int    `json:"offset,omitempty"`
	URI    string `json:"uri,omitempty"`
	Ctx    string `json:"ctx,omitempty"`
	Act    string `json:"act,omitempty"`
	Val    string `json:"val,omitempty"`
	// Refresh asks Découvrir to compute again even when its list is fresh.
	Refresh bool `json:"refresh,omitempty"`
	// Shuffle turns shuffle on before playing a context.
	Shuffle bool `json:"shuffle,omitempty"`
}

type readyEvent struct {
	Ev string `json:"ev"`
}

type helloEvent struct {
	Ev     string `json:"ev"`
	Req    int    `json:"req"`
	Paired bool   `json:"paired"`
	User   string `json:"user,omitempty"`
}

// nowPlaying is the Lecture view. Times are whole seconds so that two
// polls of a paused track compare equal.
type nowPlaying struct {
	Playing    bool   `json:"playing"`
	Title      string `json:"title"`
	Artist     string `json:"artist"`
	ArtistID   string `json:"artistId,omitempty"`
	Album      string `json:"album"`
	AlbumID    string `json:"albumId,omitempty"`
	URI        string `json:"uri"`
	Cover      string `json:"cover,omitempty"`
	Progress   int    `json:"progress"`
	Duration   int    `json:"duration"`
	Shuffle    bool   `json:"shuffle"`
	Repeat     string `json:"repeat"`
	Device     string `json:"device"`
	DeviceType string `json:"deviceType"`
	// -1 when the device has no volume control.
	Volume int    `json:"volume"`
	Ctx    string `json:"ctx,omitempty"`
	// Name of the album, playlist or artist being played.
	CtxName string `json:"ctxName,omitempty"`
	// Cover at full size, for Now Playing.
	Img   string `json:"img,omitempty"`
	Liked bool   `json:"liked"`
}

type playerEvent struct {
	Ev  string      `json:"ev"`
	Req int         `json:"req"`
	P   *nowPlaying `json:"p"`
}

type rowsEvent struct {
	Ev   string `json:"ev"`
	Req  int    `json:"req"`
	Key  string `json:"key,omitempty"`
	Rows []row  `json:"rows"`
}

type device struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Type   string `json:"type"`
	Active bool   `json:"active"`
	Volume int    `json:"vol"`
}

type devicesEvent struct {
	Ev   string   `json:"ev"`
	Req  int      `json:"req"`
	List []device `json:"list"`
}

// listEvent is one page of a list: a library tab or a detail page.
type listEvent struct {
	Ev    string `json:"ev"`
	Req   int    `json:"req"`
	Key   string `json:"key"`
	Title string `json:"title,omitempty"`
	Sub   string `json:"sub,omitempty"`
	// What "Lire" plays on a detail page.
	Ctx    string `json:"ctx,omitempty"`
	URI    string `json:"uri,omitempty"`
	Rows   []row  `json:"rows"`
	Offset int    `json:"offset"`
	Total  int    `json:"total"`
	// Offset of the next page, or -1.
	Next int    `json:"next"`
	Note string `json:"note,omitempty"`
	// Full-size cover, a line such as "2013 · 13 titres, 61 min", and
	// whether the album or playlist is in the library.
	Img   string `json:"img,omitempty"`
	Meta  string `json:"meta,omitempty"`
	Liked bool   `json:"liked,omitempty"`
}

type discoverEvent struct {
	Ev      string `json:"ev"`
	Req     int    `json:"req"`
	Rows    []row  `json:"rows"`
	Done    int    `json:"done"`
	Total   int    `json:"total"`
	Running bool   `json:"running"`
	At      int64  `json:"at"`
	Error   string `json:"error,omitempty"`
}

type doneEvent struct {
	Ev      string `json:"ev"`
	Req     int    `json:"req"`
	Op      string `json:"op"`
	Message string `json:"message"`
}

type errorEvent struct {
	Ev      string `json:"ev"`
	Req     int    `json:"req"`
	Op      string `json:"op"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

const lockedNote = "Spotify ne donne les titres que des playlists que tu as créées ou où tu collabores. « Lire » fonctionne quand même."

type app struct {
	sp   *client
	disc *discoverer
	emit func(v any) error
	// Pause between a playback command and the state read that follows,
	// for Spotify to apply it.
	settle time.Duration

	mu    sync.Mutex
	reads map[string]context.CancelFunc
	me    *userObj
	// Commands go out one at a time, in order.
	writeMu sync.Mutex

	img *imager
	// Library state of URIs already asked, for hearts.
	liked map[string]bool
	// Followed artist IDs, read once.
	followed map[string]bool
	ctxNames map[string]string
}

func newApp(sp *client, disc *discoverer) *app {
	a := &app{sp: sp, disc: disc, emit: func(any) error { return nil }, settle: 400 * time.Millisecond, reads: map[string]context.CancelFunc{},
		liked: map[string]bool{}, ctxNames: map[string]string{}}
	disc.onUpdate = func(s discoverState) { a.send(discoverOf(0, s)) }
	return a
}

func encodeEvent(v any) ([]byte, error) { return json.Marshal(v) }

func (a *app) send(v any) {
	if err := a.emit(v); err != nil {
		log.Printf("send: %v", err)
	}
}

func (a *app) fail(r request, err error) {
	code, msg := errorCode(err)
	if code == "" {
		return
	}
	if code == "other" || code == "api" {
		log.Printf("%s: %v", r.Op, err)
	}
	a.send(errorEvent{Ev: "error", Req: r.Req, Op: r.Op, Code: code, Message: msg})
}

func (a *app) connected() { a.send(readyEvent{Ev: "ready"}) }

func (a *app) disconnected() {
	a.mu.Lock()
	for k, cancel := range a.reads {
		cancel()
		delete(a.reads, k)
	}
	a.mu.Unlock()
}

func (a *app) handle(body []byte) {
	var r request
	if err := json.Unmarshal(body, &r); err != nil {
		log.Printf("bad request: %v", err)
		return
	}
	switch r.Op {
	case "hello":
		go a.hello(r)
	case "player":
		a.read("player", r, 20*time.Second, func(ctx context.Context) error {
			p, err := a.player(ctx)
			if err == nil {
				a.send(playerEvent{Ev: "player", Req: r.Req, P: p})
			}
			return err
		})
	case "queue":
		a.read("queue", r, 20*time.Second, func(ctx context.Context) error {
			rows, err := a.queue(ctx)
			if err == nil {
				a.send(rowsEvent{Ev: "queue", Req: r.Req, Rows: rows})
			}
			return err
		})
	case "devices":
		a.read("devices", r, 20*time.Second, func(ctx context.Context) error {
			list, err := a.devices(ctx)
			if err == nil {
				a.send(devicesEvent{Ev: "devices", Req: r.Req, List: list})
			}
			return err
		})
	case "library", "album", "playlist", "artist":
		a.read("list", r, 90*time.Second, func(ctx context.Context) error { return a.list(ctx, r) })
	case "discover":
		if r.Refresh || a.disc.stale() {
			a.disc.start()
		}
		a.send(discoverOf(r.Req, a.disc.snapshot()))
	case "ctl", "play", "transfer":
		go a.write(r, true, func(ctx context.Context) error { return a.command(ctx, r) })
	case "enqueue":
		go a.write(r, false, func(ctx context.Context) error {
			return a.sp.call(ctx, http.MethodPost, "/me/player/queue", url.Values{"uri": {r.URI}}, nil, nil)
		})
	case "save":
		go a.write(r, false, func(ctx context.Context) error {
			return a.sp.call(ctx, http.MethodPut, "/me/library", url.Values{"uris": {r.URI}}, nil, nil)
		})
	default:
		if a.handle2(r, body) {
			return
		}
		a.send(errorEvent{Ev: "error", Req: r.Req, Op: r.Op, Code: "other", Message: "requête inconnue"})
	}
}

// read runs a read on a channel, cancelling the one in flight there: the
// frontend only wants the answer to its latest request.
func (a *app) read(channel string, r request, timeout time.Duration, fn func(context.Context) error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	a.mu.Lock()
	if prev := a.reads[channel]; prev != nil {
		prev()
	}
	a.reads[channel] = cancel
	a.mu.Unlock()
	go func() {
		defer cancel()
		if err := fn(ctx); err != nil && !errors.Is(ctx.Err(), context.Canceled) {
			a.fail(r, err)
		}
	}()
}

// write sends a command. Playback commands answer with the player state
// read just after; the others with a done event.
func (a *app) write(r request, playback bool, fn func(context.Context) error) {
	a.writeMu.Lock()
	defer a.writeMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := fn(ctx); err != nil {
		a.fail(r, err)
		return
	}
	if r.Op == "like" {
		return
	}
	if !playback {
		msg := "Ajouté à la file"
		if r.Op == "save" {
			msg = "Ajouté à ta bibliothèque"
			if strings.HasPrefix(r.URI, "spotify:artist:") {
				msg = "Artiste suivi"
			}
		}
		a.send(doneEvent{Ev: "done", Req: r.Req, Op: r.Op, Message: msg})
		return
	}
	// Spotify reports the new state a few hundred milliseconds to a few
	// seconds after the command: read it until it shows the change, and
	// send each reading so the mini-player follows as soon as it can.
	var before string
	for i, wait := range []time.Duration{a.settle, 2 * a.settle, 4 * a.settle, 6 * a.settle} {
		time.Sleep(wait)
		p, err := a.player(ctx)
		if err != nil {
			a.fail(r, err)
			return
		}
		a.send(playerEvent{Ev: "player", Req: r.Req, P: p})
		if i == 0 && p != nil {
			before = p.URI
		}
		if applied(r, p, before, i) {
			return
		}
	}
}

// applied tells whether a reading already shows the effect of r. Commands
// it cannot judge (volume, shuffle, pause...) count as applied at once.
func applied(r request, p *nowPlaying, before string, i int) bool {
	if p == nil {
		return false
	}
	switch {
	case r.Op == "play" && r.URI != "":
		return p.URI == r.URI
	case r.Op == "play" && r.Ctx != "":
		return p.Ctx == r.Ctx
	case r.Op == "ctl" && (r.Act == "next" || r.Act == "previous"):
		// The first reading may already be the new track; later ones
		// must differ from it.
		return i > 0 && p.URI != before
	}
	return true
}

func (a *app) hello(r request) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ev := helloEvent{Ev: "hello", Req: r.Req, Paired: true}
	me, err := a.user(ctx)
	switch {
	case errors.Is(err, errNotPaired):
		ev.Paired = false
	case err != nil:
		log.Printf("hello: %v", err)
	default:
		ev.User = me.DisplayName
		if ev.User == "" {
			ev.User = me.ID
		}
	}
	a.send(ev)
}

func (a *app) user(ctx context.Context) (*userObj, error) {
	a.mu.Lock()
	me := a.me
	a.mu.Unlock()
	if me != nil {
		return me, nil
	}
	var u userObj
	if err := a.sp.get(ctx, "/me", nil, &u); err != nil {
		return nil, err
	}
	a.mu.Lock()
	a.me = &u
	a.mu.Unlock()
	return &u, nil
}

func (a *app) player(ctx context.Context) (*nowPlaying, error) {
	var p playerObj
	if err := a.sp.get(ctx, "/me/player", url.Values{"additional_types": {"episode"}}, &p); err != nil {
		return nil, err
	}
	if p.Device == nil && p.Item == nil {
		return nil, nil
	}
	np := &nowPlaying{Playing: p.IsPlaying, Progress: p.Progress / 1000, Shuffle: p.Shuffle, Repeat: p.Repeat, Volume: -1}
	if np.Repeat == "" {
		np.Repeat = "off"
	}
	if d := p.Device; d != nil {
		np.Device, np.DeviceType = d.Name, d.Type
		if d.Volume != nil && d.SupportsVolume {
			np.Volume = *d.Volume
		}
	}
	if p.Context != nil {
		np.Ctx = p.Context.URI
	}
	if it := p.Item; it != nil {
		np.Title, np.URI, np.Duration = it.Name, it.URI, it.Duration/1000
		np.Artist = names(it.Artists)
		if len(it.Artists) > 0 {
			np.ArtistID = it.Artists[0].ID
		}
		if it.Album != nil {
			np.Album, np.AlbumID, np.Cover, np.Img = it.Album.Name, it.Album.ID, cover(it.Album.Images), largest(it.Album.Images)
		}
		if it.Show != nil {
			np.Artist = it.Show.Name
			np.Cover, np.Img = cover(it.Images), largest(it.Images)
		}
		if np.URI != "" {
			np.Liked = a.isLiked(ctx, np.URI)
		}
	}
	np.CtxName = a.contextName(ctx, np.Ctx, np)
	return np, nil
}

func (a *app) queue(ctx context.Context) ([]row, error) {
	var q struct {
		Queue []trackObj `json:"queue"`
	}
	if err := a.sp.get(ctx, "/me/player/queue", nil, &q); err != nil {
		return nil, err
	}
	rows := []row{}
	for _, t := range q.Queue {
		if len(rows) == 20 {
			break
		}
		rows = append(rows, trackRow(t, "", nil))
	}
	return rows, nil
}

func (a *app) devices(ctx context.Context) ([]device, error) {
	var res struct {
		Devices []deviceObj `json:"devices"`
	}
	if err := a.sp.get(ctx, "/me/player/devices", nil, &res); err != nil {
		return nil, err
	}
	list := []device{}
	for _, d := range res.Devices {
		if d.ID == "" || d.IsRestricted {
			continue
		}
		v := -1
		if d.Volume != nil && d.SupportsVolume {
			v = *d.Volume
		}
		list = append(list, device{ID: d.ID, Name: d.Name, Type: d.Type, Active: d.IsActive, Volume: v})
	}
	return list, nil
}

// command sends a playback command: ctl (transport, volume, modes), play
// (a track or a context) or transfer (to another device).
func (a *app) command(ctx context.Context, r request) error {
	put := func(path string, q url.Values, body any) error {
		return a.sp.call(ctx, http.MethodPut, path, q, body, nil)
	}
	switch r.Op {
	case "transfer":
		return put("/me/player", nil, map[string]any{"device_ids": []string{r.ID}, "play": true})
	case "play":
		body := map[string]any{}
		switch {
		case r.Ctx != "" && r.URI != "":
			body["context_uri"] = r.Ctx
			body["offset"] = map[string]string{"uri": r.URI}
		case r.Ctx != "":
			body["context_uri"] = r.Ctx
		case r.URI != "":
			body["uris"] = []string{r.URI}
		default:
			return errors.New("rien à lire")
		}
		if r.Shuffle {
			// Fails without an active device; play then picks one.
			if err := put("/me/player/shuffle", url.Values{"state": {"true"}}, nil); err != nil {
				log.Printf("shuffle before play: %v", err)
			}
		}
		return put("/me/player/play", nil, body)
	}
	switch r.Act {
	case "play":
		return put("/me/player/play", nil, nil)
	case "pause":
		return put("/me/player/pause", nil, nil)
	case "next":
		return a.sp.call(ctx, http.MethodPost, "/me/player/next", nil, nil, nil)
	case "previous":
		return a.sp.call(ctx, http.MethodPost, "/me/player/previous", nil, nil, nil)
	case "volume":
		v, err := strconv.Atoi(r.Val)
		if err != nil {
			return err
		}
		return put("/me/player/volume", url.Values{"volume_percent": {strconv.Itoa(min(100, max(0, v)))}}, nil)
	case "shuffle":
		return put("/me/player/shuffle", url.Values{"state": {strconv.FormatBool(r.Val == "true")}}, nil)
	case "repeat":
		switch r.Val {
		case "off", "context", "track":
		default:
			return fmt.Errorf("répétition inconnue %q", r.Val)
		}
		return put("/me/player/repeat", url.Values{"state": {r.Val}}, nil)
	}
	return fmt.Errorf("commande inconnue %q", r.Act)
}

func trackRow(t trackObj, ctx string, album *albumObj) row {
	r := row{Kind: "track", ID: t.ID, URI: t.URI, Title: t.Name, Sub: names(t.Artists), Aside: minutes(t.Duration), Ctx: ctx, N: t.Number, Explicit: t.Explicit}
	if len(t.Artists) > 0 {
		r.ArtistID, r.Artist = t.Artists[0].ID, t.Artists[0].Name
	}
	if album == nil {
		album = t.Album
	}
	if album != nil {
		r.AlbumID, r.Album, r.Img = album.ID, album.Name, cover(album.Images)
	}
	if t.Show != nil {
		r.Sub = t.Show.Name
		r.Img = cover(t.Images)
	}
	return r
}

func albumRow(al albumObj) row {
	year := al.ReleaseDate
	if len(year) > 4 {
		year = year[:4]
	}
	r := row{Kind: "album", ID: al.ID, URI: al.URI, Title: al.Name, Sub: names(al.Artists), Aside: year, Album: al.Name, Img: cover(al.Images)}
	if len(al.Artists) > 0 {
		r.ArtistID, r.Artist = al.Artists[0].ID, al.Artists[0].Name
	}
	return r
}

const pageSize = 50

func (a *app) list(ctx context.Context, r request) error {
	ev := listEvent{Ev: "list", Req: r.Req, Offset: r.Offset, Next: -1, Rows: []row{}}
	q := url.Values{"limit": {strconv.Itoa(pageSize)}, "offset": {strconv.Itoa(r.Offset)}}
	next := func(total, got int) int {
		if r.Offset+got < total && got > 0 {
			return r.Offset + got
		}
		return -1
	}
	switch r.Op {
	case "library":
		ev.Key = "lib:" + r.Kind
		switch r.Kind {
		case "playlists":
			me, _ := a.user(ctx)
			var p page[playlistObj]
			if err := a.sp.get(ctx, "/me/playlists", q, &p); err != nil {
				return err
			}
			for _, pl := range p.Items {
				locked := me != nil && pl.Owner.ID != me.ID && !pl.Collaborative
				ev.Rows = append(ev.Rows, row{Kind: "playlist", ID: pl.ID, URI: pl.URI, Title: pl.Name, Sub: pl.Owner.DisplayName, Aside: strconv.Itoa(pl.total()) + " titres", Locked: locked, Img: cover(pl.Images)})
			}
			ev.Total, ev.Next = p.Total, next(p.Total, len(p.Items))
		case "albums":
			var p page[struct {
				Album albumObj `json:"album"`
			}]
			if err := a.sp.get(ctx, "/me/albums", q, &p); err != nil {
				return err
			}
			for _, it := range p.Items {
				ev.Rows = append(ev.Rows, albumRow(it.Album))
			}
			ev.Total, ev.Next = p.Total, next(p.Total, len(p.Items))
		case "tracks":
			me, err := a.user(ctx)
			if err != nil {
				return err
			}
			var p page[struct {
				Track trackObj `json:"track"`
			}]
			if err := a.sp.get(ctx, "/me/tracks", q, &p); err != nil {
				return err
			}
			ctxURI := "spotify:user:" + me.ID + ":collection"
			for _, it := range p.Items {
				ev.Rows = append(ev.Rows, trackRow(it.Track, ctxURI, nil))
			}
			ev.Total, ev.Next = p.Total, next(p.Total, len(p.Items))
		case "artists":
			arts, err := a.following(ctx, 200)
			if err != nil {
				return err
			}
			for _, ar := range arts {
				ev.Rows = append(ev.Rows, artistRow(ar))
			}
			ev.Total = len(arts)
		default:
			return fmt.Errorf("bibliothèque inconnue %q", r.Kind)
		}
	case "album":
		ev.Key = "album:" + r.ID
		var al albumObj
		if err := a.sp.get(ctx, "/albums/"+url.PathEscape(r.ID), nil, &al); err != nil {
			return err
		}
		var p page[trackObj]
		if err := a.sp.get(ctx, "/albums/"+url.PathEscape(r.ID)+"/tracks", q, &p); err != nil {
			return err
		}
		ev.Title, ev.Sub, ev.Ctx, ev.URI = al.Name, names(al.Artists), al.URI, al.URI
		year := albumRow(al).Aside
		if year != "" {
			ev.Sub += " · " + year
		}
		total := 0
		for _, t := range p.Items {
			ev.Rows = append(ev.Rows, trackRow(t, al.URI, &al))
			total += t.Duration
		}
		ev.Total, ev.Next = p.Total, next(p.Total, len(p.Items))
		if r.Offset == 0 {
			ev.Img = largest(al.Images)
			ev.Meta = joinNonEmpty(" · ", albumKind(al.AlbumType), year, count(p.Total, "titre")+durationIf(total, ev.Next < 0))
			ev.Liked = a.isLiked(ctx, al.URI)
		}
	case "playlist":
		ev.Key = "playlist:" + r.ID
		ev.Ctx = "spotify:playlist:" + r.ID
		ev.URI = ev.Ctx
		// Metadata is readable for any playlist, unlike its items.
		var meta playlistObj
		if r.Offset == 0 {
			if err := a.sp.get(ctx, "/playlists/"+url.PathEscape(r.ID), url.Values{"fields": {"name,uri,images,owner(display_name)"}}, &meta); err != nil {
				if ctx.Err() != nil {
					return err
				}
				log.Printf("playlist %s: %v", r.ID, err)
			}
			ev.Title, ev.Sub = meta.Name, meta.Owner.DisplayName
			ev.Img = largest(meta.Images)
			ev.Liked = a.isLiked(ctx, ev.URI)
		}
		var p page[struct {
			Item  *trackObj `json:"item"`
			Track *trackObj `json:"track"`
		}]
		err := a.sp.get(ctx, "/playlists/"+url.PathEscape(r.ID)+"/items", q, &p)
		var ae *apiError
		if errors.As(err, &ae) && ae.Status == http.StatusForbidden {
			ev.Note = lockedNote
			a.send(ev)
			return nil
		}
		if err != nil {
			return err
		}
		for i, it := range p.Items {
			t := it.Item
			if t == nil {
				t = it.Track
			}
			if t == nil || t.IsLocal || t.URI == "" {
				continue
			}
			tr := trackRow(*t, ev.Ctx, nil)
			tr.N = r.Offset + i + 1
			ev.Rows = append(ev.Rows, tr)
		}
		ev.Total, ev.Next = p.Total, next(p.Total, len(p.Items))
		if r.Offset == 0 {
			ev.Meta = count(p.Total, "titre")
		}
	case "artist":
		return a.artist(ctx, r, ev)
	}
	a.send(ev)
	return nil
}

// artist sends the artist's albums, then the similar artists, which take
// longer (MusicBrainz is limited to one request per second).
func (a *app) artist(ctx context.Context, r request, ev listEvent) error {
	ev.Key = "artist:" + r.ID
	var ar artistObj
	if err := a.sp.get(ctx, "/artists/"+url.PathEscape(r.ID), nil, &ar); err != nil {
		return err
	}
	ev.Title, ev.Ctx, ev.URI = ar.Name, ar.URI, ar.URI
	if len(ar.Genres) > 0 {
		ev.Sub = strings.Join(ar.Genres[:min(3, len(ar.Genres))], ", ")
	}
	// Artist albums come ten at a time since February 2026.
	var albums []row
	offset := r.Offset
	for range 5 {
		q := url.Values{"include_groups": {"album,single,compilation"}, "limit": {"10"}, "offset": {strconv.Itoa(offset)}, "market": {"from_token"}}
		var p page[albumObj]
		if err := a.sp.get(ctx, "/artists/"+url.PathEscape(r.ID)+"/albums", q, &p); err != nil {
			return err
		}
		for _, al := range p.Items {
			albums = append(albums, albumRow(al))
		}
		offset += len(p.Items)
		ev.Total = p.Total
		if p.Next == "" || len(p.Items) == 0 {
			break
		}
	}
	if offset < ev.Total {
		ev.Next = offset
	}
	if r.Offset == 0 {
		ev.Rows = append(ev.Rows, row{Kind: "head", Title: "Albums et singles (" + strconv.Itoa(ev.Total) + ")"})
	}
	ev.Rows = append(ev.Rows, albums...)
	a.send(ev)
	if r.Offset != 0 {
		return nil
	}
	// Its own channel: opening an album from the page must not cancel it.
	a.read("similar", r, 90*time.Second, func(ctx context.Context) error {
		sim, err := a.disc.similarTo(ctx, ar.ID, ar.Name)
		if err != nil && len(sim) == 0 {
			if ctx.Err() != nil {
				return nil
			}
			log.Printf("similar %q: %v", ar.Name, err)
		}
		rows := []row{{Kind: "head", Title: "Similaires"}}
		rows = append(rows, sim...)
		a.send(rowsEvent{Ev: "similar", Req: r.Req, Key: ev.Key, Rows: rows})
		return nil
	})
	return nil
}

func discoverOf(req int, s discoverState) discoverEvent {
	ev := discoverEvent{Ev: "discover", Req: req, Rows: s.Rows, Done: s.Done, Total: s.Total, Running: s.Running, Error: s.Error}
	if ev.Rows == nil {
		ev.Rows = []row{}
	}
	if !s.At.IsZero() {
		ev.At = s.At.Unix()
	}
	return ev
}
