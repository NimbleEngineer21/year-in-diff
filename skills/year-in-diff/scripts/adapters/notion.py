"""Notion pages shared with a connection, scoped to its confirmed human user."""

from core import ApiError, ProviderResult, Row, stamp

URL = "https://api.notion.com/v1"
VERSION = "2025-09-03"


def normalize(page, identity, prefer_after=None):
    if page.get("archived") or page.get("in_trash"):
        return None
    created = stamp(page["created_time"])
    edited = stamp(page["last_edited_time"])
    author = page["created_by"]["id"]
    editor = page["last_edited_by"]["id"]
    if editor == identity and (author != identity or (prefer_after and created < prefer_after <= edited)):
        when = edited
    elif author == identity:
        when = created
    else:
        return None
    parent = page.get("parent") or {}
    group = parent.get(parent.get("type", ""), "workspace")
    return Row("page", "notion", page["id"], when, identity, str(group), revision=edited)


def identify(client):
    return client.request(URL + "/users/me")


def fetch(client, settings, current_start):
    viewer = identify(client)
    owner = (viewer.get("bot") or {}).get("owner") or {}
    known = viewer.get("id") if viewer.get("type") == "person" else (owner.get("user") or {}).get("id")
    configured = settings.get("user_id")
    if known and configured and configured != known:
        raise ApiError("The configured Notion user differs from the token owner's identity.")
    identity = known or configured
    if not identity:
        raise ApiError("Set YID_NOTION_USER_ID to your own Notion user ID for a workspace connection.")
    request = {"filter": {"property": "object", "value": "page"}, "page_size": 100}
    rows = []
    while True:
        page = client.request(URL + "/search", body=request)
        for item in page["results"]:
            row = normalize(item, identity, current_start)
            if row:
                rows.append(row)
        if not page["has_more"]:
            return ProviderResult(identity, rows)
        cursor = page["next_cursor"]
        if not cursor or request.get("start_cursor") == cursor:
            raise ApiError("Notion returned a repeated pagination cursor.")
        request["start_cursor"] = cursor
