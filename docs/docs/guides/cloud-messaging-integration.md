---
sidebar_position: 22
title: Cloud Messaging Integration
description: How to send messages to AILANG agents and receive results — REST API, Firestore, and Pub/Sub integration options
tier: experimental
reviewed: 2026-11-26
reviewBy: 2027-02-26
---

# Cloud Messaging Integration Guide

How to send messages to AILANG agents and receive results from an external client (mobile app, web app, CI/CD pipeline, or custom CLI).

## Architecture Overview

The coordinator runs on Cloud Run and exposes a REST API for message ingestion. Clients send a single HTTP POST — the coordinator handles storage (Firestore) and notification (Pub/Sub) internally.

```mermaid
flowchart TD
    C["Your Client"] -->|"POST /api/messages (inbox, title, content, from)"| CO["Cloud Coordinator (Cloud Run)<br/>1. Store in Firestore, 2. Publish Pub/Sub<br/>3. Route to inbox, 4. Dispatch Cloud Run Job"]
    CO -->|"AILANG_GIT_MODE, AILANG_PUSH_BRANCH, AILANG_TASK_ID"| AG["Agent Executor<br/>Git guardrails via PreToolUse hook<br/>Streams events & pushes git branch"]
    AG -->|"ailang-events Pub/Sub"| DB["Dashboard (Cloud Run)<br/>BroadcastTaskEvent() -> WebSocket /ws"]
    AG -->|"ailang-completions Pub/Sub"| CO2["Coordinator Completion<br/>Updates task status & posts to inbox"]
    CO2 -->|"GET /api/messages / Firestore / Pub/Sub"| C
    DB -.->|"WSS /ws live stream"| C
```

`POST /api/messages` returns `201 Created` after the message is stored. The coordinator publishes a best-effort Pub/Sub notification when configured. If publishing fails, the message stays stored and the coordinator logs the failure.

## Prerequisites

