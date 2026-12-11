"""Linear issues assigned to or created by the authenticated viewer."""

import json

from core import ApiError, ProviderResult, Row, stamp

URL = "https://api.linear.app/graphql"
VIEWER = "query { viewer { id } }"


def normalize(issue, identity):
    return Row("ticket", "linear", issue["id"], stamp(issue["createdAt"]), identity,
               (issue.get("team") or {}).get("key", ""), issue.get("title", ""),
               done=stamp(issue.get("completedAt")), revision=stamp(issue.get("updatedAt")))


def identify(client):
    return client.graphql(URL, VIEWER)["viewer"]["id"]


def fetch(client, start, end):
    identity = identify(client)
    user = json.dumps(identity)
    date = "{gte:" + json.dumps(start) + ",lt:" + json.dumps(end) + "}"
    # Use nested and/or conditions so a completed issue can predate the reporting year.
    filters = (f"{{and:[{{or:[{{assignee:{{id:{{eq:{user}}}}}}},{{creator:{{id:{{eq:{user}}}}}}}]}},"
               f"{{or:[{{createdAt:{date}}},{{completedAt:{date}}}]}}]}}")
    query = ("query($c:String) { issues(first:50,after:$c,includeArchived:true,filter:" + filters
             + ") { nodes { id title createdAt updatedAt completedAt team { key } } "
             "pageInfo { hasNextPage endCursor } } }")
    rows = []
    cursor = None
    while True:
        page = client.graphql(URL, query, {"c": cursor})["issues"]
        rows.extend(normalize(issue, identity) for issue in page["nodes"])
        info = page["pageInfo"]
        if not info["hasNextPage"]:
            return ProviderResult(identity, rows)
        following = info["endCursor"]
        if not following or following == cursor:
            raise ApiError("Linear returned a repeated pagination cursor.")
        cursor = following
