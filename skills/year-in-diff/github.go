package main

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
)

const ghURL = "https://api.github.com/graphql"
const ghViewer = "query { viewer { id login } }"
const pageInfo = "pageInfo { hasNextPage endCursor }"
const ghAuthor = "author { __typename login }"
const ghReview = "id submittedAt state " + ghAuthor
const ghRepo = "nameWithOwner owner { __typename id } visibility licenseInfo { spdxId } defaultBranchRef { name }"
const ghPR = "id createdAt updatedAt mergedAt title repository { " + ghRepo + " } " + ghAuthor

func ghActor(n object) string {
	login := strings.ToLower(str(n, "author", "login"))
	if str(n, "author", "__typename") == "Bot" && login != "" && !strings.HasSuffix(login, "[bot]") {
		login += "[bot]"
	}
	return login
}
func ghPull(n object) row {
	return row{Kind: "pr", Source: "github", ID: str(n, "id"), At: instant(n, "createdAt"), Actor: ghActor(n),
		Group: str(n, "repository", "nameWithOwner"), Repo: githubRepository(asObject(n["repository"])), Label: str(n, "title"), Done: instant(n, "mergedAt"), Revision: instant(n, "updatedAt"), ReviewsKnown: true}
}
func ghReviewRow(n, pr object) row {
	return row{Kind: "review", Source: "github", ID: str(n, "id"), At: instant(n, "submittedAt"),
		PullRequestID: str(pr, "id"), Actor: ghActor(n), Target: ghActor(pr), Group: str(pr, "repository", "nameWithOwner"), Repo: githubRepository(asObject(pr["repository"])), Revision: instant(pr, "updatedAt")}
}
func ghCommit(n object, repo, login string) row {
	return row{Kind: "commit", Source: "github", ID: str(n, "oid"), At: instant(n, "authoredDate"), Actor: login, Group: repo, Label: str(n, "messageHeadline")}
}
func ghIssue(n object, viewer string) row {
	return row{Kind: "ticket", Source: "github-issues", ID: str(n, "id"), At: instant(n, "createdAt"), Actor: viewer,
		Group: str(n, "repository", "nameWithOwner"), Label: str(n, "title"), Done: instant(n, "closedAt"), Revision: instant(n, "updatedAt")}
}

func ghPages(first int, cursor any, fetch func(int, any) (object, error)) ([]object, error) {
	seen := map[string]bool{}
	var all []object
	for {
		res, err := fetch(first, cursor)
		if err != nil {
			var status *apiError
			if errors.As(err, &status) && status.Status >= 500 && first > 1 {
				first = max(1, first/2)
				continue
			}
			return nil, err
		}
		if res == nil {
			return nil, errors.New("GitHub returned an empty connection")
		}
		all = append(all, objects(res["nodes"])...)
		if !asBool(field(res, "pageInfo", "hasNextPage")) {
			return all, nil
		}
		next := str(res, "pageInfo", "endCursor")
		if err = forward(next, seen); err != nil {
			return nil, err
		}
		cursor = next
	}
}

type ghJob struct {
	query, field string
	window
}

var saturated = errors.New("GitHub search exceeded 1000 results")

func ghSearch(a *api, job ghJob, fragment string) ([]object, error) {
	q := "query($q:String!,$n:Int!,$c:String){search(query:$q,type:ISSUE,first:$n,after:$c){issueCount nodes{" + fragment + "} " + pageInfo + "}}"
	nodes, err := ghPages(100, nil, func(n int, c any) (object, error) {
		filter := fmt.Sprintf("%s %s:%s..%s", job.query, job.field, iso(job.start), iso(job.end.Add(-time.Second)))
		data, err := a.graphql(ghURL, q, object{"q": filter, "n": n, "c": c}, 1)
		if err != nil {
			return nil, err
		}
		page := asObject(data["search"])
		if number(page["issueCount"]) >= 1000 {
			return nil, saturated
		}
		return page, nil
	})
	if !errors.Is(err, saturated) {
		return nodes, err
	}
	seconds := int64(job.end.Sub(job.start) / time.Second)
	if seconds <= 1 {
		return nil, saturated
	}
	mid := job.start.Add(time.Duration(seconds/2) * time.Second)
	left, right := job, job
	left.end, right.start = mid, mid
	aRows, err := ghSearch(a, left, fragment)
	if err != nil {
		return nil, err
	}
	bRows, err := ghSearch(a, right, fragment)
	return append(aRows, bRows...), err
}

// Each job has its own slot, so concurrent retrieval preserves stable ordering.
func fourWorkers[T any, R any](jobs []T, work func(T) (R, error)) ([]R, error) {
	results := make([]R, len(jobs))
	problems := make([]error, len(jobs))
	var wg sync.WaitGroup
	for worker := range min(4, len(jobs)) {
		wg.Add(1)
		go func(offset int) {
			defer wg.Done()
			for i := offset; i < len(jobs); i += 4 {
				results[i], problems[i] = work(jobs[i])
				if problems[i] != nil {
					return
				}
			}
		}(worker)
	}
	wg.Wait()
	return results, errors.Join(problems...)
}

