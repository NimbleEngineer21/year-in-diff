"""Provider-neutral types, transport, and private on-disk storage."""

import hashlib
import json
import os
import tempfile
import time
from dataclasses import dataclass
from datetime import datetime, timedelta, timezone
from pathlib import Path
from typing import Optional
from urllib.error import HTTPError, URLError
from urllib.parse import urlencode, urlsplit
from urllib.request import HTTPRedirectHandler, Request, build_opener

UTC = timezone.utc
DATA_HOME = Path.home() / ".year-wrapped"


def stamp(value):
    """Parse ISO instants, including Z and Atlassian's -0500 offsets."""
    if not value:
        return None
    if value.endswith("Z"):
        value = value[:-1] + "+00:00"
    elif len(value) > 5 and value[-5] in "+-" and value[-4:].isdigit():
        value = value[:-2] + ":" + value[-2:]
    parsed = datetime.fromisoformat(value)
    if parsed.tzinfo is None:
        raise ValueError("Expected an ISO timestamp with an explicit UTC offset.")
    return parsed.astimezone(UTC)


def iso(value):
    return value.astimezone(UTC).isoformat(timespec="seconds").replace("+00:00", "Z")


def year_bounds(year, tz=None):
    return tuple(datetime(value, 1, 1, tzinfo=tz).astimezone(UTC) for value in (year, year + 1))


def week_windows(start, end):
    while start < end:
        stop = min(start + timedelta(days=7), end)
        yield start, stop
        start = stop


@dataclass(frozen=True)
class Row:
    kind: str
    source: str
    id: str
    at: datetime
    actor: str
    group: str = ""
    label: str = ""
    target: str = ""
    done: Optional[datetime] = None
    revision: Optional[datetime] = None


@dataclass
class ProviderResult:
    identity: str
    rows: list


class ApiError(RuntimeError):
    def __init__(self, message, status=None):
        super().__init__(message)
        self.status = status


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        return None


class Client:
    def __init__(self, headers, timeout=12, deadline=None):
        self.headers = dict(headers)
        self.timeout = timeout
        self.deadline = deadline
        self.opener = build_opener(NoRedirect())

    def request(self, url, *, params=None, body=None, attempts=2):
        site = urlsplit(url)
        if site.scheme != "https" or not site.hostname or site.username or site.password:
            raise ApiError("Provider endpoint must use HTTPS.")
        if params:
            url += "?" + urlencode(params)
        data = None if body is None else json.dumps(body).encode()
        headers = {"Accept": "application/json", "User-Agent": "year-in-diff", **self.headers}
        if data is not None:
            headers["Content-Type"] = "application/json"
        for attempt in range(attempts):
            budget = self.timeout
            if self.deadline is not None:
                budget = min(budget, self.deadline - time.monotonic())
                if budget <= 0:
                    raise ApiError("Provider time budget exceeded.")
            try:
                with self.opener.open(Request(url, data=data, headers=headers), timeout=budget) as response:
                    return json.load(response)
            except HTTPError as exc:
                if exc.code not in {429, 500, 502, 503, 504} or attempt + 1 == attempts:
                    raise ApiError(f"{site.hostname} returned HTTP {exc.code}.", exc.code) from None
            except (URLError, OSError, ValueError):
                if attempt + 1 == attempts:
                    raise ApiError(f"Could not read a JSON response from {site.hostname}.") from None
            time.sleep(0.5 * (attempt + 1))

    def graphql(self, url, query, variables=None, *, attempts=2):
        result = self.request(url, body={"query": query, "variables": variables or {}}, attempts=attempts)
        if result.get("errors"):
            raise ApiError("GraphQL rejected the query. Check the token permissions and source settings.")
        return result["data"]


def write_json(path, value):
    path.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
    fd, name = tempfile.mkstemp(dir=path.parent)
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as file:
            json.dump(value, file, ensure_ascii=True, allow_nan=False, indent=2)
            file.write("\n")
        os.replace(name, path)
    finally:
        if os.path.exists(name):
            os.unlink(name)


class ResponseCache:
    def __init__(self, path):
        self.path = path

    def _path(self, key):
        return self.path / (hashlib.sha256(key.encode()).hexdigest() + ".json")

    def read(self, key, now, closed_at):
        try:
            with self._path(key).open(encoding="utf-8") as file:
                item = json.load(file)
            fetched = stamp(item["fetched"])
            if fetched < closed_at:
                valid_until = min(fetched + timedelta(hours=12), closed_at)
            else:
                horizon = closed_at + timedelta(days=14)
                valid_until = horizon if fetched < horizon else fetched + timedelta(days=14)
            return item["response"] if now < valid_until else None
        except (OSError, KeyError, TypeError, ValueError):
            return None

    def write(self, key, raw, now):
        write_json(self._path(key), {"fetched": iso(now), "response": raw})
