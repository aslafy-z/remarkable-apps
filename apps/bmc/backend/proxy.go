package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
)

// The frontend asks for Redfish paths as the BMC serves them. Two query
// parameters belong to the companion and are not sent to the BMC:
//
//	rm_expand=1        a collection comes back with its members' full bodies
//	                   in "Members" instead of links
//	rm_follow=A,B      in each returned object (or member), the arrays of
//	                   links named A and B are replaced by the linked bodies
//
// Supermicro BMCs answer one request at a time slowly and many do not
// support $expand, so the companion fetches the members a few at a time.

const maxBody = 4 << 20

type fetcher struct {
	ctx   context.Context
	cl    *http.Client
	creds credentials
}

func (f fetcher) get(path string) (map[string]any, int, error) {
	req, err := http.NewRequestWithContext(f.ctx, http.MethodGet, f.creds.BMC+path, nil)
	if err != nil {
		return nil, 0, err
	}
	authorize(req, f.creds)
	resp, err := f.cl.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, 0, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, fmt.Errorf("%s: %s", path, redfishError(resp.Status, body))
	}
	var obj map[string]any
	if err := json.Unmarshal(body, &obj); err != nil {
		return nil, resp.StatusCode, fmt.Errorf("%s: not JSON", path)
	}
	return obj, resp.StatusCode, nil
}

func authorize(req *http.Request, c credentials) {
	req.SetBasicAuth(c.User, c.Password)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "bmc-remarkable")
}

// redfishError extracts the message of a Redfish error body.
func redfishError(status string, body []byte) string {
	var e struct {
		Error struct {
			Message  string `json:"message"`
			Extended []struct {
				Message    string `json:"Message"`
				Resolution string `json:"Resolution"`
			} `json:"@Message.ExtendedInfo"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &e) == nil {
		if len(e.Error.Extended) > 0 && e.Error.Extended[0].Message != "" {
			m := e.Error.Extended[0].Message
			if r := e.Error.Extended[0].Resolution; r != "" && r != "None" && r != "None." {
				m += " " + r
			}
			return m
		}
		if e.Error.Message != "" {
			return e.Error.Message
		}
	}
	return "the BMC answered " + status
}

func linkOf(v any) string {
	if m, ok := v.(map[string]any); ok {
		if id, ok := m["@odata.id"].(string); ok {
			return id
		}
	}
	return ""
}

// many fetches the paths four at a time. A member that fails keeps its link
// and gets an "rm_error".
func (f fetcher) many(links []any) []any {
	out := make([]any, len(links))
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i, l := range links {
		path := linkOf(l)
		if path == "" {
			out[i] = l
			continue
		}
		wg.Add(1)
		go func(i int, path string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			obj, _, err := f.get(path)
			if err != nil {
				obj = map[string]any{"@odata.id": path, "rm_error": err.Error()}
			}
			out[i] = obj
		}(i, path)
	}
	wg.Wait()
	return out
}

func (f fetcher) follow(obj map[string]any, fields []string) {
	for _, name := range fields {
		if arr, ok := obj[name].([]any); ok {
			obj[name] = f.many(arr)
		} else if one := linkOf(obj[name]); one != "" {
			if len(obj[name].(map[string]any)) == 1 {
				if got, _, err := f.get(one); err == nil {
					obj[name] = got
				}
			}
		}
	}
}

func (s *server) handleProxy(w http.ResponseWriter, r *http.Request) {
	c, ok := s.loadCredentials()
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"code": "not_paired", "message": "This tablet is not paired with a BMC."})
		return
	}
	q := r.URL.Query()
	expand := q.Get("rm_expand") == "1"
	var follow []string
	if v := q.Get("rm_follow"); v != "" {
		follow = strings.Split(v, ",")
	}
	q.Del("rm_expand")
	q.Del("rm_follow")
	path := r.URL.Path
	if len(q) > 0 {
		path += "?" + q.Encode()
	}
	cl := s.client(c)
	f := fetcher{ctx: r.Context(), cl: cl, creds: c}

	if r.Method == http.MethodGet {
		obj, status, err := f.get(path)
		if err != nil {
			if status == 0 {
				if s.serveCached(w, r.URL.RequestURI(), c.BMC) {
					return
				}
				writeJSON(w, http.StatusBadGateway, map[string]string{"code": "unreachable", "message": unreachableMessage(c.BMC, err)})
				return
			}
			writeJSON(w, status, map[string]string{"code": "bmc", "message": err.Error()})
			return
		}
		if expand {
			if members, ok := obj["Members"].([]any); ok {
				obj["Members"] = f.many(members)
			}
		}
		if len(follow) > 0 {
			if members, ok := obj["Members"].([]any); ok {
				for _, m := range members {
					if mm, ok := m.(map[string]any); ok {
						f.follow(mm, follow)
					}
				}
			}
			f.follow(obj, follow)
		}
		body, _ := json.Marshal(obj)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
		s.storeCached(r.URL.RequestURI(), c.BMC, body)
		return
	}

	payload, err := io.ReadAll(io.LimitReader(r.Body, 64<<10))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"message": err.Error()})
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), r.Method, c.BMC+path, bytes.NewReader(payload))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"message": err.Error()})
		return
	}
	authorize(req, c)
	req.Header.Set("Content-Type", "application/json")
	// Supermicro refuses a PATCH without the resource's current ETag
	// (428 Precondition Required).
	if r.Method == http.MethodPatch {
		if etag := s.etag(f, path); etag != "" {
			req.Header.Set("If-Match", etag)
		}
	}
	resp, err := cl.Do(req)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"code": "unreachable", "message": unreachableMessage(c.BMC, err)})
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if resp.StatusCode >= 300 {
		writeJSON(w, resp.StatusCode, map[string]string{"code": "bmc", "message": redfishError(resp.Status, body)})
		return
	}
	// The state changed: the cached reads are stale.
	s.clearCache()
	if len(body) == 0 || !json.Valid(body) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "task": resp.Header.Get("Location")})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(body)
}

// etag reads the resource's ETag, from the header or the body.
func (s *server) etag(f fetcher, path string) string {
	req, err := http.NewRequestWithContext(f.ctx, http.MethodGet, f.creds.BMC+path, nil)
	if err != nil {
		return ""
	}
	authorize(req, f.creds)
	resp, err := f.cl.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if e := resp.Header.Get("ETag"); e != "" {
		return e
	}
	var obj struct {
		ETag string `json:"@odata.etag"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&obj)
	return obj.ETag
}
