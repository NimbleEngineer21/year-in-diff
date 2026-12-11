"""Detect configured sources without disclosing credential values."""

import argparse
import json
import os

from adapters.atlassian import origin
from credentials import settings, token

PROVIDERS = ("github", "github-issues", "jira", "linear", "confluence", "notion")


def select_mode(providers):
    if not providers:
        return "demo"
    if "github" not in providers:
        return "tracker-only"
    return "full" if set(providers) - {"github"} else "code-only"


def detect(requested=None):
    sources, unavailable = {}, {}
    providers = list(requested) if requested is not None else list(PROVIDERS)
    if requested is None and os.environ.get("YID_GITHUB_ISSUES") != "1":
        providers.remove("github-issues")
    secrets = {}
    for provider in providers:
        key = "github" if provider == "github-issues" else provider
        if key not in secrets:
            secrets[key] = token(key)
        secret = secrets[key]
        config = settings(key)
        if not secret:
            unavailable[provider] = "missing token"
            continue
        if key in {"jira", "confluence"}:
            if not config.get("email"):
                unavailable[provider] = f"set YID_{key.upper()}_EMAIL"
                continue
            try:
                origin(config, key)
            except ValueError:
                unavailable[provider] = f"set a valid YID_{key.upper()}_SITE or YID_{key.upper()}_CLOUD_ID"
                continue
        sources[provider] = (key, secret, config)
    return sources, unavailable


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--sources", nargs="+", choices=PROVIDERS)
    args = parser.parse_args()
    sources, unavailable = detect(args.sources)
    print(json.dumps({"mode": select_mode(sources), "sources": list(sources),
                      "unavailable": unavailable}, indent=2))


if __name__ == "__main__":
    main()
