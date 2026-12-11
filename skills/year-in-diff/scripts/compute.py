"""Derive self-only statistics and card candidates from normalized records."""

import math
import re
from collections import Counter, defaultdict

from core import year_bounds

KINDS = ("pr", "review", "commit", "ticket", "page")
MONTHS = ("Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec")
WEEKDAYS = ("Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun")
BOT = re.compile(r"^(?:copilot(?:[-_].*)?|dependabot(?:[-_].*)?)$|\[bot\]$", re.IGNORECASE)
CONVENTIONAL = re.compile(r"^([a-z]+)(?:\([^)]*\))?!?:\s", re.IGNORECASE)


def dedupe(rows):
    newest = {}
    for row in rows:
        # A Git commit can appear on the default branch of more than one repo.
        key = (row.source, row.kind, row.id)
        old = newest.get(key)
        if old is None or (row.revision or row.at) > (old.revision or old.at):
            newest[key] = row
    return list(newest.values())


def percentile(counts, members, identity):
    value = counts.get(identity, 0)
    comparison = [count for login, count in counts.items() if login in members and count > 0]
    if identity not in members or not value or not comparison:
        return None
    rank = sum(n < value for n in comparison) + 0.5 * sum(n == value for n in comparison)
    return math.floor(100 * rank / len(comparison) + 0.5)


def active_review(row, identity):
    return (row.actor and row.target and row.actor != row.target
            and identity in (row.actor, row.target)
            and not (BOT.search(row.actor) or BOT.search(row.target)))


def sort_counts(counts):
    return sorted(counts.items(), key=lambda item: (-item[1], item[0].casefold(), item[0]))


def labels_for(groups, prefix, use_labels):
    def letters(index):
        text = ""
        while index:
            index, remainder = divmod(index - 1, 26)
            text = chr(65 + remainder) + text
        return text

    return {group: group if use_labels else f"{prefix} {letters(i)}"
            for i, group in enumerate(sorted(groups), 1)}


def commit_type(row):
    match = CONVENTIONAL.match(row.label)
    return match[1].lower() if match else "other"


def share_highlights(stats):
    # Give each available source category room before filling gaps.
    fields = {"prs": "PRs opened", "merges": "PRs merged", "reviews_given": "Reviews given",
              "commits": "Commits", "tickets_done": "Tickets done", "pages": "Pages",
              "repositories": "Repositories", "reviews_received": "Reviews received",
              "tickets": "Tickets opened", "active_days": "Active days"}
    priority = ("prs", "reviews_given", "commits", "tickets_done", "pages",
                "merges", "repositories", "reviews_received", "tickets", "active_days")
    selected = [key for key in priority if stats.get(key, 0) > 0][:5]
    return [(name, stats[key]) for key, name in fields.items() if key in selected]


