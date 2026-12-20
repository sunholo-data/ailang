#!/usr/bin/env python3
"""Track external GitHub references to sunholo-data/ailang and send a digest.

Checks three sources via `gh api`:
  1. Cross-reference timeline events on recently updated AILANG issues and PRs.
  2. External GitHub issues/PRs mentioning "sunholo-data/ailang" or "ailang.sunholo.com".
  3. External GitHub repositories whose code/docs reference AILANG (grouped per repo).

Persists seen keys in ~/.ailang/state/external_refs_seen.json so each run only
reports genuinely new references. Delivers a single digest to the canonical
`ailang messages` inbox (default: `user`) when new references appear, and exits
quietly with no notification when nothing is new.

Optional local ignore overrides live in ~/.ailang/state/external_refs_ignore.json:
  {"ignore_orgs": ["..."], "ignore_repos": ["owner/repo"]}
"""

from __future__ import annotations

import argparse
import datetime as dt
import json
import os
import subprocess
import sys
from dataclasses import dataclass
from pathlib import Path
from typing import Any, Callable, Iterable

TARGET_OWNER = "sunholo-data"
TARGET_REPO = "ailang"
TARGET_SLUG = f"{TARGET_OWNER}/{TARGET_REPO}"

DEFAULT_STATE_PATH = Path.home() / ".ailang" / "state" / "external_refs_seen.json"
DEFAULT_LOCAL_IGNORE_PATH = Path.home() / ".ailang" / "state" / "external_refs_ignore.json"

DEFAULT_IGNORE_ORGS = frozenset({
    "sunholo-data",
    "sunholo-voight-kampff",
})

DEFAULT_IGNORE_REPOS = frozenset({
    "sudosubin/agents.nix",
    "arniwesth/motoko_agent",
    "majiayu000/claude-skill-registry-data",
    "henkisdabro/wookstar-claude-plugins",
})

ISSUE_SEARCH_QUERIES = (
    '"sunholo-data/ailang" -org:sunholo-data -org:sunholo-voight-kampff',
    '"ailang.sunholo.com" -org:sunholo-data -org:sunholo-voight-kampff',
)

CODE_SEARCH_QUERIES = (
    '"sunholo-data/ailang" -org:sunholo-data -org:sunholo-voight-kampff',
    '"ailang.sunholo.com" -org:sunholo-data -org:sunholo-voight-kampff',
)

CROSS_REF_GRAPHQL = """
query($owner: String!, $repo: String!, $issuesFirst: Int!, $prsFirst: Int!) {
  repository(owner: $owner, name: $repo) {
    issues(first: $issuesFirst, orderBy: {field: UPDATED_AT, direction: DESC}) {
      nodes {
        number
        title
        timelineItems(last: 20, itemTypes: [CROSS_REFERENCED_EVENT]) {
          nodes {
            ... on CrossReferencedEvent {
              createdAt
              source {
                __typename
                ... on Issue {
                  number
                  title
                  state
                  url
                  repository { nameWithOwner }
                }
                ... on PullRequest {
                  number
                  title
                  state
                  url
                  repository { nameWithOwner }
                }
              }
            }
          }
        }
      }
    }
    pullRequests(first: $prsFirst, orderBy: {field: UPDATED_AT, direction: DESC}) {
      nodes {
        number
        title
        timelineItems(last: 20, itemTypes: [CROSS_REFERENCED_EVENT]) {
          nodes {
            ... on CrossReferencedEvent {
              createdAt
              source {
                __typename
                ... on Issue {
                  number
                  title
                  state
                  url
                  repository { nameWithOwner }
                }
                ... on PullRequest {
                  number
                  title
                  state
                  url
                  repository { nameWithOwner }
                }
              }
            }
          }
        }
      }
    }
  }
}
""".strip()


@dataclass(frozen=True)
class Reference:
    key: str
    kind: str  # "xref" | "issue" | "code_repo"
    repo: str
    title: str
    url: str
    date: str
    detail: str = ""


Runner = Callable[[list[str]], str]


