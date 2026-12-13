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
- **Pub/Sub clients** need the Pub/Sub SDK. Pull consumers also need a [subscription](#provisioning-client-subscriptions-terraform).
- **Pub/Sub clients**: Pub/Sub SDK + a pull subscription (see [Provisioning Client Subscriptions](#provisioning-client-subscriptions-terraform))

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

Use the REST API when possible. A direct write bypasses the coordinator's
input validation and the search index it computes for new messages.
For a trusted backend, install `google-cloud-firestore` and `google-cloud-pubsub`,
configure [credentials](#authentication) and set `PROJECT_ID` in the environment.
Set `TOPIC_PREFIX` if the deployment uses a prefix other than `ailang`.

#### Step 1: Store in Firestore

Choose a [registered inbox](#available-inboxes). The coordinator looks up
`inbox_messages/{message_id}` by document ID. Use the same value for the
document ID, both stored ID fields and the notification. Store `created_at`
as a Firestore timestamp.

```python
import json
import os
import uuid

from google.cloud import firestore, pubsub_v1

project = os.environ["PROJECT_ID"]
prefix = os.getenv("TOPIC_PREFIX", "ailang")
inbox = "design-doc-creator"
sender = "my-client"
message_id = str(uuid.uuid4())
db = firestore.Client(project=project)
db.collection("inbox_messages").document(message_id).create({
    "id": message_id,
    "message_id": message_id,
    "from_agent": sender,
    "to_inbox": inbox,
    "message_type": "request",
    "title": "Design a cache",
    "payload": "Describe how to expire cached entries.",
    "category": "feature",
    "status": "unread",
    "created_at": firestore.SERVER_TIMESTAMP,
})
print("Stored", message_id)
```

#### Step 2: Publish Notification to Pub/Sub

Continue in the same script after the write succeeds. Send only the ID in
the JSON body. Use the inbox for routing and as the ordering key.
Ordered delivery also requires a subscription with ordering enabled.

```python
options = pubsub_v1.types.PublisherOptions(enable_message_ordering=True)
publisher = pubsub_v1.PublisherClient(publisher_options=options)
topic = publisher.topic_path(project, f"{prefix}-messages")
publisher.publish(
    topic,
    data=json.dumps({"message_id": message_id}).encode("utf-8"),
    ordering_key=inbox,
    inbox=inbox,
    from_agent=sender,
    category="feature",
    message_type="request",
).result()
```

If publication fails, retry the notification with the stored ID.
Creating a new document would submit a second request.

## Receiving Results

Choose how to read messages based on your client and its access to cloud resources.

> **Most common case:** If you just need to know when an agent finishes, see [Completion Notifications](#completion-notifications) — poll the agent's inbox and match by `correlation_id`.

| Approach | Best For | Dependencies | Latency |
|----------|----------|-------------|---------|
| **REST API Polling** | Scripts, CLI tools, simple integrations | HTTP client only | Seconds (poll interval) |
| **Firestore onSnapshot** | Web apps, mobile apps needing real-time | Firestore SDK | Sub-second |
| **Pub/Sub Pull** | Backend services, always-on consumers | Pub/Sub SDK + pull subscription | Sub-second |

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

[Create a pull subscription](#provisioning-client-subscriptions-terraform) on `ailang-messages` and grant the consumer `roles/pubsub.subscriber`. This example logs each notification before acknowledging it.

```python
from google.cloud import pubsub_v1
import json

PROJECT_ID = "your-gcp-project"
SUBSCRIPTION = "ailang-messages-my-client"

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

### Real-Time Event Streaming (All Options)

Regardless of which receiving approach you use, you can also subscribe to the `ailang-events` topic for live execution progress (tool calls, model output, etc.):

```python
EVENTS_SUBSCRIPTION = "ailang-events-my-client"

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
| **Persistence** | None (live stream only) | Configured subscription retention |
| **Auth** | Dashboard bearer token or WebSocket `?token=` | GCP IAM (`roles/pubsub.subscriber`) |

## Available Inboxes

Run `ailang coordinator agents` with the registry for the target deployment.
Check the registry source printed above the table. Use the **INBOX** column
for the request's `inbox` field and the **AGENT** column for
`ailang coordinator agents <id>`. The two names can differ.

For example, send the [design request](#sending-a-message) to `design-doc-creator`
only if that inbox is registered. A successful POST confirms storage.
It doesn't tell you whether an agent picked up the request.

### Public feedback lives in PROD

The public MCP service writes general feedback to `public-feedback` and package
feedback to `pkg:<vendor>/<name>` in the `ailang-multivac` project.
To inspect general feedback without marking it read, select the store and project
for this command only:

```bash
AILANG_STORAGE_MESSAGING=gcp AILANG_MESSAGES_PROJECT=ailang-multivac \
  ailang messages list --inbox public-feedback --peek
```

See [messaging storage backends](./agent-messaging.md#storage-backends-local-sqlite-vs-canonical-cloud)
for store selection and the [notification daemon runbook](https://github.com/sunholo-data/ailang/blob/dev/docs/internal/runbooks/notify-daemon.md#dual-subscribe-devprod-external-feedback)
for watching both dev and prod.

## Agent Chain Workflow

A design request can start a [workflow with approval steps](./coordinator.md#workflow-pipelines--approvals)
before sprint planning and execution. A completion describes one task.
Check the deployment's handoff rules before treating it as the end of the workflow.

### Skip-Approval Agents (Direct Push)

Check the agent's [approval and push policy](./coordinator.md#intent-rows-tiers-and-reason-codes)
before assuming a result is live. `skip_approval` controls the approval step.
For a direct push, verify the target branch and commit separately.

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

For a browser portal, put a backend (sidecar) between the browser and the
`website-builder` agent. Keep `COORDINATOR_API_KEY` on the sidecar. Authenticate
portal users and check build ownership before returning results or streaming events.

| Example sidecar route | What the sidecar does |
|---|---|
| `POST /api/build` | [Send the brief](#sending-a-message) to `$COORDINATOR_URL/api/messages` with `inbox` set to `website-builder`. Save the returned `inbox` and `message_id` with the user's build. |
| `GET /api/status` | [Poll for completion](#polling-for-completion) using the saved identifiers. Return only the matching result. |
| WebSocket `/api/ws` | Connect to the [dashboard stream](#live-build-progress-via-websocket-dashboard) at `/ws` on `DASHBOARD_URL`. Forward progress only when you can associate the event's `task_id` with the user's build. |

A terminal event can trigger an immediate status check. Keep polling with a
deadline in case the stream disconnects or the completion message arrives later.

With [direct push](#skip-approval-agents-direct-push), the job pushes the site
to the configured branch. After a `completed` result, check that GitHub Pages
has deployed the reported `head_commit` before showing the preview.

## Push Endpoint Format (For Server-Side Integration)

With wrapped push delivery, Pub/Sub sends an HTTP POST like this for an AILANG message notification.

```json
{
  "message": {
    "data": "eyJtZXNzYWdlX2lkIjoiNTUwZTg0MDAtZTI5Yi00MWQ0LWE3MTYtNDQ2NjU1NDQwMDAwIn0=",
    "messageId": "1234567890",
    "attributes": {
      "inbox": "design-doc-creator",
      "from_agent": "user",
      "workspace": "sunholo-data/ailang",
      "category": "feature",
      "message_type": "request"
    },
    "publishTime": "2026-03-10T15:00:00.000Z",
    "orderingKey": "design-doc-creator"
  },
  "subscription": "projects/PROJECT/subscriptions/your-subscription"
}
```

Base64-decode `message.data` and parse the JSON to get `{"message_id":"550e8400-e29b-41d4-a716-446655440000"}`.
Use `message_id` to fetch the Firestore document and deduplicate deliveries. Pub/Sub assigns `message.messageId` to the notification.

### Response Semantics

Return HTTP 204 after processing succeeds. Return 500 for a transient failure so Pub/Sub can retry.
If a payload is malformed, save it for inspection before acknowledging it.

### Retry Policy

Check the subscription’s retry and dead-letter policies. Backoff intervals are configurable.
If dead-letter forwarding is enabled, Pub/Sub treats the maximum delivery attempt count as approximate.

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

Give each independent consumer its own subscription. Workers sharing a subscription split the deliveries.
The example below uses the Python client's subscription name and selects notifications for the `my-client` inbox.
AILANG publishes the inbox as both a message attribute and the ordering key.

```hcl
resource "google_pubsub_subscription" "my_client" {
  name  = "ailang-messages-my-client"
  topic = "ailang-messages"

  filter                     = "attributes.inbox = \"my-client\""
  enable_message_ordering    = true
  ack_deadline_seconds       = 30
  message_retention_duration = "604800s"
}
```

Use the existing topic name in your project. Set `filter` to `null` only if the consumer needs every inbox.
For progress events, create a separate subscription on `ailang-events` (for example, `ailang-events-my-client`).
The inbox filter above applies to message notifications.

## Offline Behavior

Pub/Sub retains unacknowledged notifications for the subscription's retention period, measured from publication.
The example sets seven days. A notification already six days old has about one day left when the client disconnects.
Check the retention and expiration settings on each subscription before relying on offline delivery.

## Error Handling Best Practices

- Deduplicate Pub/Sub redeliveries and repeated REST poll results by message ID. The REST listing exposes this ID as `id`.
- For direct Firestore and Pub/Sub integrations, store the message before publishing its notification.
- Acknowledge Pub/Sub deliveries after processing. If processing fails before acknowledgment, Pub/Sub can redeliver the notification.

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
