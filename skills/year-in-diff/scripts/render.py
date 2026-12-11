"""Render a safe, self-contained HTML deck and its terminal-friendly text."""

import argparse
import json
import math
import re
import sys
from pathlib import Path

TEMPLATE = Path(__file__).resolve().parents[1] / "assets/deck.html"
MAX_CARDS = 18
MOTIF_ORDER = (0, 10, 7, 20, 3, 13, 26, 8, 14, 5, 18, 2, 11, 21, 4, 29,
               16, 24, 1, 17, 9, 15, 22, 12, 27, 6, 30, 25, 19, 23, 28, 31, 32, 33, 34, 35)
THEME_ORDER = (0, 2, 1, 4, 5, 3)
DEFAULT = ("totals", "top_repos", "taste_shift", "review_duet", "tickets_done",
           "commits", "commit_mix", "docs", "monthly", "archetype", "chronotype",
           "percentile", "quiz", "haiku", "reviews_given", "code_twin", "peak_month")
SAFE_ID = re.compile(r"[a-z0-9_-]{1,40}\Z")
DEMO_QUIPS = {
    "cover": "For the changes that made it out of the draft.",
    "totals": "Small changes add up fast.",
    "top_repos": "Some tabs never really closed.",
    "review_duet": "A good back-and-forth beats a solo.",
    "commit_mix": "The year had a little of everything.",
    "docs": "Future you says thanks.",
    "haiku": "One last change before you close the laptop.",
}


def text(value, limit=400):
    value = str(value if value is not None else "")
    return re.sub(r"[\x00-\x1f\x7f]+", " ", value).strip()[:limit]


def count(value):
    if isinstance(value, int) and not isinstance(value, bool):
        return min(max(0, value), 10**12)
    if isinstance(value, float) and math.isfinite(value):
        return min(max(0, value), 10**12)
    return 0


def clean_card(card, index):
    if not isinstance(card, dict) or not isinstance(card.get("id"), str) or not SAFE_ID.fullmatch(card["id"]):
        raise ValueError("Every card needs a valid ID.")
    layout = card.get("layout")
    if layout not in {"cover", "metric", "bars", "list", "hist", "poem", "quiz", "share"}:
        raise ValueError(f"Unknown layout for card {card['id']}.")
    clean = {"id": card["id"], "layout": layout, "title": text(card.get("title")),
             "unit": text(card.get("unit")), "quip": text(card.get("quip"), 170),
             "private": card.get("private") is True,
             "motif": MOTIF_ORDER[index], "theme": THEME_ORDER[index % len(THEME_ORDER)]}
    if layout == "metric":
        value = card.get("value")
        clean["value"] = count(value) if isinstance(value, (int, float)) else text(value)
    if layout in {"bars", "list", "share"}:
        clean["items"] = [[text(name), text(value) if layout == "list" else count(value)]
                          for name, value in card.get("items", [])[:7]]
    if layout == "hist":
        clean["bins"] = list(map(count, card.get("bins", [])[:24]))
    if layout == "poem":
        clean["lines"] = [text(line) for line in card.get("lines", [])[:3]]
    if layout == "quiz":
        clean["options"] = [text(option, 120) for option in card.get("options", [])[:4]]
        answer = card.get("answer")
        if not isinstance(answer, int) or not 0 <= answer < len(clean["options"]):
            raise ValueError("The quiz needs a valid answer index.")
        clean["answer"] = answer
    return clean


def select(summary, choices=None, all_candidates=False):
    by_id = {card["id"]: card for card in summary["cards"]}
    if not by_id or len(by_id) != len(summary["cards"]):
        raise ValueError("A deck needs one or more cards with unique IDs.")
    extras = {}
    if choices is not None:
        chosen = choices["cards"]
        if not isinstance(chosen, list) or not chosen:
            raise ValueError("The selection needs a non-empty cards list.")
        order = []
        for item in chosen:
            key = item if isinstance(item, str) else item["id"]
            if key not in by_id or key in order:
                raise ValueError(f"Unknown or repeated card ID: {key}")
            order.append(key)
            if isinstance(item, dict) and key != "share":
                extras[key] = {"quip": item["quip"]} if isinstance(item.get("quip"), str) else {}
                if key == "haiku" and isinstance(item.get("lines"), list) and len(item["lines"]) == 3:
                    if all(isinstance(line, str) and line.strip() for line in item["lines"]):
                        extras[key]["lines"] = item["lines"]
    elif not all_candidates and "cover" in by_id:
        order = [key for key in dict.fromkeys(DEFAULT + tuple(by_id)) if key in by_id]
        order = [key for key in order if key not in {"cover", "share"}][:14]
    else:
        order = list(by_id)
    if "cover" in by_id:
        order = ["cover"] + [key for key in order if key != "cover"]
    if "share" in by_id:
        order = [key for key in order if key != "share"] + ["share"]
    if len(order) > MAX_CARDS and not all_candidates:
        if choices is not None:
            raise ValueError(f"Choose up to {MAX_CARDS} cards including cover and share.")
        order = order[:MAX_CARDS - 1] + [order[-1]]
    if len(order) > len(MOTIF_ORDER):
        raise ValueError("More cards than available motifs.")
    return [clean_card({**by_id[key], **({"quip": DEMO_QUIPS[key]} if
            summary["mode"] == "demo" and key in DEMO_QUIPS else {}), **extras.get(key, {})}, i)
            for i, key in enumerate(order)]


