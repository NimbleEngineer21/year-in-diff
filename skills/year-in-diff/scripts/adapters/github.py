"""GitHub's authenticated viewer, search windows, and authored commit history."""

from collections import Counter
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timedelta

from core import ApiError, ProviderResult, Row, UTC, iso, stamp, week_windows, year_bounds

URL = "https://api.github.com/graphql"
VIEWER = "query { viewer { id login } }"
PAGE = "pageInfo { hasNextPage endCursor }"
AUTHOR = "author { __typename login }"
REVIEW = "id submittedAt state " + AUTHOR
PR = "id createdAt updatedAt mergedAt title repository { nameWithOwner } " + AUTHOR
PAGE_SIZE = 100


def user(item):
    actor = item.get("author") or {}
    login = actor.get("login") or ""
    if actor.get("__typename") == "Bot" and login and not login.lower().endswith("[bot]"):
        login += "[bot]"
    return login.lower()


def pull(node):
    return Row("pr", "github", node["id"], stamp(node["createdAt"]), user(node),
               node["repository"]["nameWithOwner"], node.get("title", ""),
               done=stamp(node.get("mergedAt")), revision=stamp(node["updatedAt"]))


def review(node, parent):
    if not node or not node.get("submittedAt") or node.get("state") == "PENDING":
        return None
    return Row("review", "github", node["id"], stamp(node["submittedAt"]), user(node),
               parent["repository"]["nameWithOwner"], target=user(parent),
               revision=stamp(parent["updatedAt"]))


def commit(node, group, actor):
    return Row("commit", "github", node["oid"], stamp(node["authoredDate"]), actor, group,
               node.get("messageHeadline", ""))


