#!/usr/bin/env python3
"""Unit tests for tools/track_external_refs.py."""

from __future__ import annotations

import json
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import track_external_refs as tracker


class TrackExternalRefsTests(unittest.TestCase):
    def test_parse_cross_references_filters_ignored_and_dedupes(self) -> None:
        payload = {
            "data": {
                "repository": {
                    "issues": {
                        "nodes": [
                            {
                                "number": 2618,
                                "title": "Type errors",
                                "timelineItems": {
                                    "nodes": [
                                        {
                                            "createdAt": "2026-12-20T10:00:00Z",
                                            "source": {
                                                "__typename": "Issue",
                                                "number": 42,
                                                "title": "Internal bookkeeping",
                                                "state": "OPEN",
                                                "url": "https://github.com/sunholo-data/ailang/issues/42",
                                                "repository": {"nameWithOwner": "sunholo-data/ailang"},
                                            },
                                        },
                                        {
                                            "createdAt": "2026-12-20T12:00:00Z",
                                            "source": {
                                                "__typename": "PullRequest",
                                                "number": 7,
                                                "title": "Compare diagnostics",
                                                "state": "OPEN",
                                                "url": "https://github.com/acme/otherlang/pull/7",
                                                "repository": {"nameWithOwner": "acme/otherlang"},
                                            },
                                        },
                                        {
                                            "createdAt": "2026-12-20T13:00:00Z",
                                            "source": {
                                                "__typename": "Issue",
                                                "number": 9,
                                                "title": "Muted repo issue",
                                                "state": "OPEN",
                                                "url": "https://github.com/muted-org/muted-repo/issues/9",
                                                "repository": {"nameWithOwner": "muted-org/muted-repo"},
                                            },
                                        },
                                    ]
                                },
                            }
                        ]
                    },
                    "pullRequests": {"nodes": []},
                }
            }
        }
        refs = tracker.parse_cross_references(
            payload,
            ignore_orgs={"sunholo-data"},
            ignore_repos={"muted-org/muted-repo"},
        )
        self.assertEqual(len(refs), 1)
        self.assertEqual(refs[0].key, "xref:acme/otherlang#7->#2618")
        self.assertEqual(refs[0].repo, "acme/otherlang")
        self.assertIn("PR [open]", refs[0].detail)

    def test_parse_code_search_groups_multiple_files_per_repo(self) -> None:
        items = [
            {
                "path": "docs/a.md",
                "repository": {
                    "full_name": "someone/cool-bench",
                    "html_url": "https://github.com/someone/cool-bench",
                    "description": "Language benchmark",
                },
            },
            {
                "path": "docs/b.md",
                "repository": {
                    "full_name": "someone/cool-bench",
                    "html_url": "https://github.com/someone/cool-bench",
                    "description": "Language benchmark",
                },
            },
            {
                "path": "README.md",
                "repository": {
                    "full_name": "sunholo-data/ailang_bootstrap",
                    "html_url": "https://github.com/sunholo-data/ailang_bootstrap",
                    "description": "Own repo",
                },
            },
        ]
        refs = tracker.parse_code_search(
            items,
            ignore_orgs={"sunholo-data"},
            ignore_repos=set(),
        )
        self.assertEqual(len(refs), 1)
        self.assertEqual(refs[0].key, "code_repo:someone/cool-bench")
        self.assertIn("docs/a.md, docs/b.md", refs[0].detail)

    def test_seed_then_incremental_notify_and_failure_preserves_unseen(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            state_file = Path(tmp) / "seen.json"
            ignore_file = Path(tmp) / "ignore.json"
            ignore_file.write_text(
                json.dumps({"ignore_repos": ["ignored/repo"]}), encoding="utf-8"
            )

            sent_calls: list[list[str]] = []
            issue_items = [
                {
                    "repository_url": "https://api.github.com/repos/aallan/vera-bench",
                    "number": 70,
                    "state": "closed",
                    "title": "Add AILANG as a baseline target language",
                    "html_url": "https://github.com/aallan/vera-bench/issues/70",
                    "updated_at": "2026-05-25T10:00:00Z",
                }
            ]
            fail_send = False

            def fake_runner(argv: list[str]) -> str:
                if argv[:3] == ["gh", "api", "graphql"]:
                    return json.dumps({"data": {"repository": {"issues": {"nodes": []}, "pullRequests": {"nodes": []}}}})
                if argv[:4] == ["gh", "api", "-X", "GET"] and argv[4] == "search/issues":
                    return json.dumps({"items": issue_items})
                if argv[:4] == ["gh", "api", "-X", "GET"] and argv[4] == "search/code":
                    return json.dumps({"items": []})
                if argv[:3] == ["ailang", "messages", "send"]:
                    if fail_send:
                        raise RuntimeError("firestore unavailable")
                    sent_calls.append(argv)
                    return "ok"
                raise AssertionError(f"unexpected command: {argv}")

            # 1. Seed baseline -> no notification, state written.
            rc = tracker.main(
                ["--state-file", str(state_file), "--ignore-file", str(ignore_file), "--seed"],
                runner=fake_runner,
            )
            self.assertEqual(rc, 0)
            self.assertEqual(len(sent_calls), 0)

            # 2. Re-run with no new items -> still no notification.
            rc = tracker.main(
                ["--state-file", str(state_file), "--ignore-file", str(ignore_file)],
                runner=fake_runner,
            )
            self.assertEqual(rc, 0)
            self.assertEqual(len(sent_calls), 0)

            # 3. Add a new external reference, simulate inbox send failure -> state NOT updated.
            issue_items.append(
                {
                    "repository_url": "https://api.github.com/repos/neworg/newlang",
                    "number": 12,
                    "state": "open",
                    "title": "Compare with AILANG",
                    "html_url": "https://github.com/neworg/newlang/issues/12",
                    "updated_at": "2026-12-21T08:00:00Z",
                }
            )
            fail_send = True
            with self.assertRaises(RuntimeError):
                tracker.main(
                    ["--state-file", str(state_file), "--ignore-file", str(ignore_file)],
                    runner=fake_runner,
                )

            # 4. Retry after inbox recovers -> sends exactly 1 notification and persists seen.
            fail_send = False
            rc = tracker.main(
                ["--state-file", str(state_file), "--ignore-file", str(ignore_file)],
                runner=fake_runner,
            )
            self.assertEqual(rc, 0)
            self.assertEqual(len(sent_calls), 1)
            self.assertIn("neworg/newlang", sent_calls[0][-1])

            # 5. Next run is quiet again.
            rc = tracker.main(
                ["--state-file", str(state_file), "--ignore-file", str(ignore_file)],
                runner=fake_runner,
            )
            self.assertEqual(rc, 0)
            self.assertEqual(len(sent_calls), 1)


if __name__ == "__main__":
    unittest.main()
