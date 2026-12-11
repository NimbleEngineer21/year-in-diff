import sys
import tempfile
import unittest
from datetime import datetime, timedelta, timezone
from pathlib import Path
from unittest.mock import Mock

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "skills/year-in-diff/scripts"))

from adapters import confluence, github, github_issues, jira, linear, notion
from compute import analyze, dedupe, percentile
from core import ApiError, ResponseCache, Row, stamp, week_windows
from login import clipboard_login
from preflight import select_mode


class Normalization(unittest.TestCase):
    def test_github_pr_review_commit(self):
        pr = {"id": "P", "author": {"login": "me"}, "repository": {"nameWithOwner": "o/r"},
              "createdAt": "2026-01-01T00:00:00Z", "updatedAt": "2026-02-01T00:00:00Z",
              "title": "Change", "mergedAt": "2026-01-02T00:00:00Z"}
        review = {"id": "R", "author": {"login": "me"}, "state": "APPROVED",
                  "submittedAt": "2026-01-07T00:00:00Z"}
        self.assertEqual(github.pull(pr).group, "o/r")
        self.assertEqual(github.review(review, pr).target, "me")
        self.assertEqual(github.commit({"oid": "abc", "authoredDate": "2026-01-01T02:00:00Z",
                                        "messageHeadline": "fix: test"}, "o/r", "me").kind, "commit")

    def test_github_issue(self):
        row = github_issues.normalize({"id": "I", "createdAt": "2026-01-01T00:00:00Z",
                                      "closedAt": "2026-02-01T00:00:00Z", "title": "One",
                                      "repository": {"nameWithOwner": "org/repo"}}, "me")
        self.assertEqual((row.kind, row.actor, row.done.month), ("ticket", "me", 2))

    def test_jira_offset_without_colon(self):
        row = jira.normalize({"id": "42", "fields": {"summary": "Bug",
            "created": "2026-01-01T02:00:00.001-0500", "project": {"key": "CORE"}}}, "me")
        self.assertEqual((row.at.hour, row.at.microsecond, row.at.tzinfo), (7, 1000, timezone.utc))

    def test_jira_next_page_token(self):
        client = Mock()
        client.request.side_effect = [{"accountId": "a"}, {"issues": [], "nextPageToken": "next"},
                                      {"issues": [], "isLast": True}]
        jira.fetch(client, {"site": "https://team.atlassian.net"}, "2026-01-01", "2027-01-01")
        self.assertEqual(client.request.call_args.kwargs["body"]["nextPageToken"], "next")
        self.assertNotIn("startAt", client.request.call_args.kwargs["body"])

    def test_linear_completion(self):
        row = linear.normalize({"id": "uuid", "title": "Fix", "team": {"key": "API"},
                                "createdAt": "2025-12-01T00:00:00Z",
                                "completedAt": "2026-01-01T00:00:00Z"}, "viewer")
        self.assertEqual((row.actor, row.group, row.done.year), ("viewer", "API", 2026))

    def test_confluence_page(self):
        row = confluence.normalize({"content": {"id": "1", "title": "Plan",
            "space": {"key": "ENG"}, "history": {"createdDate": "2026-03-02T19:00:00Z"}}}, "viewer")
        self.assertEqual((row.kind, row.group, row.at.day), ("page", "ENG", 2))

    def test_notion_self_edits_and_creator(self):
        base = {"id": "n", "created_time": "2025-11-10T14:00:00Z",
                "last_edited_time": "2026-02-01T01:00:00Z", "created_by": {"id": "someone"},
                "last_edited_by": {"id": "self"}}
        self.assertEqual(notion.normalize(base, "self").at.month, 2)
        self.assertIsNone(notion.normalize(base, "another"))
        self.assertIsNone(notion.normalize(dict(base, archived=True), "self"))


