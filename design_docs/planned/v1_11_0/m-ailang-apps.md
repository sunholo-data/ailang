# M-AILANG-APPS: make it easy to start, publish and share something built in AILANG

**Status**: Planned. Direction approved and queued (Mark, attended 2027-01-02). C and D each need their own
approved design before any code. Progress is tracked in [M-BLOOD-HILL-CLIMB](m-blood-hill-climb.md)
**Target**: v1.11.0 for slices A to C, then D and E
**Priority**: P1
**Dependencies**: none for A and B. C builds on scoped publish keys and on
[M-PKG-NAMESPACE-MIGRATION](../v1_8_0/m-pkg-namespace-migration.md)
**Lane** (PROGRAM.md): registry, docs and tooling. No language change and no motoko core change

## Why now

Blood, a new language from the OpenCode team, launched on 22 December 2026 and had 38,475 GitHub stars
on 2 January 2027. AILANG had 40. It shares several of our ideas: effects in the signature, package
permissions and contracts. People are now looking at languages for agent-written code, and some of them
should find AILANG.

Most of that attention came from reach we do not have. Three things are still worth copying or answering:

1. **One sentence gets an agent started.** Blood's homepage opens with a prompt to paste:
   "Set up Blood from https://github.com/anomalyco/blood and read its skill."
2. **It leads with a concrete example**, not with concepts.
3. **It has no central package registry**, and we found no official gallery of apps. We have a registry already.

The full comparison, including where Blood is ahead, is in the
[language tracker](../../ai-language-landscape.md#observations) under 2027-01-02.

## What we measured (2 January 2027)

| Question | Answer |
|---|---|
| Who publishes to our registry? | 171 packages: 170 under `sunholo`, 1 under `world` |
| How many install a command you can run? | At least 7 declare `[bin]` |
| Can an outsider publish? | Only by asking us. The publishing guide says "No self-serve signup" |
| What does the registry already store? | Effects for each package, and contracts verified out of contracts total (`sunholo/life`: 8 of 8) |
| What does an agent see if pointed at our repository? | `AGENTS.md`, which is for people changing AILANG, not for people using it |

So a marketplace opened today would show almost only our own work, and little of it can be run. We need
both: more apps of our own, and a way for other people to publish theirs.

## Slices

### A. One sentence to get started

A single line on the homepage and in the README that takes any coding agent from nothing to a verified
program. It points at one public skill, generated from the same source as the AILANG Bootstrap plugin so
the two cannot drift.

**Done when:** fresh sessions of Claude Code, Codex and one open-weight agent, each in a clean container
with no AILANG installed, go from that sentence to a program that passes `ailang verify`. Three runs each.
Publish every result, including the failures.

### B. A comparison people can check

Blood's README finds a rounding bug with random tests. AILANG finds the same bug without running the
code, then proves the fix:

```ailang
export pure func pageCountBuggy(rows: int) -> int
  requires { rows >= 0 }
  ensures { result * 25 >= rows }
{ rows / 25 }

export pure func pageCount(rows: int) -> int
  requires { rows >= 0, rows <= 1000000000000 }
  ensures { result * 25 >= rows, (result - 1) * 25 < rows }
{ (rows + 24) / 25 }
```

On v1.10.0, `ailang verify` reports the first as a violation with `rows = 1`, and the second as verified.
The bound on `rows` matters: without it the proof still passes, but with a note that `rows + 24` can
overflow a 64-bit integer.

Ground rules: credit Blood for the example, say plainly where it is ahead, and do not say "Blood cannot
prove anything". Its `verify` library exhaustively checks finite models. What its security policy rules out
is treating `requires` and `ensures` as proofs. Re-run everything on the day of publishing. Mark posts it.

### C. Publish without asking us

Sign in with GitHub and receive a scoped key for a namespace that matches your GitHub user or
organisation. Scoped keys, licence checks, hiding and removal already exist; what is missing is issuing
keys without a maintainer.

**Needs its own design document and an independent review**, because it lets strangers put code on our
servers. It must settle: reserved and lookalike names, rate limits, who handles abuse reports and how
fast, and whether to reuse the Sunholo sign-in service.

**Done when:** someone outside Sunholo publishes a package without contacting us.

### D. AILANG Apps

A view of the existing registry, not a second one. An app is a package you can run.

- **Browser apps first.** They run from a link and can be shared, and the visitor installs nothing.
- **Serve other people's apps from a separate domain**, so their code cannot reach our site's sessions.
- **Each page shows** what the app may access, how many of its contracts are verified, and its source.
- **"Build your own version"** gives the visitor a prompt for their agent.
- **Say what the numbers mean.** "8 of 8 contracts verified" does not mean the app is correct or safe.
  Use the wording rules from [M-INTENT-ASSURANCE](m-intent-assurance.md).

**Needs its own design document**, including whether apps need a new manifest table.

### E. Something worth browsing

A starter template that goes from idea to published link, and about ten small, good apps to open with.
Reuse what exists first: Game of Life, the terminal UI and the browser demos.

Mission loops build the apps (Mark, 2027-01-02). An app counts only if:

- a person would use it again, or send it to someone;
- it starts with one command or one click;
- its contracts say something about what the app is for, not only that a result is positive;
- it asks for no more access than it needs;
- Mark or another person has tried it.

Loops can produce many apps quickly. Ten good ones help, and a hundred thin ones would hide them.

## Order

A and B first, because they help whatever happens next. C and the apps in E can then run side by side, and
D opens once there are about ten apps worth showing.

Count outside publishers separately from our own apps. If C has been open for 30 days and nobody outside
Sunholo has published, the problem is reach or usefulness, and more of our own apps will not fix it.

## Not doing

- Competing with Blood on speed. It compiles to native code and we do not.
- Payments, ratings or paid listings.
- A second registry or a second package format.

## Open questions for Mark

1. Who answers abuse reports once anyone can publish?
2. Which domain should other people's browser apps run on?