func ghSearchAll(a *api, jobs []ghJob, fragment string, cache responseCache) ([]object, error) {
	out, err := fourWorkers(jobs, func(job ghJob) ([]object, error) {
		key := "search-v1:" + job.query + ":" + job.field + ":" + iso(job.start) + ":" + iso(job.end) + ":" + fragment
		if rows, ok := cache.get(key, time.Now(), job.end); ok {
			return rows, nil
		}
		rows, err := ghSearch(a, job, fragment)
		if err == nil {
			err = cache.save(key, rows, time.Now())
		}
		return rows, err
	})
	var rows []object
	for _, batch := range out {
		rows = append(rows, batch...)
	}
	return rows, err
}

func ghReviewRows(a *api, pr object) ([]row, error) {
	reviews := asObject(pr["reviews"])
	items := objects(reviews["nodes"])
	if asBool(field(reviews, "pageInfo", "hasNextPage")) {
		q := "query($id:ID!,$n:Int!,$c:String){node(id:$id){... on PullRequest{reviews(first:$n,after:$c){nodes{" + ghReview + "} " + pageInfo + "}}}}"
		rest, err := ghPages(50, str(reviews, "pageInfo", "endCursor"), func(n int, c any) (object, error) {
			data, err := a.graphql(ghURL, q, object{"id": str(pr, "id"), "n": n, "c": c}, 1)
			return asObject(field(data, "node", "reviews")), err
		})
		if err != nil {
			return nil, err
		}
		items = append(items, rest...)
	}
	var rows []row
	for _, node := range items {
		r := ghReviewRow(node, pr)
		if str(node, "state") != "PENDING" && !r.At.IsZero() {
			rows = append(rows, r)
		}
	}
	return rows, nil
}

type commitJob struct {
	name string
	window
	facts repositoryFacts
}

func ghCommitRepos(a *api, w window) ([]object, error) {
	q := "query($s:DateTime!,$e:DateTime!){viewer{contributionsCollection(from:$s,to:$e){commitContributionsByRepository(maxRepositories:100){repository{" + ghRepo + "}}}}}"
	r, err := a.graphql(ghURL, q, object{"s": iso(w.start), "e": iso(w.end.Add(-time.Second))}, 2)
	return objects(field(r, "viewer", "contributionsCollection", "commitContributionsByRepository")), err
}
func ghRepoCommits(a *api, job commitJob, viewerID, login string, cache responseCache) ([]row, error) {
	key := "commits-v1:" + job.name + ":" + iso(job.start) + ":" + iso(job.end)
	nodes, cached := cache.get(key, time.Now(), job.end)
	if !cached {
		org, repo, ok := strings.Cut(job.name, "/")
		if !ok {
			return nil, errors.New("GitHub returned an invalid repository name")
		}
		q := "query($o:String!,$r:String!,$u:ID!,$s:GitTimestamp!,$e:GitTimestamp!,$n:Int!,$c:String){repository(owner:$o,name:$r){defaultBranchRef{target{... on Commit{history(author:{id:$u},since:$s,until:$e,first:$n,after:$c){nodes{oid authoredDate messageHeadline} " + pageInfo + "}}}}}}"
		var err error
		nodes, err = ghPages(100, nil, func(n int, c any) (object, error) {
			data, err := a.graphql(ghURL, q, object{"o": org, "r": repo, "u": viewerID, "s": iso(job.start.AddDate(0, 0, -1)), "e": iso(job.end.AddDate(0, 0, 1)), "n": n, "c": c}, 1)
			if err != nil {
				return nil, err
			}
			if field(data, "repository", "defaultBranchRef") == nil {
				return object{}, nil
			}
			return asObject(field(data, "repository", "defaultBranchRef", "target", "history")), nil
		})
		if err != nil {
			return nil, err
		}
		if err = cache.save(key, nodes, time.Now()); err != nil {
			return nil, err
		}
	}
	var rows []row
	for _, node := range nodes {
		r := ghCommit(node, job.name, login)
		r.Repo = job.facts
		rows = append(rows, r)
	}
	return rows, nil
}

