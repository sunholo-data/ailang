package firestore

import (
	"context"
	"fmt"
	"time"

	"google.golang.org/api/iterator"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/sunholo-data/ailang/internal/ops/mapval"
	obs "github.com/sunholo-data/ailang/internal/ops/observatory"
)

// Compile-time check that ObservatoryStore implements observatory.Backend.
var _ obs.Backend = (*ObservatoryStore)(nil)

// Observatory Firestore collection names (prefixed with obs_ to avoid collisions).
const (
	collObsWorkspaces       = "obs_workspaces"
	collObsTasks            = "obs_tasks"
	collObsAgentAssignments = "obs_agent_assignments"
	collObsSpans            = "obs_spans"
	collObsSpanEvents       = "obs_span_events"
	collObsMessages         = "obs_messages"
	collObsMetrics          = "obs_metrics"
	collObsSessions         = "obs_sessions"
	collObsSessionTools     = "obs_session_tools"
	collObsChatMessages     = "obs_chat_messages"
	collObsChains           = "obs_chains"
	collObsChainStages      = "obs_chain_stages"
)

// ObservatoryStore implements observatory.Backend backed by Firestore.
type ObservatoryStore struct {
	client *Client

	// Dashboard aggregate caches.
	metricsSummaryCache *ttlCache[obs.MetricsSummary]

	// spanTTL is the expire_at horizon for obs_spans, obs_session_tools and
	// obs_metrics; chainTTL for obs_chains, obs_chain_stages and
	// obs_sessions. A Firestore TTL policy on each collection's expire_at
	// field (terraform/firestore.tf in ailang-multivac) does the deleting.
	// Both default in every environment: WithSpanTTL has no caller, so the
	// old "30 days for prod" note here described nothing.
	spanTTL  time.Duration
	chainTTL time.Duration
}

// DefaultSpanTTL is the default time-to-live for span, tool and metric documents.
const DefaultSpanTTL = 7 * 24 * time.Hour // 7 days

// DefaultChainTTL is the default time-to-live for chain, stage and session
// documents — the same 90-day window the SQLite observatory's RunRetention
// applies, so `chains stats` means the same period on either backend.
const DefaultChainTTL = 90 * 24 * time.Hour

// expireAt is the TTL deadline for a document dated base; a document with no
// usable date counts from now rather than never expiring.
func expireAt(base time.Time, ttl time.Duration) time.Time {
	if base.IsZero() {
		base = time.Now()
	}
	return base.Add(ttl)
}

// NewObservatoryStore creates a new Firestore-backed observatory store.
func NewObservatoryStore(client *Client) *ObservatoryStore {
	return &ObservatoryStore{
		client:              client,
		metricsSummaryCache: newTTLCache[obs.MetricsSummary](2 * time.Minute),
		spanTTL:             DefaultSpanTTL,
		chainTTL:            DefaultChainTTL,
	}
}

// WithSpanTTL sets the TTL for observatory span documents.
func (s *ObservatoryStore) WithSpanTTL(d time.Duration) *ObservatoryStore {
	s.spanTTL = d
	return s
}

func (s *ObservatoryStore) Close() error {
	return s.client.Close()
}

// --- Workspace operations ---

func (s *ObservatoryStore) CreateWorkspace(ctx context.Context, w *obs.Workspace) error {
	if w.CreatedAt.IsZero() {
		w.CreatedAt = time.Now()
	}
	w.UpdatedAt = w.CreatedAt
	_, err := s.client.Doc(collObsWorkspaces, w.ID).Set(ctx, workspaceToMap(w))
	return err
}

func (s *ObservatoryStore) GetWorkspace(ctx context.Context, id string) (*obs.Workspace, error) {
	doc, err := s.client.Doc(collObsWorkspaces, id).Get(ctx)
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, fmt.Errorf("workspace not found: %s", id)
		}
		return nil, err
	}
	return mapToWorkspace(doc.Data()), nil
}

func (s *ObservatoryStore) ListWorkspaces(ctx context.Context) ([]*obs.Workspace, error) {
	iter := s.client.Collection(collObsWorkspaces).Documents(ctx)
	defer iter.Stop()

	var result []*obs.Workspace
	for {
		doc, err := iter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, err
		}
		result = append(result, mapToWorkspace(doc.Data()))
	}
	return result, nil
}

func (s *ObservatoryStore) UpdateWorkspace(ctx context.Context, w *obs.Workspace) error {
	w.UpdatedAt = time.Now()
	_, err := s.client.Doc(collObsWorkspaces, w.ID).Set(ctx, workspaceToMap(w))
	return err
}

func (s *ObservatoryStore) DeleteWorkspace(ctx context.Context, id string) error {
	_, err := s.client.Doc(collObsWorkspaces, id).Delete(ctx)
	return err
}

func (s *ObservatoryStore) GetWorkspaceStats(ctx context.Context, id string) (*obs.WorkspaceStats, error) {
	ws, err := s.GetWorkspace(ctx, id)
	if err != nil {
		return nil, err
	}

	// Count tasks in this workspace
	taskIter := s.client.Collection(collObsTasks).
		Where("workspace_id", "==", id).
		Documents(ctx)
	defer taskIter.Stop()

	stats := &obs.WorkspaceStats{
		ID:   ws.ID,
		Name: ws.Name,
		Path: ws.Path,
	}

	agents := make(map[string]bool)
	for {
		doc, err := taskIter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, err
		}
		data := doc.Data()
		stats.TaskCount++
		stats.TotalCost += mapval.Float(data, "total_cost_usd")
		stats.TotalTokens += mapval.Int64(data, "total_tokens_in") + mapval.Int64(data, "total_tokens_out")
		if mapval.String(data, "status") == "completed" {
			// Track for success rate
		}
	}

	// Count unique agents via assignments
	aaIter := s.client.Collection(collObsAgentAssignments).Documents(ctx)
	defer aaIter.Stop()
	for {
		doc, err := aaIter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			break
		}
		agents[mapval.String(doc.Data(), "agent_id")] = true
	}
	stats.UniqueAgents = len(agents)

	return stats, nil
}

// --- Workspace conversion helpers ---

func workspaceToMap(w *obs.Workspace) map[string]interface{} {
	return map[string]interface{}{
		"id":         w.ID,
		"name":       w.Name,
		"path":       w.Path,
		"git_remote": w.GitRemote,
		"created_at": timeToFirestore(w.CreatedAt),
		"updated_at": timeToFirestore(w.UpdatedAt),
	}
}

func mapToWorkspace(data map[string]interface{}) *obs.Workspace {
	return &obs.Workspace{
		ID:        mapval.String(data, "id"),
		Name:      mapval.String(data, "name"),
		Path:      mapval.String(data, "path"),
		GitRemote: mapval.String(data, "git_remote"),
		CreatedAt: snapshotToTime(data, "created_at"),
		UpdatedAt: snapshotToTime(data, "updated_at"),
	}
}
