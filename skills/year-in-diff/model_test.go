package main

import (
	"slices"
	"testing"
	"time"
)

func at(value string) time.Time {
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		panic(err)
	}
	return t
}

func lookup(s summary, id string) (card, bool) {
	for _, c := range s.Cards {
		if c.ID == id {
			return c, true
		}
	}
	return card{}, false
}

func TestOwnActivityAndPrivacy(t *testing.T) {
	now := at("2026-01-02T02:00:00Z")
	prior := at("2025-12-02T02:00:00Z")
	rows := []row{
		{Kind: "pr", Source: "github", ID: "p", Actor: "me", Group: "a/repo", At: now},
		{Kind: "pr", Source: "github", ID: "p", Actor: "me", Group: "a/repo", At: now, Revision: now.Add(time.Hour), Done: now.Add(time.Hour)},
		{Kind: "pr", Source: "github", ID: "outside", Actor: "other", Group: "else/private", At: now},
		{Kind: "commit", Source: "github", ID: "c", Actor: "me", Group: "b/repo", At: now, Label: "fix: test"},
		{Kind: "review", Source: "github", ID: "r1", Actor: "me", Target: "peer", Group: "b/repo", At: now},
		{Kind: "review", Source: "github", ID: "r2", Actor: "peer", Target: "me", Group: "b/repo", At: now},
		{Kind: "review", Source: "github", ID: "r3", Actor: "me", Target: "me", At: now},
		{Kind: "review", Source: "github", ID: "r4", Actor: "dependabot[bot]", Target: "me", At: now},
		{Kind: "ticket", Source: "jira", ID: "t", Actor: "self", At: prior, Done: now},
	}
	opt := analysisOptions{Zone: time.FixedZone("local", -5*3600), Mode: "full"}
	who := map[string]string{"github": "me", "jira": "self"}
	s := analyze(rows, 2026, who, opt)
	for k, v := range map[string]int{"prs": 1, "merges": 1, "reviews_given": 1, "reviews_received": 1, "commits": 1, "repositories": 2, "tickets_done": 1} {
		if s.Stats[k] != v {
			t.Errorf("%s: got %v, want %d", k, s.Stats[k], v)
		}
	}
	top, _ := lookup(s, "top_repos")
	if !slices.Contains(top.Items, pair{"Repository B", 2}) {
		t.Fatalf("private repository grouping: %v", top.Items)
	}
	if _, ok := lookup(s, "year_over_year"); ok {
		t.Fatal("ticket history turned into code history")
	}
	if _, ok := lookup(s, "chronotype"); ok {
		t.Fatal("chronotype must be opt in")
	}
	opt.Chronotype, opt.Labels = true, true
	labeled := analyze(rows, 2026, who, opt)
	hours := labeled.Stats["hours"].([]int)
	if hours[21] != 1 {
		t.Fatalf("expected local 21:00, got %v", hours)
	}
	top, _ = lookup(labeled, "top_repos")
	if !slices.Contains(top.Items, pair{"b/repo", 2}) {
		t.Fatalf("missing approved labels: %v", top.Items)
	}
	share, _ := lookup(labeled, "share")
	if !slices.Contains(share.Items, pair{"PRs merged", 1}) || slices.ContainsFunc(share.Items, func(p pair) bool { return p[0] == "b/repo" }) {
		t.Fatalf("unexpected share: %v", share.Items)
	}
}

func TestPercentileUsesOnlyActiveMembers(t *testing.T) {
	got := percentile(map[string]int{"me": 5, "active": 3, "higher": 9, "inactive": 0, "outsider": 40}, map[string]bool{"me": true, "active": true, "higher": true, "inactive": true}, "me")
	if got == nil || *got != 50 {
		t.Fatalf("expected median, got %v", got)
	}
	if percentile(map[string]int{"other": 5}, map[string]bool{"me": true, "other": true}, "me") != nil {
		t.Fatal("inactive viewer has percentile")
	}
}
