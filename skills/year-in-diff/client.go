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
	"math"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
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

const maxResponseSize = 32 << 20
const maxRateRetries = 2

type api struct {
	ctx       context.Context
	http      *http.Client
	headers   map[string]string
	oneShot   bool
	rateMu    sync.Mutex
	rateUntil time.Time
}

func newAPI(ctx context.Context, headers map[string]string) *api {
	return &api{ctx: ctx, headers: headers, http: &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

type rateLimitError struct {
	host  string
	until time.Time
}

func (e *rateLimitError) Error() string {
	return fmt.Sprintf("%s rate limit reached; retry after %s", e.host, iso(e.until))
}

func (a *api) waitForRate(host string) error {
	for {
		a.rateMu.Lock()
		until := a.rateUntil
		a.rateMu.Unlock()
		now := time.Now()
		if !now.Before(until) {
			return a.ctx.Err()
		}
		if deadline, ok := a.ctx.Deadline(); ok && !until.Before(deadline) {
			return &rateLimitError{host, until}
		}
		if err := waitUntil(a.ctx, until); err != nil {
			return err
		}
	}
}

func waitUntil(ctx context.Context, until time.Time) error {
	timer := time.NewTimer(time.Until(until))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (a *api) rememberRate(until time.Time) time.Time {
	a.rateMu.Lock()
	defer a.rateMu.Unlock()
	if until.After(a.rateUntil) {
		a.rateUntil = until
	}
	return a.rateUntil
}

func retryAfter(headers http.Header, now time.Time) (time.Time, bool) {
	value := headers.Get("Retry-After")
	if seconds, err := strconv.ParseInt(value, 10, 64); err == nil && seconds >= 0 && seconds <= math.MaxInt64/int64(time.Second) {
		return now.Add(time.Duration(seconds) * time.Second), true
	}
	if date, err := http.ParseTime(value); err == nil {
		return date, true
	}
	return time.Time{}, false
}

func resetTime(headers http.Header) (time.Time, bool) {
	if headers.Get("X-RateLimit-Remaining") != "0" {
		return time.Time{}, false
	}
	if seconds, err := strconv.ParseInt(headers.Get("X-RateLimit-Reset"), 10, 64); err == nil && seconds > 0 {
		return time.Unix(seconds, 0), true
	}
	return time.Time{}, false
}

func isRateMessage(message string) bool {
	message = strings.ToLower(message)
	return strings.Contains(message, "rate limit") || strings.Contains(message, "rate_limit")
}

func isThrottled(status int, headers http.Header, body object, graphql bool) bool {
	if status == http.StatusTooManyRequests {
		return true
	}
	if status == http.StatusForbidden {
		if headers.Get("X-RateLimit-Remaining") == "0" || headers.Get("Retry-After") != "" || isRateMessage(str(body, "message")) {
			return true
		}
	}
	if graphql && status >= 200 && status < 300 {
		for _, e := range objects(body["errors"]) {
			if headers.Get("X-RateLimit-Remaining") == "0" || isRateMessage(str(e, "type")) ||
				isRateMessage(str(e, "extensions", "code")) || isRateMessage(str(e, "message")) {
				return true
			}
		}
	}
	return false
}

func rateDeadline(host string, headers http.Header, attempt int, now time.Time) time.Time {
	// A zero remaining count makes the primary reset authoritative. A
	// Retry-After may ask us to wait longer.
	reset, hasReset := resetTime(headers)
	retry, hasRetry := retryAfter(headers, now)
	if hasReset || hasRetry {
		if retry.After(reset) {
			return retry
		}
		return reset
	}
	delay := time.Second
	if host == "api.github.com" {
		delay = time.Minute
	}
	return now.Add(delay * time.Duration(1<<attempt))
}

func (a *api) call(endpoint string, params url.Values, body any, tries int) (object, error) {
	return a.requestObject(endpoint, params, body, tries, false)
}

type providerResponse struct {
	json any
	link string
	host string
}

func (a *api) requestObject(endpoint string, params url.Values, body any, tries int, graphql bool) (object, error) {
	resp, err := a.request(endpoint, params, body, tries, graphql)
	if err != nil {
		return nil, err
	}
	if value := asObject(resp.json); value != nil {
		return value, nil
	}
	return nil, fmt.Errorf("%s returned unreadable JSON", resp.host)
}

func (a *api) request(endpoint string, params url.Values, body any, tries int, graphql bool) (*providerResponse, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return nil, errors.New("provider endpoint must use HTTPS")
	}
	if params != nil {
		u.RawQuery = params.Encode()
	}
	host := u.Hostname()
	method := http.MethodGet
	var data []byte
	if body != nil {
		method = http.MethodPost
		data, err = json.Marshal(body)
		if err != nil {
			return nil, err
		}
	}
	for failures, rateRetries := 0, 0; failures < tries; {
		if err := a.waitForRate(host); err != nil {
			return nil, err
		}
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
		var failure error
		var retryAt time.Time
		if err != nil {
			if a.ctx.Err() != nil {
				return nil, a.ctx.Err()
			}
			failure = fmt.Errorf("could not read a response from %s", host)
		} else {
			// Read through EOF for bounded bodies, including error responses,
			// so the pooled connection can be reused.
			buffer, readErr := io.ReadAll(io.LimitReader(resp.Body, maxResponseSize+1))
			resp.Body.Close()
			if readErr != nil {
				return nil, fmt.Errorf("could not read a response from %s", host)
			}
			if len(buffer) > maxResponseSize {
				return nil, fmt.Errorf("%s response exceeded the 32 MiB limit", host)
			}
			var value any
			decoder := json.NewDecoder(bytes.NewReader(buffer))
			decoder.UseNumber()
			decodeErr := decoder.Decode(&value)
			if isThrottled(resp.StatusCode, resp.Header, asObject(value), graphql) {
				after := a.rememberRate(rateDeadline(host, resp.Header, rateRetries, time.Now()))
				if a.oneShot || rateRetries >= maxRateRetries {
					return nil, &rateLimitError{host, after}
				}
				rateRetries++
				continue
			}
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				if decodeErr != nil || value == nil {
					return nil, fmt.Errorf("%s returned unreadable JSON", host)
				}
				return &providerResponse{json: value, link: resp.Header.Get("Link"), host: host}, nil
			}
			failure = &apiError{host, resp.StatusCode}
			if resp.StatusCode < 500 {
				return nil, failure
			}
			retryAt, _ = retryAfter(resp.Header, time.Now())
			if !retryAt.IsZero() {
				a.rememberRate(retryAt)
			}
		}
		failures++
		if failures >= tries {
			return nil, failure
		}
		if retryAt.IsZero() {
			retryAt = time.Now().Add(time.Duration(failures) * 500 * time.Millisecond)
		}
		if err := waitUntil(a.ctx, retryAt); err != nil {
			return nil, err
		}
	}
	return nil, errors.New("provider request failed")
}

func (a *api) graphql(endpoint, query string, vars object, tries int) (object, error) {
	if vars == nil {
		vars = object{}
	}
	resp, err := a.requestObject(endpoint, nil, object{"query": query, "variables": vars}, tries, true)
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
