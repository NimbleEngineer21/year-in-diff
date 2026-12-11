package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"
)

type object = map[string]any

func asObject(v any) object { o, _ := v.(map[string]any); return o }
func asString(v any) string { s, _ := v.(string); return s }
func asBool(v any) bool     { b, _ := v.(bool); return b }
func objects(v any) []object {
	raw, _ := v.([]any)
	list := make([]object, 0, len(raw))
	for _, n := range raw {
		if o := asObject(n); o != nil {
			list = append(list, o)
		}
	}
	return list
}
func field(o object, path ...string) any {
	var v any = o
	for _, key := range path {
		v = asObject(v)[key]
	}
	return v
}
func str(o object, path ...string) string { return asString(field(o, path...)) }

func stamp(s string) time.Time {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999-0700"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}
func iso(t time.Time) string                 { return t.UTC().Format(time.RFC3339) }
func instant(o object, key string) time.Time { return stamp(str(o, key)) }

type apiError struct {
	Host   string
	Status int
}

func (e *apiError) Error() string { return fmt.Sprintf("%s returned HTTP %d", e.Host, e.Status) }

type api struct {
	ctx     context.Context
	http    *http.Client
	headers map[string]string
}

func newAPI(ctx context.Context, headers map[string]string) *api {
	return &api{ctx: ctx, headers: headers, http: &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (a *api) call(endpoint string, params url.Values, body any, tries int) (object, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return nil, errors.New("provider endpoint must use HTTPS")
	}
	if params != nil {
		u.RawQuery = params.Encode()
	}
	method := http.MethodGet
	var data []byte
	if body != nil {
		method = http.MethodPost
		data, err = json.Marshal(body)
		if err != nil {
			return nil, err
		}
	}
	for attempt := 0; attempt < tries; attempt++ {
		req, err := http.NewRequestWithContext(a.ctx, method, u.String(), bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "year-in-diff")
		for k, v := range a.headers {
			req.Header.Set(k, v)
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := a.http.Do(req)
		if err == nil {
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				var response object
				decoder := json.NewDecoder(io.LimitReader(resp.Body, 32<<20))
				decoder.UseNumber()
				err = decoder.Decode(&response)
				resp.Body.Close()
				if err != nil {
					return nil, fmt.Errorf("%s returned unreadable JSON", u.Hostname())
				}
				return response, nil
			}
			resp.Body.Close()
			failure := &apiError{u.Hostname(), resp.StatusCode}
			if attempt+1 == tries || resp.StatusCode != 429 && resp.StatusCode < 500 {
				return nil, failure
			}
		} else if attempt+1 == tries || a.ctx.Err() != nil {
			if a.ctx.Err() != nil {
				return nil, a.ctx.Err()
			}
			return nil, fmt.Errorf("could not read a response from %s", u.Hostname())
		}
		select {
		case <-a.ctx.Done():
			return nil, a.ctx.Err()
		case <-time.After(time.Duration(attempt+1) * 500 * time.Millisecond):
		}
	}
	return nil, errors.New("provider request failed")
}

func (a *api) graphql(endpoint, query string, vars object, tries int) (object, error) {
	if vars == nil {
		vars = object{}
	}
	resp, err := a.call(endpoint, nil, object{"query": query, "variables": vars}, tries)
	if err != nil {
		return nil, err
	}
	if list, _ := resp["errors"].([]any); len(list) > 0 {
		return nil, errors.New("GraphQL rejected the query. Check token permissions and source settings")
	}
	data := asObject(resp["data"])
	if data == nil {
		return nil, errors.New("GraphQL response did not include data")
	}
	return data, nil
}

type window struct{ start, end time.Time }

func weeks(start, end time.Time) []window {
	var list []window
	for t := start; t.Before(end); {
		next := t.AddDate(0, 0, 7)
		if next.After(end) {
			next = end
		}
		list = append(list, window{t, next})
		t = next
	}
	return list
}

type responseCache struct{ dir, scope string }
type cacheEntry struct {
	Fetched  time.Time `json:"fetched"`
	Response []object  `json:"response"`
}

func (c responseCache) path(key string) string {
	h := sha256.Sum256([]byte(c.scope + "|" + key))
	return filepath.Join(c.dir, hex.EncodeToString(h[:])+".json")
}
func (c responseCache) get(key string, now, close time.Time) ([]object, bool) {
	if c.dir == "" {
		return nil, false
	}
	var entry cacheEntry
	if readJSON(c.path(key), &entry) != nil {
		return nil, false
	}
	var expiry time.Time
	if entry.Fetched.Before(close) {
		expiry = entry.Fetched.Add(12 * time.Hour)
		if close.Before(expiry) {
			expiry = close
		}
	} else {
		expiry = close.AddDate(0, 0, 14)
		if !entry.Fetched.Before(expiry) {
			expiry = entry.Fetched.AddDate(0, 0, 14)
		}
	}
	return entry.Response, now.Before(expiry)
}
func (c responseCache) save(key string, rows []object, now time.Time) error {
	if c.dir == "" {
		return nil
	}
	return writeJSON(c.path(key), cacheEntry{now.UTC(), rows})
}

func forward(next string, seen map[string]bool) error {
	if strings.TrimSpace(next) == "" || seen[next] {
		return errors.New("provider returned an invalid or repeated pagination cursor")
	}
	seen[next] = true
	return nil
}
