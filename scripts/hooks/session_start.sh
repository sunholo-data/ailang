#!/bin/bash
# session_start.sh - Claude Code SessionStart hook → Check User Inbox
#
# This script is called by Claude Code when a session starts.
# It checks the user inbox for new messages from autonomous agents
# using the ailang messages CLI, pinned to the CANONICAL store (prod Firestore).
# Hooks do not inherit a login shell, so the store is exported explicitly below.
#
# Hook configuration (.claude/hooks.json):
# {
#   "hooks": {
#     "SessionStart": {
#       "command": "scripts/hooks/session_start.sh",
#       "timeout": 10
#     }
#   }
# }
#
# Input:
#   stdin - JSON payload from Claude Code (hook event data)
#
# Environment variables:
#   CLAUDE_ENV_FILE - File to write environment variables to (provided by Claude Code)


# ISOLATED MISSION STAGE — emit nothing.
#
# A mission work item is meant to be FROZEN: same spec, same inputs, same result. This hook
# injects prompt-MATCHED brain resolutions, so its content differs run to run with whatever is
# in the brain DB that day. A stage whose input varies per run is not frozen, and the whole
# work-item design rests on it being so.
#
# It is also the shape this repo has already been burned by: d6060c325 fixed the SessionStart
# banner because "sessions arrived, found a backlog addressed to nobody in particular, and
# triaged it instead of the work they were started for". Measured 2026-09-08, a mission
# evaluator handed ambient repo instructions declined the job as a suspected prompt injection.
#
# The CONTROLLER is deliberately NOT isolated: it is a session-shaped agent and this context is
# doing its job there. Only frozen stage execution is exempted.
#
# Hook install runs FIRST, for every session including frozen stages: it adds nothing to the
# context (stderr only, silent when already installed) and stages push too. The pre-push hook
# refuses a dev push whose std/ interfaces drift from .stdlib-golden/ (#1274, #1318 reached dev
# by direct push, where PR CI never ran). A refusal here goes to stderr, which no session reads;
# git_health.sh (same SessionStart group) surfaces it as one line via `install_hooks.sh --check`
# for attended sessions, so it is reported once, by the hook whose job is reporting.
( cd "$(dirname "$0")/../.." 2>/dev/null && bash scripts/hooks/install_hooks.sh >&2 ) || true
# Coordinator tasks (AILANG_TASK_ID, set by the cloud dispatcher and the local provider script)
# are unattended for the same reason: 2026-09-28 two sprint-executor jobs read the unread-inbox
# banner, applied CLAUDE.md's attended "ask before acking" rule, and BLOCKED on turn 1 waiting
# for a user who does not exist (task-53f2673c, task-cb51ed78).
[ -n "${AILANG_MISSION_STAGE:-}" ] && exit 0
[ -n "${AILANG_TASK_ID:-}" ] && exit 0
[ "${AILANG_EVAL_RUN:-}" = "1" ] && exit 0

set -euo pipefail

# Read hook JSON from stdin (Claude Code sends hook data via stdin, not env var)
HOOK_JSON=$(cat || echo "{}")

# Configuration
DEFAULT_STATE_DIR="${HOME}/.ailang/state"
STATE_DIR="${STATE_DIR:-$DEFAULT_STATE_DIR}"
LOG_FILE="${STATE_DIR}/hooks.log"
LOCK_FILE="${STATE_DIR}/session_start.lock"

# Detect project root (where .claude/ directory is)
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"

# Ensure log directory exists
mkdir -p "$(dirname "$LOG_FILE")"

# Log function
log() {
    echo "[$(date -u +%Y-%m-%dT%H:%M:%SZ)] $*" >> "$LOG_FILE"
}

log "=== Session Start Hook Started ==="

# Switch GitHub auth to AI agent account for commits/pushes
# This ensures all AI-generated commits are attributed to sunholo-voight-kampff
if command -v gh &> /dev/null; then
    CURRENT_GH_USER=$(gh api user --jq '.login' 2>/dev/null || echo "")
    if [ "$CURRENT_GH_USER" != "sunholo-voight-kampff" ]; then
        if gh auth switch --user sunholo-voight-kampff 2>/dev/null; then
            log "Switched GitHub auth to sunholo-voight-kampff"
        else
            log "Could not switch to sunholo-voight-kampff (account may not be configured)"
        fi
    else
        log "GitHub auth already set to sunholo-voight-kampff"
    fi
