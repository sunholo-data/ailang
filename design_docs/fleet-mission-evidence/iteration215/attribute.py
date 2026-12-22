#!/usr/bin/env python3
"""Attribute the supplied v1.4.0 Sonar line snapshot. No writes or network."""
import argparse
from collections import defaultdict
from dataclasses import dataclass
from datetime import datetime, timezone
from difflib import SequenceMatcher
from fnmatch import fnmatchcase
from pathlib import Path
import json
import subprocess

BASELINE = datetime(2026, 12, 21, 12, 51, 32, tzinfo=timezone.utc)
NEXT_BASELINE = datetime(2026, 12, 22, 9, 22, 35, tzinfo=timezone.utc)
START = "5b21bd406"
END = "2e9e27acb"
M3A = "5e680b770"
M3B = "e5adbb44a"
CLI = "internal/ops/cli/"
PUBLISHED = {
    "d63b0e52f": 52.6,
    "409d88b39": 52.6,
    M3A: 69.6,
    "4fa7da4be": 69.6,
    "c6efc146a": 69.6,
    "2cfc786b3": 69.8,
    "5d2ff4644": 69.6,
    M3B: 68.0,
    "5e92cf2a1": 68.1,
    "7a85fb7cc": 68.1,
    END: 68.2,
}


@dataclass(frozen=True)
class Line:
    path: str
    number: int
    date: datetime
    revision: str
    hits: int | None

    @property
    def in_window(self):
        return self.hits is not None and BASELINE < self.date <= NEXT_BASELINE


def read_lines(folder):
    for file in sorted(folder.glob("*.json")):
        path = file.name.removesuffix(".json").replace("+", "/")
        rows = json.loads(file.read_text())
        if not isinstance(rows, list):
            raise ValueError(f"{file}: expected line array")
        seen = set()
        for number, date, revision, hits in rows:
            if number in seen or number < 1:
                raise ValueError(f"{file}: invalid or duplicate line {number}")
            if hits is not None and (not isinstance(hits, int) or hits < 0):
                raise ValueError(f"{file}:{number}: invalid hits {hits}")
            seen.add(number)
            yield Line(path, number, datetime.fromisoformat(date), revision, hits)


def counts(lines):
    return len(lines), sum(line.hits == 0 for line in lines)


def coverage(coverable, uncovered):
    return 100 * (coverable - uncovered) / coverable if coverable else None


def metric(lines):
    c, u = counts(lines)
    return f"{c} | {u} | {coverage(c, u):.3f}%" if c else "0 | 0 | n/a"


def group(lines, key):
    groups = defaultdict(list)
    for line in lines:
        groups[key(line)].append(line)
    return groups


def ranked(groups):
    return sorted(groups.items(), key=lambda item: (-counts(item[1])[1], item[0]))


def git(repo, *args):
    return subprocess.check_output(["git", "-C", str(repo), *args], text=True)


def renames(repo, revision):
    result = {}
    for entry in git(repo, "diff", "-M50%", "--name-status", revision + "^", revision).splitlines():
        status, *paths = entry.split("\t")
        if status.startswith("R"):
            old, new = paths
            result[new] = (status, old)
    return result


def coverage_exclusions(repo, revision):
    properties = git(repo, "show", f"{revision}:sonar-project.properties")
    logical_lines = properties.replace("\\\n", "").splitlines()
    value = next(line.split("=", 1)[1] for line in logical_lines
                 if line.startswith("sonar.coverage.exclusions="))
    return [pattern.strip() for pattern in value.split(",")]


def target_paths(namestatus):
    paths = set()
    for entry in namestatus.read_text().splitlines():
        status, *names = entry.split("\t")
        path = names[-1]
        if (
            status != "D"
            and path.startswith(("cmd/", "internal/", "prompts/"))
            and not path.startswith("cmd/ailang/")
            and path.endswith(".go")
            and not path.endswith("_test.go")
        ):
            paths.add(path)
    return paths


def controls(lines):
    # Positive controls are independently identified rows in supplied JSON.
    lookup = {(line.path, line.number): line for line in lines}
    daemon = "internal/ops/coordinator/daemon_tasks_exec_run.go"
    covered = lookup[daemon, 27]
    uncovered = lookup[daemon, 53]
    assert covered.in_window and covered.hits == 1 and covered.revision == M3A
    assert uncovered.in_window and uncovered.hits == 0 and uncovered.revision == M3A
    # Negative controls check both an old zero and an explicitly null new row.
    old = lookup["internal/ops/cli/access_approvals.go", 20]
    null = lookup["internal/ops/eval_analyzer/design_generator.go", 1]
    assert old.hits == 0 and old.date <= BASELINE and not old.in_window
    assert null.hits is None and BASELINE < null.date <= NEXT_BASELINE and not null.in_window
    assert not Line("boundary", 1, BASELINE, "r", 0).in_window
    assert Line("boundary", 2, NEXT_BASELINE, "r", 0).in_window
    print("Controls passed: covered/new zero included; old zero/new null excluded; boundaries verified.")


def compact(numbers):
    numbers = sorted(numbers)
    ranges = []
    start = end = numbers[0]
    for number in numbers[1:]:
        if number == end + 1:
            end = number
        else:
            ranges.append(str(start) if start == end else f"{start}-{end}")
            start = end = number
    ranges.append(str(start) if start == end else f"{start}-{end}")
    return ",".join(ranges)


