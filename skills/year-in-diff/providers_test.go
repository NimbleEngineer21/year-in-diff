package main

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestNormalizeProviders(t *testing.T) {
	created := "2026-02-02T02:10:00Z"
	event := object{"id": "id", "createdAt": created, "authoredDate": created, "submittedAt": created, "oid": "commit",
		"author": object{"login": "Self"}, "repository": object{"nameWithOwner": "owner/project"}, "closedAt": created, "mergedAt": created}
	pr := ghPull(event)
	review := ghReviewRow(event, event)
	commit := ghCommit(event, "owner/project", "self")
	issue := ghIssue(event, "self")
	jira := jiraRow(object{"id": "42", "fields": object{"created": "2026-02-01T21:10:00.000-0500", "project": object{"key": "DOC"}}}, "self")
	linear := linearRow(object{"id": "42", "createdAt": created, "completedAt": created, "team": object{"key": "DOC"}}, "self")
	conf := confluenceRow(object{"content": object{"id": "42", "history": object{"createdDate": created, "createdBy": object{"accountId": "self"}}}}, "self", time.Time{})
	notion := notionRow(object{"id": "42", "created_time": created, "last_edited_time": created, "created_by": object{"id": "self"}}, "self", time.Time{})
	cases := []struct {
		got          row
		kind, source string
	}{
		{pr, "pr", "github"}, {review, "review", "github"}, {commit, "commit", "github"}, {issue, "ticket", "github-issues"},
		{jira, "ticket", "jira"}, {linear, "ticket", "linear"}, {conf, "page", "confluence"}, {notion, "page", "notion"},
	}
	for _, tt := range cases {
		if tt.got.Kind != tt.kind || tt.got.Source != tt.source || tt.got.Actor != "self" || !tt.got.At.Equal(at(created)) {
			t.Errorf("%s: %+v", tt.source, tt.got)
		}
	}
	if pr.Group != "owner/project" || review.Target != "self" || issue.Done.IsZero() || linear.Done.IsZero() {
		t.Fatal("missing normalized fields")
	}
	if !notionRow(object{"id": "42", "created_time": created, "created_by": object{"id": "others"}}, "self", time.Time{}).At.IsZero() {
		t.Fatal("counted somebody else's page")
	}
}

func TestGitHubBackoffAndWeeklyWindows(t *testing.T) {
	var tries []int
	rows, err := ghPages(100, nil, func(n int, c any) (object, error) {
		tries = append(tries, n)
		if n > 25 {
			return nil, &apiError{"fixture", 502}
		}
		return object{"nodes": []any{object{"id": "one"}}}, nil
	})
	if err != nil || len(rows) != 1 || !slices.Equal(tries, []int{100, 50, 25}) {
		t.Fatalf("%v %v %v", rows, tries, err)
	}
	start, end := at("2026-01-01T00:00:00Z"), at("2026-01-18T00:00:00Z")
	w := weeks(start, end)
	if len(w) != 3 || w[0].start != start || w[2].end != end || w[0].end != w[1].start {
		t.Fatalf("invalid weekly windows: %+v", w)
	}
}

func TestResponseCacheHorizon(t *testing.T) {
	cache := responseCache{t.TempDir(), "owner"}
	close := at("2026-01-20T00:00:00Z")
	response := []object{{"id": "one"}}
	if err := cache.save("w", response, close.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, ok := cache.get("w", close, close); ok {
		t.Fatal("open window must refresh at close")
	}
	if err := cache.save("w", response, close.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if got, ok := cache.get("w", close.AddDate(0, 0, 13), close); !ok || !reflect.DeepEqual(got, response) {
		t.Fatalf("missing cached result: %v", got)
	}
	if _, ok := cache.get("w", close.AddDate(0, 0, 14), close); ok {
		t.Fatal("closed window must expire")
	}
}

func TestClipboardOnlyClearsValidatedUnchangedToken(t *testing.T) {
	token := "lin_api_" + strings.Repeat("x", 32)
	cleared, saved, validated := 0, 0, 0
	validate := func(value string) error {
		validated++
		if value != token {
			return errors.New("invalid")
		}
		return nil
	}
	save := func(string) (string, error) { saved++; return "fixture store", nil }
	clear := func() error { cleared++; return nil }
	read := func() (string, error) { return "ordinary text", nil }
	if _, err := clipboardLogin("linear", read, validate, save, clear); err == nil || validated != 0 || saved != 0 || cleared != 0 {
		t.Fatal("accepted ordinary clipboard content")
	}
	read = func() (string, error) { return token, nil }
	if _, err := clipboardLogin("linear", read, validate, save, clear); err != nil || saved != 1 || cleared != 1 {
		t.Fatal("did not clear the stored token")
	}
	read = func() (string, error) {
		if saved == 1 {
			return token, nil
		}
		return "new clipboard content", nil
	}
	if _, err := clipboardLogin("linear", read, validate, save, clear); err != nil || saved != 2 || cleared != 1 {
		t.Fatal("cleared a replacement clipboard value")
	}
}

func TestModes(t *testing.T) {
	for _, c := range []struct {
		names []string
		want  string
	}{{nil, "demo"}, {[]string{"github"}, "code-only"}, {[]string{"notion"}, "tracker-only"}, {[]string{"github", "jira"}, "full"}} {
		if got := modeFor(c.names); got != c.want {
			t.Errorf("%v got %s", c.names, got)
		}
	}
}
