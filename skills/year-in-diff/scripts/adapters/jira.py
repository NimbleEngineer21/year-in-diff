"""Jira Cloud enhanced JQL search for the authenticated account."""

from adapters.atlassian import origin
from core import ApiError, ProviderResult, Row, stamp


def normalize(issue, identity):
    fields = issue["fields"]
    return Row("ticket", "jira", issue["id"], stamp(fields["created"]), identity,
               (fields.get("project") or {}).get("key", ""), fields.get("summary", ""),
               done=stamp(fields.get("resolutiondate")), revision=stamp(fields.get("updated")))


def identify(client, settings):
    return client.request(origin(settings, "jira") + "/rest/api/3/myself")["accountId"]


def fetch(client, settings, start, end):
    identity = identify(client, settings)
    url = origin(settings, "jira") + "/rest/api/3/search/jql"
    query = (f'(assignee = currentUser() OR reporter = currentUser()) AND '
             f'((created >= "{start}" AND created < "{end}") OR '
             f'(resolved >= "{start}" AND resolved < "{end}")) ORDER BY created ASC')
    request = {"jql": query, "maxResults": 100,
               "fields": ["summary", "created", "resolutiondate", "updated", "project"]}
    rows = []
    while True:
        page = client.request(url, body=request)
        rows.extend(normalize(issue, identity) for issue in page["issues"])
        cursor = page.get("nextPageToken")
        if page.get("isLast") or not cursor:
            return ProviderResult(identity, rows)
        if request.get("nextPageToken") == cursor:
            raise ApiError("Jira returned a repeated pagination cursor.")
        request["nextPageToken"] = cursor
