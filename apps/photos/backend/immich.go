package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// upstream talks to the Immich server. It follows no redirect, so the API
// key is only ever sent to the host the user paired with.
var upstream = &http.Client{
	Timeout: 60 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

// requiredPermissions are what a restricted API key needs. Every call of
// this client reads; nothing is ever written to Immich.
var requiredPermissions = []string{"asset.read", "asset.view", "album.read", "person.read"}

type immich struct {
	server string
	key    string
	// offline, when set and true, fails every call as unreachable.
	offline func() bool
}

func newImmich(c credentials) *immich { return &immich{server: c.Server, key: c.APIKey} }

type upstreamError struct {
	status  int
	code    string
	message string
}

func (e *upstreamError) Error() string { return e.message }

func (c *immich) do(ctx context.Context, method, path string, query url.Values, body any) (*http.Response, error) {
	target := c.server + "/api" + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.offline != nil && c.offline() {
		return nil, &url.Error{Op: method, URL: target, Err: errors.New("hors ligne simulé")}
	}
	req.Header.Set("x-api-key", c.key)
	req.Header.Set("User-Agent", "photos-remarkable")
	resp, err := upstream.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		defer resp.Body.Close()
		var msg struct {
			Message any `json:"message"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&msg)
		e := &upstreamError{status: resp.StatusCode, code: "upstream"}
		switch resp.StatusCode {
		case http.StatusUnauthorized:
			e.code, e.message = "refused", "Immich a refusé la clé de la tablette."
		case http.StatusForbidden:
			e.code, e.message = "forbidden", "Il manque une permission à la clé de la tablette."
		default:
			e.message = fmt.Sprintf("Immich a répondu %s", resp.Status)
			if s, ok := msg.Message.(string); ok && s != "" {
				e.message += ": " + s
			}
		}
		return nil, e
	}
	return resp, nil
}

func (c *immich) getJSON(ctx context.Context, path string, query url.Values, out any) error {
	return c.callJSON(ctx, http.MethodGet, path, query, nil, out)
}

func (c *immich) callJSON(ctx context.Context, method, path string, query url.Values, body, out any) error {
	resp, err := c.do(ctx, method, path, query, body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<20)).Decode(out); err != nil {
		return &upstreamError{status: http.StatusBadGateway, code: "bad_answer", message: "Réponse inattendue d'Immich (" + path + ") : " + err.Error()}
	}
	return nil
}

// fetch downloads binary content such as a thumbnail.
func (c *immich) fetch(ctx context.Context, path string, query url.Values) ([]byte, error) {
	resp, err := c.do(ctx, http.MethodGet, path, query, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(io.LimitReader(resp.Body, 128<<20))
}

// scope narrows the timeline to an album or a person.
func scope(r *http.Request) url.Values {
	q := url.Values{}
	if a := r.URL.Query().Get("album"); a != "" {
		q.Set("albumId", a)
	} else {
		// The main timeline and a person's photos leave out the archive,
		// like the Immich web client.
		q.Set("visibility", "timeline")
		if p := r.URL.Query().Get("person"); p != "" {
			q.Set("personId", p)
		}
	}
	return q
}

func (s *server) handleMonths(w http.ResponseWriter, r *http.Request) {
	var buckets []struct {
		TimeBucket string `json:"timeBucket"`
		Count      int    `json:"count"`
	}
	if err := s.client().getJSON(r.Context(), "/timeline/buckets", scope(r), &buckets); err != nil {
		writeError(w, err)
		return
	}
	months := make([]map[string]any, 0, len(buckets))
	total := 0
	for _, b := range buckets {
		months = append(months, map[string]any{"key": b.TimeBucket, "count": b.Count})
		total += b.Count
	}
	writeJSON(w, http.StatusOK, map[string]any{"months": months, "total": total})
}

func (s *server) handleBucket(w http.ResponseWriter, r *http.Request) {
	q := scope(r)
	q.Set("timeBucket", r.URL.Query().Get("b"))
	var b struct {
		ID            []string  `json:"id"`
		IsImage       []bool    `json:"isImage"`
		IsFavorite    []bool    `json:"isFavorite"`
		FileCreatedAt []string  `json:"fileCreatedAt"`
		Offset        []float64 `json:"localOffsetHours"`
		// Milliseconds, null for still images.
		Duration []*int64 `json:"duration"`
	}
	if err := s.client().getJSON(r.Context(), "/timeline/bucket", q, &b); err != nil {
		writeError(w, err)
		return
	}
	items := make([]map[string]any, 0, len(b.ID))
	for i, id := range b.ID {
		item := map[string]any{"id": id, "video": i < len(b.IsImage) && !b.IsImage[i]}
		if i < len(b.FileCreatedAt) {
			off := 0.0
			if i < len(b.Offset) {
				off = b.Offset[i]
			}
			item["date"] = localDate(b.FileCreatedAt[i], off)
		}
		if i < len(b.IsFavorite) && b.IsFavorite[i] {
			item["fav"] = true
		}
		if i < len(b.Duration) && b.Duration[i] != nil && *b.Duration[i] > 0 {
			item["length"] = clock(*b.Duration[i])
		}
		items = append(items, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// localDate turns a UTC timestamp and the offset of where it was taken into
// the local date and time, "2006-01-02 15:04".
func localDate(utc string, offsetHours float64) string {
	t, err := time.Parse(time.RFC3339Nano, utc)
	if err != nil {
		return ""
	}
	return t.Add(time.Duration(offsetHours * float64(time.Hour))).UTC().Format("2006-01-02 15:04")
}

func (s *server) handleAlbums(w http.ResponseWriter, r *http.Request) {
	type album struct {
		ID          string `json:"id"`
		Name        string `json:"albumName"`
		Thumb       string `json:"albumThumbnailAssetId"`
		Count       int    `json:"assetCount"`
		Shared      bool   `json:"shared"`
		Start       string `json:"startDate"`
		End         string `json:"endDate"`
		LastAsset   string `json:"lastModifiedAssetTimestamp"`
		UpdatedAt   string `json:"updatedAt"`
		Description string `json:"description"`
	}
	var all []album
	seen := map[string]bool{}
	// Owned albums, then those shared with the user.
	for _, q := range []url.Values{{}, {"shared": {"true"}}} {
		var page []album
		if err := s.client().getJSON(r.Context(), "/albums", q, &page); err != nil {
			writeError(w, err)
			return
		}
		for _, a := range page {
			if !seen[a.ID] {
				seen[a.ID] = true
				all = append(all, a)
			}
		}
	}
	sort.SliceStable(all, func(i, j int) bool {
		return newest(all[i].LastAsset, all[i].UpdatedAt) > newest(all[j].LastAsset, all[j].UpdatedAt)
	})
	out := make([]map[string]any, 0, len(all))
	for _, a := range all {
		out = append(out, map[string]any{
			"id": a.ID, "name": a.Name, "thumb": a.Thumb, "count": a.Count, "shared": a.Shared,
			"start": dateOnly(a.Start), "end": dateOnly(a.End), "description": a.Description,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"albums": out})
}

func newest(a, b string) string {
	if a > b {
		return a
	}
	return b
}

func dateOnly(ts string) string {
	if len(ts) >= 10 {
		return ts[:10]
	}
	return ts
}

func (s *server) handlePeople(w http.ResponseWriter, r *http.Request) {
	type person struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Hidden   bool   `json:"isHidden"`
		Favorite bool   `json:"isFavorite"`
	}
	var named, unnamed []map[string]any
	for page := 1; page <= 10; page++ {
		var resp struct {
			People      []person `json:"people"`
			HasNextPage bool     `json:"hasNextPage"`
		}
		q := url.Values{"page": {fmt.Sprint(page)}, "size": {"500"}, "withHidden": {"false"}}
		if err := s.client().getJSON(r.Context(), "/people", q, &resp); err != nil {
			writeError(w, err)
			return
		}
		for _, p := range resp.People {
			if p.Hidden {
				continue
			}
			item := map[string]any{"id": p.ID, "name": p.Name, "fav": p.Favorite}
			if strings.TrimSpace(p.Name) != "" {
				named = append(named, item)
			} else {
				unnamed = append(unnamed, item)
			}
		}
		if !resp.HasNextPage {
			break
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"people": append(named, unnamed...), "named": len(named)})
}

// searchSize is the number of results asked per page of smart search.
const searchSize = 108

func (s *server) handleSearch(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	page := 1
	fmt.Sscan(r.URL.Query().Get("page"), &page)
	if query == "" {
		writeJSON(w, http.StatusOK, map[string]any{"items": []any{}, "more": false})
		return
	}
	body := map[string]any{"query": query, "page": page, "size": searchSize, "withExif": false}
	var resp struct {
		Assets struct {
			Items []struct {
				ID            string `json:"id"`
				Type          string `json:"type"`
				LocalDateTime string `json:"localDateTime"`
				IsFavorite    bool   `json:"isFavorite"`
				Duration      *int64 `json:"duration"`
			} `json:"items"`
			NextPage *string `json:"nextPage"`
		} `json:"assets"`
	}
	if err := s.client().callJSON(r.Context(), http.MethodPost, "/search/smart", nil, body, &resp); err != nil {
		writeError(w, err)
		return
	}
	items := make([]map[string]any, 0, len(resp.Assets.Items))
	for _, a := range resp.Assets.Items {
		item := map[string]any{"id": a.ID, "video": a.Type == "VIDEO", "date": localDateTime(a.LocalDateTime)}
		if a.IsFavorite {
			item["fav"] = true
		}
		if a.Duration != nil && *a.Duration > 0 {
			item["length"] = clock(*a.Duration)
		}
		items = append(items, item)
	}
	more := resp.Assets.NextPage != nil && *resp.Assets.NextPage != ""
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "more": more})
}

// localDateTime formats Immich's localDateTime, which is the wall-clock
// time where the photo was taken written with a "Z".
func localDateTime(ts string) string {
	t, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil {
		return ""
	}
	return t.UTC().Format("2006-01-02 15:04")
}

func (s *server) handleInfo(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if !validID(id) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"message": "bad id"})
		return
	}
	var a struct {
		OriginalFileName string `json:"originalFileName"`
		OriginalMimeType string `json:"originalMimeType"`
		LocalDateTime    string `json:"localDateTime"`
		Type             string `json:"type"`
		Duration         *int64 `json:"duration"`
		IsFavorite       bool   `json:"isFavorite"`
		Width            int    `json:"width"`
		Height           int    `json:"height"`
		Owner            struct {
			Name string `json:"name"`
		} `json:"owner"`
		People []struct {
			Name string `json:"name"`
		} `json:"people"`
		Tags []struct {
			Value string `json:"value"`
		} `json:"tags"`
		Exif struct {
			Make         string   `json:"make"`
			Model        string   `json:"model"`
			Lens         string   `json:"lensModel"`
			FNumber      *float64 `json:"fNumber"`
			FocalLength  *float64 `json:"focalLength"`
			ISO          *float64 `json:"iso"`
			ExposureTime string   `json:"exposureTime"`
			Width        *int     `json:"exifImageWidth"`
			Height       *int     `json:"exifImageHeight"`
			FileSize     *int64   `json:"fileSizeInByte"`
			City         string   `json:"city"`
			State        string   `json:"state"`
			Country      string   `json:"country"`
			Description  string   `json:"description"`
			Rating       *int     `json:"rating"`
			TimeZone     string   `json:"timeZone"`
		} `json:"exifInfo"`
	}
	if err := s.client().getJSON(r.Context(), "/assets/"+id, nil, &a); err != nil {
		writeError(w, err)
		return
	}
	var rows [][2]string
	add := func(label, value string) {
		if strings.TrimSpace(value) != "" {
			rows = append(rows, [2]string{label, value})
		}
	}
	date := localDateTime(a.LocalDateTime)
	if a.Exif.TimeZone != "" {
		date += " (" + a.Exif.TimeZone + ")"
	}
	add("Prise", date)
	add("Fichier", a.OriginalFileName)
	w0, h0 := a.Width, a.Height
	if a.Exif.Width != nil && a.Exif.Height != nil {
		w0, h0 = *a.Exif.Width, *a.Exif.Height
	}
	size := ""
	if w0 > 0 && h0 > 0 {
		size = strings.Replace(fmt.Sprintf("%d x %d (%.1f Mpx)", w0, h0, float64(w0*h0)/1e6), ".", ",", 1)
	}
	if a.Exif.FileSize != nil {
		size = strings.TrimSpace(size + "  " + humanBytes(*a.Exif.FileSize))
	}
	add("Taille", size)
	if a.Type == "VIDEO" && a.Duration != nil {
		add("Vidéo", clock(*a.Duration))
	}
	camera := strings.TrimSpace(a.Exif.Make + " " + a.Exif.Model)
	if a.Exif.Make != "" && strings.HasPrefix(strings.ToLower(a.Exif.Model), strings.ToLower(a.Exif.Make)) {
		camera = a.Exif.Model
	}
	add("Appareil", camera)
	add("Objectif", a.Exif.Lens)
	var shot []string
	if a.Exif.FNumber != nil && *a.Exif.FNumber > 0 {
		shot = append(shot, fmt.Sprintf("f/%g", *a.Exif.FNumber))
	}
	if a.Exif.ExposureTime != "" {
		shot = append(shot, a.Exif.ExposureTime+" s")
	}
	if a.Exif.FocalLength != nil && *a.Exif.FocalLength > 0 {
		shot = append(shot, fmt.Sprintf("%g mm", *a.Exif.FocalLength))
	}
	if a.Exif.ISO != nil && *a.Exif.ISO > 0 {
		shot = append(shot, fmt.Sprintf("ISO %g", *a.Exif.ISO))
	}
	add("Exposition", strings.Join(shot, "  "))
	var place []string
	for _, p := range []string{a.Exif.City, a.Exif.State, a.Exif.Country} {
		if p != "" && (len(place) == 0 || place[len(place)-1] != p) {
			place = append(place, p)
		}
	}
	add("Lieu", strings.Join(place, ", "))
	var people []string
	for _, p := range a.People {
		if p.Name != "" {
			people = append(people, p.Name)
		}
	}
	add("Personnes", strings.Join(people, ", "))
	var tags []string
	for _, t := range a.Tags {
		tags = append(tags, t.Value)
	}
	add("Étiquettes", strings.Join(tags, ", "))
	if a.Exif.Rating != nil && *a.Exif.Rating > 0 {
		add("Note", fmt.Sprintf("%d / 5", *a.Exif.Rating))
	}
	add("Propriétaire", a.Owner.Name)
	add("Légende", a.Exif.Description)
	out := make([]map[string]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, map[string]string{"k": row[0], "v": row[1]})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id": id, "rows": out, "video": a.Type == "VIDEO", "fav": a.IsFavorite, "date": localDateTime(a.LocalDateTime),
	})
}

// clock formats a duration in milliseconds as m:ss or h:mm:ss.
func clock(ms int64) string {
	sec := ms / 1000
	if sec >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", sec/3600, sec/60%60, sec%60)
	}
	return fmt.Sprintf("%d:%02d", sec/60, sec%60)
}

func humanBytes(n int64) string {
	switch {
	case n >= 1<<30:
		return strings.Replace(fmt.Sprintf("%.1f Go", float64(n)/(1<<30)), ".", ",", 1)
	case n >= 1<<20:
		return strings.Replace(fmt.Sprintf("%.1f Mo", float64(n)/(1<<20)), ".", ",", 1)
	case n >= 1<<10:
		return fmt.Sprintf("%d ko", n>>10)
	}
	return fmt.Sprintf("%d o", n)
}

// validID accepts the UUIDs Immich uses, so that an id never changes the
// path of an upstream request or of a cache file.
func validID(id string) bool {
	if len(id) < 8 || len(id) > 64 {
		return false
	}
	for _, c := range id {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' || c == '-') {
			return false
		}
	}
	return true
}

func shortError(err error) string {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return urlErr.Err.Error()
	}
	return err.Error()
}

// verifyKey checks the key against the server and reads who it belongs to.
func verifyKey(server, key string) (credentials, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	c := &immich{server: server, key: key}
	var me struct {
		Name        string   `json:"name"`
		Permissions []string `json:"permissions"`
	}
	if err := c.getJSON(ctx, "/api-keys/me", nil, &me); err != nil {
		var ue *upstreamError
		switch {
		case errors.As(err, &ue) && ue.status == http.StatusUnauthorized:
			return credentials{}, errors.New("Immich refused this key")
		case errors.As(err, &ue) && ue.status == http.StatusNotFound:
			return credentials{}, errors.New("that address does not answer like an Immich server")
		case errors.As(err, &ue):
			return credentials{}, fmt.Errorf("Immich answered %d", ue.status)
		}
		return credentials{}, fmt.Errorf("the tablet cannot reach %s (%s)", server, shortError(err))
	}
	if missing := missingPermissions(me.Permissions); len(missing) > 0 {
		return credentials{}, fmt.Errorf("the key lacks these permissions: %s", strings.Join(missing, ", "))
	}
	creds := credentials{Server: server, APIKey: key, User: me.Name}
	var user struct {
		Name  string `json:"name"`
		Email string `json:"email"`
	}
	// user.read is optional: without it the key's own name is shown.
	if err := c.getJSON(ctx, "/users/me", nil, &user); err == nil && user.Name != "" {
		creds.User, creds.Email = user.Name, user.Email
	}
	return creds, nil
}

func missingPermissions(have []string) []string {
	set := map[string]bool{}
	for _, p := range have {
		set[p] = true
	}
	if set["all"] {
		return nil
	}
	var missing []string
	for _, p := range requiredPermissions {
		if !set[p] {
			missing = append(missing, p)
		}
	}
	return missing
}

func normalizeServer(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("the server address is missing")
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", errors.New("the server address must look like https://photos.example.com")
	}
	return u.Scheme + "://" + u.Host + strings.TrimSuffix(strings.TrimRight(u.Path, "/"), "/api"), nil
}
