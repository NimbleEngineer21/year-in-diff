package main

import (
	"os"
	"strings"
	"time"
)

// Creation is attributed by GitHub's contribution record. Current ownership
// and the repository's creation timestamp can't distinguish transfers.
func ghRepositoryLifecycle(a *api, viewer string, start, end time.Time) ([]row, bool) {
	q := "query($s:DateTime!,$e:DateTime!,$n:Int!,$c:String){viewer{contributionsCollection(from:$s,to:$e){repositoryContributions(first:$n,after:$c){nodes{occurredAt isRestricted repository{id nameWithOwner}} " + pageInfo + "}}}}"
	created, err := ghPages(100, nil, func(n int, c any) (object, error) {
		data, err := a.graphql(ghURL, q, object{"s": iso(start), "e": iso(end.Add(-time.Second)), "n": n, "c": c}, 1)
		return asObject(field(data, "viewer", "contributionsCollection", "repositoryContributions")), err
	})
	if err != nil {
		warnLifecycle("repo creation", err)
	}
	var rows []row
	for _, node := range created {
		id := str(node, "repository", "id")
		at := instant(node, "occurredAt")
		if id == "" || at.IsZero() || asBool(node["isRestricted"]) {
			continue
		}
		rows = append(rows, row{Kind: "repo_created", Source: "github", Actor: viewer, ID: id, At: at, Group: str(node, "repository", "nameWithOwner")})
	}
	q = "query($n:Int!,$c:String){viewer{repositories(first:$n,after:$c,affiliations:[OWNER],ownerAffiliations:[OWNER]){nodes{id nameWithOwner isArchived isFork archivedAt owner{login}} " + pageInfo + "}}}"
	owned, err := ghPages(100, nil, func(n int, c any) (object, error) {
		data, err := a.graphql(ghURL, q, object{"n": n, "c": c}, 1)
		return asObject(field(data, "viewer", "repositories")), err
	})
	if err != nil {
		warnLifecycle("repo archives", err)
	}
	for _, node := range owned {
		if !asBool(node["isArchived"]) || !strings.EqualFold(str(node, "owner", "login"), viewer) {
			continue
		}
		rows = append(rows, row{Kind: "repo_archived", Source: "github", Actor: viewer, ID: str(node, "id"), At: instant(node, "archivedAt"), Group: str(node, "nameWithOwner"), Repo: repositoryFacts{fork: asBool(node["isFork"])}})
	}
	return rows, err == nil
}

func warnLifecycle(what string, err error) {
	// This optional enrichment should not discard the user's usable recap.
	if err != nil {
		_, _ = os.Stderr.WriteString("Skipping GitHub " + what + ": " + err.Error() + "\n")
	}
}
