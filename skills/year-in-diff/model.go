package main

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type row struct {
	Kind, Source, ID, Actor, Group, Label, Target string
	PullRequestID                                 string
	At, Done, Revision                            time.Time
	Repo                                          repositoryFacts
	ReviewsKnown                                  bool
}

type result struct {
	Identity              string
	Rows                  []row
	ArchiveInventoryReady bool
}

type pair [2]any

type card struct {
	ID      string    `json:"id"`
	Title   string    `json:"title"`
	Layout  string    `json:"layout"`
	Unit    string    `json:"unit,omitempty"`
	Value   any       `json:"value,omitempty"`
	Items   []pair    `json:"items,omitempty"`
	Bins    []float64 `json:"bins,omitempty"`
	Lines   []string  `json:"lines,omitempty"`
	Options []any     `json:"options,omitempty"`
	Answer  *int      `json:"answer,omitempty"`
	Quip    string    `json:"quip,omitempty"`
	Private bool      `json:"private,omitempty"`
	Theme   *int      `json:"theme,omitempty"`
	Motif   *int      `json:"motif,omitempty"`
}

type summary struct {
	Schema      int            `json:"schema"`
	Year        int            `json:"year"`
	Mode        string         `json:"mode"`
	Sources     []string       `json:"sources"`
	Stats       map[string]any `json:"stats"`
	Cards       []card         `json:"cards"`
	Unavailable []string       `json:"unavailable_sources,omitempty"`
}

type analysisOptions struct {
	Zone                  *time.Location
	Chronotype, Labels    bool
	Percentile            *int
	ArchiveInventoryReady bool
	Mode                  string
}

func yearBounds(year int, loc *time.Location) (time.Time, time.Time) {
	return time.Date(year, 1, 1, 0, 0, 0, 0, loc).UTC(), time.Date(year+1, 1, 1, 0, 0, 0, 0, loc).UTC()
}

func between(t, start, end time.Time) bool {
	return !t.Before(start) && t.Before(end)
}

func revision(r row) time.Time {
	if r.Revision.IsZero() {
		return r.At
	}
	return r.Revision
}

func dedupe(rows []row) []row {
	type key struct{ source, kind, id string }
	seen := make(map[key]int)
	var unique []row
	for _, r := range rows {
		k := key{r.Source, r.Kind, r.ID}
		i, seenBefore := seen[k]
		if !seenBefore {
			seen[k] = len(unique)
			unique = append(unique, r)
		} else if revision(r).After(revision(unique[i])) {
			unique[i] = r
		}
	}
	return unique
}

var botPattern = regexp.MustCompile(`(?i)^(copilot|dependabot)([-_].*)?$|\[bot\]$`)
var commitPattern = regexp.MustCompile(`(?i)^([a-z]+)(\([^)]*\))?!?:\s`)

func isSelf(r row, viewer string) bool {
	if viewer == "" {
		return false
	}
	if r.Kind != "review" {
		return r.Actor == viewer
	}
	return r.Actor != "" && r.Target != "" && r.Actor != r.Target &&
		(r.Actor == viewer || r.Target == viewer) && !botPattern.MatchString(r.Actor) && !botPattern.MatchString(r.Target)
}

func counts(rows []row) map[string]int {
	m := make(map[string]int)
	for _, r := range rows {
		if r.Group != "" {
			m[r.Group]++
		}
	}
	return m
}

func ranked(m map[string]int) []string {
	keys := slices.Collect(maps.Keys(m))
	folded := make(map[string]string, len(keys))
	for _, key := range keys {
		folded[key] = foldLabel(key)
	}
	slices.SortFunc(keys, func(a, b string) int {
		return cmp.Or(cmp.Compare(m[b], m[a]), strings.Compare(folded[a], folded[b]), strings.Compare(a, b))
	})
	return keys
}

func numberedLabel(index int, prefix string) string {
	var alphabet string
	for index++; index != 0; index = (index - 1) / 26 {
		alphabet = string(rune('A'+(index-1)%26)) + alphabet
	}
	return prefix + " " + alphabet
}