fi

# Get current version. Primary source: newest git tag (authoritative — set by
# the release workflow). Fallback: newest version string in CHANGELOG.md.
# The root CHANGELOG.md is now an index referencing per-series files
# (e.g. "v0.18-current.md"), so a naive grep/head would pin to an old series.
get_current_version() {
    local tag
    tag=$(git -C "$PROJECT_ROOT" tag --sort=-version:refname 2>/dev/null \
          | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | head -1)
    if [ -n "$tag" ]; then
        echo "$tag"
        return
    fi
    local CHANGELOG="$PROJECT_ROOT/CHANGELOG.md"
    if [ -f "$CHANGELOG" ]; then
        grep -oE 'v[0-9]+\.[0-9]+\.[0-9]+' "$CHANGELOG" \
          | sort -t. -k1.2,1n -k2,2n -k3,3n \
          | tail -1
    else
        echo "unknown"
    fi
}

CURRENT_VERSION=$(get_current_version)
log "Current AILANG version: $CURRENT_VERSION"

# Prevent duplicate execution within 3 seconds
# Claude Code seems to run SessionStart hook twice on session start
if [ -f "$LOCK_FILE" ]; then
    LOCK_AGE=$(($(date +%s) - $(stat -f %m "$LOCK_FILE" 2>/dev/null || stat -c %Y "$LOCK_FILE" 2>/dev/null || echo 0)))
    if [ "$LOCK_AGE" -lt 3 ]; then
        log "Skipping duplicate execution (lock file age: ${LOCK_AGE}s)"
        # Output empty context to avoid breaking Claude Code
        jq -n \
          --arg context "📭 Agent inbox: Already checked in this session." \
          '{
            "hookSpecificOutput": {
              "hookEventName": "SessionStart",
              "additionalContext": $context
            }
          }'
        exit 0
    fi
fi

# Create lock file
touch "$LOCK_FILE"
log "Created lock file to prevent duplicate execution"

# Parse Claude hook JSON from stdin
SESSION_ID=$(echo "$HOOK_JSON" | jq -r '.sessionId // "unknown"')
USER_ID=$(echo "$HOOK_JSON" | jq -r '.userId // "unknown"')
log "Session ID: $SESSION_ID"
log "User ID: $USER_ID"

# GitHub issue import is now handled by the coordinator daemon's github_sync
# (see coordinator.github_sync.enabled in ~/.ailang/config.yaml)
# The hook no longer imports directly to avoid routing to wrong inbox.
# If coordinator is not running, issues can still be imported manually:
#   ailang messages import-github --inbox design-doc-creator
log "GitHub import handled by coordinator (github_sync enabled)"

# Read the CANONICAL message store, not this machine's local SQLite.
#
# Hooks do not inherit a login shell, so exports in ~/.zshenv are NOT in scope here.
# Without pinning the store the hook queries local SQLite and reports a number that
# has nothing to do with the shared inbox: measured 2026-08-26, the banner said
# "16 unread" while the canonical store held 74, including four months of public
# feedback nobody had seen. A quiet banner is the single most effective way to make
# a full inbox look empty, so pin it explicitly rather than inheriting.
#
# Overridable: set AILANG_STORAGE_MESSAGING/_PROJECT before the hook to point elsewhere
# (e.g. =local to inspect this machine's private inbox). AILANG_STORAGE_MESSAGING is
# the per-store override of the ONE plane switch AILANG_STORAGE (M-V1-SIMPLIFY-S3 M3).
export AILANG_STORAGE_MESSAGING="${AILANG_STORAGE_MESSAGING:-gcp}"
export AILANG_MESSAGES_PROJECT="${AILANG_MESSAGES_PROJECT:-ailang-multivac}"

# The retired selectors are HARD ERRORS in a current binary. Inherited from a
# ~/.zshenv that predates M3 they would make every query below fail — and the
# `|| echo "[]"` fallbacks would render that as an EMPTY inbox, the exact failure
# this hook exists to prevent. Unset them for the hook's own queries and say so
# in the banner; the shell that exports them still has to be fixed.
RETIRED_STORE_VARS=""
for _v in AILANG_MESSAGES_STORE AILANG_COORDINATOR_REMOTE AILANG_CHAINS_READ AILANG_CHAINS_CLOUD; do
    if [ -n "$(printenv "$_v" 2>/dev/null)" ]; then
        RETIRED_STORE_VARS="${RETIRED_STORE_VARS:+$RETIRED_STORE_VARS }$_v"
        unset "$_v"
    fi