class Math(unittest.TestCase):
    def row(self, kind, id, at, actor="me", target="", group="org/one", **fields):
        return Row(kind=kind, source="github", id=id, at=stamp(at), actor=actor,
                   target=target, group=group, **fields)

    def test_dedupe_newest_revision(self):
        old = self.row("pr", "p", "2026-01-01T01:00:00Z", revision=stamp("2026-01-03T00:00:00Z"))
        new = self.row("pr", "p", "2026-01-01T01:00:00Z", revision=stamp("2026-02-01T00:00:00Z"))
        self.assertEqual(dedupe([new, old]), [new])

    def test_duet_both_directions_and_bot_self_exclusion(self):
        at = "2026-03-15T22:00:00Z"
        rows = [self.row("review", "in", at, "alice", "me"),
                self.row("review", "out", at, "me", "alice"),
                self.row("review", "self", at, "me", "me"),
                self.row("review", "bot1", at, "dependabot", "me"),
                self.row("review", "bot2", at, "me", "ci[bot]"),
                self.row("review", "bot3", at, "Copilot", "me")]
        stats = analyze(rows, 2026, {"github": "me"}, tz=timezone.utc)["stats"]
        self.assertEqual(stats["reviews_given"], 1)
        self.assertEqual(stats["reviews_received"], 1)
        self.assertEqual(stats["duet"], {"given": 1, "received": 1})

    def test_local_hour_and_private_default(self):
        rows = [self.row("commit", "c", "2026-03-03T02:00:00Z", label="fix: cache")]
        local = timezone(timedelta(hours=-5))
        self.assertNotIn("hours", analyze(rows, 2026, {"github": "me"}, tz=local)["stats"])
        stats = analyze(rows, 2026, {"github": "me"}, tz=local, chronotype=True)["stats"]
        self.assertEqual(stats["hours"][21], 1)
        self.assertEqual(sum(stats["hours"]), 1)

    def test_percentile_populates_only_org_members_with_prs(self):
        self.assertEqual(percentile({"me": 5, "active": 2, "higher": 9, "zero": 0,
                                     "outsider": 100}, {"me", "active", "higher", "zero"}, "me"), 50)
        self.assertIsNone(percentile({"other": 4}, {"me", "other"}, "me"))

    def test_history_and_missing_suppress_cards(self):
        at = "2026-05-03T01:00:00Z"
        own = self.row("pr", "1", at)
        summary = analyze([own, self.row("pr", "2", at, actor="stranger")], 2026,
                          {"github": "me"}, tz=timezone.utc)
        self.assertEqual(summary["stats"]["prs"], 1)
        self.assertTrue({"first_repo", "deep_cut", "year_over_year", "tickets", "docs"}
                        .isdisjoint(card["id"] for card in summary["cards"]))

    def test_tickets_can_be_closed_the_year_after_creation(self):
        row = Row("ticket", "jira", "t", stamp("2025-10-03T00:00:00Z"), "me",
                  done=stamp("2026-10-03T00:00:00Z"))
        stats = analyze([row], 2026, {"jira": "me"}, tz=timezone.utc)["stats"]
        self.assertEqual(stats["tickets_done"], 1)

    def test_github_combines_repositories_across_organizations_without_merging_names(self):
        at = "2026-05-03T01:00:00Z"
        rows = [self.row("pr", "first", at, group="org-one/tools"),
                self.row("pr", "second", at, group="org-two/tools")]
        summary = analyze(rows, 2026, {"github": "me"}, tz=timezone.utc, org_percentile=75)
        cards = {card["id"]: card for card in summary["cards"]}
        self.assertEqual(summary["stats"]["prs"], 2)
        self.assertEqual(cards["repo_range"]["value"], 2)
        self.assertEqual(cards["top_repos"]["items"], [("Repository A", 1), ("Repository B", 1)])
        self.assertEqual(cards["percentile"]["value"], "75th")

    def test_code_only_share_uses_available_aggregate_highlights(self):
        at = stamp("2026-05-03T01:00:00Z")
        rows = [self.row("pr", "merged", "2026-05-03T01:00:00Z", done=at),
                self.row("commit", "commit", "2026-05-03T02:00:00Z")]
        summary = analyze(rows, 2026, {"github": "me"}, tz=timezone.utc)
        share = next(card for card in summary["cards"] if card["id"] == "share")
        self.assertEqual(dict(share["items"]), {"PRs opened": 1, "PRs merged": 1, "Commits": 1,
                                               "Repositories": 1, "Active days": 1})

    def test_default_share_has_no_private_label_or_chronotype(self):
        row = self.row("commit", "c", "2026-02-01T02:00:00Z", group="company/secret")
        result = analyze([row], 2026, {"github": "me"}, tz=timezone.utc, chronotype=True,
                         labels=True)
        share = next(card for card in result["cards"] if card["id"] == "share")
        self.assertNotIn("company/secret", str(share))
        self.assertNotIn("hour", str(share))