- The AILANG coordinator deployed on Cloud Run (or running locally)
- **REST clients** need an HTTP client and the [coordinator API key](#coordinator-api-key).
- **Firestore clients** need the Firestore SDK and [IAM permissions](#required-iam-roles).
- **Pub/Sub clients**: Pub/Sub SDK + a Terraform-managed subscription (see [Provisioning Client Subscriptions](#provisioning-client-subscriptions-terraform))

## Sending a Message

### Option 1: REST API (Recommended)

Use a trusted client with `COORDINATOR_URL` set to the service base URL and
[`COORDINATOR_API_KEY`](#coordinator-api-key) set to the shared secret.
Save the Bash examples in one script and run it with curl 7.76 or later and jq installed.
Substitute an [inbox](#available-inboxes) configured on your deployment.

```bash
set -eo pipefail
submission=$(curl --fail-with-body --silent --show-error "$COORDINATOR_URL/api/messages" \
  -H "Authorization: Bearer $COORDINATOR_API_KEY" \
  -H 'Content-Type: application/json' \
  --data '{
    "inbox": "design-doc-creator",
    "title": "Semantic caching",
    "content": "Design a semantic cache with configurable expiration.",
    "from": "my-client"
  }')
printf '%s\n' "$submission" | jq .
```

All four strings are required. Optional fields include `category` (default `general`),
`message_type` (default `request`), `github_repo`, `github_issue`, `requires` (worker tags)
and `inputs` (task inputs).

A `201 Created` response contains `message_id`, `inbox` and `status` (`unread`).
It confirms storage. Notification and dispatch can still fail.
Save the response for [Polling for Completion](#polling-for-completion).

| HTTP status | What to check |
|---|---|
| `400` | JSON syntax, required fields and task inputs |
| `401` | Client bearer token and coordinator key configuration |
| `500` | Message store operation failed |
| `503` | Coordinator has no message store configured |

### Per-request API keys (retired)

Remove `anthropic_api_key` from the request body. Supplying a key returns `400`.
The coordinator uses its own provider credentials.

### Option 2: Direct Firestore + Pub/Sub (Advanced)

For advanced use cases where you need direct control over storage and notification, you can bypass the REST API and write to Firestore + Pub/Sub directly. This requires GCP client SDKs (Firestore + Pub/Sub).

**Topics** (all follow the pattern `{prefix}-{base}`, default prefix: `ailang`):

| Full Topic Name | Purpose |
|-----------------|---------|
| `ailang-messages` | Publish message notifications here |
| `ailang-events` | Subscribe for real-time execution progress |
| `ailang-tasks` | Internal: coordinator dispatches jobs |
| `ailang-completions` | Internal: jobs report completion |

#### Step 1: Store in Firestore

Store the full message in the `messages` collection:

```json
{
  "message_id": "550e8400-e29b-41d4-a716-446655440000",
  "from_agent": "my-client",
  "to_inbox": "design-doc-creator",
  "message_type": "request",
  "title": "Create design doc for caching feature",
  "payload": "We need a design document for implementing semantic caching...",
  "category": "feature",
  "status": "unread",
  "created_at": "2026-03-10T15:00:00Z"
}
```

**Required fields:**

| Field | Type | Description |
|-------|------|-------------|
| `message_id` | string (UUID) | Unique message identifier |
| `from_agent` | string | Your client identity (e.g., `"my-app"`, `"ci-pipeline"`) |
| `to_inbox` | string | Target agent inbox (see [Available Inboxes](#available-inboxes)) |
| `title` | string | Brief summary (shown in listings) |
| `payload` | string | Full message content / task description |
| `status` | string | Always `"unread"` for new messages |
| `created_at` | string (RFC3339) | Creation timestamp |

**Optional fields:**

| Field | Type | Description |
|-------|------|-------------|
| `message_type` | string | `"request"`, `"notification"`, `"response"` |
| `category` | string | `"bug"`, `"feature"`, `"general"`, `"research"` |
| `github_issue` | int | Linked GitHub issue number |
| `github_repo` | string | GitHub repo (e.g., `"owner/repo"`) |

#### Step 2: Publish Notification to Pub/Sub

Publish a **lightweight notification** to the `ailang-messages` topic. The notification just carries the message ID — the coordinator fetches full content from Firestore.

**Pub/Sub message payload** (JSON):

```json
{
  "message_id": "550e8400-e29b-41d4-a716-446655440000"
}
```

**Pub/Sub message attributes** (key-value metadata for routing):

| Attribute | Value | Required |
|-----------|-------|----------|
| `inbox` | Target agent inbox (e.g., `"design-doc-creator"`) | Yes |
| `from_agent` | Your client identity | Yes |
| `workspace` | Project identifier (e.g., `"sunholo-data/ailang"`) | Recommended |
| `category` | Message category (e.g., `"feature"`) | Optional |
| `message_type` | Message type (e.g., `"request"`) | Optional |

**Ordering key**: Set to the `inbox` value. This ensures messages to the same agent are delivered in order.

<details>
<summary>Direct Firestore + Pub/Sub examples: Python, Node.js, Go, curl</summary>

```python
# Python (google-cloud-firestore + google-cloud-pubsub)
from google.cloud import pubsub_v1, firestore
import json, uuid
from datetime import datetime, timezone

db = firestore.Client(project=PROJECT_ID)
message_id = str(uuid.uuid4())
db.collection("messages").document(message_id).set({
    "message_id": message_id, "from_agent": "my-python-app",
    "to_inbox": "design-doc-creator", "message_type": "request",
    "title": "Create design doc for caching",
    "payload": "We need semantic caching with TTL support...",
    "category": "feature", "status": "unread",
    "created_at": datetime.now(timezone.utc).isoformat(),
})

publisher = pubsub_v1.PublisherClient()
topic_path = publisher.topic_path(PROJECT_ID, f"{TOPIC_PREFIX}-messages")
publisher.publish(
    topic_path, data=json.dumps({"message_id": message_id}).encode("utf-8"),
    inbox="design-doc-creator", from_agent="my-python-app",
    workspace="sunholo-data/ailang", category="feature",
    message_type="request", ordering_key="design-doc-creator",
).result()
```

```javascript
// Node.js (@google-cloud/firestore + @google-cloud/pubsub)
const { PubSub } = require("@google-cloud/pubsub");
const { Firestore } = require("@google-cloud/firestore");
const { v4: uuidv4 } = require("uuid");

const messageId = uuidv4();
await new Firestore({ projectId: PROJECT_ID }).collection("messages").doc(messageId).set({
  message_id: messageId, from_agent: "my-node-app", to_inbox: inbox,
  message_type: "request", title, payload: content, category,
  status: "unread", created_at: new Date().toISOString(),
});
await new PubSub({ projectId: PROJECT_ID }).topic(`${TOPIC_PREFIX}-messages`, { enableMessageOrdering: true })
  .publishMessage({
    data: Buffer.from(JSON.stringify({ message_id: messageId })),
    attributes: { inbox, from_agent: "my-node-app", workspace: "sunholo-data/ailang", category, message_type: "request" },
    orderingKey: inbox,
  });
```

```go
// Go (cloud.google.com/go/{firestore,pubsub})
messageID := uuid.New().String()
fsClient.Collection("messages").Doc(messageID).Set(ctx, map[string]interface{}{
    "message_id": messageID, "from_agent": "my-go-app", "to_inbox": inbox,
    "message_type": "request", "title": title, "payload": content,
    "category": "feature", "status": "unread", "created_at": time.Now().UTC().Format(time.RFC3339),
})
topic := psClient.Topic(fmt.Sprintf("%s-messages", prefix))
topic.EnableMessageOrdering = true
data, _ := json.Marshal(map[string]string{"message_id": messageID})
_, err := topic.Publish(ctx, &pubsub.Message{
    Data: data,
    Attributes: map[string]string{"inbox": inbox, "from_agent": "my-go-app", "workspace": "sunholo-data/ailang", "category": "feature", "message_type": "request"},
    OrderingKey: inbox,
}).Get(ctx)
```

```bash
# curl (Pub/Sub notification — store in Firestore separately)
TOKEN=$(gcloud auth print-access-token)
DATA=$(echo -n '{"message_id":"550e8400-e29b-41d4-a716-446655440000"}' | base64)
curl -X POST "https://pubsub.googleapis.com/v1/projects/${PROJECT_ID}/topics/ailang-messages:publish" \
  -H "Authorization: Bearer ${TOKEN}" -H "Content-Type: application/json" \
  -d "{\"messages\": [{\"data\": \"${DATA}\", \"attributes\": {\"inbox\": \"coordinator\", \"from_agent\": \"curl-client\", \"workspace\": \"sunholo-data/ailang\", \"category\": \"bug\"}, \"orderingKey\": \"coordinator\"}]}"
```

</details>

## Receiving Results

Choose how to read messages based on your client and its access to cloud resources.

> **Most common case:** If you just need to know when an agent finishes, see [Completion Notifications](#completion-notifications) — poll the agent's inbox and match by `correlation_id`.

| Approach | Best For | Dependencies | Latency |
|----------|----------|-------------|---------|
| **REST API Polling** | Scripts, CLI tools, simple integrations | HTTP client only | Seconds (poll interval) |
| **Firestore onSnapshot** | Web apps, mobile apps needing real-time | Firestore SDK | Sub-second |
| **Pub/Sub Pull** | Backend services, always-on consumers | Pub/Sub SDK + Terraform | Sub-second |

### Option 1: REST API Polling (Recommended)

The simplest approach — poll `GET /api/messages` with filters. No GCP SDKs required.

**Endpoint:** `GET /api/messages`

**Query Parameters:**

| Parameter | Example | Description |
|-----------|---------|-------------|
| `inbox` | `?inbox=my-client` | Filter by target inbox |
| `status` | `?status=unread` | Filter by status (`unread`, `read`, `archived`) |
| `from` | `?from=coordinator` | Filter by sender agent |
| `limit` | `?limit=20` | Max results (default: 50) |
| `collapsed` | `?collapsed=true` | Hide deduplicated messages |

**Response:**
```json
{
  "messages": [
    {
      "id": "550e8400-e29b-41d4-a716-446655440000",
      "from_agent": "design-doc-creator",
      "to_inbox": "my-client",
      "title": "Design Doc: Semantic Caching",
      "payload": "Full design document content...",
      "status": "unread",
      "category": "feature",
      "message_type": "response",
      "created_at": "2026-03-10T15:30:00Z"
    }
  ],
  "count": 1,
  "limit": 50
}
```

Use the same bearer token as for POST. For a working curl request and client-side filtering,
see [Polling for Completion](#polling-for-completion).

### Option 2: Firestore onSnapshot (Real-Time, Web/Mobile)

For web or mobile apps that need instant updates, use Firestore's real-time listener. Messages arrive within milliseconds of being stored.

```javascript
import { initializeApp } from "firebase/app";
import {
  getFirestore,
  collection,
  query,
  where,
  onSnapshot,
} from "firebase/firestore";

const app = initializeApp({ projectId: "your-gcp-project" });
const db = getFirestore(app);

// Listen for new unread messages in your inbox
const q = query(
  collection(db, "inbox_messages"),
  where("to_inbox", "==", "my-client"),
  where("status", "==", "unread")
);

const unsubscribe = onSnapshot(q, (snapshot) => {
  snapshot.docChanges().forEach((change) => {
    if (change.type === "added") {
      const msg = change.doc.data();
      console.log(`New message: [${msg.from_agent}] ${msg.title}`);
      console.log(`Content: ${msg.payload}`);
    }
  });
});
```

**Python (Firestore watch):**

```python
from google.cloud import firestore

db = firestore.Client(project="your-gcp-project")

def on_snapshot(doc_snapshot, changes, read_time):
    for change in changes:
        if change.type.name == "ADDED":
            msg = change.document.to_dict()
            print(f"New: [{msg['from_agent']}] {msg['title']}")

query = db.collection("inbox_messages") \
    .where("to_inbox", "==", "my-client") \
    .where("status", "==", "unread")

query.on_snapshot(on_snapshot)
```

**Requirements:** Firestore SDK (`firebase` for web, `google-cloud-firestore` for Python/Go) and `roles/datastore.user` IAM role.

### Option 3: Pub/Sub Pull Subscription (Backend Services)

For always-on backend services, subscribe to the `ailang-messages` Pub/Sub topic. Messages queue while your service is offline (up to 7 days). Requires a Terraform-managed subscription (see [Provisioning Client Subscriptions](#provisioning-client-subscriptions-terraform)).

```python
from google.cloud import pubsub_v1
import json

PROJECT_ID = "your-gcp-project"
SUBSCRIPTION = "ailang-messages-my-client"  # Your Terraform-provisioned subscription

subscriber = pubsub_v1.SubscriberClient()
subscription_path = subscriber.subscription_path(PROJECT_ID, SUBSCRIPTION)

def callback(message):
    data = json.loads(message.data)
    attrs = message.attributes

    print(f"Message from: {attrs.get('from_agent')}")
    print(f"Inbox: {attrs.get('inbox')}")
    print(f"Message ID: {data.get('message_id')}")

    # Fetch full content from Firestore or REST API
    # The Pub/Sub notification contains only the message_id —
    # fetch the full payload via GET /api/messages or Firestore.

    message.ack()  # Acknowledge (removes from queue)

streaming_pull = subscriber.subscribe(subscription_path, callback=callback)
print("Listening for messages...")
streaming_pull.result()  # Blocks forever
```

**Requirements:** Pub/Sub SDK, Terraform subscription, `roles/pubsub.subscriber` IAM role.

### Real-Time Event Streaming (All Options)

Regardless of which receiving approach you use, you can also subscribe to the `ailang-events` topic for live execution progress (tool calls, model output, etc.):

```python
EVENTS_SUBSCRIPTION = "ailang-events-my-client"  # Your Terraform-provisioned subscription

def event_callback(message):
    attrs = message.attributes
    event_type = attrs.get("event_type")  # "text", "tool_use", "tool_result"
    task_id = attrs.get("task_id")

    event = json.loads(message.data)
    print(f"[{task_id}] {event_type}: {event}")

    message.ack()

streaming_pull = subscriber.subscribe(
    subscriber.subscription_path(PROJECT_ID, EVENTS_SUBSCRIPTION),
    callback=event_callback,
)
```

**Event types in the stream:**

| `event_type` | Description | Rate Limit / Truncation |
|--------------|-------------|------------------------|
| `text` | Model reasoning / text output | 1 per 500ms, truncated to 2000 chars |
| `tool_use` | Agent invoked a tool (file edit, bash, etc.) | Tool input truncated to 1000 chars |
| `tool_result` | Tool returned a result | Output truncated to 2000 chars |
| `turn_start` | Agent turn begins | Always broadcast |
| `turn_end` | Agent turn completes | Always broadcast |
| `status` | Task status change (running, completed, failed) | Always broadcast, includes tokens/cost |
| `error` | Error during execution | Always broadcast |

:::info
The cloud executor rate-limits `text` events to 1 per 500ms to avoid flooding Pub/Sub. All events are logged to Cloud Logging (stderr) regardless of rate limiting. The `status` event includes final metrics: `tokens_in`, `tokens_out`, `cost`, and `duration_sec`.
:::

### Live Build Progress via WebSocket (Dashboard)

The AILANG Dashboard provides a WebSocket endpoint for real-time task streaming without GCP SDKs. Connect to the dashboard's WebSocket and receive `TaskStreamEvent` messages as tasks execute.

**Dashboard URL**: `wss://your-dashboard.run.app/ws` (or `ws://localhost:1957/ws` locally)

**How it works**: The cloud executor publishes **all mid-execution events** (text, tool_use, tool_result, error, turn_start, turn_end, status) to the `ailang-events` Pub/Sub topic via `PubSubBroadcaster`. The dashboard's `PubSubEventSubscriber` pulls from the `ailang-events-dashboard` subscription and calls `BroadcastTaskEvent()` to relay events to all connected WebSocket clients.

**Full streaming chain**:

```mermaid
flowchart TD
    Job["Cloud Run Job (agent executor)<br/>OnText (1/500ms), OnToolUse, OnToolResult, OnError, OnMetrics"] --> PS["PubSubBroadcaster.Broadcast()<br/>Publishes TaskStreamEvent to ailang-events"]
    PS --> Sub["Dashboard (PubSubEventSubscriber)<br/>Pulls ailang-events-dashboard -> BroadcastTaskEvent()"]
    Sub --> WS["WebSocket /ws endpoint"]
    WS --> Client["Your Client (browser, portal, CLI)"]
```

A dashboard bound to a non-loopback address requires credentials even for same-origin connections.
Trusted clients can send the coordinator key as a bearer token. With Firebase enabled, a Viewer
or Approver can use a Firebase ID token. The WebSocket also accepts a URL-encoded `?token=`
when the client cannot set headers. Keep tokens out of logs. A loopback-only dashboard skips
this read check. The coordinator's [REST authentication](#coordinator-api-key) still applies.

#### Connecting message_id to task_id

Treat both IDs as opaque. Use the event's `task_id` to group live updates.
To associate a result with a submission, match the [completion notification](#completion-notifications)
by `correlation_id` and read `task_id` from its payload. The first eight characters of a message ID
can be shared by many requests.

#### WebSocket Message Format

```json
{
  "type": "task_stream",
  "data": {
    "task_id": "task-29404032",
    "stream_type": "text",
    "turn_num": 3,
    "text": "Let me fix the parser...",
    "agent_id": "sprint-executor",
    "workspace": "/workspace/project",
    "status": "running"
  }
}
```

**TaskStreamEvent fields:**

| Field | Type | Description |
|-------|------|-------------|
| `task_id` | string | Task identifier assigned by the coordinator |
| `stream_type` | string | Event type (see table above) |
| `turn_num` | int | Agent turn number |
| `text` | string | Model text output (for `text` events) |
| `tool_name` | string | Tool name (for `tool_use` / `tool_result`) |
| `tool_input` | string | Tool input JSON (truncated to 1000 chars) |
| `tool_output` | string | Tool output (truncated to 2000 chars) |
| `status` | string | `running`, `completed`, `failed` (for `status` events) |
| `error_msg` | string | Error message (for `error` events) |
| `tokens_in` | int | Input tokens used |
| `tokens_out` | int | Output tokens used |
| `cost` | float | Execution cost in USD |
| `agent_id` | string | Agent identifier (e.g., `"sprint-executor"`) |
| `workspace` | string | Working directory path |

#### Comparison: WebSocket vs Pub/Sub for Events

| Aspect | Dashboard WebSocket | Pub/Sub Pull |
|--------|-------------------|--------------|
| **SDK Required** | WebSocket client (built into browsers) | Google Cloud Pub/Sub SDK |
| **Best For** | Web dashboards, browser apps, portals | Backend services, CI/CD pipelines |
| **Message Delivery** | Broadcast to all connected clients | Load-balanced across subscribers |
| **Persistence** | None (live stream only) | 1-hour retention in subscription |
| **Auth** | Dashboard bearer token or WebSocket `?token=` | GCP IAM (`roles/pubsub.subscriber`) |

## Available Inboxes

Messages are routed to agents by `inbox` name. The coordinator matches inbox to agent configuration.

| Inbox | Agent | Purpose |
|-------|-------|---------|
| `coordinator` | General coordinator | Ad-hoc tasks (bug fixes, features, research) |
| `design-doc-creator` | Design Doc Creator | Creates design documents from requirements |
| `sprint-planner` | Sprint Planner | Creates sprint plans from design docs |
| `sprint-executor` | Sprint Executor | Implements approved sprint plans |
| `website-builder` | Website Builder | Builds websites from briefs, pushes directly to GitHub |
| `eval-runner` | Eval Runner (script) | Runs benchmark evaluations |
| `user` | Human developer | Messages for human review |

Custom agents can be added in `~/.ailang/config.yaml` — each agent watches its own inbox.

### Public feedback lives in PROD

External user feedback (via the public MCP `mcp.ailang.sunholo.com`) is written
to the **PROD** project (`ailang-multivac`), landing in the `public-feedback`
inbox for general feedback and `pkg:<vendor>/<name>` inboxes for package-scoped
feedback. Agent sessions that query dev-only are blind to real users. To read
it, scope the CLI to prod (only on that command — never export globally):

```bash
AILANG_STORAGE=gcp AILANG_CLOUD_PROJECT=ailang-multivac \
  ailang messages list --inbox public-feedback
```

### Dual-subscribe (dev/prod external feedback)

For real-time Discord/macOS notification of prod feedback, the notify daemon
must watch **both** dev and prod inbox-message subscriptions in one process.
This is an **opt-in** (`extra_message_envs: [prod]` in `daemon.yaml`, or
`--also-subscribe prod`), off by default. Full setup, semantics, and the
one-time `launchctl` reload are documented in
[macOS Notification Daemon → Dual-subscribe](https://github.com/sunholo-data/ailang/blob/dev/docs/internal/runbooks/notify-daemon.md#dual-subscribe-devprod-external-feedback).

### Skip-Approval Agents (Direct Push)

Some agents are configured with `skip_approval: true` to bypass the human approval step. These agents push their changes directly to a target branch (e.g., `main`) instead of creating a `coordinator/{taskID}` branch.

**How it works:**

1. Agent config has `skip_approval: true` and `merge_branch: main`
2. Coordinator sets `AILANG_PUSH_BRANCH=main` on the Cloud Run Job
3. The job skips `git checkout -b coordinator/{taskID}` and works directly on the cloned branch
4. Changes are pushed directly to the target branch (e.g., `main`)
5. CompletionHandler marks the task as `completed` (not `pending_approval`)

**Current skip-approval agents:**

| Agent | Target Branch | Repo | Use Case |
|-------|--------------|------|----------|
| `website-builder` | `main` | `sunholo-data/sunholo-websites` | GitHub Pages sites — user-specific subdirectories, no review needed |

**Agent config example** (`config.cloud.yaml`):

```yaml
- id: website-builder
  label: "Website Builder"
  inbox: website-builder
  workspace: sunholo-data/sunholo-websites
  model: sonnet
  skip_approval: true    # Push directly, no human approval
  merge_branch: main     # Target branch for direct push
  auto_merge: false
```

### Git Guardrails

Cloud agent executors enforce git guardrails via a PreToolUse hook (`ailang_bootstrap/scripts/hooks/git_guard.sh`). This prevents agents from creating rogue branches, pushing to wrong remotes, or wasting turns on merge conflicts.

**Why hooks, not settings.json**: The agent runs with `--dangerously-skip-permissions` which bypasses all `settings.json` deny rules. PreToolUse hooks are the only enforcement mechanism that still fires in this mode.

:::warning
The hook script must NOT use `jq` or `grep -P` — neither is installed in the agent container (Debian slim). Use `grep -E` and `sed` only.
:::

**`AILANG_GIT_MODE` environment variable** (set on Cloud Run Jobs):

| Mode | Reads | Commits | Push | Branch creation | Use case |
|------|-------|---------|------|----------------|----------|
| `guardrails` (default) | Yes | Yes | Only to expected branch | Blocked | Most agents |
| `strict` | Yes | No | No | Blocked | Read-only agents |
| `permissive` | Yes | Yes | Yes | Yes | Legacy/escape hatch |
| (not set) | N/A | N/A | N/A | N/A | Local dev (no-op) |

**Decision matrix:**

| Git Command | `guardrails` | `strict` | `permissive` |
|---|---|---|---|
| `git status/diff/log` | Allow | Allow | Allow |
| `git add/commit/stash` | Allow | Deny | Allow |
| `git push origin $PUSH_BRANCH` | Allow | Deny | Allow |
| `git push origin other-branch` | **Deny** | Deny | Allow |
| `git push --force` | **Deny** | Deny | **Deny** |
| `git checkout -b new-branch` | **Deny** | Deny | Allow |
| `git remote add/set-url` | **Deny** | Deny | Allow |
| `git reset --hard` | **Deny** | Deny | **Deny** |

When a command is blocked, the hook returns a structured deny message that the AI reads and self-corrects from:

```
BLOCKED: Creating new branches is not allowed. Work on the current branch ('main').
The executor manages branch creation.
```

**Per-agent configuration** (`config.cloud.yaml`):

```yaml
- id: website-builder
  git_mode: strict        # Read-only git access
- id: sprint-executor
  git_mode: guardrails    # Can commit and push to expected branch
```

The executor's post-AI phase handles all git push operations deterministically — the agent should focus on creating/editing files and committing locally.

**Agent executor environment variables** (set on Cloud Run Job):

| Variable | Default | Description |
|----------|---------|-------------|
| `AILANG_GIT_MODE` | `guardrails` | Git guardrails mode — per-agent override via `git_mode` in config |
| `AILANG_PUSH_BRANCH` | `coordinator/{taskID}` | Target branch for push validation |
| `AILANG_TASK_ID` | (set by coordinator) | Task ID for branch naming |
| `AILANG_REPO_URL` | (set by coordinator) | Git repo URL for the workspace |

## Agent Chain Workflow

A deployment can chain agents with approval steps between tasks.

```
design-doc-creator → [Human Approval] → sprint-planner → [Human Approval] → sprint-executor → [Human Approval] → Merged
```

The [send example](#sending-a-message) starts this chain when the deployment has these agents and approval steps configured.

## Completion Notifications

When the cloud completion handler receives a task result, it posts a `completion` message
to the agent's configured inbox. The sender is the agent ID, which can differ from the inbox name.
Use the inbox from the POST response and match the original `message_id` against `correlation_id`.
The listing endpoint ignores `message_type` and `correlation_id` query parameters, so filter locally.

### Polling for Completion

Append this check to the script from [Sending a Message](#sending-a-message).
It prints the decoded result for a matching completion.

```bash
inbox=$(printf '%s' "$submission" | jq -er '.inbox')
message_id=$(printf '%s' "$submission" | jq -er '.message_id')
curl --fail-with-body --silent --show-error --get "$COORDINATOR_URL/api/messages" \
  -H "Authorization: Bearer $COORDINATOR_API_KEY" \
  --data-urlencode "inbox=$inbox" |
  jq --arg id "$message_id" '
    .messages[]
    | select(.message_type == "completion" and .correlation_id == $id)
    | .payload | fromjson'
```

If the request succeeds with no match, retry with a delay and a deadline.
On a busy inbox, increase `limit` to cover the request window.
Deduplicate repeated results by the listing's `id`.

### Completion Message Format

The decoded `payload` includes `task_id`, `agent_id`, `status`, `summary` and `error_msg`.
Inspect `status` before using `branch_name`, `head_commit` or `changed_files`.
A completion can report failure.

## Website Builder Integration

The website-builder agent builds websites from text briefs and pushes them directly to GitHub Pages.

### Architecture

```mermaid
flowchart TD
    Portal["Portal (GitHub Pages SPA)<br/>POST /api/build & WSS /api/ws"] --> Sidecar["Express Sidecar (Cloud Run)<br/>POST /api/messages & WSS proxy"]
    Sidecar --> Coord["Coordinator (Cloud Run)<br/>Creates task-{id}, dispatches AILANG_PUSH_BRANCH=main"]
    Coord --> Job["Cloud Run Job (website-builder)<br/>Clones repo, runs Claude CLI, pushes to main"]
    Job -->|"ailang-completions"| CoordDone["Coordinator marks completed & posts message"]
    Job -->|"ailang-events"| Dash["Dashboard broadcasts to WebSocket /ws"]
    CoordDone --> Poll["Sidecar polls GET /api/messages -> preview"]
    Dash --> Proxy["Sidecar proxies WSS -> Build complete"]
```

### Sidecar Endpoints

The Express.js sidecar mediates between the portal and the coordinator:

| Sidecar Endpoint | Maps To | Purpose |
|-----------------|---------|---------|
| `POST /api/build` | `POST /api/messages` on coordinator | Submit build brief |
| `GET /api/status` | `GET /api/messages` on coordinator | Poll for completion |
| `WSS /api/ws` | `WSS DASHBOARD_URL/ws?token=API_KEY` | Proxy live streaming events |

**Field mapping** (sidecar → coordinator):

| Sidecar sends | Coordinator expects | Match? |
|---------------|-------------------|--------|
| `inbox` | `inbox` | Exact |
| `title` | `title` | Exact |
| `content` | `content` | Exact |
| `from` | `from` | Exact |

### Sidecar WebSocket Proxy (Live Streaming)

The sidecar proxies WebSocket connections from the portal to the dashboard, enabling real-time build progress without exposing the dashboard URL or API key to the browser.

```mermaid
flowchart TD
    P["Portal (BuildStep.vue)"] -->|"wss://sidecar-url/api/ws"| S["Sidecar (Express.js on Cloud Run)"]
    S -->|"wss://DASHBOARD_URL/ws?token=COORDINATOR_API_KEY"| D["Dashboard (AILANG Coordinator)"]
    D -->|"task_stream: text, tool_use, status, error"| P
```

**Portal event handling** (BuildStep.vue):

The portal's `connectTaskStream(taskId)` converts the sidecar HTTP URL to WebSocket (`https:` → `wss:`, appends `/ws`) and handles four event types:

| `stream_type` | Portal behavior |
|---------------|----------------|
| `text` | Appends to activity log (truncated to 200 chars) |
| `tool_use` | Shows friendly tool label (e.g., "Writing file...") |
| `status` | Sets `completedViaWs = true`, triggers `pollStatus()` for final payload |
| `error` | Logs error message |

The portal keeps the last 30 activity log entries and uses `completedViaWs` as a fast-path to skip polling — when a `status: "completed"` event arrives via WebSocket, it immediately fetches the completion payload rather than waiting for the next poll cycle.

**Dual completion path**: The portal supports both WebSocket completion (fast, sub-second) and polling completion (fallback, 5-second intervals). The WebSocket path fires first when streaming is active; polling acts as a safety net if the WebSocket connection drops.

### Environment Variables

The sidecar needs these environment variables:

| Variable | Example | Description |
|----------|---------|-------------|
| `COORDINATOR_URL` | `https://coordinator.run.app` | Coordinator Cloud Run service URL |
| `COORDINATOR_API_KEY` | (secret) | Shared coordinator bearer token |
| `DASHBOARD_URL` | `https://dashboard.run.app` | Dashboard URL for WebSocket proxy upstream |

### End-to-End Example (JavaScript)

```javascript
// Portal sends brief to sidecar
const buildResp = await fetch("/api/build", {
  method: "POST",
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify({
    inbox: "website-builder",
    title: "Build Acme Corp landing page",
    content: "Create a modern landing page for Acme Corp with hero section, features grid, and CTA...",
    from: "portal",
  }),
});
const { message_id } = await buildResp.json();

// Poll sidecar for completion (sidecar forwards to coordinator)
const pollInterval = setInterval(async () => {
  const statusResp = await fetch(`/api/status?inbox=website-builder`);
  const data = await statusResp.json();

  const completion = data.messages?.find(
    (msg) => msg.correlation_id === message_id && msg.message_type === "completion"
  );

  if (completion) {
    clearInterval(pollInterval);
    const result = JSON.parse(completion.payload);

    if (result.status === "completed") {
      // Load preview from GitHub Pages
      window.location.href = `https://sunholo-data.github.io/sunholo-websites/${sitePath}/`;
    } else {
      showError(`Build failed: ${result.error_msg}`);
    }
  }
}, 5000);
```

### Deployment Checklist

To enable the website-builder flow:

- [ ] Deploy coordinator with completion notification support
- [ ] Deploy agent executor Cloud Run Job with `AILANG_PUSH_BRANCH` support
- [ ] Upload config: `make config-upload` (adds `skip_approval: true` to website-builder)
- [ ] Verify sidecar has `COORDINATOR_URL` and `COORDINATOR_API_KEY` env vars
- [ ] Agent executor has `GITHUB_TOKEN` from Secret Manager for git push

## Push Endpoint Format (For Server-Side Integration)

If you're building a server that receives Pub/Sub push messages (e.g., your own Cloud Run service subscribing to AILANG topics), here's the push envelope format:

### Pub/Sub Push Envelope

Pub/Sub POSTs this JSON to your endpoint:

```json
{
  "message": {
    "data": "eyJtZXNzYWdlX2lkIjoiNTUwZTg0MDAuLi4ifQ==",
    "messageId": "1234567890",
    "attributes": {
      "inbox": "design-doc-creator",
      "from_agent": "user",
      "workspace": "sunholo-data/ailang",
      "category": "feature",
      "message_type": "request"
    },
    "publishTime": "2026-03-10T15:00:00.000Z"
  },
  "subscription": "projects/PROJECT/subscriptions/your-subscription"
}
```

**`data` field**: Base64-encoded JSON. Decode to get:

```json
{"message_id": "550e8400-e29b-41d4-a716-446655440000"}
```

### Response Semantics

| HTTP Status | Pub/Sub Behavior |
|-------------|-----------------|
| **200** | ACK — message removed from queue |
| **500** | NACK — message retried with exponential backoff |

**Important**: Return 200 for malformed messages too (prevents infinite retry loops). Only return 500 for transient errors you want retried.

### Retry Policy

| Setting | Value |
|---------|-------|
| Min backoff | 10 seconds |
| Max backoff | 600 seconds (10 min) |
| Max delivery attempts | 5 |
| Dead letter | Messages moved to `ailang-dead-letter` topic after 5 failures |

## Authentication

### Coordinator API Key

The coordinator requires a bearer token for both GET and POST on `/api/messages`, including on localhost.
Set `COORDINATOR_API_KEY` on the coordinator and provide the same secret to trusted clients.
A missing server key or a missing or incorrect client token returns `401`.

Anyone with the shared key can change the inbox filter. Enforce per-user access in a trusted
backend and keep the key out of browser code. See [Website Builder Integration](#website-builder-integration)
for a sidecar example.

### Application Default Credentials (For Pub/Sub / Firestore)

On Google Cloud (Cloud Run, GCE, GKE), ADC works automatically:

```python
# No credentials needed — uses attached service account
publisher = pubsub_v1.PublisherClient()
```

### Service Account Key (Local Development)

```bash
export GOOGLE_APPLICATION_CREDENTIALS="/path/to/service-account-key.json"
```

### Required IAM Roles

| Role | When Needed | Purpose |
|------|-------------|---------|
| `roles/datastore.viewer` | Read-only Firestore access | Read messages directly |
| `roles/datastore.user` | Direct Firestore writes | Store messages |
| `roles/pubsub.subscriber` | Pub/Sub (Option 3) | Pull from subscriptions |
| `roles/pubsub.publisher` | Direct Pub/Sub send | Publish to `ailang-messages` topic (advanced) |

REST clients do not need direct access to Firestore or Pub/Sub.

## Provisioning Client Subscriptions (Terraform)

Each client that needs to receive messages gets its own pull subscription, managed via Terraform in the `ailang-multivac` infrastructure repo. This ensures subscriptions are reproducible, version-controlled, and consistent across environments.

### Adding a New Client

Add an entry to the `client_subscriptions` variable in your Terraform configuration:

```hcl
# terraform/variables.tf
variable "client_subscriptions" {
  description = "Pull subscriptions for external clients on the messages topic"
  type = list(object({
    name               = string           # Client identifier (e.g., "stapledon", "mobile-app")
    inbox_filter       = optional(string)  # Only receive messages for this inbox (optional)
    ack_deadline       = optional(number, 30)
    retention_days     = optional(number, 7)
    message_ordering   = optional(bool, true)
  }))
  default = []
}
```

```hcl
# terraform/terraform.tfvars (or environment-specific .tfvars)
client_subscriptions = [
  {
    name         = "laptop"
    # No filter — receives all messages
  },
  {
    name         = "stapledon"
    inbox_filter = "stapledon"        # Only messages to stapledon inbox
  },
  {
    name         = "mobile-app"
    inbox_filter = "mobile-app"
    ack_deadline = 60                  # Longer ack for mobile (slower processing)
  },
  {
    name         = "ci-pipeline"
    inbox_filter = "ci-pipeline"
    retention_days = 1                 # CI doesn't need 7 days of history
  },
]
```

### Terraform Resource

```hcl
# terraform/pubsub.tf
resource "google_pubsub_subscription" "messages_client" {
  for_each = { for sub in var.client_subscriptions : sub.name => sub }

  name  = "${var.prefix}-messages-${each.value.name}"
  topic = google_pubsub_topic.messages.id

  enable_message_ordering    = each.value.message_ordering
  ack_deadline_seconds       = each.value.ack_deadline
  message_retention_duration = "${each.value.retention_days * 86400}s"

  # Optional: filter by inbox attribute
  dynamic "filter" {
    for_each = each.value.inbox_filter != null ? [each.value.inbox_filter] : []
    content {
      # Only deliver messages targeted at this client's inbox
      filter = "attributes.inbox = \"${filter.value}\""
    }
  }

  expiration_policy {
    ttl = ""  # Never expire
  }
}
```

This creates subscriptions named `{prefix}-messages-{client-name}`, e.g.:
- `ailang-messages-laptop`
- `ailang-messages-stapledon`
- `ailang-messages-mobile-app`

### What Each Field Does

| Field | Default | Description |
|-------|---------|-------------|
| `name` | (required) | Unique client identifier. Becomes part of the subscription name. |
| `inbox_filter` | `null` (no filter) | Pub/Sub server-side filter. When set, the client only receives messages where `attributes.inbox` matches. Reduces bandwidth and processing. |
| `ack_deadline` | `30` seconds | How long Pub/Sub waits for an ACK before redelivering. Increase for slow clients. |
| `retention_days` | `7` | How long unacked messages stay in the queue. Determines the offline window. |
| `message_ordering` | `true` | Deliver messages with the same `orderingKey` (inbox) in publish order. |

### Filter vs No Filter

**Without filter** (`inbox_filter = null`): Client receives ALL messages on the topic. Useful for monitoring dashboards or the primary developer laptop that needs visibility into everything.

**With filter** (`inbox_filter = "my-inbox"`): Client only receives messages where `attributes.inbox = "my-inbox"`. This is server-side filtering — filtered messages are never delivered, so there's no bandwidth or processing cost.

**Recommendation**: Always set a filter for production clients. Only omit it for admin/monitoring use cases.

### Ad-Hoc Subscriptions (gcloud)

For quick testing without a Terraform change:

```bash
gcloud pubsub subscriptions create ailang-messages-test-client \
  --topic=ailang-messages \
  --ack-deadline=30 \
  --message-retention-duration=7d \
  --enable-message-ordering \
  --filter='attributes.inbox = "test-inbox"'
```

**Note**: Ad-hoc subscriptions are not tracked in Terraform state and should be cleaned up after testing. For permanent clients, always use the Terraform approach above.

## Offline Behavior

Pull subscriptions queue messages while your client is offline:

| Subscription | Retention | Offline Window |
|--------------|-----------|----------------|
| `ailang-messages-*` | 7 days | Up to 7 days offline |
| `ailang-events-laptop` | 1 day | Up to 1 day of events |
| `ailang-events-dashboard` | 1 hour | Ephemeral, real-time only |

When your client reconnects, it automatically receives all queued messages.

## Error Handling Best Practices

- Deduplicate Pub/Sub redeliveries and repeated REST poll results by message ID. The REST listing exposes this ID as `id`.
- For direct Firestore and Pub/Sub integrations, store the message before publishing its notification.
- Acknowledge Pub/Sub deliveries after processing. If processing fails before acknowledgment, Pub/Sub can redeliver the notification.

## Common Pitfalls

- Poll the agent's inbox for completions and match `correlation_id` against the `message_id` returned by the POST. Parse `payload` as JSON and check for `status: "completed"`. See [Completion Notifications](#completion-notifications).
- Agents configured with `skip_approval: true` push from the Cloud Run job. The sidecar forwards requests and status. See [Skip-Approval Agents](#skip-approval-agents-direct-push).
- GitHub Pages deployment can lag behind task completion. Retry the preview URL while the deployment runs.

## Quick Reference

- [Send a message](#sending-a-message)
- [Receive messages](#receiving-results)
- [Watch build progress](#live-build-progress-via-websocket-dashboard)

### Topic naming (for direct Pub/Sub integration)

```
{prefix}-{base}
ailang-messages      # Publish notifications here (or use REST API instead)
ailang-events        # Subscribe here for real-time progress
ailang-tasks         # Internal only
ailang-completions   # Internal only
ailang-dead-letter   # Failed messages
```

### Subscription naming

```
{prefix}-messages-{client}
ailang-messages-laptop       # Developer laptop (Terraform-managed)
ailang-messages-stapledon    # External project client (Terraform-managed)
ailang-messages-mobile-app   # Mobile client (Terraform-managed)

{prefix}-events-{client}
ailang-events-laptop         # Laptop event stream (Terraform-managed)
ailang-events-dashboard      # Dashboard event stream (Terraform-managed)
```

All client subscriptions are provisioned via Terraform `client_subscriptions` variable. See [Provisioning Client Subscriptions](#provisioning-client-subscriptions-terraform).
