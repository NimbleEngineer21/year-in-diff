package main

import (
	"strings"
	"testing"
	"time"
)

func TestRepositorySignalsUseAttributionAndHistory(t *testing.T) {
	now, before := at("2026-06-01T03:00:00Z"), at("2025-06-01T03:00:00Z")
	entry := func(kind, id, repo, actor string, when time.Time, facts repositoryFacts) row {
		return row{Kind: kind, Source: "github", ID: id, Group: repo, Actor: actor, At: when, Repo: facts}
	}
	org := repositoryFacts{ownerType: "Organization", publicLicensed: true}
	rows := []row{
		entry("repo_created", "ours", "self/fresh", "self", now, repositoryFacts{}),
		entry("repo_created", "other", "other/fresh", "other", now, repositoryFacts{}),
		entry("repo_archived", "archived", "self/archived", "self", now, repositoryFacts{}),
		entry("commit", "beforeArchive", "SELF/archived", "self", before, repositoryFacts{}),
		entry("commit", "beforeQuiet", "self/quiet", "self", before, repositoryFacts{}),
		entry("commit", "beforeOther", "someone/quiet", "self", before, repositoryFacts{}),
		entry("commit", "beforeExistingOrg", "existing/old", "self", before, org),
		entry("pr", "existingOrg", "existing/new", "self", now, org),
		entry("pr", "a", "new-org/project", "self", now, org),
		entry("commit", "b", "NEW-ORG/project", "self", now, org),
		entry("pr", "c", "new-org/private", "self", now, repositoryFacts{ownerType: "Organization"}),
		entry("pr", "not-self", "another-org/ignored", "another-person", now, org),
		entry("commit", "own", "self/fresh", "self", now, repositoryFacts{}),
	}
	opt := analysisOptions{Zone: time.UTC, Mode: "code-only"}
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
	rows := []row{{Kind: "pr", Source: "github", ID: "first", Actor: "self", Group: "some-org/repo", At: when, Repo: repositoryFacts{ownerType: "Organization"}}}
	s := analyze(rows, 2026, map[string]string{"github": "self"}, analysisOptions{Zone: time.UTC, Mode: "code-only"})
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
		map[string]string{"github": "self"}, analysisOptions{Zone: time.UTC, Mode: "code-only"})
	c, ok := lookup(s, "repo_lifecycle")
	if !ok || len(c.Items) != 1 || c.Items[0] != (pair{"Created", 1}) {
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
	s := analyze(rows, 2026, map[string]string{"github": "self"}, analysisOptions{Zone: time.UTC, Mode: "code-only"})
	if _, ok := lookup(s, "repo_lifecycle"); ok {
		t.Fatal("archive date was invented or archived repo counted as quiet")
	}
}