def exact_move_matches(repo, lines, moves):
    """Match unchanged line sequences between the old and final Git blobs."""
    matched = []
    for path, rows in group(lines, lambda line: line.path).items():
        _, old = moves[path]
        before = git(repo, "show", f"{M3A}^:{old}").splitlines()
        final = git(repo, "show", f"{END}:{path}").splitlines()
        unchanged = set()
        for _, final_offset, length in SequenceMatcher(
            None, before, final, autojunk=False
        ).get_matching_blocks():
            unchanged.update(range(final_offset + 1, final_offset + length + 1))
        matched.extend(line for line in rows if line.number in unchanged)
    return matched


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--data", type=Path, default=Path("/tmp/fleet215.1GAP"))
    parser.add_argument("--repo", type=Path, default=Path("/Users/voightkampff/.ailang-driver-pin/fleet"))
    parser.add_argument("--uncovered", action="store_true", help="Print all uncovered path/revision/line ranges")
    args = parser.parse_args()
    all_lines = list(read_lines(args.data / "lines"))
    window = [line for line in all_lines if line.in_window]
    if args.uncovered:
        for (revision, path), rows in sorted(
            group((line for line in window if line.hits == 0),
                  lambda line: (line.revision, line.path)).items()
        ):
            print(f"{revision}\t{path}\t{compact([line.number for line in rows])}")
        return
    controls(all_lines)
    actual = {line.path for line in all_lines}
    expected = target_paths(args.data / "namestatus.txt")
    print(f"Snapshot: {len(actual)} paths, {len(all_lines)} rows, {len(expected)} expected paths")
    print("Missing:", sorted(expected - actual), "Extra:", sorted(actual - expected))
    print("Total C | U | coverage:", metric(window))

    revisions = group(window, lambda line: line.revision)
    dirs = group(window, lambda line: "/".join(line.path.split("/")[:-1][:3]))
    files = group(window, lambda line: line.path)
    history = {}
    for record in git(args.repo, "log", "--reverse", "--format=%h%x09%cI%x09%s", f"{START}..{END}").splitlines():
        rev, timestamp, subject = record.split("\t", 2)
        history[rev] = datetime.fromisoformat(timestamp), subject
    print("\nRevision | C | U | coverage | subject")
    for rev, rows in sorted(revisions.items(), key=lambda item: history[item[0]][0]):
        print(f"{rev} | {metric(rows)} | {history[rev][1]}")
    for title, groups in (("Directory", dirs), ("Top file", files)):
        print(f"\n{title} | C | U | coverage")
        entries = ranked(groups)
        if title == "Top file":
            entries = entries[:25]
        for name, rows in entries:
            print(f"{name} | {metric(rows)}")

    m3a_moves = renames(args.repo, M3A)
    m3b_moves = renames(args.repo, M3B)
    m3a_exclusions = coverage_exclusions(args.repo, M3A + "^")
    m3b_exclusions = coverage_exclusions(args.repo, M3B + "^")
    print("Pre-M3a coverage exclusions:", m3a_exclusions)
    print("Pre-M3b coverage exclusions:", m3b_exclusions)
    # Before M3b, current CLI lines were at excluded cmd/ailang paths.
    for line in window:
        if line.path.startswith(CLI) and line.date < history[M3B][0]:
            assert m3b_moves[line.path][1].startswith("cmd/ailang/")
    print("\nCommit | UTC commit date | raw C/U/coverage | CLI-adjusted C/U/coverage | published")
    for rev, (date, subject) in sorted(history.items(), key=lambda item: item[1][0]):
        if date < history["d63b0e52f"][0]:
            continue
        cumulative = [line for line in window if line.date <= date]
        adjusted = [
            line for line in cumulative
            if date >= history[M3B][0] or not line.path.startswith(CLI)
        ]
        print(f"{rev} | {date.astimezone(timezone.utc).isoformat()} | "
              f"{metric(cumulative)} | {metric(adjusted)} | {PUBLISHED.get(rev, 'n/a')}")

    print("\nGit move evidence for the top 25")
    for path, rows in ranked(files)[:25]:
        moves = m3a_moves if path in m3a_moves else m3b_moves
        exclusions = m3a_exclusions if path in m3a_moves else m3b_exclusions
        status, old = moves[path]
        excluded = any(fnmatchcase(old, pattern) for pattern in exclusions)
        package = path.rsplit("/", 1)[0]
        tests = sorted(new for new in moves if new.rsplit("/", 1)[0] == package and new.endswith("_test.go"))
        named = [test.rsplit("/", 1)[-1] for test in tests if test.startswith(path[:-3])]
        print(f"{path} | {status} {old} | previously excluded: {excluded} | "
              f"package test renames {len(tests)} | same-prefix tests {', '.join(named) or 'none'}")
    moved = revisions[M3A]
    assert all(line.path in m3a_moves for line in moved)
    print("M3a rows on Git-renamed files:", metric(moved), "files =", len(group(moved, lambda line: line.path)))
    print("M3a rows matched unchanged in pre-M3a and final blobs:", metric(exact_move_matches(args.repo, moved, m3a_moves)))
    for rev, moves in ((M3A, m3a_moves), (M3B, m3b_moves)):
        tests = [path for path in moves if path.startswith("internal/ops/") and path.endswith("_test.go")]
        print(f"{rev}: {len(tests)} test files renamed into internal/ops/")

    c, u = counts(window)
    print("\nExclude CLI:", metric([line for line in window if not line.path.startswith(CLI)]))
    needed = u - c // 5
    print("Uncovered lines that must become covered:", needed)
    for title, groups in (("files", files), ("depth-3 dirs", dirs)):
        saved = 0
        selected = []
        for name, rows in ranked(groups):
            saved += counts(rows)[1]
            selected.append(name)
            if saved >= needed:
                break
        print(f"Minimum {title}: {len(selected)}, "
              f"gain {saved}, coverage {coverage(c, u - saved):.3f}%")
        print("\n".join(selected))


if __name__ == "__main__":
    main()
