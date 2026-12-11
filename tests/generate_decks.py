"""Build reproducible browser fixtures with the production renderer."""

import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "skills/year-in-diff/scripts"))

from compute import analyze
from demo import summary
from render import render


def make_fixtures(path):
    path.mkdir(exist_ok=True, parents=True)
    demo = summary(2026)
    render(demo, path / "demo.html")
    render(demo, path / "catalog.html", all_candidates=True)
    cards = [{"id": "zeros", "title": "Nothing on the axis", "layout": "hist", "bins": [0] * 24},
             {"id": "edge", "title": "Empty series", "layout": "hist", "bins": []},
             {"id": "zero_bars", "title": "Nothing to count", "layout": "bars", "items": [["Zero", 0]]}]
    base = analyze([], 2026, {})
    render({**base, "cards": base["cards"] + cards}, path / "edge.html")
    long = "a/very-wide-repository-name-with-unbroken-" + "W" * 400
    malicious = '<script>window.fixtureExecuted = true</script><img src=x onerror="window.fixtureExecuted=true">'
    render({**base, "cards": [
        {"id": "metric", "title": long, "layout": "metric", "value": long, "unit": long},
        {"id": "bars", "title": long, "layout": "bars", "items": [[long, 1]] * 7},
        {"id": "rows", "title": long, "layout": "list", "items": [[long, long]] * 7},
        {"id": "poem", "title": long, "layout": "poem", "lines": [long] * 3, "quip": long}]},
           path / "long.html")
    render({**base, "cards": [
        {"id": "xss", "title": malicious, "layout": "metric", "value": malicious, "unit": malicious},
        {"id": "notes", "title": "Notes", "layout": "poem", "lines": [malicious], "quip": malicious}]},
           path / "xss.html")


if __name__ == "__main__":
    make_fixtures(Path(sys.argv[1]))
