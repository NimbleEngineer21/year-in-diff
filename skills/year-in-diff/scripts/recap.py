"""Build a synthetic demo or a year-in-review deck from configured sources."""

import argparse
import hashlib
import shlex
import sys
import time
from datetime import datetime, timedelta
from pathlib import Path
from zoneinfo import ZoneInfo, ZoneInfoNotFoundError

from adapters import confluence, github, github_issues, jira, linear, notion
from compute import analyze, percentile
from core import ApiError, Client, DATA_HOME, ResponseCache, UTC, iso, write_json, year_bounds
from credentials import headers
from demo import summary as demo_summary
from preflight import PROVIDERS, detect, select_mode
from render import render, write_ascii


def collect(args, sources, tz, cache):
    current, end = year_bounds(args.year, tz)
    prior, _ = year_bounds(args.year - 1, tz)
    # Jira and CQL interpret dates in the provider account timezone.
    # Widen the provider window and let compute filter exact local instants.
    date_window = ((prior - timedelta(days=2)).date().isoformat(),
                   (end + timedelta(days=2)).date().isoformat())
    modules = {"github": github, "github-issues": github_issues}
    deadline = time.monotonic() + 245
    identities = {}
    rows = []
    github_client = None
    failed = []
    for source, (provider, secret, config) in sources.items():
        client = Client(headers(provider, secret, config), deadline=deadline)
        print(f"Reading {source}…", file=sys.stderr, flush=True)
        try:
            if source in modules:
                scope = hashlib.sha256(secret.encode()).hexdigest()[:24]
                result = modules[source].fetch(client, args.year, tz, cache, scope)
                if source == "github":
                    github_client = client
            elif source == "jira":
                result = jira.fetch(client, config, *date_window)
            elif source == "linear":
                result = linear.fetch(client, iso(prior), iso(end))
            elif source == "confluence":
                result = confluence.fetch(client, config, *date_window, current)
            else:
                result = notion.fetch(client, config, current)
            identities[source] = result.identity
            rows.extend(result.rows)
        except (ApiError, KeyError, TypeError, ValueError) as exc:
            print(f"{source} unavailable: {exc}", file=sys.stderr)
            failed.append(source)
    if not identities:
        raise ApiError("No configured source returned data. Check preflight or run the demo.")
    if failed and args.sources:
        raise ApiError("A requested source failed. No personal deck was overwritten.")
    mode = select_mode(identities)
    score = None
    if args.org:
        if mode != "full" or not github_client:
            raise ApiError("An organization percentile requires full mode and GitHub.")
        counts, members = github.organization_population(github_client, args.org, args.year, tz)
        score = percentile(counts, members, identities["github"])
        if score is None:
            print("No organization percentile is available for this viewer and year.", file=sys.stderr)
    result = analyze(rows, args.year, identities, tz, chronotype=args.chronotype, labels=args.labels,
                     org_percentile=score, mode=mode)
    if failed:
        result["unavailable_sources"] = failed
    return result


def delete_command(path):
    if sys.platform == "win32":
        quoted = str(path).replace("'", "''")
        return f"Remove-Item -LiteralPath '{quoted}' -Recurse -Force"
    return "rm -rf -- " + shlex.quote(str(path))


def main():
    now = datetime.now().year
    parser = argparse.ArgumentParser(description=__doc__)
    operation = parser.add_mutually_exclusive_group()
    operation.add_argument("--demo", action="store_true", help="use synthetic data (the default)")
    operation.add_argument("--live", action="store_true", help="read your configured provider accounts")
    parser.add_argument("--year", type=int, default=now)
    parser.add_argument("--sources", nargs="+", choices=PROVIDERS)
    parser.add_argument("--timezone", help="IANA timezone name; defaults to local computer time")
    parser.add_argument("--labels", action="store_true", help="include repository and project labels")
    parser.add_argument("--chronotype", action="store_true", help="include the private local-hour card")
    parser.add_argument("--org", help="opt into your own GitHub org percentile in full mode")
    parser.add_argument("--no-cache", action="store_true", help="fetch without writing raw responses")
    parser.add_argument("--summary-only", action="store_true", help="stop before rendering for agent curation")
    parser.add_argument("--output-dir", type=Path, default=Path.cwd())
    parser.add_argument("--data-dir", type=Path, default=DATA_HOME)
    args = parser.parse_args()
    if not 2009 <= args.year <= now:
        parser.error(f"Choose a year between 2009 and {now}.")
    if not args.live and (args.sources or args.org or args.chronotype or args.labels):
        parser.error("Use --live when selecting sources or personal metrics.")
    try:
        tz = ZoneInfo(args.timezone) if args.timezone else None
    except (ZoneInfoNotFoundError, ValueError):
        parser.error("Timezone unavailable in the system IANA database. Omit --timezone for local time.")
    try:
        home = args.data_dir.expanduser().resolve() / str(args.year)
        if args.live:
            sources, missing = detect(args.sources)
            for source, reason in missing.items():
                if args.sources or reason != "missing token":
                    print(f"Skipping {source}: {reason}", file=sys.stderr)
            if args.sources and missing:
                raise ApiError("Some explicitly requested sources are unconfigured.")
            if not sources:
                raise ApiError("No sources are configured. Run preflight.py or use --demo.")
            if args.org and select_mode(sources) != "full":
                raise ApiError("An organization percentile requires full mode and GitHub.")
            cache = None if args.no_cache else ResponseCache(home / "cache")
            result = collect(args, sources, tz, cache)
            summary_path = home / "summary.json"
            stem = f"year-in-diff-{args.year}"
        else:
            result = demo_summary(args.year)
            stem = "year-in-diff-demo"
            summary_path = args.output_dir / f"{stem}-summary.json"
        write_json(summary_path, result)
        print(f"Mode {result['mode']}\nSummary {summary_path.resolve()}")
        if args.live:
            if not args.no_cache:
                print(f"Raw-response cache {(home / 'cache').resolve()}")
            print(f"Delete local source data: {delete_command(home)}")
        if not args.summary_only:
            output = args.output_dir / f"{stem}.html"
            cards = render(result, output)
            companion = output.with_suffix(".txt")
            write_ascii(cards, companion)
            print(f"Deck {output.resolve()}\nASCII {companion.resolve()}")
    except (ApiError, OSError, ValueError) as exc:
        print(f"Year in Diff: {exc}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