def run_cmd(argv: list[str]) -> str:
    proc = subprocess.run(argv, capture_output=True, text=True)
    if proc.returncode != 0:
        raise RuntimeError(
            f"command failed ({proc.returncode}): {' '.join(argv)}\n{proc.stderr.strip()}"
        )
    return proc.stdout


def load_ignore_rules(
    local_ignore_path: Path | None,
) -> tuple[set[str], set[str]]:
    orgs = {o.lower() for o in DEFAULT_IGNORE_ORGS}
    repos = {r.lower() for r in DEFAULT_IGNORE_REPOS}
    if local_ignore_path and local_ignore_path.exists():
        data = json.loads(local_ignore_path.read_text(encoding="utf-8"))
        for o in data.get("ignore_orgs", []):
            orgs.add(str(o).strip().lower())
        for r in data.get("ignore_repos", []):
            repos.add(str(r).strip().lower())
    return orgs, repos


def is_ignored(repo_full_name: str, ignore_orgs: set[str], ignore_repos: set[str]) -> bool:
    slug = repo_full_name.strip().lower()
    if not slug or "/" not in slug:
        return True
    owner = slug.split("/", 1)[0]
    return owner in ignore_orgs or slug in ignore_repos


def parse_cross_references(
    payload: dict[str, Any],
    ignore_orgs: set[str],
    ignore_repos: set[str],
) -> list[Reference]:
    repo_node = (payload.get("data") or {}).get("repository") or {}
    refs: dict[str, Reference] = {}
    for bucket in ("issues", "pullRequests"):
        nodes = (repo_node.get(bucket) or {}).get("nodes") or []
        for target in nodes:
            if not target:
                continue
            target_num = target.get("number")
            events = (target.get("timelineItems") or {}).get("nodes") or []
            for ev in events:
                if not ev:
                    continue
                src = ev.get("source") or {}
                src_repo = ((src.get("repository") or {}).get("nameWithOwner") or "").strip()
                if not src_repo or is_ignored(src_repo, ignore_orgs, ignore_repos):
                    continue
                src_num = src.get("number")
                if src_num is None or target_num is None:
                    continue
                key = f"xref:{src_repo.lower()}#{src_num}->#{target_num}"
                date = str(ev.get("createdAt") or "")[:10]
                state = str(src.get("state") or "").lower()
                kind_label = "PR" if src.get("__typename") == "PullRequest" else "issue"
                refs[key] = Reference(
                    key=key,
                    kind="xref",
                    repo=src_repo,
                    title=str(src.get("title") or "").strip(),
                    url=str(src.get("url") or "").strip(),
                    date=date,
                    detail=f"{kind_label} [{state}] referenced {TARGET_SLUG}#{target_num}",
                )
    return sorted(refs.values(), key=lambda r: (r.date, r.key), reverse=True)


def parse_issue_search(
    items: Iterable[dict[str, Any]],
    ignore_orgs: set[str],
    ignore_repos: set[str],
) -> list[Reference]:
    refs: dict[str, Reference] = {}
    for item in items:
        repo_url = str(item.get("repository_url") or "")
        parts = [p for p in repo_url.split("/") if p]
        if len(parts) < 2:
            continue
        repo_slug = f"{parts[-2]}/{parts[-1]}"
        if is_ignored(repo_slug, ignore_orgs, ignore_repos):
            continue
        num = item.get("number")
        if num is None:
            continue
        key = f"issue:{repo_slug.lower()}#{num}"
        state = str(item.get("state") or "").lower()
        is_pr = "pull_request" in item
        kind_label = "PR" if is_pr else "issue"
        date = str(item.get("updated_at") or item.get("created_at") or "")[:10]
        refs[key] = Reference(
            key=key,
            kind="issue",
            repo=repo_slug,
            title=str(item.get("title") or "").strip(),
            url=str(item.get("html_url") or "").strip(),
            date=date,
            detail=f"{kind_label} [{state}]",
        )
    return sorted(refs.values(), key=lambda r: (r.date, r.key), reverse=True)