def analyze(records, year, identities, tz=None, *, chronotype=False, labels=False, org_percentile=None,
            mode="code-only"):
    start, end = year_bounds(year, tz)
    prior, _ = year_bounds(year - 1, tz)
    current = {kind: [] for kind in KINDS}
    previous = []
    merged, completed = [], []
    for row in dedupe(records):
        identity = identities.get(row.source)
        if not identity or row.kind not in current:
            continue
        if row.kind == "review":
            if not active_review(row, identity):
                continue
        elif row.actor != identity:
            continue
        if start <= row.at < end:
            current[row.kind].append(row)
        elif prior <= row.at < start:
            previous.append(row)
        if row.done and start <= row.done < end:
            if row.kind == "pr":
                merged.append(row)
            elif row.kind == "ticket":
                completed.append(row)
    prs, reviews, commits, tickets, docs = (current[kind] for kind in KINDS)
    given = [row for row in reviews if row.actor == identities[row.source]]
    received = [row for row in reviews if row.target == identities[row.source]]
    code = prs + given + commits

    repo_counts = Counter(row.group for row in code if row.group)
    repo_label = labels_for(repo_counts, "Repository", labels)
    work = [row for kind in (prs, given, commits, tickets, docs) for row in kind]
    seen_events = {kind: bool(items) for kind, items in current.items()}
    stats = {"prs": len(prs), "merges": len(merged), "reviews_given": len(given),
             "reviews_received": len(received), "commits": len(commits), "tickets": len(tickets),
             "tickets_done": len(completed), "pages": len(docs), "repositories": len(repo_counts)}
    cards = []

    def card(id, title, layout, **fields):
        cards.append({"id": id, "title": title, "layout": layout, **fields})

    def metric(id, title, value, unit, **fields):
        if value:
            card(id, title, "metric", value=value, unit=unit, **fields)

    def bars(id, title, items, **fields):
        if items:
            card(id, title, "bars", items=list(items), **fields)

    card("cover", f"{year} in Diff", "cover", unit="Your engineering year in review")
    if work or completed or merged or received:
        totals = [("Pull requests opened", len(prs)), ("Reviews given", len(given)),
                  ("Commits", len(commits)), ("Tickets completed", len(completed)),
                  ("Docs pages", len(docs))]
        if not any(value for _, value in totals):
            totals = [("PRs merged", len(merged)), ("Reviews received", len(received)),
                      ("Tickets opened", len(tickets))]
        bars("totals", "The year in numbers", [(name, value) for name, value in totals if value])
    if org_percentile is not None and prs:
        suffix = "th" if 11 <= org_percentile % 100 <= 13 else {1: "st", 2: "nd", 3: "rd"}.get(org_percentile % 10, "th")
        card("percentile", "Your PR percentile", "metric", value=f"{org_percentile}{suffix}",
             unit="Among active members in the selected organization", private=True)
    metric("prs", "Pull requests", len(prs), "Opened this year")
    metric("merges", "Across the finish line", len(merged), "Pull requests merged")
    metric("reviews_given", "A second pair of eyes", len(given), "Reviews you submitted")
    metric("reviews_received", "Good things get reviewed", len(received), "Reviews on your PRs")
    metric("commits", "One change at a time", len(commits), "Authored commits")
    metric("tickets", "On the board", len(tickets), "Tickets opened in your scope")
    metric("tickets_done", "Moving to done", len(completed), "Tickets completed")
    metric("docs", "Written down", len(docs), "Pages created or last edited")

    bars("top_repos", "Most visited repositories",
         [(repo_label[group], count) for group, count in sort_counts(repo_counts)[:5]])
    metric("repo_range", "Across the codebase", len(repo_counts), "Repositories you worked in")

    quarters = defaultdict(Counter)
    for row in code:
        if row.group:
            quarters[(row.at.astimezone(tz).month - 1) // 3 + 1][row.group] += 1
    leaders = [(f"Q{quarter}", repo_label[sort_counts(counts)[0][0]])
               for quarter, counts in sorted(quarters.items())]
    if len({label for _, label in leaders}) > 1:
        card("taste_shift", "Changing lanes", "list", items=leaders)

    earlier = [row for row in previous if row.kind in {"pr", "commit"}
               or (row.kind == "review" and row.actor == identities[row.source])]
    if earlier:
        earlier_repos = {row.group for row in earlier if row.group}
        if set(repo_counts) - earlier_repos:
            group = max(set(repo_counts) - earlier_repos, key=lambda key: (repo_counts[key], key))
            card("first_repo", "New on your map", "metric", value=repo_label[group],
                 unit="Active this year and absent from last year's visible activity")
        rare = [group for group in earlier_repos & repo_counts.keys() if repo_counts[group] == 1]
        if rare and len(repo_counts) > 1:
            card("deep_cut", "The deep cut", "metric", value=repo_label[min(rare)],
                 unit="One visible return visit this year")
        bars("year_over_year", "Then and now", [(str(year - 1), len(earlier)), (str(year), len(code))],
             unit="Your PRs, reviews given, and commits")
    if repo_counts and min(repo_counts.values()) == 1 and len(repo_counts) > 1:
        group = min(group for group, count in repo_counts.items() if count == 1)
        card("rare_repo", "A quick detour", "metric", value=repo_label[group],
             unit="One recorded contribution in this repository")

    sends = Counter(row.target for row in given)
    returns = Counter(row.actor for row in received)
    duet = sends.keys() & returns.keys()
    if duet:
        partner = max(duet, key=lambda login: (min(sends[login], returns[login]),
                                                sends[login] + returns[login], login))
        stats["duet"] = {"given": sends[partner], "received": returns[partner]}
        card("review_duet", "Review duet", "bars", items=[("You reviewed", sends[partner]),
              ("They reviewed yours", returns[partner])], unit="Your busiest two-way review exchange")
    overlaps = defaultdict(set)
    for row in reviews:
        if row.group:
            partner = row.target if row.actor == identities[row.source] else row.actor
            overlaps[partner].add(row.group)
    shared = max((len(groups & repo_counts.keys()) for groups in overlaps.values()), default=0)
    if shared > 1:
        metric("code_twin", "Code twin", shared, "Repositories shared with one review collaborator")

    if commits:
        types = Counter(map(commit_type, commits))
        known = {"feat", "fix", "docs", "style", "refactor", "perf", "test", "build", "ci",
                 "chore", "revert", "other"}
        safe = Counter()
        for kind, count in types.items():
            safe[kind if kind in known else "other"] += count
        stats["commit_types"] = dict(safe)
        bars("commit_mix", "The commit mix", sort_counts(safe)[:6], unit="Commit title prefixes")
        if chronotype:
            hours = [0] * 24
            for row in commits:
                hours[row.at.astimezone(tz).hour] += 1
            stats["hours"] = hours
            card("chronotype", "When you hit commit", "hist", bins=hours,
                 unit="Local hour of authored commits", private=True)
    if work:
        months = Counter(row.at.astimezone(tz).month for row in work)
        month, peak = max(months.items(), key=lambda item: (item[1], -item[0]))
        card("monthly", "A year in motion", "hist", bins=[months[i] for i in range(1, 13)],
             unit="Activity by month")
        card("peak_month", "Peak season", "metric", value=MONTHS[month - 1],
             unit=f"{peak:,} recorded contributions")
        days = Counter(row.at.astimezone(tz).date() for row in work)
        stats["active_days"] = len(days)
        metric("active_days", "Days on the record", len(days), "Days with recorded work")
        streak = run = 0
        previous_day = None
        for day in sorted(days):
            run = run + 1 if previous_day and (day - previous_day).days == 1 else 1
            streak, previous_day = max(streak, run), day
        metric("streak", "On a roll", streak, "Longest run of consecutive active days")
        weekdays = Counter(date.weekday() for date in days)
        bars("weekdays", "The week at work", [(WEEKDAYS[i], weekdays[i]) for i in range(7)],
             unit="Active days by weekday")
    for items, key, title, prefix in ((tickets + completed, "projects", "Where tickets landed", "Project"),
                                       (docs, "spaces", "Where words landed", "Space")):
        counts = Counter(row.group for row in dedupe(items) if row.group)
        display = labels_for(counts, prefix, labels)
        bars(key, title, [(display[group], count) for group, count in sort_counts(counts)[:5]])

    if any(seen_events.values()) or completed or merged:
        categories = [(len(prs) + len(commits) + len(merged), "The Builder"),
                      (len(given) + len(received), "The Reviewer"),
                      (len(tickets) + len(completed), "The Closer"), (len(docs), "The Documentarian")]
        _, archetype = max(categories, key=lambda pair: pair[0])
        card("archetype", "Your work archetype", "metric", value=archetype, unit="Based on your activity mix")
        if repo_counts:
            answer = len(repo_counts)
            options = sorted({answer, answer + 2, answer + 5})
            card("quiz", "How many repositories did you work in?", "quiz",
                 options=options, answer=options.index(answer))
        card("haiku", "A year in three lines", "poem",
             lines=["Blue light on the keys", "Small changes find their places", "Morning starts again"])
        card("share", f"{year} in Diff", "share", items=share_highlights(stats))
    else:
        card("empty", "A quiet year in the data", "cover", unit="No self activity in the connected sources")

    if org_percentile is not None:
        stats["percentile"] = org_percentile
    return {"schema": 1, "year": year, "mode": mode, "sources": sorted(identities),
            "stats": stats, "cards": cards}
