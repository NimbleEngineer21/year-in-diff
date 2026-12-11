"""Issues authored by or assigned to the authenticated GitHub viewer."""

from datetime import datetime

from adapters import github
from core import ProviderResult, Row, UTC, stamp


def normalize(node, identity):
    return Row("ticket", "github-issues", node["id"], stamp(node["createdAt"]), identity,
               node["repository"]["nameWithOwner"], node.get("title", ""),
               done=stamp(node.get("closedAt")), revision=stamp(node.get("updatedAt")))


def fetch(client, year, tz=None, cache=None, scope=""):
    identity = client.graphql(github.URL, github.VIEWER)["viewer"]["login"].lower()
    windows = github.reporting_windows(year, tz, datetime.now(UTC))
    jobs = [(f"is:issue {role}:{identity}", date, start, stop) for start, stop in windows
            for role in ("author", "assignee") for date in ("created", "closed")]
    fragment = "... on Issue { id title createdAt closedAt updatedAt repository { nameWithOwner } }"
    return ProviderResult(identity, [normalize(node, identity)
                                    for node in github.parallel_search(client, jobs, fragment, cache, scope)])