def parse_code_search(
    items: Iterable[dict[str, Any]],
    ignore_orgs: set[str],
    ignore_repos: set[str],
) -> list[Reference]:
    by_repo: dict[str, dict[str, Any]] = {}
    for item in items:
        repo_obj = item.get("repository") or {}
        repo_slug = str(repo_obj.get("full_name") or "").strip()
        if not repo_slug or is_ignored(repo_slug, ignore_orgs, ignore_repos):
            continue
        slug_lower = repo_slug.lower()
        entry = by_repo.setdefault(
            slug_lower,
            {
                "repo": repo_slug,
                "url": str(repo_obj.get("html_url") or f"https://github.com/{repo_slug}"),
                "description": str(repo_obj.get("description") or "").strip(),
                "paths": [],
            },
        )
        path = str(item.get("path") or "").strip()
        if path and path not in entry["paths"]:
            entry["paths"].append(path)

    today = dt.date.today().isoformat()
    out: list[Reference] = []
    for slug_lower, entry in sorted(by_repo.items()):
        paths = sorted(entry["paths"])
        sample = ", ".join(paths[:3])
        if len(paths) > 3:
            sample += f" (+{len(paths) - 3} more)"
        desc = entry["description"] or "(no description)"
        out.append(
            Reference(
                key=f"code_repo:{slug_lower}",
                kind="code_repo",
                repo=entry["repo"],
                title=desc,
                url=entry["url"],
                date=today,
                detail=f"files: {sample}" if sample else "",
            )
        )
    return out


def fetch_all_references(
    runner: Runner,
    ignore_orgs: set[str],
    ignore_repos: set[str],
    issues_limit: int = 50,
    prs_limit: int = 25,
) -> list[Reference]:
    # 1. Cross-reference timeline events (single GraphQL call).
    gql_out = runner(
        [
            "gh",
            "api",
            "graphql",
            "-f",
            f"query={CROSS_REF_GRAPHQL}",
            "-F",
            f"owner={TARGET_OWNER}",
            "-F",
            f"repo={TARGET_REPO}",
            "-F",
            f"issuesFirst={issues_limit}",
            "-F",
            f"prsFirst={prs_limit}",
        ]
    )
    xrefs = parse_cross_references(json.loads(gql_out), ignore_orgs, ignore_repos)

    # 2. Issue / PR search.
    issue_items: list[dict[str, Any]] = []
    for q in ISSUE_SEARCH_QUERIES:
        raw = runner(
            [
                "gh",
                "api",
                "-X",
                "GET",
                "search/issues",
                "-f",
                f"q={q}",
                "-f",
                "sort=updated",
                "-f",
                "order=desc",
                "-f",
                "per_page=30",
            ]
        )
        issue_items.extend(json.loads(raw).get("items") or [])
    issues = parse_issue_search(issue_items, ignore_orgs, ignore_repos)

    # 3. Code / docs search (grouped per external repo).
    code_items: list[dict[str, Any]] = []
    for q in CODE_SEARCH_QUERIES:
        raw = runner(
            [
                "gh",
                "api",
                "-X",
                "GET",
                "search/code",
                "-f",
                f"q={q}",
                "-f",
                "per_page=50",
            ]
        )
        code_items.extend(json.loads(raw).get("items") or [])
    code_repos = parse_code_search(code_items, ignore_orgs, ignore_repos)

    # Preserve order while deduplicating by key.
    combined: dict[str, Reference] = {}
    for ref in (*xrefs, *issues, *code_repos):
        combined.setdefault(ref.key, ref)
    return list(combined.values())


def load_seen_state(state_path: Path) -> dict[str, Any]:
    if not state_path.exists():
        return {"schema": 1, "seen": {}}
    data = json.loads(state_path.read_text(encoding="utf-8"))
    if not isinstance(data.get("seen"), dict):
        data["seen"] = {}
    return data


def save_seen_state(state_path: Path, state: dict[str, Any]) -> None:
    state_path.parent.mkdir(parents=True, exist_ok=True)
    state["schema"] = 1
    state["updated_at"] = dt.datetime.now(dt.timezone.utc).isoformat()
    tmp = state_path.with_suffix(state_path.suffix + ".tmp")
    tmp.write_text(json.dumps(state, indent=2, sort_keys=True) + "\n", encoding="utf-8")
    os.replace(tmp, state_path)


