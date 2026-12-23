package coordinator

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/messaging"
	"github.com/sunholo-data/ailang/internal/ops/observatory"
	config "github.com/sunholo-data/ailang/internal/ops/opsconfig"
	"github.com/sunholo-data/ailang/internal/ops/opskit/httpjson"
	"github.com/sunholo-data/ailang/internal/ops/pubsub"
)

// apiKeyEnv names the bearer token the coordinator's HTTP API requires.
const apiKeyEnv = config.EnvCoordinatorAPIKey

// requireAPIKey returns middleware that checks for a valid Bearer token and
// FAILS CLOSED: with COORDINATOR_API_KEY unset every request is rejected.
//
// Until M-V1-SIMPLIFY-S3 M5 (2026-09-15) an unset key meant "open" — so a
// deploy that lost the secret binding silently exposed /status, /pending,
// /chains/* and the /api/messages ingestion path, and the comparison was a
// plain string equality, which leaks the key length and prefix through
// timing. instances_http.go already refused that default for its own routes;
// this makes the two rules one. Local installs get a key from
// tools/launchd/install_coordinator.sh and `ailang messages send` reads it
// from the rendered plist, so the loopback daemon keeps working.
func (d *Daemon) requireAPIKey(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := config.CoordinatorAPIKey()
		if key == "" {
			httpjson.Error(w, http.StatusUnauthorized,
				apiKeyEnv+" is not set on the coordinator; this endpoint is closed until it is")
			return
		}
		const scheme = "Bearer "
		auth := r.Header.Get("Authorization")
		if !strings.HasPrefix(auth, scheme) ||
			subtle.ConstantTimeCompare([]byte(auth[len(scheme):]), []byte(key)) != 1 {
			httpjson.Error(w, http.StatusUnauthorized, "invalid or missing bearer token")
			return
		}
		next(w, r)
	}
}

// startHealthServer starts an HTTP server on the given port with health and status endpoints.
// Called from Run() when PORT env var is set (Cloud Run convention).
func (d *Daemon) startHealthServer(port string) {
	mux := http.NewServeMux()

	if config.CoordinatorAPIKey() == "" {
		d.logger.Printf("SECURITY: %s is unset — /status, /chains/*, /pending and /api/messages will reject every request until it is set (fail-closed since M-V1-SIMPLIFY-S3 M5; `make coord-install` writes one)", apiKeyEnv)
	}

	// M3: Health endpoint (Cloud Run startup/liveness probe) — always public
	mux.HandleFunc("/health", d.handleHealth)

	// M4: Status API endpoints — protected by API key when configured
	mux.HandleFunc("/status", d.requireAPIKey(d.handleStatus))
	mux.HandleFunc("/chains/active", d.requireAPIKey(d.handleChainsActive))
	mux.HandleFunc("/chains/stats", d.requireAPIKey(d.handleChainsStats))
	mux.HandleFunc("/pending", d.requireAPIKey(d.handlePending))

	// M-REST-INGESTION: REST API for client message ingestion and retrieval (all modes).
	mux.HandleFunc("/api/messages", d.requireAPIKey(d.handleMessages))

	// v6.40.0 M4: start a stopped resident agent instance.
	//
	// Not behind requireAPIKey: a route that operates infrastructure verifies
	// Google-signed OIDC against an explicit caller allowlist instead of a
	// shared bearer token. Both fail CLOSED when unconfigured.
	mux.HandleFunc("/instances/start", d.handleStartInstance)
	mux.HandleFunc("/instances/sweep", d.handleSweepInstances)

	// M-CLOUD-PUSH: Pub/Sub push endpoints for cloud mode.
	// Pub/Sub delivers messages via HTTP POST instead of pull subscriptions.
	if IsCloudMode() {
		mux.HandleFunc("/pubsub/push", d.handlePushMessage)
		mux.HandleFunc("/pubsub/completions", d.handlePushCompletion)
		d.logger.Println("Pub/Sub push endpoints registered: /pubsub/push, /pubsub/completions")

		// M-CLOUD-WEBHOOK: GitHub webhook endpoint replaces polling-based
		// ApprovalWatcher and GitHub sync in cloud mode.
		//
		// Registered ONLY with a signing secret present (2026-08-10). The handler
		// also refuses without one, but not registering it at all means a
		// misconfigured deploy 404s instead of advertising an endpoint whose whole
		// chain ends in task dispatch. Loud, because a silently-absent webhook and a
		// silently-unauthenticated one look identical from outside.
		if config.GitHubWebhookSecret() == "" {
			d.logger.Println("SECURITY: GitHub webhook endpoint NOT registered — GITHUB_WEBHOOK_SECRET is unset")
		} else {
			mux.HandleFunc("/github/webhook", d.handleGitHubWebhook)
			d.logger.Println("GitHub webhook endpoint registered: /github/webhook")
		}
	}

	// Bind scope follows the mode (2026-08-10). Cloud Run REQUIRES 0.0.0.0 to receive
	// traffic; the local daemon does not, and binding it to every interface exposed
	// /health plus the API-key surface to the LAN and the tailnet for no reason.
	// Override with COORDINATOR_BIND_ADDR when the local daemon genuinely must be
	// reachable off-host.
	host := "127.0.0.1"
	if IsCloudMode() {
		host = "0.0.0.0"
	}
	if override := config.CoordinatorBindAddr(); override != "" {
		host = override
	}
	addr := fmt.Sprintf("%s:%s", host, port)
	server := &http.Server{
		Addr:         addr,
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second, // Increased for Firestore fetch in push handlers
	}

	d.logger.Printf("Health server starting on %s", addr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		d.logger.Printf("Health server error: %v", err)
	}
}