func ghConnection(a *api, year int, loc *time.Location, cache responseCache, issues bool) (result, error) {
	data, err := a.graphql(ghURL, ghViewer, nil, 2)
	if err != nil {
		return result{}, err
	}
	login := strings.ToLower(str(data, "viewer", "login"))
	if login == "" {
		return result{}, errors.New("GitHub did not identify the viewer")
	}
	viewerID := str(data, "viewer", "id")
	start, end := yearBounds(year, loc)
	prior, _ := yearBounds(year-1, loc)
	now := time.Now().UTC()
	var jobs []ghJob
	windows := append(weeks(prior, start), weeks(start, end)...)
	if issues {
		for _, w := range windows {
			if w.start.After(now) {
				continue
			}
			for _, who := range []string{"author", "assignee"} {
				for _, field := range []string{"created", "closed"} {
					jobs = append(jobs, ghJob{"is:issue " + who + ":" + login, field, w})
				}
			}
		}
		nodes, err := ghSearchAll(a, jobs, "... on Issue { id title createdAt closedAt updatedAt repository { nameWithOwner } }", cache)
		if err != nil {
			return result{}, err
		}
		out := result{Identity: login}
		for _, n := range nodes {
			out.Rows = append(out.Rows, ghIssue(n, login))
		}
		return out, nil
	}
	for _, w := range windows {
		if !w.start.After(now) {
			jobs = append(jobs, ghJob{"is:pr author:" + login, "created", w})
		}
	}
	for t := prior; !t.After(now); t = t.AddDate(0, 0, 7) {
		w := window{t, t.AddDate(0, 0, 7)}
		for _, role := range []string{"reviewed-by", "author"} {
			jobs = append(jobs, ghJob{"is:pr " + role + ":" + login, "updated", w})
		}
	}
	fragment := "... on PullRequest { " + ghPR + " reviews(first:25){nodes{" + ghReview + "} " + pageInfo + "} }"
	nodes, err := ghSearchAll(a, jobs, fragment, cache)
	if err != nil {
		return result{}, err
	}
	latest := map[string]int{}
	var prs []object
	for _, n := range nodes {
		i, exists := latest[str(n, "id")]
		if !exists {
			latest[str(n, "id")] = len(prs)
			prs = append(prs, n)
		} else if !instant(n, "updatedAt").Before(instant(prs[i], "updatedAt")) {
			prs[i] = n
		}
	}
	out := result{Identity: login}
	for _, pr := range prs {
		if ghActor(pr) == login {
			out.Rows = append(out.Rows, ghPull(pr))
		}
	}
	reviews, err := fourWorkers(prs, func(pr object) ([]row, error) { return ghReviewRows(a, pr) })
	if err != nil {
		return result{}, err
	}
	for _, list := range reviews {
		out.Rows = append(out.Rows, list...)
	}
	var commitJobs []commitJob
	for _, w := range []window{{prior, start}, {start, end}} {
		if w.start.After(now) {
			continue
		}
		repos, err := ghCommitRepos(a, w)
		if err != nil {
			return result{}, err
		}
		for _, repo := range repos {
			commitJobs = append(commitJobs, commitJob{str(repo, "repository", "nameWithOwner"), w, githubRepository(asObject(repo["repository"]))})
		}
	}
	commits, err := fourWorkers(commitJobs, func(job commitJob) ([]row, error) { return ghRepoCommits(a, job, viewerID, login, cache) })
	if err != nil {
		return result{}, err
	}
	for _, list := range commits {
		out.Rows = append(out.Rows, list...)
	}
	lifecycle, archivesReady := ghRepositoryLifecycle(a, login, start, end)
	out.Rows = append(out.Rows, lifecycle...)
	out.ArchiveInventoryReady = archivesReady
	out.Rows = append(out.Rows, ghDirectPushes(a, login, out.Rows, window{start, end})...)
	return out, nil
}

var orgName = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,37}[A-Za-z0-9])?$`)

func orgRank(a *api, org, viewer string, year int, loc *time.Location) (*int, error) {
	if !orgName.MatchString(org) {
		return nil, errors.New("enter a valid GitHub organization login")
	}
	q := "query($org:String!,$n:Int!,$c:String){organization(login:$org){membersWithRole(first:$n,after:$c){nodes{login} " + pageInfo + "}}}"
	members, err := ghPages(100, nil, func(n int, c any) (object, error) {
		data, err := a.graphql(ghURL, q, object{"org": org, "n": n, "c": c}, 1)
		return asObject(field(data, "organization", "membersWithRole")), err
	})
	if err != nil {
		return nil, err
	}
	eligible := map[string]bool{}
	for _, m := range members {
		eligible[strings.ToLower(str(m, "login"))] = true
	}
	start, end := yearBounds(year, loc)
	var jobs []ghJob
	for _, w := range weeks(start, end) {
		if !w.start.After(time.Now()) {
			jobs = append(jobs, ghJob{"is:pr org:" + org, "created", w})
		}
	}
	// The population is never written to disk or put into the summary.
	records, err := ghSearchAll(a, jobs, "... on PullRequest { id "+ghAuthor+" }", responseCache{})
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	seen := map[string]bool{}
	for _, n := range records {
		id, who := str(n, "id"), ghActor(n)
		if !seen[id] && eligible[who] && !botPattern.MatchString(who) {
			counts[who]++
			seen[id] = true
		}
	}
	return percentile(counts, eligible, viewer), nil
}
