package main

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestRepositorySignalsUseAttributionAndHistory(t *testing.T) {
	now, before := at("2026-06-01T03:00:00Z"), at("2025-06-01T03:00:00Z")
	entry := func(kind, id, repo, actor string, when time.Time, facts repositoryFacts) row {
		return row{Kind: kind, Source: "github", ID: id, Group: repo, Actor: actor, At: when, Repo: facts}
	}
	existingOrg := repositoryFacts{ownerType: "Organization", ownerID: "existing", publicLicensed: true}
	newOrg := repositoryFacts{ownerType: "Organization", ownerID: "new", publicLicensed: true}
	rows := []row{
		entry("repo_created", "ours", "self/fresh", "self", now, repositoryFacts{}),
		entry("repo_created", "other", "other/fresh", "other", now, repositoryFacts{}),
		entry("repo_archived", "archived", "self/archived", "self", now, repositoryFacts{}),
		entry("commit", "beforeArchive", "SELF/archived", "self", before, repositoryFacts{}),
		entry("commit", "beforeQuiet", "self/quiet", "self", before, repositoryFacts{}),
		entry("commit", "beforeFork", "self/fork", "self", before, repositoryFacts{}),
		entry("repo_archived", "fork", "self/fork", "self", now, repositoryFacts{fork: true}),
		entry("commit", "beforeOther", "someone/quiet", "self", before, repositoryFacts{}),
		entry("commit", "beforeExistingOrg", "existing/old", "self", before, existingOrg),
		entry("pr", "existingOrg", "renamed-existing/new", "self", now, existingOrg),
		entry("pr", "a", "new-org/project", "self", now, newOrg),
		entry("commit", "b", "NEW-ORG/project", "self", now, newOrg),
		entry("pr", "c", "new-org/private", "self", now, repositoryFacts{ownerType: "Organization", ownerID: "new"}),
		entry("pr", "not-self", "another-org/ignored", "another-person", now, newOrg),
		entry("commit", "own", "self/fresh", "self", now, repositoryFacts{}),
	}
	opt := analysisOptions{Zone: time.UTC, Mode: "code-only", ArchiveInventoryReady: true}
	s := analyze(rows, 2026, map[string]string{"github": "self"}, opt)
	want := map[string]int{"repositories_created": 1, "repositories_archived": 1, "repositories_quiet": 1,
		"external_repositories": 3, "external_contributions": 4, "licensed_public_repositories": 2, "new_orgs_in_activity": 1}
	for key, n := range want {
		if val := s.Stats[key]; val != n {
			t.Errorf("%s got %v, want %d", key, val, n)
		}
	}
	for _, id := range []string{"repo_lifecycle", "outside_repos", "new_org_work"} {
		got, ok := lookup(s, id)
		if !ok || strings.Contains(asciiCard(got, false), "new-org/") {
			t.Errorf("missing or identifiable card: %v", got)
		}
	}
}

func TestQuietAndNewOrganizationCardsRequirePriorEvidence(t *testing.T) {
	when := at("2026-01-02T00:00:00Z")
	rows := []row{{Kind: "pr", Source: "github", ID: "first", Actor: "self", Group: "some-org/repo", At: when, Repo: repositoryFacts{ownerType: "Organization", ownerID: "new"}}}
	s := analyze(rows, 2026, map[string]string{"github": "self"}, analysisOptions{Zone: time.UTC, Mode: "code-only", ArchiveInventoryReady: true})
	for _, id := range []string{"repo_lifecycle", "new_org_work"} {
		if _, ok := lookup(s, id); ok {
			t.Errorf("unexpected %s with no prior-year history", id)
		}
	}
	if _, ok := lookup(s, "outside_repos"); !ok {
		t.Fatal("missing outside repository contribution")
	}
}

func TestRepositoryCreationCanStandAlone(t *testing.T) {
	when := at("2026-06-01T03:00:00Z")
	s := analyze([]row{{Kind: "repo_created", Source: "github", ID: "created", Actor: "self", Group: "self/repo", At: when}}, 2026,
		map[string]string{"github": "self"}, analysisOptions{Zone: time.UTC, Mode: "code-only", ArchiveInventoryReady: true})
	c, ok := lookup(s, "repo_lifecycle")
	if !ok || len(c.Items) != 1 || c.Items[0] != (pair{"Created", 1}) || c.Unit != "" {
		t.Fatalf("invalid lifecycle card: %v", c)
	}
	if share, ok := lookup(s, "share"); !ok || len(share.Items) == 0 {
		t.Fatal("missing share highlight for creation-only year")
	}
	if _, ok := lookup(s, "archetype"); ok {
		t.Fatal("repository creation alone cannot determine a work archetype")
	}
}

func TestArchiveRequiresAnInYearTimestamp(t *testing.T) {
	old, when := at("2025-06-01T03:00:00Z"), at("2026-06-01T03:00:00Z")
	rows := []row{
		{Kind: "commit", Source: "github", ID: "last", Actor: "self", At: old, Group: "self/archived"},
		{Kind: "repo_archived", Source: "github", ID: "archived", Actor: "self", Group: "self/archived"},
		{Kind: "commit", Source: "github", ID: "now", Actor: "self", At: when, Group: "self/today"},
	}
	s := analyze(rows, 2026, map[string]string{"github": "self"}, analysisOptions{Zone: time.UTC, Mode: "code-only", ArchiveInventoryReady: true})
	if _, ok := lookup(s, "repo_lifecycle"); ok {
		t.Fatal("archive date was invented or archived repo counted as quiet")
	}
}