func groups(m map[string]int, prefix string, reveal bool) map[string]string {
	labels := make(map[string]string)
	for i, name := range slices.Sorted(maps.Keys(m)) {
		labels[name] = numberedLabel(i, prefix)
		if reveal {
			labels[name] = name
		}
	}
	return labels
}

func rankedPairs(m map[string]int, labels map[string]string, limit int) []pair {
	keys := ranked(m)
	var out []pair
	for _, key := range keys[:min(limit, len(keys))] {
		name := key
		if labels != nil {
			name = labels[key]
		}
		out = append(out, pair{name, m[key]})
	}
	return out
}

func percentile(counts map[string]int, members map[string]bool, login string) *int {
	target := counts[login]
	if !members[login] || target == 0 {
		return nil
	}
	population, rank := 0, 0
	for who, n := range counts {
		if !members[who] || n <= 0 {
			continue
		}
		population++
		if n < target {
			rank += 2
		} else if n == target {
			rank++
		}
	}
	score := (100*rank + population) / (2 * population)
	return &score
}

func ordinal(n int) string {
	suffix := "th"
	if n%100 < 11 || n%100 > 13 {
		if one := map[int]string{1: "st", 2: "nd", 3: "rd"}[n%10]; one != "" {
			suffix = one
		}
	}
	return strconv.Itoa(n) + suffix
}

type metricDef struct{ Key, Label string }

func highlightPairs(stats map[string]any) []pair {
	primary := []metricDef{{"prs", "PRs opened"}, {"reviews_given", "Reviews given"}, {"commits", "Commits"}, {"tickets_done", "Tickets done"}, {"pages", "Pages"}}
	more := []metricDef{{"merges", "PRs merged"}, {"repositories", "Repositories"}, {"reviews_received", "Reviews received"}, {"tickets", "Tickets opened"}, {"active_days", "Active days"}, {"repositories_created", "Repos created"}, {"repositories_archived", "Repos archived"}}
	var list []pair
	for _, item := range append(primary, more...) {
		if n, ok := stats[item.Key].(int); ok && n > 0 && len(list) < 5 {
			list = append(list, pair{item.Label, n})
		}
	}
	if i := slices.IndexFunc(list, func(p pair) bool { return p[0] == "PRs merged" }); i > 0 {
		merged := list[i]
		position := 0
		if list[0][0] == "PRs opened" {
			position = 1
		}
		list = slices.Insert(slices.Delete(list, i, i+1), position, merged)
	}
	return list
}

type cardList []card

func (list *cardList) add(c card) { *list = append(*list, c) }

func (list *cardList) metric(id, title string, n int, unit string) {
	if n > 0 {
		list.add(card{ID: id, Title: title, Layout: "metric", Value: n, Unit: unit})
	}
}

func (list *cardList) bars(id, title string, items []pair, unit string) {
	if len(items) > 0 {
		list.add(card{ID: id, Title: title, Layout: "bars", Items: items, Unit: unit})
	}
}