class FetchRules(unittest.TestCase):
    def test_week_windows_do_not_overlap(self):
        start, end = stamp("2026-01-01T00:00:00Z"), stamp("2026-01-18T00:00:00Z")
        a, b, c = list(week_windows(start, end))
        self.assertEqual((a[0], a[1], b[0], b[1], c[0], c[1]),
                         (start, start + timedelta(days=7), start + timedelta(days=7),
                          start + timedelta(days=14), start + timedelta(days=14), end))

    def test_cache_horizon(self):
        close = stamp("2026-01-20T00:00:00Z")
        with tempfile.TemporaryDirectory() as td:
            cache = ResponseCache(Path(td))
            created = close - timedelta(hours=1)
            cache.write("window", ["fresh"], created)
            self.assertIsNone(cache.read("window", close + timedelta(hours=12), close))
            cache.write("window", ["final"], close + timedelta(minutes=1))
            self.assertEqual(cache.read("window", close + timedelta(days=14) - timedelta(seconds=1), close), ["final"])
            self.assertIsNone(cache.read("window", close + timedelta(days=14), close))

    def test_github_halves_page_size_without_advancing_cursor(self):
        calls = []

        def fetch(size, cursor):
            calls.append((size, cursor))
            if size > 25:
                raise ApiError("upstream", 502)
            return {"nodes": ["one"], "pageInfo": {"hasNextPage": False}}

        self.assertEqual(github.pages(fetch), ["one"])
        self.assertEqual(calls, [(100, None), (50, None), (25, None)])


class Setup(unittest.TestCase):
    def test_all_modes(self):
        self.assertEqual(select_mode(set()), "demo")
        self.assertEqual(select_mode({"github"}), "code-only")
        self.assertEqual(select_mode({"jira"}), "tracker-only")
        self.assertEqual(select_mode({"notion"}), "tracker-only")
        self.assertEqual(select_mode({"github", "notion"}), "full")

    def test_clipboard_text_and_invalid_tokens_are_preserved(self):
        validate, save, clear = Mock(return_value=False), Mock(), Mock()
        self.assertFalse(clipboard_login("linear", lambda: "ordinary text", clear, validate, save))
        validate.assert_not_called()
        self.assertFalse(clipboard_login("linear", lambda: "lin_api_" + "a" * 40, clear, validate, save))
        clear.assert_not_called()
        save.assert_not_called()

    def test_valid_token_is_saved_then_clipboard_clears(self):
        events = []
        token = "ntn_" + "B" * 40
        self.assertTrue(clipboard_login("notion", lambda: token, lambda: events.append("clear"),
                                       lambda value: events.append(("validate", value)) or True,
                                       lambda value: events.append(("save", value))))
        self.assertEqual(events, [("validate", token), ("save", token), "clear"])

    def test_clipboard_changed_during_validation_is_preserved(self):
        token = "lin_api_" + "A" * 30
        read, clear = Mock(side_effect=[token, "other text"]), Mock()
        self.assertTrue(clipboard_login("linear", read, clear, lambda _: True, Mock()))
        clear.assert_not_called()


if __name__ == "__main__":
    unittest.main()