func TestDefaultSelectsNewCardsAndPrivateOptIns(t *testing.T) {
	cards, err := choose(demo(2026), nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(cards) > 18 || cards[0].ID != "cover" || cards[len(cards)-1].ID != "share" {
		t.Fatalf("bad deck boundaries: %v", cards)
	}
	for _, id := range []string{"repo_lifecycle", "outside_repos", "new_org_work", "quiz", "percentile", "chronotype", "haiku"} {
		if !slices.ContainsFunc(cards, func(c card) bool { return c.ID == id }) {
			t.Errorf("default omitted %s", id)
		}
	}
}

func TestOnlyConfirmedPublicLicenses(t *testing.T) {
	for _, c := range []struct {
		visibility string
		license    any
		want       bool
	}{
		{"PUBLIC", object{"spdxId": "MIT"}, true},
		{"PUBLIC", object{"spdxId": "NOASSERTION"}, false},
		{"PUBLIC", object{"spdxId": "NONE"}, false},
		{"PUBLIC", nil, false},
		{"INTERNAL", object{"spdxId": "MIT"}, false},
		{"PRIVATE", object{"spdxId": "MIT"}, false},
	} {
		facts := githubRepository(object{"owner": object{"__typename": "Organization", "id": "stable"},
			"visibility": c.visibility, "licenseInfo": c.license})
		if facts.publicLicensed != c.want || facts.ownerID != "stable" || facts.ownerType != "Organization" {
			t.Errorf("%s %v: %+v", c.visibility, c.license, facts)
		}
	}
}

func TestPersonalPriorActivityDoesNotEstablishOrgBaseline(t *testing.T) {
	rows := []row{
		{Kind: "pr", Source: "github", ID: "past", Actor: "self", Group: "self/prior", At: at("2025-02-01T01:00:00Z")},
		{Kind: "pr", Source: "github", ID: "current", Actor: "self", Group: "new-org/repo", At: at("2026-02-01T01:00:00Z"),
			Repo: repositoryFacts{ownerType: "Organization", ownerID: "stable"}},
	}
	got := analyze(rows, 2026, map[string]string{"github": "self"}, analysisOptions{Zone: time.UTC, Mode: "code-only"})
	if _, ok := lookup(got, "new_org_work"); ok {
		t.Fatal("personal history was treated as prior organization coverage")
	}
}

func TestArchiveInventoryCompleteness(t *testing.T) {
	start, end := yearBounds(2026, time.UTC)
	for _, fail := range []bool{false, true} {
		a := fixtureAPI(func(r *http.Request) (int, string) {
			var req object
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(str(req, "query"), "repositoryContributions") {
				return 200, `{"data":{"viewer":{"contributionsCollection":{"repositoryContributions":{"nodes":[{"occurredAt":"2026-02-02T02:00:00Z","repository":{"id":"new","nameWithOwner":"self/new"}},{"occurredAt":"2026-02-02T02:00:00Z","isRestricted":true,"repository":{"id":"restricted"}}]}}}}}`
			}
			if str(req, "variables", "c") == "next" {
				if fail {
					return 403, `{"message":"Permission fixture"}`
				}
				return 200, `{"data":{"viewer":{"repositories":{"nodes":[{"id":"fork","nameWithOwner":"self/fork","isArchived":true,"isFork":true,"archivedAt":"2026-02-02T02:00:00Z","owner":{"login":"self"}},{"id":"other","nameWithOwner":"other/repo","isArchived":true,"owner":{"login":"other"}}]}}}}`
			}
			return 200, `{"data":{"viewer":{"repositories":{"pageInfo":{"hasNextPage":true,"endCursor":"next"},"nodes":[{"id":"archive","nameWithOwner":"self/archive","isArchived":true,"archivedAt":"2026-02-02T02:00:00Z","owner":{"login":"SELF"}}]}}}}`
		})
		lifecycle, complete := ghRepositoryLifecycle(a, "self", start, end)
		if complete == fail {
			t.Fatalf("archive readiness: complete=%v with failure=%v", complete, fail)
		}
		if len(lifecycle) == 0 || len(lifecycle) > 3 || lifecycle[0].ID != "new" {
			t.Fatalf("unexpected repository events: %+v", lifecycle)
		}
		if !fail && (len(lifecycle) != 3 || !lifecycle[1].At.Equal(at("2026-02-02T02:00:00Z")) || !lifecycle[2].Repo.fork) {
			t.Fatalf("archive data was not preserved: %+v", lifecycle)
		}
		rows := append(lifecycle,
			row{Kind: "commit", Source: "github", ID: "past-archived", Actor: "self", Group: "self/archive", At: at("2025-02-01T01:00:00Z")},
			row{Kind: "commit", Source: "github", ID: "past-quiet", Actor: "self", Group: "self/quiet", At: at("2025-02-01T01:00:00Z")})
		s := analyze(rows, 2026, map[string]string{"github": "self"}, analysisOptions{Zone: time.UTC, Mode: "code-only", ArchiveInventoryReady: complete})
		if fail && s.Stats["repositories_quiet"] != nil {
			t.Fatal("partial archive inventory produced a quiet count")
		}
		if !fail && (s.Stats["repositories_quiet"] != 1 || s.Stats["repositories_archived"] != 1) {
			t.Fatalf("archive or quiet count wrong: %v", s.Stats)
		}
	}
}
