"""Shared Atlassian Cloud endpoint validation."""

import re
from urllib.parse import urlsplit


def origin(settings, product):
    if settings.get("cloud_id"):
        cloud_id = settings["cloud_id"]
        if not re.fullmatch(r"[a-fA-F0-9-]{36}", cloud_id):
            raise ValueError("The Atlassian cloud ID must be a UUID.")
        return f"https://api.atlassian.com/ex/{product}/{cloud_id}"
    url = urlsplit(settings.get("site", ""))
    if (url.scheme != "https" or not re.fullmatch(r"[a-z0-9-]+\.atlassian\.net", url.netloc)
            or url.path not in {"", "/", "/wiki", "/wiki/"} or url.query or url.fragment):
        raise ValueError("Use an HTTPS *.atlassian.net site URL or an Atlassian cloud ID.")
    return f"https://{url.netloc}"
