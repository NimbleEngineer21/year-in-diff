package main

import (
	"fmt"
	"math/rand"
	"time"
)

func demo(year int) summary {
	random := rand.New(rand.NewSource(43))
	start, _ := yearBounds(year, time.UTC)
	repos := []string{"riya/paper-kite", "riya/violet-api", "studio/north-star", "community/relay", "riya/map-room"}
	commitTypes := []string{"fix", "fix", "feat", "feat", "refactor", "docs", "test", "chore"}
	peers := []string{"kavi", "kavi", "robin", "tal"}
	tickets := []string{"jira", "linear", "github-issues"}
	docs := []string{"confluence", "notion"}
	identities := map[string]string{"github": "riya"}
	for _, source := range append(tickets, docs...) {
		identities[source] = "riya"
	}
	atDay := func(day int) time.Time { return start.AddDate(0, 0, day) }
	rows := []row{{Kind: "commit", Source: "github", ID: "past-1", Actor: "riya", At: atDay(-54), Group: repos[0]},
		{Kind: "commit", Source: "github", ID: "past-2", Actor: "riya", At: atDay(-12), Group: repos[4]}}
	for i := 0; i < 426; i++ {
		day := random.Intn(350)
		at := atDay(day).Add(time.Duration(9+random.Intn(12)) * time.Hour)
		group := repos[random.Intn(3)]
		if i%5 == 0 {
			group = repos[min(day/80, 3)]
		}
		key := fmt.Sprint(i)
		rows = append(rows, row{Kind: "commit", Source: "github", ID: key, Actor: "riya", At: at, Group: group, Label: commitTypes[random.Intn(len(commitTypes))] + ": make a change"})
		if i%4 == 0 {
			rows = append(rows, row{Kind: "pr", Source: "github", ID: key, Actor: "riya", At: at, Group: group, Done: at.AddDate(0, 0, 2), ReviewsKnown: true})
			reviewer := []string{"kavi", "robin", "copilot[bot]", "riya", ""}[(i/4)%5]
			if reviewer != "" {
				rows = append(rows, row{Kind: "review", Source: "github", ID: "pr-review-" + key, PullRequestID: key,
					Actor: reviewer, Target: "riya", At: at.Add(12 * time.Hour), Group: group})
			}
			if i%16 == 0 && group == repos[0] {
				rows = append(rows, row{Kind: "direct_push", Source: "github", ID: "push-" + key, Actor: "riya", At: at, Group: group})
			}
		}
		if i%3 == 0 {
			a, b := "riya", peers[random.Intn(len(peers))]
			if i%2 == 0 {
				a, b = b, a
			}
			rows = append(rows, row{Kind: "review", Source: "github", ID: key, Actor: a, Target: b, At: at, Group: group})
		}
		if i%7 == 0 {
			rows = append(rows, row{Kind: "ticket", Source: tickets[random.Intn(3)], ID: key, Actor: "riya", At: at, Done: at.AddDate(0, 0, 5), Group: []string{"Platform", "Studio", "Toolkit"}[random.Intn(3)]})
		}
		if i%14 == 0 {
			rows = append(rows, row{Kind: "page", Source: docs[random.Intn(2)], ID: key, Actor: "riya", At: at, Group: []string{"Field notes", "Library"}[random.Intn(2)]})
		}
	}
	rows = append(rows, row{Kind: "commit", Source: "github", ID: "rare", Actor: "riya", At: atDay(88), Group: repos[4], Label: "docs: notes"})
	rows = append(rows,
		row{Kind: "commit", Source: "github", ID: "quiet", Actor: "riya", Group: "riya/old-console", At: atDay(-30)},
		row{Kind: "repo_created", Source: "github", ID: "created", Actor: "riya", Group: repos[1], At: atDay(20)},
		row{Kind: "repo_archived", Source: "github", ID: "archived", Actor: "riya", Group: "riya/cabinet", At: atDay(175)})
	for i := range rows {
		switch rows[i].Group {
		case repos[2], repos[3]:
			rows[i].Repo = repositoryFacts{ownerType: "Organization", publicLicensed: rows[i].Group == repos[3], ownerID: rows[i].Group}
		case repos[0], repos[1], repos[4]:
			rows[i].Repo.ownerType = "User"
		}
	}
	rows = append(rows, row{Kind: "commit", Source: "github", ID: "past-org", Actor: "riya", At: atDay(-85), Group: repos[2], Repo: repositoryFacts{ownerType: "Organization", ownerID: repos[2]}})
	score := 83
	return analyze(rows, year, identities, analysisOptions{Zone: time.UTC, Chronotype: true, Labels: true, Percentile: &score, Mode: "demo", ArchiveInventoryReady: true})
}
