package main

import (
	"slices"
	"strings"
	"time"
)

type repositoryFacts struct {
	ownerType, ownerID, defaultRef string
	fork                           bool
	publicLicensed                 bool
}

func githubRepository(n object) repositoryFacts {
	license := strings.ToUpper(str(n, "licenseInfo", "spdxId"))
	return repositoryFacts{
		ownerType:      str(n, "owner", "__typename"),
		ownerID:        str(n, "owner", "id"),
		defaultRef:     str(n, "defaultBranchRef", "name"),
		publicLicensed: str(n, "visibility") == "PUBLIC" && license != "" && license != "NOASSERTION" && license != "NONE",
	}
}

// A quiet repository requires observed personal activity in the previous year.
// A lack of observations cannot establish project abandonment.
func addRepositorySignals(list *cardList, stats map[string]any, current, previous, merged, created, archived []row, viewer string, start, end time.Time, archivesReady bool) {
	if viewer == "" {
		return
	}
	viewer = strings.ToLower(viewer)
	own := func(name string) bool {
		owner, _, ok := strings.Cut(name, "/")
		return ok && strings.EqualFold(owner, viewer)
	}
	now := map[string]bool{}
	for _, r := range slices.Concat(current, merged) {
		if r.Source == "github" && r.Group != "" {
			now[strings.ToLower(r.Group)] = true
		}
	}
	past := map[string]bool{}
	previousOrgs := map[string]bool{}
	for _, r := range previous {
		if r.Source != "github" || r.Group == "" {
			continue
		}
		past[strings.ToLower(r.Group)] = true
		if r.Repo.ownerType == "Organization" && r.Repo.ownerID != "" {
			previousOrgs[r.Repo.ownerID] = true
		}
	}
	archives := map[string]bool{}
	closed := 0
	for _, r := range archived {
		if !own(r.Group) {
			continue
		}
		if r.At.Before(end) {
			archives[strings.ToLower(r.Group)] = true
		}
		if !r.Repo.fork && between(r.At, start, end) {
			closed++
		}
	}
	quiet := 0
	for name := range past {
		if archivesReady && own(name) && !now[name] && !archives[name] {
			quiet++
		}
	}
	life := []pair{}
	for _, value := range []struct {
		key, label string
		count      int
	}{
		{"repositories_created", "Created", len(created)},
		{"repositories_archived", "Archived", closed},
		{"repositories_quiet", "Quiet since last year", quiet},
	} {
		if value.count > 0 {
			stats[value.key] = value.count
			life = append(life, pair{value.label, value.count})
		}
	}
	caption := ""
	if quiet > 0 {
		caption = "Quiet means prior-year work and no visible work this year"
	}
	list.bars("repo_lifecycle", "Your repositories", life, caption)

	outside, licensed, newOrgs := map[string]bool{}, map[string]bool{}, map[string]bool{}
	events := 0
	for _, r := range current {
		if r.Source != "github" || r.Group == "" {
			continue
		}
		name := strings.ToLower(r.Group)
		owner, _, ok := strings.Cut(name, "/")
		if !ok || owner == "" {
			continue
		}
		if !own(name) {
			outside[name] = true
			events++
			if r.Repo.publicLicensed {
				licensed[name] = true
			}
		}
		if len(previousOrgs) > 0 && r.Repo.ownerType == "Organization" && r.Repo.ownerID != "" && !previousOrgs[r.Repo.ownerID] {
			newOrgs[r.Repo.ownerID] = true
		}
	}
	if len(outside) > 0 {
		stats["external_repositories"] = len(outside)
		stats["external_contributions"] = events
		items := []pair{{"Repositories", len(outside)}, {"PRs, reviews, and commits", events}}
		if len(licensed) > 0 {
			stats["licensed_public_repositories"] = len(licensed)
			items = append(items, pair{"Licensed public repositories", len(licensed)})
		}
		list.bars("outside_repos", "Beyond your personal repos", items, "")
	}
	if len(newOrgs) > 0 {
		stats["new_orgs_in_activity"] = len(newOrgs)
		list.metric("new_org_work", "New in your recorded org work", len(newOrgs), "Present in this year’s fetched code activity and absent from the prior-year data")
	}
}