func analyze(rows []row, year int, identities map[string]string, opt analysisOptions) summary {
	if opt.Zone == nil {
		opt.Zone = time.Local
	}
	start, end := yearBounds(year, opt.Zone)
	prior, _ := yearBounds(year-1, opt.Zone)
	current := make(map[string][]row)
	var earlier, merged, completed, archived []row
	rows = dedupe(rows)
	for _, r := range rows {
		viewer := identities[r.Source]
		if !isSelf(r, viewer) {
			continue
		}
		if r.Kind == "repo_archived" {
			archived = append(archived, r)
			continue
		}
		if between(r.At, start, end) {
			current[r.Kind] = append(current[r.Kind], r)
		} else if between(r.At, prior, start) {
			if r.Kind == "pr" || r.Kind == "commit" || r.Kind == "review" && r.Actor == viewer {
				earlier = append(earlier, r)
			}
		}
		if between(r.Done, start, end) {
			switch r.Kind {
			case "pr":
				merged = append(merged, r)
			case "ticket":
				completed = append(completed, r)
			}
		}
	}
	prs, reviews, commits, tickets, docs := current["pr"], current["review"], current["commit"], current["ticket"], current["page"]
	var give, receive []row
	for _, r := range reviews {
		if r.Actor == identities[r.Source] {
			give = append(give, r)
		} else {
			receive = append(receive, r)
		}
	}
	code := slices.Concat(prs, give, commits)
	work := slices.Concat(code, tickets, docs)
	repos := counts(code)
	stats := map[string]any{"prs": len(prs), "merges": len(merged), "reviews_given": len(give),
		"reviews_received": len(receive), "commits": len(commits), "tickets": len(tickets),
		"tickets_done": len(completed), "pages": len(docs), "repositories": len(repos)}
	title := fmt.Sprintf("%d in Diff", year)
	list := cardList{{ID: "cover", Title: title, Layout: "cover", Unit: "Your engineering year in review"}}
	if opt.Percentile != nil {
		stats["percentile"] = *opt.Percentile
	}
	addRepositorySignals(&list, stats, code, earlier, merged, current["repo_created"], archived, identities["github"], start, end, opt.ArchiveInventoryReady)
	addWorkflowCards(&list, prs, rows, current["direct_push"], end)
	if len(work)+len(completed)+len(merged)+len(receive) == 0 {
		hasLifecycle := len(list) > 1
		addRepositoryCards(&list, code, earlier, repos, year, opt)
		if !hasLifecycle {
			list.add(card{ID: "empty", Title: "A quiet year in the data", Layout: "cover", Unit: "No self activity in the connected sources"})
		} else if highlights := highlightPairs(stats); len(highlights) > 0 {
			list.add(card{ID: "share", Title: title, Layout: "share", Items: highlights})
		}
		return summary{Schema: 1, Year: year, Mode: opt.Mode, Sources: slices.Sorted(maps.Keys(identities)), Stats: stats, Cards: list}
	}
	headlines := []pair{{"Pull requests opened", len(prs)}, {"Reviews given", len(give)}, {"Commits", len(commits)},
		{"Tickets completed", len(completed)}, {"Docs pages", len(docs)}}
	items := slices.DeleteFunc(headlines, func(p pair) bool { return p[1] == 0 })
	if len(items) == 0 {
		items = slices.DeleteFunc([]pair{{"PRs merged", len(merged)}, {"Reviews received", len(receive)}, {"Tickets opened", len(tickets)}}, func(p pair) bool { return p[1] == 0 })
	}
	list.bars("totals", "The year in numbers", items, "")
	if opt.Percentile != nil && len(prs) > 0 {
		n := *opt.Percentile
		list.add(card{ID: "percentile", Title: "Your PR percentile", Layout: "metric", Value: ordinal(n), Unit: "Among active members in the selected organization", Private: true})
	}
	for _, m := range []struct{ id, title, unit string }{
		{"prs", "Pull requests", "Opened this year"}, {"merges", "Across the finish line", "Pull requests merged"},
		{"reviews_given", "A second pair of eyes", "Reviews you submitted"}, {"reviews_received", "Good things get reviewed", "Reviews on your PRs"},
		{"commits", "One change at a time", "Authored commits"}, {"tickets", "On the board", "Tickets opened in your scope"},
		{"tickets_done", "Moving to done", "Tickets completed"}, {"pages", "Written down", "Pages created or last edited"},
	} {
		id := m.id
		if id == "pages" {
			id = "docs"
		}
		list.metric(id, m.title, stats[m.id].(int), m.unit)
	}
	addRepositoryCards(&list, code, earlier, repos, year, opt)
	addReviewCards(&list, stats, give, receive, repos)
	addTimeCards(&list, stats, commits, work, opt)
	for _, group := range []struct {
		rows              []row
		id, title, prefix string
	}{
		{slices.Concat(tickets, completed), "projects", "Where tickets landed", "Project"},
		{docs, "spaces", "Where words landed", "Space"},
	} {
		c := counts(dedupe(group.rows))
		list.bars(group.id, group.title, rankedPairs(c, groups(c, group.prefix, opt.Labels), 5), "")
	}
	names := []string{"The Builder", "The Reviewer", "The Closer", "The Documentarian"}
	mix := []int{len(prs) + len(commits) + len(merged), len(reviews), len(tickets) + len(completed), len(docs)}
	list.add(card{ID: "archetype", Title: "Your work archetype", Layout: "metric", Value: names[slices.Index(mix, slices.Max(mix))], Unit: "Based on your activity mix"})
	if n := len(repos); n > 0 {
		list.add(card{ID: "quiz", Title: "How many repositories did you work in?", Layout: "quiz", Options: []any{n, n + 2, n + 5}, Answer: intPointer(0)})
	}
	list.add(card{ID: "haiku", Title: "A year in three lines", Layout: "poem", Lines: []string{"Blue light on the keys", "Small changes find their places", "Morning starts again"}})
	if highlights := highlightPairs(stats); len(highlights) > 0 {
		list.add(card{ID: "share", Title: title, Layout: "share", Items: highlights})
	}
	return summary{Schema: 1, Year: year, Mode: opt.Mode, Sources: slices.Sorted(maps.Keys(identities)), Stats: stats, Cards: list}
}

