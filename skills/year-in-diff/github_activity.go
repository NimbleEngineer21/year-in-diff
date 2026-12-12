package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
	"time"
)

func ghDirectPushes(a *api, login string, rows []row, dates window) []row {
	repos := map[string]string{}
	for _, r := range rows {
		if r.Actor == login && r.Repo.defaultRef != "" &&
			(between(r.At, dates.start, dates.end) || between(r.Done, dates.start, dates.end)) {
			repos[strings.ToLower(r.Group)] = r.Repo.defaultRef
		}
	}
	if len(repos) == 0 {
		return nil
	}
	// Activity is optional and must leave time for other configured providers.
	ctx, cancel := context.WithTimeout(a.ctx, 12*time.Second)
	defer cancel()
	client := newAPI(ctx, a.headers)
	client.http = a.http
	client.oneShot = true
	batches, _ := fourWorkers(slices.Sorted(maps.Keys(repos)), func(repo string) ([]row, error) {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		collected, err := ghRepoDirectPushes(client, repo, repos[repo], login, dates)
		if err != nil {
			return nil, nil // Keep checking repositories if access to one is unavailable.
		}
		return collected, nil
	})
	var pushes []row
	for _, batch := range batches {
		pushes = append(pushes, batch...)
	}
	return pushes
}

func ghRepoDirectPushes(a *api, repo, branch, login string, dates window) ([]row, error) {
	owner, name, ok := strings.Cut(repo, "/")
	if !ok || owner == "" || name == "" {
		return nil, errors.New("invalid GitHub repository name")
	}
	endpoint := "https://api.github.com/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(name) + "/activity"
	ref := "refs/heads/" + branch
	params := url.Values{"ref": {ref}, "actor": {login}, "activity_type": {"push"}, "direction": {"desc"}, "per_page": {"100"}}
	seen := map[string]bool{}
	var pushes []row
	for {
		resp, err := a.request(endpoint, params, nil, 1, false)
		if err != nil {
			return nil, err
		}
		if _, ok := resp.json.([]any); !ok {
			return nil, fmt.Errorf("%s returned unreadable repository activity", resp.host)
		}
		for _, event := range objects(resp.json) {
			at := instant(event, "timestamp")
			if !at.IsZero() && at.Before(dates.start) {
				return pushes, nil
			}
			if !between(at, dates.start, dates.end) || str(event, "activity_type") != "push" ||
				str(event, "ref") != ref || !strings.EqualFold(str(event, "actor", "login"), login) {
				continue
			}
			id := str(event, "node_id")
			if id == "" {
				id = text(event["id"], 32)
			}
			if id != "" {
				pushes = append(pushes, row{Kind: "direct_push", Source: "github", Group: repo, ID: repo + ":" + id, Actor: login, At: at})
			}
		}
		cursor, more := ghActivityCursor(resp.link)
		if !more {
			return pushes, nil
		}
		if err := forward(cursor, seen); err != nil {
			return nil, err
		}
		params.Set("after", cursor)
	}
}

func ghActivityCursor(links string) (string, bool) {
	for _, link := range strings.Split(links, ",") {
		target, rel, _ := strings.Cut(strings.TrimSpace(link), ">;")
		if strings.TrimSpace(rel) == `rel="next"` {
			next, err := url.Parse(strings.TrimPrefix(target, "<"))
			if err != nil {
				return "", true
			}
			return next.Query().Get("after"), true
		}
	}
	return "", false
}