def render(summary, output, choices=None, all_candidates=False):
    cards = select(summary, choices, all_candidates)
    data = {"year": int(summary["year"]), "mode": summary["mode"], "cards": cards}
    encoded = json.dumps(data, ensure_ascii=True, allow_nan=False, separators=(",", ":"))
    for literal, replacement in (("<", "\\u003c"), (">", "\\u003e"), ("&", "\\u0026")):
        encoded = encoded.replace(literal, replacement)
    output.parent.mkdir(parents=True, exist_ok=True)
    from html import escape
    fallback = (f'<article class="static-deck"><h1>{data["year"]} in Diff</h1>'
                '<p>Open this HTML file in a browser for the full deck and PNG export.</p>'
                + "".join(f"<section><pre>{escape(ascii_card(card))}</pre></section>" for card in cards)
                + "</article>")
    tokens = {"@@DATA@@": encoded, "@@FALLBACK@@": fallback}
    template = re.sub(r"@@(?:DATA|FALLBACK)@@", lambda token: tokens[token[0]],
                      TEMPLATE.read_text(encoding="utf-8"))
    output.write_text(template, encoding="utf-8")
    return cards


def ascii_card(card, reveal=False):
    lines = [card["title"], "=" * min(70, len(card["title"]))]
    if card.get("value") is not None:
        lines.append(str(card["value"]))
    if card.get("unit"):
        lines.append(card["unit"])
    items = card.get("items", [])
    if card["layout"] == "bars":
        top = max([1] + [value for _, value in items])
        lines.extend(f"{name[:36]:36} {value:>5}  {'#' * round(22 * value / top)}" for name, value in items)
    else:
        lines.extend(f"{name}: {value}" for name, value in items)
    if card.get("bins"):
        top = max([1] + card["bins"])
        lines.extend(f"{i + (len(card['bins']) == 12):02d} {value:>5}  {'#' * round(27 * value / top)}"
                     for i, value in enumerate(card["bins"]))
    lines.extend(card.get("lines", []))
    if card.get("options"):
        lines.extend(f"{i + 1}. {value}" for i, value in enumerate(card["options"]))
        if reveal:
            lines.append(f"Answer: {card['options'][card['answer']]}")
    if card.get("quip"):
        lines.append(card["quip"])
    return "\n".join(lines)


def ascii_only(value):
    replacements = str.maketrans({"…": "...", "−": "-", "—": "-", "“": '"', "”": '"',
                                  "’": "'", "‘": "'", "→": "->"})
    return value.translate(replacements).encode("ascii", "backslashreplace").decode("ascii")


def write_ascii(cards, output):
    output.write_text(ascii_only("\n\n".join(ascii_card(card, reveal=True) for card in cards) + "\n"),
                      encoding="ascii")


def read_json(path):
    return json.loads(path.read_text(encoding="utf-8"))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("summary", type=Path)
    parser.add_argument("--selection", type=Path)
    parser.add_argument("--output", type=Path, default=Path("year-in-diff.html"))
    parser.add_argument("--all-candidates", action="store_true", help=argparse.SUPPRESS)
    args = parser.parse_args()
    try:
        cards = render(read_json(args.summary), args.output,
                       read_json(args.selection) if args.selection else None, args.all_candidates)
        companion = args.output.with_suffix(".txt")
        write_ascii(cards, companion)
        print(f"Deck {args.output.resolve()}\nASCII {companion.resolve()}")
    except (OSError, KeyError, TypeError, ValueError) as exc:
        print(f"Render failed: {exc}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
