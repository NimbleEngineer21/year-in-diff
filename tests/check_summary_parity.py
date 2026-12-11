"""Verify the Go compatibility fixture against the Python implementation."""
import json
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1] / "skills/year-in-diff"
sys.path.insert(0, str(ROOT / "scripts"))

from compute import analyze
from core import Row, UTC, stamp


def reference_cases():
    inputs = json.loads((ROOT / "testdata/summary-parity-input.json").read_text(encoding="utf-8"))
    expected = {}
    for case in inputs:
        rows = []
        for item in case["rows"]:
            for index in range(item.get("Repeat", 1)):
                rows.append(Row(
                    kind=item["Kind"], source=item["Source"], id=f'{item["ID"]}-{index}',
                    at=stamp(item["At"]), actor=item["Actor"], group=item["Group"],
                    label=item.get("Label", ""), target=item.get("Target", ""),
                    done=stamp(item.get("Done")),
                ))
        expected[case["name"]] = analyze(rows, 2026, {"github": "self"}, UTC,
                                          labels=True, org_percentile=case.get("percentile"))
    return expected


if __name__ == "__main__":
    # Compare the public JSON representation, where Python tuples are arrays.
    result = json.loads(json.dumps(reference_cases()))
    if "--write" in sys.argv:
        path = ROOT / "testdata/summary-parity-expected.json"
        path.write_text(json.dumps(result, indent=2) + "\n", encoding="utf-8")
    else:
        assert result == json.loads((ROOT / "testdata/summary-parity-expected.json").read_text(encoding="utf-8"))