func addRepositoryCards(list *cardList, code, earlier []row, repos map[string]int, year int, opt analysisOptions) {
	label := groups(repos, "Repository", opt.Labels)
	addComebackCard(list, code, earlier, label, opt.Zone)
	list.bars("top_repos", "Most visited repositories", rankedPairs(repos, label, 5), "")
	list.metric("repo_range", "Across the codebase", len(repos), "Repositories you worked in")
	quarterCounts := [4]map[string]int{{}, {}, {}, {}}
	for _, r := range code {
		if r.Group != "" {
			quarterCounts[(int(r.At.In(opt.Zone).Month())-1)/3][r.Group]++
		}
	}
	var leaders []pair
	unique := map[string]bool{}
	for i, q := range quarterCounts {
		if names := ranked(q); len(names) > 0 {
			leaders = append(leaders, pair{fmt.Sprintf("Q%d", i+1), label[names[0]]})
			unique[names[0]] = true
		}
	}
	if len(unique) > 1 {
		list.add(card{ID: "taste_shift", Title: "Changing lanes", Layout: "list", Items: leaders})
	}
	before := counts(earlier)
	if len(earlier) > 0 {
		newest, deepCut := "", ""
		for _, name := range slices.Sorted(maps.Keys(repos)) {
			if before[name] == 0 && repos[name] >= repos[newest] {
				newest = name
			}
			if deepCut == "" && before[name] > 0 && repos[name] == 1 {
				deepCut = name
			}
		}
		if newest != "" {
			list.add(card{ID: "first_repo", Title: "New on your map", Layout: "metric", Value: label[newest], Unit: "Active this year and absent from last year's visible activity"})
		}
		if deepCut != "" && len(repos) > 1 {
			list.add(card{ID: "deep_cut", Title: "The deep cut", Layout: "metric", Value: label[deepCut], Unit: "One visible return visit this year"})
		}
		list.bars("year_over_year", "Then and now", []pair{{strconv.Itoa(year - 1), len(earlier)}, {strconv.Itoa(year), len(code)}}, "Your PRs, reviews given, and commits")
	}
	if len(repos) > 1 {
		for _, name := range slices.Sorted(maps.Keys(repos)) {
			if repos[name] == 1 {
				list.add(card{ID: "rare_repo", Title: "A quick detour", Layout: "metric", Value: label[name], Unit: "One recorded contribution in this repository"})
				break
			}
		}
	}
}