done
if [ -n "$RETIRED_STORE_VARS" ]; then
    log "WARNING: retired selector(s) exported in this shell: $RETIRED_STORE_VARS — use AILANG_STORAGE_MESSAGING / _COORDINATOR / _OBSERVATORY"
fi

# Cap the startup injection at 5 most-recent unread messages; full backlog
# is still visible via `ailang messages list --unread`.
INBOX_DUMP_LIMIT="${AILANG_INBOX_DUMP_LIMIT:-5}"
ALL_MESSAGES_JSON=$(ailang messages list --unread --json 2>/dev/null || echo "[]")
UNREAD_COUNT=$(echo "$ALL_MESSAGES_JSON" | jq 'length' 2>/dev/null || echo "0")

# A binary that predates the plane switch (M-V1-SIMPLIFY-S3 M3, after v0.38.8) ignores
# AILANG_STORAGE_MESSAGING silently — it reads local SQLite and exits 0, so the count
# above would be wrong with no error anywhere. Probe with an INVALID value: a current
# binary refuses it, an old one lists normally.
STORE_LABEL="canonical (prod)"
if AILANG_STORAGE_MESSAGING=__invalid__ ailang messages list --unread --json >/dev/null 2>&1; then
    # An invalid store value SUCCEEDED, so this binary is not reading the variable
    # at all — the count above came from local SQLite regardless of what we exported.
    STORE_LABEL="LOCAL ONLY — binary predates the AILANG_STORAGE_MESSAGING switch, run 'make quick-install'"
    log "WARNING: ailang binary ignores AILANG_STORAGE_MESSAGING; inbox count is local-only"
fi
if [ -n "$RETIRED_STORE_VARS" ]; then
    STORE_LABEL="$STORE_LABEL — WARNING: this shell exports retired $RETIRED_STORE_VARS; replace with AILANG_STORAGE_MESSAGING=gcp"
fi
MESSAGES_JSON=$(echo "$ALL_MESSAGES_JSON" | jq ".[:${INBOX_DUMP_LIMIT}]" 2>/dev/null || echo "[]")

# Function to query brain for relevant context based on recent files
# Bound a command's runtime. macOS ships no coreutils `timeout`, so use perl's alarm.
# Guards against `ailang cache search` blocking ~30s on its Ollama embedding request
# whenever an eval job holds the GPU with a large model (see AILANG_BRAIN_TIMEOUT).
run_bounded() {
    local secs="$1"; shift
    perl -e 'alarm(shift @ARGV); exec @ARGV' "$secs" "$@" 2>/dev/null
}

get_brain_context() {
    local BRAIN_CONTEXT=""
    local BRAIN_TIMEOUT="${AILANG_BRAIN_TIMEOUT:-3}"

    # Check if brain hooks are disabled
    if [ "${AILANG_BRAIN_HOOKS:-1}" = "0" ]; then
        echo ""
        return
    fi

    # Check if ailang supports cache command
    if ! command -v ailang &> /dev/null; then
        echo ""
        return
    fi

    # Check if any brain DB exists (graceful bootstrap)
    if [ ! -f "$PROJECT_ROOT/.ailang/state/brain.db" ] && [ ! -f "$HOME/.ailang/state/brain.db" ]; then
        echo ""
        return
    fi

    # Get recently modified files for context query
    local RECENT_FILES
    RECENT_FILES=$(git diff --name-only HEAD~3 HEAD 2>/dev/null | head -5 | tr '\n' ',' | sed 's/,$//')

    local BRAIN_RESULTS=""
    if [ -n "$RECENT_FILES" ]; then
        # Search brain based on recently touched files
        BRAIN_RESULTS=$(run_bounded "$BRAIN_TIMEOUT" ailang cache search --context "$RECENT_FILES" --limit 2 2>/dev/null || echo "")
    fi

    # Also do a general search based on current branch/task
    local BRANCH_NAME
    BRANCH_NAME=$(git branch --show-current 2>/dev/null || echo "")
    if [ -n "$BRANCH_NAME" ] && [ "$BRANCH_NAME" != "dev" ] && [ "$BRANCH_NAME" != "main" ]; then
        local BRANCH_RESULTS
        BRANCH_RESULTS=$(run_bounded "$BRAIN_TIMEOUT" ailang cache search "${BRANCH_NAME//-/ }" --limit 1 2>/dev/null || echo "")
        if [ -n "$BRANCH_RESULTS" ] && ! echo "$BRANCH_RESULTS" | grep -q "No results"; then
            BRAIN_RESULTS="${BRAIN_RESULTS}
${BRANCH_RESULTS}"
        fi
    fi

    # Only output if we got results
    if [ -n "$BRAIN_RESULTS" ] && ! echo "$BRAIN_RESULTS" | grep -q "No results"; then
        # Filter to just the result lines (skip metadata)
        local FILTERED
        FILTERED=$(echo "$BRAIN_RESULTS" | grep -E '^\s+[0-9]+\.|^\s+[0-9]+[dhm] ago' | head -6)
        if [ -n "$FILTERED" ]; then
            BRAIN_CONTEXT="
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
🧠 BRAIN: Relevant knowledge for this session
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
$FILTERED
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
            log "Brain context injected ($(echo "$FILTERED" | wc -l | tr -d ' ') entries)"
        fi
    fi

    echo "$BRAIN_CONTEXT"
}