def pages(fetch, first=PAGE_SIZE, cursor=None):
    results = []
    while True:
        try:
            page = fetch(first, cursor)
        except ApiError as exc:
            if exc.status is not None and 500 <= exc.status <= 599 and first > 1:
                first = max(1, first // 2)
                continue
            raise
        results.extend(node for node in page.get("nodes", []) if node is not None)
        info = page["pageInfo"]
        if not info["hasNextPage"]:
            return results
        following = info["endCursor"]
        if not following or following == cursor:
            raise ApiError("GitHub returned a repeated pagination cursor.")
        cursor = following


def github_range(start, end):
    return f"{iso(start)}..{iso(end - timedelta(seconds=1))}"


def search_window(client, search, field, start, stop, node_fragment, kind="ISSUE"):
    """Split a saturated window before reading GitHub's 1,000-result slice."""
    query = (
        f"query($q:String!, $n:Int!, $c:String) {{ search(query:$q,type:{kind},first:$n,after:$c) "
        "{ issueCount nodes { " + node_fragment + " } " + PAGE + " } }"
    )

    def fetch(size, cursor):
        result = client.graphql(URL, query, {"q": f"{search} {field}:{github_range(start, stop)}",
                                           "n": size, "c": cursor}, attempts=1)["search"]
        if result["issueCount"] >= 1000:
            raise SaturatedWindow
        return result

    try:
        return pages(fetch)
    except SaturatedWindow:
        seconds = int((stop - start).total_seconds())
        if seconds <= 1:
            raise ApiError("A GitHub search window exceeded 1,000 results in one second.") from None
        middle = start + timedelta(seconds=seconds // 2)
        return (search_window(client, search, field, start, middle, node_fragment, kind) +
                search_window(client, search, field, middle, stop, node_fragment, kind))


class SaturatedWindow(Exception):
    pass


def parallel_search(client, queries, node_fragment, cache=None, scope=""):
    now = datetime.now(UTC).replace(microsecond=0)

    def window(job):
        query, field, start, stop = job
        key = f"github-v2:{scope}:{query}:{field}:{iso(start)}:{iso(stop)}:{node_fragment}"
        raw = cache.read(key, now, stop) if cache else None
        if raw is None:
            raw = search_window(client, query, field, start, stop, node_fragment)
            if cache:
                cache.write(key, raw, datetime.now(UTC))
        return raw

    with ThreadPoolExecutor(max_workers=4) as executor:
        return [node for response in executor.map(window, queries) for node in response]


def complete_reviews(client, pr_node):
    connection = pr_node["reviews"]
    result = list(connection["nodes"])
    if connection["pageInfo"]["hasNextPage"]:
        query = ("query($id:ID!,$n:Int!,$c:String){node(id:$id){... on PullRequest{"
                 "reviews(first:$n,after:$c){nodes{" + REVIEW + "} " + PAGE + "}}}}")

        def fetch(size, cursor):
            return client.graphql(URL, query, {"id": pr_node["id"], "n": size, "c": cursor},
                                  attempts=1)["node"]["reviews"]

        result.extend(pages(fetch, first=50, cursor=connection["pageInfo"]["endCursor"]))
    return [row for node in result if (row := review(node, pr_node)) is not None]


def commit_repos(client, bounds):
    query = ("query($s:DateTime!,$e:DateTime!){viewer{contributionsCollection(from:$s,to:$e){"
             "commitContributionsByRepository(maxRepositories:100){repository{nameWithOwner}}}}}")
    start, end = bounds
    response = client.graphql(URL, query, {"s": iso(start), "e": iso(end - timedelta(seconds=1))})
    return {item["repository"]["nameWithOwner"]
            for item in response["viewer"]["contributionsCollection"]["commitContributionsByRepository"]}


def repo_commits(client, name, actor, viewer_id, start, stop, cache, scope):
    owner, repo = name.split("/", 1)
    query = ("query($o:String!,$r:String!,$u:ID!,$s:GitTimestamp!,$e:GitTimestamp!,$n:Int!,$c:String){"
             "repository(owner:$o,name:$r){defaultBranchRef{target{... on Commit{"
             "history(author:{id:$u},since:$s,until:$e,first:$n,after:$c){"
             "nodes{oid authoredDate messageHeadline} " + PAGE + "}}}}}}")
    key = f"github-commits-v1:{scope}:{name}:{iso(start)}:{iso(stop)}"
    now = datetime.now(UTC)
    raw = cache.read(key, now, stop) if cache else None
    if raw is None:
        def fetch(size, cursor):
            response = client.graphql(URL, query, {"o": owner, "r": repo, "u": viewer_id,
                "s": iso(start - timedelta(days=1)), "e": iso(stop + timedelta(days=1)),
                "n": size, "c": cursor}, attempts=1).get("repository")
            branch = (response or {}).get("defaultBranchRef")
            return branch["target"]["history"] if branch else {
                "nodes": [], "pageInfo": {"hasNextPage": False}}

        raw = pages(fetch)
        if cache:
            cache.write(key, raw, now)
    return [commit(node, name, actor) for node in raw]


def reporting_windows(year, tz, today):
    return [(start, stop) for candidate in (year - 1, year)
            for start, stop in week_windows(*year_bounds(candidate, tz)) if start <= today]


def fetch(client, year, tz=None, cache=None, scope=""):
    viewer = client.graphql(URL, VIEWER)["viewer"]
    login = viewer["login"].lower()
    now = datetime.now(UTC)
    windows = reporting_windows(year, tz, now)
    first, current = year_bounds(year - 1, tz)
    history = [(first, current), year_bounds(year, tz)]
    fragment = "... on PullRequest { " + PR + " reviews(first:25){ nodes{" + REVIEW + "} " + PAGE + "} }"
    jobs = [(f"is:pr author:{login}", "created", start, stop) for start, stop in windows]
    # Review search is indexed by the PR's latest update. Include the time after a
    # historical reporting year so a later update cannot hide an in-year review.
    if first < now:
        # Keep the last window's boundary fixed so its open-window cache can be reused.
        cursor = first
        while cursor <= now:
            stop = cursor + timedelta(days=7)
            jobs.extend((f"is:pr {qualifier}:{login}", "updated", cursor, stop)
                        for qualifier in ("reviewed-by", "author"))
            cursor = stop
    nodes = parallel_search(client, jobs, fragment, cache, scope)
    newest = {}
    for node in nodes:
        old = newest.get(node["id"])
        if old is None or stamp(node["updatedAt"]) >= stamp(old["updatedAt"]):
            newest[node["id"]] = node

    with ThreadPoolExecutor(max_workers=4) as executor:
        review_lists = list(executor.map(lambda node: complete_reviews(client, node), newest.values()))
        commit_jobs = [(name, bounds) for bounds in history if bounds[0] < now
                       for name in sorted(commit_repos(client, bounds))]
        commit_lists = list(executor.map(
            lambda job: repo_commits(client, job[0], login, viewer["id"], *job[1], cache, scope), commit_jobs))
    rows = [pull(node) for node in newest.values() if user(node) == login]
    rows.extend(row for batch in review_lists + commit_lists for row in batch)
    return ProviderResult(login, rows)


def organization_population(client, org, year, tz=None):
    from re import fullmatch

    if not fullmatch(r"[A-Za-z0-9](?:[A-Za-z0-9-]{0,37}[A-Za-z0-9])?", org):
        raise ValueError("Enter a GitHub organization login.")
    query = ("query($org:String!,$n:Int!,$c:String){organization(login:$org){"
             "membersWithRole(first:$n,after:$c){nodes{login} " + PAGE + "}}}")

    def fetch_members(size, cursor):
        group = client.graphql(URL, query, {"org": org, "n": size, "c": cursor},
                               attempts=1)["organization"]
        if group is None:
            raise ApiError("GitHub organization membership is unavailable.")
        return group["membersWithRole"]

    members = {row["login"].lower() for row in pages(fetch_members)}
    start, stop = year_bounds(year, tz)
    now = datetime.now(UTC)
    jobs = [(f"is:pr org:{org}", "created", a, b) for a, b in week_windows(start, stop) if a <= now]
    nodes = parallel_search(client, jobs, "... on PullRequest { id " + AUTHOR + " }")
    counts = Counter(user(node) for node in {node["id"]: node for node in nodes}.values())
    return counts, members
