//go:build !ailang_lang

package main

import (
	"encoding/json"
	"strings"
	"unicode"

	"github.com/sunholo-data/ailang/internal/config"
)

// Turning a task directive into a subject line a person can read.
//
// The commit subject was `Task <id>: <the entire directive>` — the whole prompt,
// on one line, with no length bound. What that produced, measured 2026-09-11:
//
//	PR #1143  Task task-080f4657: {"project":"ailang","target":"ailang","request":"…
//	PR #1033  Task task-88a9fa95: `ailang lock` stamps a wall-clock `generated_at` …
//
// The second reads well only because that request happened to arrive as prose.
// A structured request lands as raw JSON in the subject line, and the PR title —
// derived from nothing at all — was `[agent] design-doc-creator: task-080f4657`.
// Neither says what the change is, so every PR costs a click.
//
// This is NOT a tradeoff against determinism, which was the question worth
// asking. The subject stays a pure function of committed inputs — no model, no
// network, same directive in, same subject out. Deterministic and uninformative
// were never the same constraint; the old code simply threw the informative part
// away.

// directiveSubjectMax is the subject budget. 68 leaves room for a
// `[agent] <id>: ` prefix inside git's conventional 72.
const directiveSubjectMax = 68

// jsonSubjectKeys are the fields a structured request might carry its human
// description in, most specific first.
//
// Ordered rather than "first string field": a JSON object's key order is not
// stable through Go's decoder, so picking arbitrarily would make the subject
// non-deterministic for the same input — the one property this must not lose.
var jsonSubjectKeys = []string{"request", "title", "summary", "description", "task", "goal"}

// summarizeDirective derives a short, human subject from a task directive.
//
// Returns "" when nothing usable can be derived; callers fall back to the task
// id rather than inventing a description.
func summarizeDirective(directive string) string {
	s := strings.TrimSpace(directive)
	if s == "" {
		return ""
	}

	// A structured request: pull the human field out rather than printing the
	// payload. Tried before line-splitting, because pretty-printed JSON would
	// otherwise yield "{" as its first line.
	if extracted := subjectFromJSON(s); extracted != "" {
		s = extracted
	}

	// An already-prefixed directive would otherwise produce
	// "Task X: Task X: …" once the caller adds its own prefix.
	s = stripTaskPrefix(s)

	// First non-empty line: a directive's later paragraphs are context, and a
	// subject that swallows them is the unbounded case all over again.
	for _, line := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			s = t
			break
		}
	}

	s = strings.Join(strings.Fields(s), " ") // collapse runs of whitespace
	s = strings.TrimSpace(stripTaskPrefix(s))
	if s == "" {
		return ""
	}
	return truncateOnWord(s, directiveSubjectMax)
}

// subjectFromJSON returns a human field from a JSON object directive, or "".
//
// Decodes the FIRST JSON value and ignores whatever follows, because by the time
// a directive reaches here it is rarely pure JSON: the skill path appends
// "Invoke the <skill> skill to complete this task." after the payload
// (buildSkillDirectiveWithConfig). json.Unmarshal rejects that as
// `invalid character 'I' after top-level value`, so this returned "" and the
// caller fell back to "first line" — which for a single-line payload is the
// whole blob. Measured 2026-09-13 on five design-doc PRs (#1145-#1149), every
// title reading:
//
//	[agent] design-doc-creator: {"workflow":"design-document-v1","project":"ail…
//
// Still a pure function of the directive: same bytes in, same subject out.
func subjectFromJSON(s string) string {
	if !strings.HasPrefix(s, "{") {
		return ""
	}
	var obj map[string]interface{}
	if err := json.NewDecoder(strings.NewReader(s)).Decode(&obj); err != nil {
		// Not JSON after all — a directive that merely starts with a brace is
		// prose, and prose is handled by the caller.
		return ""
	}
	for _, k := range jsonSubjectKeys {
		if v, ok := obj[k].(string); ok {
			if t := strings.TrimSpace(v); t != "" {
				return t
			}
		}
	}
	return ""
}

// stripTaskPrefix removes a leading "Task <id>: ".
func stripTaskPrefix(s string) string {
	const marker = "Task "
	if !strings.HasPrefix(s, marker) {
		return s
	}
	rest := s[len(marker):]
	colon := strings.Index(rest, ": ")
	// Bounded: a long "Task …" sentence that merely contains a colon later on is
	// prose, not a prefix, and must survive intact.
	if colon <= 0 || colon > 48 {
		return s
	}
	return strings.TrimSpace(rest[colon+2:])
}

// truncateOnWord shortens to at most max runes, breaking at a word boundary.
func truncateOnWord(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	cut := r[:max]
	// Back up to the last space so a subject never ends mid-word.
	for i := len(cut) - 1; i > max/2; i-- {
		if unicode.IsSpace(cut[i]) {
			return strings.TrimRight(string(cut[:i]), " \t.,;:—-") + "…"
		}
	}
	return strings.TrimRight(string(cut), " \t.,;:—-") + "…"
}

// taskSubject is the description to put on a PR or commit, most trustworthy
// source first.
//
// THE TITLE IS CARRIED, NOT DERIVED. The directive reaching this binary is the
// template-wrapped prompt, not the request: its first line is boilerplate, so
// the "first non-empty line" rule produced
//
//	PR #62  [agent] pkg-sunholo-testing-utils: You are an autonomous AIL…
//
// measured 2026-09-14 — a title naming the harness instead of the change. The
// earlier JSON fix (2026-09-13) addressed a different shape of the same
// mistake, which is the tell: deriving a description from a prompt produces a
// new wrong answer each time the prompt template changes. The task already HAS
// a human title, written by whoever asked; AILANG_TASK_TITLE carries it, and
// derivation is now only the fallback for a dispatcher too old to send it.
//
// A carried title can itself be opaque — Daneel names its requests "Daneel
// design <sha>", and every handoff wraps the parent's title in "Handoff: ", so
// three stages of one piece of work all read as a hash (PRs #1347, #1356, #1367,
// 2026-09-28). The handoff wrapping is always removed (the `[agent] <id>:`
// prefix already says which stage this is), and an opaque title yields to the
// subject of the original request (requestSubject).
func taskSubject(directive string) string {
	if t := config.TaskTitle(); t != "" {
		clean := strings.Join(strings.Fields(stripTaskPrefix(stripHandoffWrapping(t))), " ")
		if isOpaqueTitle(clean) {
			if s := requestSubject(directive); s != "" {
				return s
			}
		}
		// Same bounds as a derived subject: a title is human-written and
		// occasionally long, and an unbounded subject is the original bug.
		return truncateOnWord(clean, directiveSubjectMax)
	}
	return summarizeDirective(directive)
}

// agentPRTitle is the PR title: descriptive when we can be, and always
// deterministic.
//
// The task id moves into the body. It is a lookup key, not a description, and
// it was occupying the one line a reader actually sees.
func agentPRTitle(agentID, taskID, directive string) string {
	if subject := taskSubject(directive); subject != "" {
		return "[agent] " + agentID + ": " + subject
	}
	return "[agent] " + agentID + ": " + taskID
}

// agentCommitSubject is the git subject line for the wrapper's commit.
func agentCommitSubject(taskID, directive string) string {
	if subject := taskSubject(directive); subject != "" {
		return subject
	}
	return "Task " + taskID
}
