"""A deterministic synthetic dataset with no account data or network calls."""

from datetime import datetime, timedelta
from random import Random

from compute import analyze
from core import Row, UTC

GITHUB = "github"
IDENTITIES = {GITHUB: "riya", "jira": "riya", "linear": "riya",
              "confluence": "riya", "notion": "riya", "github-issues": "riya"}
REPOS = ("paper-kite", "violet-api", "north-star", "relay", "map-room")


def summary(year, seed=43):
    random = Random(seed)
    start = datetime(year, 1, 1, tzinfo=UTC)
    rows = [Row("commit", GITHUB, "past-1", start - timedelta(days=54), "riya", "paper-kite"),
            Row("commit", GITHUB, "past-2", start - timedelta(days=12), "riya", "map-room")]
    for i in range(426):
        day = random.randrange(350)
        at = start + timedelta(days=day, hours=random.choice([9, 10, 12, 14, 14, 15, 17, 20]))
        group = random.choice(REPOS[:3]) if i % 5 else REPOS[day // 80 if day < 320 else 3]
        kind = random.choice(("fix", "fix", "feat", "feat", "refactor", "docs", "test", "chore"))
        rows.append(Row("commit", GITHUB, f"commit-{i}", at, "riya", group, f"{kind}: make a change"))
        if i % 4 == 0:
            rows.append(Row("pr", GITHUB, f"pr-{i}", at, "riya", group, done=at + timedelta(days=2)))
        if i % 3 == 0:
            peer = random.choice(("kavi", "kavi", "robin", "tal"))
            pair = ("riya", peer) if i % 2 else (peer, "riya")
            rows.append(Row("review", GITHUB, f"review-{i}", at, pair[0], group, target=pair[1]))
        if i % 7 == 0:
            provider = random.choice(("jira", "linear", "github-issues"))
            rows.append(Row("ticket", provider, f"ticket-{i}", at, "riya",
                            random.choice(("Platform", "Studio", "Toolkit")), done=at + timedelta(days=5)))
        if i % 14 == 0:
            provider = random.choice(("confluence", "notion"))
            rows.append(Row("page", provider, f"page-{i}", at, "riya", random.choice(("Field notes", "Library"))))
    rows.append(Row("commit", GITHUB, "rare", start + timedelta(days=88), "riya", "map-room", "docs: notes"))
    return analyze(rows, year, IDENTITIES, UTC, chronotype=True, labels=True,
                   org_percentile=83, mode="demo")
