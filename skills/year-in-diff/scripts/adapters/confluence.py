"""Confluence Cloud pages created or most recently edited by the viewer."""

from urllib.parse import parse_qsl, urlsplit

from adapters.atlassian import origin
from core import ApiError, ProviderResult, Row, stamp


def normalize(item, identity, prefer_after=None):
    page = item["content"]
    history = page.get("history") or {}
    version = page.get("version") or {}
    created = stamp(history.get("createdDate"))
    edited = stamp(version.get("when"))
    author = (history.get("createdBy") or {}).get("accountId", identity)
    editor = (version.get("by") or {}).get("accountId")
    if edited and editor == identity and (author != identity or not created
                                          or (prefer_after and created < prefer_after <= edited)):
        when = edited
    elif author == identity and created:
        when = created
    else:
        return None
    return Row("page", "confluence", page["id"], when, identity,
               (page.get("space") or {}).get("key", ""), page.get("title", ""),
               revision=edited)


def identify(client, settings):
    return client.request(origin(settings, "confluence") + "/wiki/rest/api/user/current")["accountId"]


def fetch(client, settings, start, end, current_start):
    identity = identify(client, settings)
    url = origin(settings, "confluence") + "/wiki/rest/api/search"
    cql = (f'type = page AND (creator = currentUser() OR contributor = currentUser()) AND '
           f'((created >= "{start}" AND created < "{end}") OR '
           f'(lastModified >= "{start}" AND lastModified < "{end}"))')
    params = {"cql": cql, "limit": 50, "expand": "content.history,content.version,content.space"}
    rows = []
    seen = set()
    while True:
        page = client.request(url, params=params)
        for item in page["results"]:
            row = normalize(item, identity, current_start)
            if row:
                rows.append(row)
        following = (page.get("_links") or {}).get("next")
        if not following:
            return ProviderResult(identity, rows)
        if following in seen:
            raise ApiError("Confluence returned a repeated pagination cursor.")
        seen.add(following)
        # Only copy query parameters. Credentials always go to the trusted origin.
        params = {**params, **dict(parse_qsl(urlsplit(following).query))}