// handleHealth returns a simple health check response.
// Used by Cloud Run startup probes (TCP check) and liveness probes.
func (d *Daemon) handleHealth(w http.ResponseWriter, r *http.Request) {
	resp := map[string]interface{}{
		"status":    "ok",
		"component": "coordinator",
		"uptime":    time.Since(d.startedAt).Round(time.Second).String(),
	}
	httpjson.Write(w, http.StatusOK, resp)
}

// handleStatus returns the coordinator's current state with task counts.
func (d *Daemon) handleStatus(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	status, err := d.Status()
	if err != nil {
		httpjson.Write(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	// Enrich with task stats from the store if available
	if d.taskStore != nil {
		stats, err := d.taskStore.GetTaskStats(ctx)
		if err == nil {
			status.TasksRun = stats.CompletedTasks
			status.PendingTasks = stats.PendingTasks
			status.RunningTasks = stats.RunningTasks
			status.PendingApprovals = stats.PendingApprovals
			status.FailedTasks = stats.FailedTasks
			status.TotalCost = stats.TotalCost
			status.TotalTokens = stats.TotalTokens
		}
	}

	httpjson.Write(w, http.StatusOK, status)
}

// handleChainsActive returns currently running execution chains.
func (d *Daemon) handleChainsActive(w http.ResponseWriter, r *http.Request) {
	if d.obsBackend == nil {
		httpjson.Write(w, http.StatusOK, []interface{}{})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	chains, err := d.obsBackend.ListChains(ctx, observatory.ChainListOptions{
		Status: observatory.ChainStatusActive,
		Limit:  50,
	})
	if err != nil {
		httpjson.Write(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	httpjson.Write(w, http.StatusOK, chains)
}

// handleChainsStats returns aggregate chain metrics.
// Accepts ?hours=N query parameter (default: 168 = 1 week).
func (d *Daemon) handleChainsStats(w http.ResponseWriter, r *http.Request) {
	if d.obsBackend == nil {
		httpjson.Write(w, http.StatusOK, &observatory.ChainStatusCounts{})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	// Parse hours query parameter
	hours := 168 // default: 1 week
	if h := r.URL.Query().Get("hours"); h != "" {
		if parsed, err := strconv.Atoi(h); err == nil && parsed > 0 {
			hours = parsed
		}
	}

	createdAfter := time.Now().Add(-time.Duration(hours) * time.Hour)
	counts, err := d.obsBackend.GetChainStatusCounts(ctx, &createdAfter)
	if err != nil {
		httpjson.Write(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	httpjson.Write(w, http.StatusOK, counts)
}

// handlePending returns pending approval requests.
func (d *Daemon) handlePending(w http.ResponseWriter, r *http.Request) {
	if d.obsBackend == nil {
		httpjson.Write(w, http.StatusOK, []interface{}{})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	approvals, err := d.obsBackend.ListPendingApprovals(ctx, 50)
	if err != nil {
		httpjson.Write(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	httpjson.Write(w, http.StatusOK, approvals)
}

// handlePushMessage receives Pub/Sub push messages from the messages topic.
// Pub/Sub POSTs a JSON envelope containing base64-encoded data and attributes.
// HTTP 200 = ack, 5xx = nack (Pub/Sub retries).
func (d *Daemon) handlePushMessage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	data, attrs, msgID, err := pubsub.DecodePushEnvelope(r.Body)
	if err != nil {
		d.logger.Printf("Push /pubsub/push: bad envelope: %v (acking to prevent retry)", err)
		w.WriteHeader(http.StatusOK) // Ack malformed messages to prevent infinite retry.
		return
	}

	// M-SECRET-REMOTE-APPROVAL-WIRING: approval push events are forwarded to the
	// ntfy service (→ operator's phone), not the task inbox.
	if attrs["kind"] == "approval" {
		if err := d.handlePushApproval(r.Context(), msgID, data, attrs); err != nil {
			d.logger.Printf("Push /pubsub/push: approval forward error for %s: %v", msgID, err)
			w.WriteHeader(http.StatusInternalServerError) // Nack → Pub/Sub retries.
			return
		}
		w.WriteHeader(http.StatusOK)
		return
	}

	if d.cloudInboxAdapter == nil {
		d.logger.Printf("Push /pubsub/push: no inbox adapter configured (msg=%s)", msgID)
		w.WriteHeader(http.StatusOK)
		return
	}

	if err := d.cloudInboxAdapter.HandleNotification(data, attrs); err != nil {
		d.logger.Printf("Push /pubsub/push: handler error for %s: %v", msgID, err)
		w.WriteHeader(http.StatusInternalServerError) // Nack → Pub/Sub retries.
		return
	}

	d.logger.Printf("Push /pubsub/push: processed message %s", msgID)

	// M-CLOUD-WEBHOOK: Immediately process and dispatch (no 30s ticker wait).
	// This makes cloud mode fully push-driven — message arrives, task dispatches.
	if d.msgAdapter != nil {
		if err := d.pollAndProcessTasks(); err != nil {
			d.logger.Printf("Push /pubsub/push: poll error: %v", err)
		}
	}
	if err := d.executeTaskQueue(); err != nil {
		d.logger.Printf("Push /pubsub/push: dispatch error: %v", err)
	}

	w.WriteHeader(http.StatusOK)
}

// handlePushCompletion receives Pub/Sub push messages from the completions topic.
func (d *Daemon) handlePushCompletion(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	data, attrs, msgID, err := pubsub.DecodePushEnvelope(r.Body)
	if err != nil {
		d.logger.Printf("Push /pubsub/completions: bad envelope: %v (acking to prevent retry)", err)
		w.WriteHeader(http.StatusOK)
		return
	}

	if d.completionHandler == nil {
		d.logger.Printf("Push /pubsub/completions: no completion handler configured (msg=%s)", msgID)
		w.WriteHeader(http.StatusOK)
		return
	}

	if err := d.completionHandler.HandleCompletion(data, attrs); err != nil {
		d.logger.Printf("Push /pubsub/completions: handler error for %s: %v", msgID, err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	d.logger.Printf("Push /pubsub/completions: processed completion %s", msgID)
	w.WriteHeader(http.StatusOK)
}

// M-REST-INGESTION: REST API for client message ingestion and retrieval.

// handleMessages dispatches /api/messages by HTTP method.
func (d *Daemon) handleMessages(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		d.handleGetMessages(w, r)
	case http.MethodPost:
		d.handlePostMessage(w, r)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

// getMessagesResponse is returned by GET /api/messages.
type getMessagesResponse struct {
	Messages []messaging.InboxMessage `json:"messages"`
	Count    int                      `json:"count"`
	Limit    int                      `json:"limit"`
}

// handleGetMessages returns messages matching query filters.
// Query params: inbox, status, from, limit (default 50), collapsed.
func (d *Daemon) handleGetMessages(w http.ResponseWriter, r *http.Request) {
	if d.msgStore == nil {
		httpjson.Write(w, http.StatusServiceUnavailable, map[string]string{"error": "message store not configured"})
		return
	}

	q := r.URL.Query()
	limit := 50
	if l := q.Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 {
			limit = parsed
		}
	}

	opts := messaging.InboxListOptions{
		Inbox:     q.Get("inbox"),
		Status:    q.Get("status"),
		FromAgent: q.Get("from"),
		Limit:     limit,
		Collapsed: q.Get("collapsed") == "true",
	}

	msgs, err := d.msgStore.ListInboxMessages(opts)
	if err != nil {
		d.logger.Printf("GET /api/messages: list error: %v", err)
		httpjson.Write(w, http.StatusInternalServerError, map[string]string{"error": "failed to list messages"})
		return
	}

	// Return empty array (not null) when no messages found.
	if msgs == nil {
		msgs = []messaging.InboxMessage{}
	}

	httpjson.Write(w, http.StatusOK, getMessagesResponse{
		Messages: msgs,
		Count:    len(msgs),
		Limit:    limit,
	})
}

// postMessageRequest is the JSON body for POST /api/messages.
type postMessageRequest struct {
	Inbox       string `json:"inbox"`
	Title       string `json:"title"`
	Content     string `json:"content"`
	From        string `json:"from"`
	Category    string `json:"category"`
	MessageType string `json:"message_type"`
	GitHubIssue *int   `json:"github_issue,omitempty"`
	GitHubRepo  string `json:"github_repo,omitempty"`

	// RetiredAnthropicAPIKey is decoded only so a client still sending a
	// per-request Anthropic key is refused, not silently ignored: the
	// M-CLOUD-DUAL-AUTH lane (and its *-apikey jobs) was retired 2026-11-10.
	RetiredAnthropicAPIKey *string `json:"anthropic_api_key,omitempty"`

	// M-COORD-MULTI-HOST-WORKERS (v0.22.0): list of worker tags this message
	// requires. Routed to a worker whose advertised tags ⊇ this set. Empty
	// (default) = no routing constraint (any subscribed worker may claim).
	// Examples: ["ollama:gemma4-26b-ailang"], ["gpu:m4-max", "local-models"].
	Requires []string    `json:"requires,omitempty"`
	Inputs   []TaskInput `json:"inputs,omitempty"`
}

// errRetiredAnthropicAPIKey is the 400 body for a request that still carries
// anthropic_api_key. Per-request API keys (M-CLOUD-DUAL-AUTH, v0.9.2) were
// retired 2026-11-10; no task runs on a caller-supplied key any more.
const errRetiredAnthropicAPIKey = "anthropic_api_key is no longer accepted: per-request API keys were retired on 2026-11-10. Remove the field and resend; the task runs on the coordinator's own credentials"

// postMessageResponse is returned on successful message creation.
type postMessageResponse struct {
	MessageID string `json:"message_id"`
	Inbox     string `json:"inbox"`
	Status    string `json:"status"`
}

// handlePostMessage accepts a JSON message from an external client, stores it,
// and optionally publishes a Pub/Sub notification to trigger processing.
// This is the primary ingestion endpoint — clients only need an HTTP client.
func (d *Daemon) handlePostMessage(w http.ResponseWriter, r *http.Request) {
	var req postMessageRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpjson.Write(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
		return
	}

	// Refuse before storing anything: the sender expects its key to be used,
	// and dropping it would run the task on our credentials instead.
	if req.RetiredAnthropicAPIKey != nil {
		httpjson.Write(w, http.StatusBadRequest, map[string]string{"error": errRetiredAnthropicAPIKey})
		return
	}

	// Validate required fields.
	switch {
	case req.Inbox == "":
		httpjson.Write(w, http.StatusBadRequest, map[string]string{"error": "missing required field: inbox"})
		return
	case req.Title == "":
		httpjson.Write(w, http.StatusBadRequest, map[string]string{"error": "missing required field: title"})
		return
	case req.Content == "":
		httpjson.Write(w, http.StatusBadRequest, map[string]string{"error": "missing required field: content"})
		return
	case req.From == "":
		httpjson.Write(w, http.StatusBadRequest, map[string]string{"error": "missing required field: from"})
		return
	}

	if err := messaging.ValidateTaskInputs(req.Inputs); err != nil {
		httpjson.Write(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	// Apply defaults.
	if req.Category == "" {
		req.Category = messaging.CategoryGeneral
	}
	if req.MessageType == "" {
		req.MessageType = messaging.InboxTypeRequest
	}

	if d.msgStore == nil {
		httpjson.Write(w, http.StatusServiceUnavailable, map[string]string{"error": "message store not configured"})
		return
	}

	// Build and store the message.
	msg := &messaging.InboxMessage{
		FromAgent:   req.From,
		Inputs:      req.Inputs,
		ToInbox:     req.Inbox,
		MessageType: req.MessageType,
		Title:       req.Title,
		Payload:     req.Content,
		Category:    req.Category,
		GitHubIssue: req.GitHubIssue,
		GitHubRepo:  req.GitHubRepo,
		Status:      messaging.InboxStatusUnread,
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	if err := d.msgStore.InsertInboxMessageWithContext(ctx, msg); err != nil {
		d.logger.Printf("POST /api/messages: store error: %v", err)
		httpjson.Write(w, http.StatusInternalServerError, map[string]string{"error": "failed to store message"})
		return
	}

	// Publish Pub/Sub notification (best-effort — message is already stored).
	if d.pubsubPublisher != nil {
		attrs := pubsub.MessageAttributes{
			Inbox:       req.Inbox,
			FromAgent:   req.From,
			Category:    req.Category,
			MessageType: req.MessageType,
			// M-COORD-MULTI-HOST-WORKERS (v0.22.0): propagate worker tag
			// requirements so PubSubInboxAdapter can do tag-subset filtering.
			Requires: req.Requires,
		}
		if err := d.pubsubPublisher.PublishMessage(ctx, messaging.NotificationIDFor(msg), attrs); err != nil {
			d.logger.Printf("POST /api/messages: pubsub publish warning (message stored OK): %v", err)
			// Don't fail the request — message is safely stored.
		}
	}

	// Trigger immediate processing (same pattern as handlePushMessage).
	if d.msgAdapter != nil {
		if err := d.pollAndProcessTasks(); err != nil {
			d.logger.Printf("POST /api/messages: poll error: %v", err)
		}
	}
	if err := d.executeTaskQueue(); err != nil {
		d.logger.Printf("POST /api/messages: dispatch error: %v", err)
	}

	d.logger.Printf("POST /api/messages: created %s (inbox=%s, from=%s)", SanitizeLog(msg.ID), SanitizeLog(req.Inbox), SanitizeLog(req.From))

	httpjson.Write(w, http.StatusCreated, postMessageResponse{
		MessageID: msg.ID,
		Inbox:     req.Inbox,
		Status:    messaging.InboxStatusUnread,
	})
}

// writeJSON writes a JSON response with the given status code.