func addReviewCards(list *cardList, stats map[string]any, give, receive []row, repos map[string]int) {
	given, received := map[string]int{}, map[string]int{}
	collab := map[string]map[string]bool{}
	record := func(who, repo string) {
		if repo == "" || repos[repo] == 0 {
			return
		}
		if collab[who] == nil {
			collab[who] = map[string]bool{}
		}
		collab[who][repo] = true
	}
	for _, r := range give {
		given[r.Target]++
		record(r.Target, r.Group)
	}
	for _, r := range receive {
		received[r.Actor]++
		record(r.Actor, r.Group)
	}
	var partner string
	for who, g := range given {
		r := received[who]
		if r == 0 {
			continue
		}
		if cmp.Or(cmp.Compare(min(g, r), min(given[partner], received[partner])), cmp.Compare(g+r, given[partner]+received[partner]), strings.Compare(who, partner)) > 0 {
			partner = who
		}
	}
	if partner != "" {
		stats["duet"] = map[string]int{"given": given[partner], "received": received[partner]}
		list.bars("review_duet", "Review duet", []pair{{"You reviewed", given[partner]}, {"They reviewed yours", received[partner]}}, "Your busiest two-way review exchange")
	}
	overlap := 0
	for _, rs := range collab {
		overlap = max(overlap, len(rs))
	}
	if overlap > 1 {
		list.metric("code_twin", "Code twin", overlap, "Repositories shared with one review collaborator")
	}
}

func addTimeCards(list *cardList, stats map[string]any, commits, work []row, opt analysisOptions) {
	if len(commits) > 0 {
		types := map[string]int{}
		hours := make([]int, 24)
		for _, r := range commits {
			kind := "other"
			if m := commitPattern.FindStringSubmatch(r.Label); len(m) > 0 {
				switch strings.ToLower(m[1]) {
				case "feat", "fix", "docs", "style", "refactor", "perf", "test", "build", "ci", "chore", "revert":
					kind = strings.ToLower(m[1])
				}
			}
			types[kind]++
			hours[r.At.In(opt.Zone).Hour()]++
		}
		stats["commit_types"] = types
		list.bars("commit_mix", "The commit mix", rankedPairs(types, nil, 6), "Commit title prefixes")
		if opt.Chronotype {
			stats["hours"] = hours
			list.add(card{ID: "chronotype", Title: "When you hit commit", Layout: "hist", Bins: floatBins(hours), Unit: "Local hour of authored commits", Private: true})
		}
	}
	if len(work) == 0 {
		return
	}
	months := make([]int, 12)
	days := map[time.Time]bool{}
	for _, r := range work {
		y, m, d := r.At.In(opt.Zone).Date()
		months[int(m)-1]++
		days[time.Date(y, m, d, 0, 0, 0, 0, time.UTC)] = true
	}
	stats["active_days"] = len(days)
	list.add(card{ID: "monthly", Title: "A year in motion", Layout: "hist", Bins: floatBins(months), Unit: "Activity by month"})
	peak := slices.Max(months)
	m := time.Month(slices.Index(months, peak) + 1)
	list.add(card{ID: "peak_month", Title: "Peak season", Layout: "metric", Value: m.String()[:3], Unit: groupedCount(peak) + " recorded contributions"})
	list.metric("active_days", "Days on the record", len(days), "Days with recorded work")
	ordered := slices.Collect(maps.Keys(days))
	slices.SortFunc(ordered, func(a, b time.Time) int { return a.Compare(b) })
	streak, run := 0, 0
	var last time.Time
	week := [7]int{}
	for _, d := range ordered {
		if d.Sub(last) == 24*time.Hour {
			run++
		} else {
			run = 1
		}
		streak, last = max(streak, run), d
		week[(int(d.Weekday())+6)%7]++
	}
	list.metric("streak", "On a roll", streak, "Longest run of consecutive active days")
	items := make([]pair, 0, 7)
	for i, n := range week {
		items = append(items, pair{time.Weekday((i + 1) % 7).String()[:3], n})
	}
	list.bars("weekdays", "The week at work", items, "Active days by weekday")
}

func intPointer(n int) *int { return &n }

func floatBins(ints []int) []float64 {
	bins := make([]float64, len(ints))
	for i, n := range ints {
		bins[i] = float64(n)
	}
	return bins
}

func groupedCount(n int) string {
	s := strconv.Itoa(n)
	var text strings.Builder
	for i, ch := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			text.WriteByte(',')
		}
		text.WriteRune(ch)
	}
	return text.String()
}