def format_digest(new_refs: list[Reference]) -> str:
    sections = [
        ("Cross-references to AILANG issues/PRs", [r for r in new_refs if r.kind == "xref"]),
        ("External issues & PRs mentioning AILANG", [r for r in new_refs if r.kind == "issue"]),
        ("New external repositories referencing AILANG", [r for r in new_refs if r.kind == "code_repo"]),
    ]
    lines: list[str] = [
        f"Found {len(new_refs)} new external GitHub reference(s) to {TARGET_SLUG}:",
        "",
    ]
    for heading, items in sections:
        if not items:
            continue
        lines.append(f"## {heading} ({len(items)})")
        for r in items:
            meta = f" ({r.date}, {r.detail})" if r.detail else f" ({r.date})"
            lines.append(f"- **{r.repo}**: {r.title}{meta}")
            lines.append(f"  {r.url}")
        lines.append("")
    lines.append(
        "To mute a repo or org, add it to ~/.ailang/state/external_refs_ignore.json "
        '({"ignore_orgs": [...], "ignore_repos": ["owner/repo"]}).'
    )
    return "\n".join(lines).strip() + "\n"


def send_inbox_digest(
    runner: Runner,
    inbox: str,
    new_refs: list[Reference],
    body: str,
) -> None:
    title = f"External GitHub references to AILANG ({len(new_refs)} new)"
    runner(
        [
            "ailang",
            "messages",
            "send",
            inbox,
            "--from",
            "external-ref-tracker",
            "--title",
            title,
            "--no-envelope",
            body,
        ]
    )


def main(argv: list[str] | None = None, runner: Runner = run_cmd) -> int:
    parser = argparse.ArgumentParser(
        description="Track new external GitHub references to sunholo-data/ailang."
    )
    parser.add_argument(
        "--state-file",
        type=Path,
        default=DEFAULT_STATE_PATH,
        help=f"Path to seen-state JSON (default: {DEFAULT_STATE_PATH})",
    )
    parser.add_argument(
        "--ignore-file",
        type=Path,
        default=DEFAULT_LOCAL_IGNORE_PATH,
        help=f"Optional local ignore overrides JSON (default: {DEFAULT_LOCAL_IGNORE_PATH})",
    )
    parser.add_argument(
        "--notify-inbox",
        default="user",
        help="ailang messages inbox to notify (default: user)",
    )
    parser.add_argument(
        "--dry-run",
        action="store_true",
        help="Print new references without updating state or sending a message.",
    )
    parser.add_argument(
        "--seed",
        action="store_true",
        help="Record all currently found references as seen without notifying.",
    )
    args = parser.parse_args(argv)

    ignore_orgs, ignore_repos = load_ignore_rules(args.ignore_file)
    all_refs = fetch_all_references(runner, ignore_orgs, ignore_repos)
    state = load_seen_state(args.state_file)
    seen: dict[str, Any] = state["seen"]

    new_refs = [r for r in all_refs if r.key not in seen]

    if args.seed:
        now = dt.datetime.now(dt.timezone.utc).isoformat()
        for r in new_refs:
            seen[r.key] = {"first_seen": now, "repo": r.repo, "url": r.url, "title": r.title}
        save_seen_state(args.state_file, state)
        print(f"Seeded {len(new_refs)} reference(s) ({len(seen)} total seen) into {args.state_file}")
        return 0

    if not new_refs:
        print(f"No new external references (checked {len(all_refs)}, {len(seen)} seen).")
        return 0

    digest = format_digest(new_refs)
    if args.dry_run:
        print(digest, end="")
        return 0

    # Deliver first; only mark seen after delivery succeeds so transient errors never drop alerts.
    send_inbox_digest(runner, args.notify_inbox, new_refs, digest)
    now = dt.datetime.now(dt.timezone.utc).isoformat()
    for r in new_refs:
        seen[r.key] = {"first_seen": now, "repo": r.repo, "url": r.url, "title": r.title}
    save_seen_state(args.state_file, state)
    print(f"Notified inbox '{args.notify_inbox}' with {len(new_refs)} new reference(s).")
    return 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except Exception as exc:
        print(f"external-ref-tracker error: {exc}", file=sys.stderr)
        sys.exit(1)