# ── Pending approvals: the lead line, and the only genuinely actionable one ──
#
# The message plane's binding constraint moved. Delivery, execution and the
# design→plan→execute handoff all work now (measured 2026-09-07/08), so what
# stalls the loop is no longer a lost message — it is a decision nobody was
# told was waiting. Six approvals sat pending in prod the day this was written,
# the oldest 8h, each one holding a finished branch; the banner said "20 unread"
# and nothing about any of them.
#
# Unread counts are ambient. A pending approval is addressed to WHOEVER IS HERE,
# so it leads, and it is the one block that names commands meant to be run.
#
# Fail-loud, per Principle 2: an unreachable queue prints UNREADABLE, never 0.
# "No approvals pending" and "I could not ask" are the same picture to a reader
# and opposite facts, and this project has been burned by exactly that shape
# (the inbox banner reading local SQLite while prod held four months of unseen
# feedback, 2026-08-26).
get_approvals_context() {
    local APPROVALS_TIMEOUT="${AILANG_APPROVALS_TIMEOUT:-5}"
    local PLANE="${AILANG_APPROVALS_REMOTE:-gcp}"

    if [ "${AILANG_APPROVALS_HOOK:-1}" = "0" ] || ! command -v ailang &> /dev/null; then
        echo ""
        return
    fi

    local JSON
    JSON=$(run_bounded "$APPROVALS_TIMEOUT" ailang coordinator approvals --remote "$PLANE" --json 2>/dev/null || echo "")

    if [ -z "$JSON" ] || ! echo "$JSON" | jq -e '.pending' >/dev/null 2>&1; then
        log "Approvals query FAILED or timed out (plane: $PLANE)"
        echo "⚖️  APPROVALS: UNREADABLE — could not reach the ${PLANE} queue (this is NOT 'none pending')
     retry: ailang coordinator approvals --remote ${PLANE}"
        return
    fi

    local COUNT ORPHANS AUTHORITY IDENTITY AUTH_REASON ACTIONABLE
    COUNT=$(echo "$JSON" | jq '.pending | length')
    ORPHANS=$(echo "$JSON" | jq '.orphans // 0')
    AUTHORITY=$(echo "$JSON" | jq -r '.authority // false')
    IDENTITY=$(echo "$JSON" | jq -r '.identity // ""')
    AUTH_REASON=$(echo "$JSON" | jq -r '.authority_reason // ""')
    ACTIONABLE=$(echo "$JSON" | jq '[.pending[] | select(.agent_actionable)] | length')

    if [ "$COUNT" -eq 0 ] && [ "$ORPHANS" -eq 0 ]; then
        log "No pending approvals on $PLANE"
        echo ""
        return
    fi

    # Oldest first — age is the whole signal. A row that has waited a day is a
    # finished branch nobody merged, not a new arrival.
    local ROWS
    ROWS=$(echo "$JSON" | jq -r '
        .pending | sort_by(.created_at) | .[0:5] | .[] |
        "     " + .task_id
          + "  " + (if .age_hours >= 24 then ((.age_hours/24)|floor|tostring) + "d"
                    else ((.age_hours)|floor|tostring) + "h" end)
          + (if .agent_actionable then "  ✓you-may" else "" end)
          + (if (.diff_available|not) then "  ⚠NO-DIFF" else "  " + (.changed_files|tostring) + "f" end)
          + (if (.handoff_targets|length) > 0 then "  →dispatches " + (.handoff_targets|join(",")) else "" end)
          + "  " + (.description // "" | .[0:72])' 2>/dev/null)

    local HEADER="⚖️  ${COUNT} APPROVAL(S) PENDING on ${PLANE} — work is finished and waiting on a decision"
    if [ "$COUNT" -eq 0 ]; then
        HEADER="⚖️  0 pending, but ${ORPHANS} STUCK task(s) the queue cannot show"
    fi

    local ORPHAN_LINE=""
    if [ "$ORPHANS" -gt 0 ]; then
        ORPHAN_LINE="
     ⚠ plus ${ORPHANS} orphaned (awaiting an approval record that does not exist):
       ailang coordinator approvals --remote ${PLANE} --clear-orphans"
    fi

    # Say who this session IS, and therefore whether it may decide.
    #
    # Authority is identity, not row quality (Mark, attended 2026-09-08): the
    # default is none, and controller sessions — attended, or a mission loop on
    # fable/astra/opus — may resolve unattended. The grant comes off the driver's
    # own exports, so a controller demoted to a dry-out rung loses it by itself.
    #
    # It is ADVICE. An agent and Mark drive the same CLI against the same store,
    # so nothing printed here can enforce anything; claiming otherwise would be a
    # safeguard that does not exist.
    local POLICY_LINE
    if [ "$AUTHORITY" = "true" ]; then
        POLICY_LINE="     YOU MAY DECIDE as ${IDENTITY} — ${ACTIONABLE} of ${COUNT} covered (✓you-may). ${AUTH_REASON}
     Rows without ✓you-may stay Mark's (no visible diff, or an evaluator verdict that is not PASS)."
    else
        POLICY_LINE="     NOT yours to decide — surface, do not resolve. ${AUTH_REASON}"
    fi

    echo "$HEADER
$ROWS$ORPHAN_LINE
     review: ailang coordinator approvals --remote ${PLANE} [--full]
     act:    ailang coordinator approve|reject <task-id> --remote ${PLANE} --yes
$POLICY_LINE"
}

# Function to check for active sprint and return context
get_sprint_context() {
    local SPRINT_DIR="$PROJECT_ROOT/.ailang/state/sprints"
    local SPRINT_CONTEXT=""

    if [ -d "$SPRINT_DIR" ]; then
        for SPRINT_FILE in "$SPRINT_DIR"/sprint_*.json; do
            if [ -f "$SPRINT_FILE" ] && grep -q '"status": "in_progress"' "$SPRINT_FILE" 2>/dev/null; then
                local SPRINT_ID=$(jq -r '.sprint_id // "unknown"' "$SPRINT_FILE" 2>/dev/null)
                local DESIGN_DOC=$(jq -r '.design_doc // ""' "$SPRINT_FILE" 2>/dev/null)
                local TOTAL_MILESTONES=$(jq '.features | length' "$SPRINT_FILE" 2>/dev/null || echo 0)
                local COMPLETED=$(jq '[.features[] | select(.passes == true)] | length' "$SPRINT_FILE" 2>/dev/null || echo 0)
                local NEXT_MILESTONE=$(jq -r '.features[] | select(.passes == null) | .id' "$SPRINT_FILE" 2>/dev/null | head -1)
                local NEXT_DESCRIPTION=$(jq -r --arg id "$NEXT_MILESTONE" '.features[] | select(.id == $id) | .description' "$SPRINT_FILE" 2>/dev/null)
                local NEXT_CRITERIA=$(jq -r --arg id "$NEXT_MILESTONE" '.features[] | select(.id == $id) | .acceptance_criteria // [] | .[]' "$SPRINT_FILE" 2>/dev/null | head -5)

                if [ -n "$NEXT_MILESTONE" ]; then
                    SPRINT_CONTEXT="
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
🏃 ACTIVE SPRINT: $SPRINT_ID
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━

Progress: $COMPLETED/$TOTAL_MILESTONES milestones complete
Design doc: $DESIGN_DOC
JSON file: $SPRINT_FILE

▶ NEXT MILESTONE: $NEXT_MILESTONE
  $NEXT_DESCRIPTION

Acceptance criteria:
$(echo "$NEXT_CRITERIA" | sed 's/^/  • /')

💡 Use this milestone's criteria to guide your work.
   Run checkpoint when done: .claude/skills/sprint-executor/scripts/milestone_checkpoint.sh $NEXT_MILESTONE
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
                else
                    SPRINT_CONTEXT="
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
🏃 ACTIVE SPRINT: $SPRINT_ID (ALL MILESTONES COMPLETE!)
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━

Progress: $COMPLETED/$TOTAL_MILESTONES milestones complete ✅

💡 Sprint appears complete. Consider:
   1. Update JSON status to \"completed\"
   2. Final commit with sprint summary
   3. Move design doc to implemented/
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
                fi
                log "Found active sprint: $SPRINT_ID ($COMPLETED/$TOTAL_MILESTONES complete)"
                break
            fi
        done
    fi
    echo "$SPRINT_CONTEXT"
}

if [ "$UNREAD_COUNT" -eq 0 ]; then
    log "No unread messages"

    # Export empty message indicator to Claude Code environment
    if [ -n "${CLAUDE_ENV_FILE:-}" ]; then
        echo "export AGENT_INBOX_COUNT=0" >> "$CLAUDE_ENV_FILE"
        log "Exported AGENT_INBOX_COUNT=0 to CLAUDE_ENV_FILE"
    fi

    # Check for active sprint and brain context even when no inbox messages
    SPRINT_CONTEXT=$(get_sprint_context)
    BRAIN_CONTEXT=$(get_brain_context)
    # An empty inbox does NOT mean an empty decision queue — the two are
    # independent, and approvals outlive the messages that created them.
    APPROVALS_CONTEXT=$(get_approvals_context)

    # Output context (will appear in system reminders)
    echo "📦 AILANG $CURRENT_VERSION"
    if [ -n "$APPROVALS_CONTEXT" ]; then
        echo "$APPROVALS_CONTEXT"
    fi
    echo "📭 Agent inbox: No unread messages — store: $STORE_LABEL"
    if [ -n "$SPRINT_CONTEXT" ]; then
        echo "$SPRINT_CONTEXT"
    fi
    if [ -n "$BRAIN_CONTEXT" ]; then
        echo "$BRAIN_CONTEXT"
    fi

    log "Outputted context to Claude"
    exit 0
fi

log "Found $UNREAD_COUNT unread message(s)"

# Export message count to Claude Code environment
if [ -n "${CLAUDE_ENV_FILE:-}" ]; then
    echo "export AGENT_INBOX_COUNT=$UNREAD_COUNT" >> "$CLAUDE_ENV_FILE"
    log "Exported AGENT_INBOX_COUNT=$UNREAD_COUNT to CLAUDE_ENV_FILE"
fi

# Export messages as environment variable (base64 encoded to handle special characters)
if [ -n "${CLAUDE_ENV_FILE:-}" ]; then
    MESSAGES_B64=$(echo "$MESSAGES_JSON" | base64)
    echo "export AGENT_INBOX_MESSAGES='$MESSAGES_B64'" >> "$CLAUDE_ENV_FILE"
    log "Exported AGENT_INBOX_MESSAGES (base64 encoded JSON) to CLAUDE_ENV_FILE"
fi

# Get sprint context (brain context is now handled by user-level hook ~/.ailang/hooks/brain_session.sh)
SPRINT_CONTEXT=$(get_sprint_context)

# If many messages (5+), try to generate triage summary
TRIAGE_SUMMARY=""
if [ "$UNREAD_COUNT" -ge 5 ]; then
    TRIAGE_OUTPUT=$(ailang messages triage --threshold 0.50 2>/dev/null || echo "")
    if [ -n "$TRIAGE_OUTPUT" ] && echo "$TRIAGE_OUTPUT" | grep -q "Cluster"; then
        TRIAGE_SUMMARY="
📊 TRIAGE SUMMARY (clustered by intent):
$TRIAGE_OUTPUT"
        log "Triage summary generated for $UNREAD_COUNT messages"
    fi
fi

# Build formatted context string for Claude
# The MESSAGES_JSON comes from the CLI and has format:
# [{"id":"msg_xxx","from_agent":"test","to_inbox":"user","title":"Title","payload":"...","status":"unread","created_at":"..."}]
INBOX_HEADER="📬 AGENT INBOX: $UNREAD_COUNT unread — store: $STORE_LABEL"
if [ "$UNREAD_COUNT" -gt "$INBOX_DUMP_LIMIT" ] 2>/dev/null; then
    INBOX_HEADER="$INBOX_HEADER (showing $INBOX_DUMP_LIMIT most recent)"
fi

# The banner is AMBIENT CONTEXT, not a work queue.
#
# It used to print four lines per message for the five most recent, plus a triage
# instruction block ("After handling: ack <id>"). Read at the top of a session
# that was opened to do something else, that is an implied task list: sessions
# arrived, saw a backlog addressed to nobody in particular, and triaged it
# instead of the work they were started for. Most of the volume is eval-suite and
# mission chatter that no session needs to act on.
#
# What a session genuinely needs at startup is: the plane it is reading (a wrong
# store is silently wrong), that a backlog exists at all, and HOW TO SEND — the
# capability is worth more than the queue, and nothing else advertises it.
# Details stay one command away.
SENDER_SUMMARY=$(echo "$ALL_MESSAGES_JSON" | jq -r '
    [.[] | .from_agent // "?"] | group_by(.) | map({n: length, who: .[0]})
    | sort_by(-.n) | .[0:3] | map("\(.who) \(.n)") | join(", ")' 2>/dev/null || echo "")
INBOX_LINE="📬 $UNREAD_COUNT unread — store: $STORE_LABEL"
if [ -n "$SENDER_SUMMARY" ]; then
    INBOX_LINE="$INBOX_LINE · mostly: $SENDER_SUMMARY"
fi

# Approvals lead. They are the only block here that is addressed to whoever is
# reading it, and the only one naming commands meant to be run.
APPROVALS_CONTEXT=$(get_approvals_context)
if [ -n "$APPROVALS_CONTEXT" ]; then
    APPROVALS_CONTEXT="$APPROVALS_CONTEXT
"
fi

CONTEXT_MESSAGE=$(cat <<EOF
📦 AILANG $CURRENT_VERSION
$APPROVALS_CONTEXT$INBOX_LINE
   Ambient, not a task list — read only if this session is about messages:
     ailang messages list --unread --json     (full ids + bodies; 'read' marks read)
   Send work to an agent (handoff topology comes from the registry, not the body):
     ailang messages send <inbox> "<body>" --title "<t>" [--type feedback]
     inboxes: design-doc-creator · sprint-planner · pkg:sunholo/<package> · user
   LOOK UP the inbox — a wrong one is FILED, NOT DISPATCHED, and only bounces:
     ailang messages inboxes            what each inbox does, and which dispatch
     ailang coordinator agents          the 37 agents on the LIVE plane
     ailang coordinator agents <id>     one agent, declared vs effective (defaults are NOT unset)
$TRIAGE_SUMMARY
$SPRINT_CONTEXT
EOF
)

log "Context message prepared (length: ${#CONTEXT_MESSAGE} chars)"

# Output plain text to stdout
# Note: This appears in system reminders but may have length limits
# Messages are NOT marked as read - Claude must acknowledge them with: ailang messages ack <id>
echo "$CONTEXT_MESSAGE"

# Background: warm embedding cache for neural search (non-blocking)
# This prevents cold-cache hangs when design-doc-creator uses --neural
#
# `>/dev/null 2>&1` IS LOAD-BEARING — without it this line is non-blocking for the SCRIPT and
# blocking for every CONSUMER that captures our stdout (2026-08-14, motoko mission iteration 5).
# A backgrounded child inherits stdout, so a `$(...)`-style capture cannot see EOF until the CHILD
# exits, however promptly the script itself `exit 0`s. Claude Code captures hook stdout (that is
# how this banner reaches the session), so the SessionStart hook was effectively held open for as
# long as the warmup ran — bounded only by its own `--timeout 3m`, i.e. 180s against the mission
# driver's 120s model-probe cap. Measured: capture arm 8433ms vs redirected arm 8ms vs 237ms with
# the background child removed; one real hook capture took 96,377ms. That is what produced the
# fleet's "probe timed out — captured output: ''" refusals (47/186 fires on v1, 6/11 on motoko,
# 0/89 on world, the one mission with no hooks at all). See queue item 5a.
if command -v ailang &> /dev/null; then
    ailang docs embed-warmup --quiet --timeout 3m >/dev/null 2>&1 &
    log "Started background embedding cache warmup (PID: $!)"
fi

log "=== Session Start Hook Completed ==="
exit 0
