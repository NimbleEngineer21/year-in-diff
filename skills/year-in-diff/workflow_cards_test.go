package main

import (
	"net/http"
	"slices"
	"testing"
	"time"
)

func TestWorkflowCountsEachKnownPullRequestOnce(t *testing.T) {
	now := at("2026-04-01T10:00:00Z")
	var rows []row
	for _, id := range []string{"human", "self", "bot", "unknown", "none", "unchecked"} {
		pr := row{Kind: "pr", Source: "github", ID: id, Actor: "self", Group: "self/repo", At: now,
			ReviewsKnown: id != "unchecked", Repo: repositoryFacts{ownerType: "User"}}
		rows = append(rows, pr)
	}
	for _, review := range []struct{ id, pr, who string }{
		{"r1", "human", "self"}, {"r2", "human", "bot[bot]"},
		{"r3", "human", "peer"}, {"r4", "human", "peer"}, {"r5", "bot", "copilot[bot]"},
		{"r6", "self", "self"}, {"r7", "unknown", ""},
	} {
		rows = append(rows, row{Kind: "review", Source: "github", ID: review.id, PullRequestID: review.pr,
			Actor: review.who, Target: "self", Group: "self/repo", At: now.Add(time.Hour)})
	}
	rows = append(rows, row{Kind: "review", Source: "github", ID: "next-year", PullRequestID: "none",
		Actor: "peer", Target: "self", Group: "self/repo", At: at("2027-01-01T00:00:00Z")})
	s := analyze(rows, 2026, map[string]string{"github": "self"}, analysisOptions{Zone: time.UTC})
	c, ok := lookup(s, "workflow")
	want := []pair{{"Another human", 1}, {"Reviewer unavailable", 1}, {"Automation only", 1}, {"Self-review only", 1}, {"No recorded review", 1}}
	if !ok || !slices.Equal(c.Items, want) || c.Title != "A second set of eyes" {
		t.Fatalf("workflow = %+v", c)
	}
}

func TestComebackUsesAdjacentVisibleActivityAndMasksTheRepo(t *testing.T) {
	commit := func(id, date, repo string) row {
		return row{Kind: "commit", ID: id, Source: "github", Actor: "self", Group: repo, At: at(date)}
	}
	rows := []row{
		commit("return", "2026-04-28T01:00:00Z", "self/private"),
		commit("later", "2026-05-02T01:00:00Z", "self/private"),
		commit("older", "2025-02-01T01:00:00Z", "self/private"),
		commit("last", "2025-12-31T01:00:00Z", "SELF/private"),
		commit("new", "2026-12-20T01:00:00Z", "self/new"),
	}
	s := analyze(rows, 2026, map[string]string{"github": "self"}, analysisOptions{Zone: time.UTC})
	c, ok := lookup(s, "repo_comeback")
	if !ok || c.Value != 118 || c.Unit != "Days between your visible contributions to Repository B" {
		t.Fatalf("comeback = %+v", c)
	}
}

func TestDirectPushRequiresTheRecordedActorAndDefaultBranch(t *testing.T) {
	a := fixtureAPI(func(r *http.Request) (int, string) {
		q := r.URL.Query()
		if r.URL.Path != "/repos/self/repo/activity" || q.Get("ref") != "refs/heads/main" ||
			q.Get("actor") != "self" || q.Get("activity_type") != "push" {
			t.Errorf("unexpected activity request %s", r.URL)
		}
		return 200, `[
			{"node_id":"yes","actor":{"login":"Self"},"ref":"refs/heads/main","activity_type":"push","timestamp":"2026-05-10T12:00:00Z"},
			{"node_id":"force","actor":{"login":"self"},"ref":"refs/heads/main","activity_type":"force_push","timestamp":"2026-05-01T12:00:00Z"},
			{"node_id":"branch","actor":{"login":"self"},"ref":"refs/heads/test","activity_type":"push","timestamp":"2026-04-10T12:00:00Z"},
			{"node_id":"other","actor":{"login":"other"},"ref":"refs/heads/main","activity_type":"push","timestamp":"2026-04-01T12:00:00Z"},
			{"node_id":"last-year","actor":{"login":"self"},"ref":"refs/heads/main","activity_type":"push","timestamp":"2025-12-31T00:00:00Z"}
		]`
	})
	start, end := yearBounds(2026, time.UTC)
	pushes, err := ghRepoDirectPushes(a, "self/repo", "main", "self", window{start, end})
	if err != nil || len(pushes) != 1 || pushes[0].ID != "self/repo:yes" {
		t.Fatalf("pushes = %+v, %v", pushes, err)
	}
}
