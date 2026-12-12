package main

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

func addWorkflowCards(list *cardList, prs, rows, pushes []row, end time.Time) {
	const (
		noReview = iota
		selfReview
		automatedReview
		unknownReviewer
		otherHuman
	)
	reviewKinds := make(map[string]int)
	for _, r := range rows {
		if r.Kind != "review" || r.Source != "github" || r.PullRequestID == "" || r.At.IsZero() || !r.At.Before(end) {
			continue
		}
		kind := otherHuman
		switch {
		case r.Actor == "":
			kind = unknownReviewer
		case r.Actor == r.Target:
			kind = selfReview
		case botPattern.MatchString(r.Actor):
			kind = automatedReview
		}
		reviewKinds[r.PullRequestID] = max(reviewKinds[r.PullRequestID], kind)
	}
	labels := [...]string{"No recorded review", "Self-review only", "Automation only", "Reviewer unavailable", "Another human"}
	var totals [len(labels)]int
	var personal, organizations int
	for _, pr := range prs {
		if pr.Source != "github" || !pr.ReviewsKnown {
			continue
		}
		totals[reviewKinds[pr.ID]]++
		switch pr.Repo.ownerType {
		case "User":
			personal++
		case "Organization":
			organizations++
		}
	}
	var items []pair
	for i := len(totals) - 1; i >= 0; i-- {
		if totals[i] > 0 {
			items = append(items, pair{labels[i], totals[i]})
		}
	}
	title := "How your PRs were reviewed"
	if totals[otherHuman] > 0 {
		title = "A second set of eyes"
	} else if totals[unknownReviewer] == 0 {
		title = "Solo in the review log"
	}
	caption := "PRs you opened, through the end of the recap"
	if personal+organizations > 0 {
		caption = fmt.Sprintf("PRs opened · %d in personal repos, %d in org repos", personal, organizations)
	}
	list.bars("workflow", title, items, caption)
	list.metric("direct_pushes", "Straight to the default branch", len(pushes), "Recorded direct pushes in the repositories checked")
}

func addComebackCard(list *cardList, current, previous []row, labels map[string]string, zone *time.Location) {
	type activity struct {
		at    time.Time
		label string
	}
	byRepo := make(map[string][]activity)
	for _, r := range previous {
		if r.Source == "github" && r.Group != "" {
			key := strings.ToLower(r.Group)
			byRepo[key] = append(byRepo[key], activity{at: r.At})
		}
	}
	for _, r := range current {
		if r.Source == "github" && r.Group != "" {
			key := strings.ToLower(r.Group)
			byRepo[key] = append(byRepo[key], activity{at: r.At, label: labels[r.Group]})
		}
	}
	day := func(t time.Time) int64 {
		y, m, d := t.In(zone).Date()
		return time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400
	}
	longest, label := 89, ""
	for _, repo := range slices.Sorted(maps.Keys(byRepo)) {
		events := byRepo[repo]
		slices.SortFunc(events, func(a, b activity) int {
			return cmp.Or(a.at.Compare(b.at), strings.Compare(a.label, b.label))
		})
		for i, event := range events {
			if i == 0 || event.label == "" {
				continue
			}
			if gap := int(day(event.at) - day(events[i-1].at)); gap > longest {
				longest, label = gap, event.label
			}
		}
	}
	if label != "" {
		list.metric("repo_comeback", "Back in the rotation", longest, "Days between your visible contributions to "+label)
	}
}
