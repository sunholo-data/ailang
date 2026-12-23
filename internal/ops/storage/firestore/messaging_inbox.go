package firestore

import (
	"context"
	"fmt"
	"sort"
	"time"

	"cloud.google.com/go/firestore"
	"google.golang.org/api/iterator"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/sunholo-data/ailang/internal/ops/mapval"
	"github.com/sunholo-data/ailang/internal/ops/messaging"
)

// --- Inbox Management ---

func (s *MessagingStore) InsertInboxMessage(msg *messaging.InboxMessage) error {
	return s.InsertInboxMessageWithContext(context.Background(), msg)
}

// normalizeInboxDefaults fills the fields every write path must agree on.
//
// Shared by InsertInboxMessageWithContext and PutMessageIfAbsent so the two
// cannot drift: a finalisation replay that normalized differently would produce a
// document that looks like a different message.
func normalizeInboxDefaults(msg *messaging.InboxMessage) {
	// MessageID is the stable business identifier used by the Pub/Sub publisher
	// (MessageNotification.MessageID) and by the daemon's downstream fetch. For
	// the Firestore backend the doc ID is the only lookup key (GetInboxMessage
	// uses s.client.Doc(...)), so MessageID must equal ID. The SQLite backend
	// uses a separate "msg_..." format and looks up by `id OR message_id`; we
	// can't do that in Firestore without a second index. Without this, every
	// CLI send published `{"message_id":""}` and the daemon's GetInboxMessage("")
	// silently failed — no notification ever fired.
	if msg.MessageID == "" {
		msg.MessageID = msg.ID
	}
	// An empty ToInbox is unreachable by every --inbox query; reroute so failure
	// notifications stay listable. See messaging.NormalizeInboxRouting.
	messaging.NormalizeInboxRouting(msg)
	if msg.Status == "" {
		msg.Status = "unread"
	}
	if msg.CreatedAt.IsZero() {
		msg.CreatedAt = time.Now()
	}
}

func (s *MessagingStore) InsertInboxMessageWithContext(ctx context.Context, msg *messaging.InboxMessage) error {
	if err := messaging.ValidateTaskInputs(msg.Inputs); err != nil {
		return err
	}
	if msg.ID == "" {
		msg.ID = fmt.Sprintf("inbox_%d_%s", time.Now().UnixMilli(), generateShortID())
	}
	normalizeInboxDefaults(msg)
	// Populate the search index at write time, exactly as the SQLite backend does.
	// Without this every cloud-written message landed with simhash=nil, and both
	// SemanticSearch and FindDuplicates skip such documents — so `messages search`
	// against the canonical prod store scanned everything and matched nothing.
	if msg.Simhash == nil {
		h := messaging.ComputeSimhash(msg.Title, msg.Payload)
		msg.Simhash = &h
	}
	_, err := s.client.Doc(collInbox, msg.ID).Set(ctx, inboxToMap(msg))
	return err
}

func (s *MessagingStore) ListInboxMessages(opts messaging.InboxListOptions) ([]messaging.InboxMessage, error) {
	ctx := context.Background()
	q := s.client.Collection(collInbox).Query

	if opts.Inbox != "" {
		q = q.Where("to_inbox", "==", opts.Inbox)
	}
	if opts.UnreadOnly {
		q = q.Where("status", "==", "unread")
	} else if opts.Status != "" {
		q = q.Where("status", "==", opts.Status)
	}
	if opts.FromAgent != "" {
		q = q.Where("from_agent", "==", opts.FromAgent)
	}
	if opts.Collapsed {
		// Firestore doesn't support IS NULL natively in compound queries.
		// We filter dup_of=="" to get non-duplicate messages.
		q = q.Where("dup_of", "==", "")
	}
	if opts.DupOf != "" {
		q = q.Where("dup_of", "==", opts.DupOf)
	}

	// A sender filter orders and limits in Go, not in Firestore. Every
	// equality-filter combination ORDERED by created_at needs its own composite
	// index, and none of the combinations with from_agent exists — so `messages
	// list --from X` and the dashboard's sender filter failed on the prod store
	// with FailedPrecondition "the query requires an index" (reported by an agent
	// 2026-09-27). Equality-only queries need no composite index (Firestore
	// merges single-field indexes), and one sender's messages are a bounded set.
	clientOrder := opts.FromAgent != ""
	if !clientOrder {
		q = q.OrderBy("created_at", firestore.Desc)
		if opts.Limit > 0 {
			q = q.Limit(opts.Limit)
		}
	}

	iter := q.Documents(ctx)
	defer iter.Stop()

	var msgs []messaging.InboxMessage
	for {
		doc, err := iter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, err
		}
		m, err := mapToInbox(doc.Data())
		if err != nil {
			return nil, err
		}

		// Client-side date filtering (Firestore compound query limits)
		if opts.StartDate != "" {
			if start, parseErr := time.Parse("2006-01-02", opts.StartDate); parseErr == nil {
				if m.CreatedAt.Before(start) {
					continue
				}
			}
		}
		if opts.EndDate != "" {
			if end, parseErr := time.Parse("2006-01-02", opts.EndDate); parseErr == nil {
				if m.CreatedAt.After(end.Add(24 * time.Hour)) {
					continue
				}
			}
		}
		msgs = append(msgs, *m)
	}
	if clientOrder {
		msgs = newestFirst(msgs, opts.Limit)
	}
	return msgs, nil
}

// newestFirst orders messages by created_at descending and keeps the first
// limit (0 = all) — what the Firestore OrderBy+Limit would have returned.
func newestFirst(msgs []messaging.InboxMessage, limit int) []messaging.InboxMessage {
	sort.SliceStable(msgs, func(i, j int) bool { return msgs[i].CreatedAt.After(msgs[j].CreatedAt) })
	if limit > 0 && len(msgs) > limit {
		msgs = msgs[:limit]
	}
	return msgs
}

func (s *MessagingStore) GetInboxMessage(id string) (*messaging.InboxMessage, error) {
	doc, err := s.client.Doc(collInbox, id).Get(context.Background())
	if err != nil {
		if status.Code(err) == codes.NotFound {
			// Wrap the shared sentinel: a caller (the notify daemon) must be able
			// to tell "this id resolves to nothing, stop retrying" from a network
			// or permission failure, which IS worth a retry.
			return nil, fmt.Errorf("%w: %s", messaging.ErrMessageNotFound, id)
		}
		return nil, err
	}
	return mapToInbox(doc.Data())
}

// FindMessageByPrefix resolves a short ID prefix to a full message ID.
// Firestore doesn't support LIKE queries, so we use range queries on the ID field.
func (s *MessagingStore) FindMessageByPrefix(prefix string) (string, error) {
	// Firestore range query: id >= prefix AND id < prefix + high unicode char
	endPrefix := prefix + "\uf8ff"
	iter := s.client.Collection(collInbox).
		Where("id", ">=", prefix).
		Where("id", "<", endPrefix).
		Limit(2).
		Documents(context.Background())
	defer iter.Stop()

	var matches []string
	for {
		doc, err := iter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return "", err
		}
		matches = append(matches, doc.Ref.ID)
	}

	switch len(matches) {
	case 0:
		return "", fmt.Errorf("no message found with prefix '%s'", prefix)
	case 1:
		return matches[0], nil
	default:
		return "", fmt.Errorf("ambiguous prefix '%s' matches multiple messages, use a longer prefix", prefix)
	}
}

func (s *MessagingStore) MarkInboxMessageRead(id string) error {
	now := time.Now()
	_, err := s.client.Doc(collInbox, id).Update(context.Background(), []firestore.Update{
		{Path: "status", Value: "read"},
		{Path: "read_at", Value: timeToFirestore(now)},
	})
	return err
}

func (s *MessagingStore) MarkInboxMessageUnread(id string) error {
	_, err := s.client.Doc(collInbox, id).Update(context.Background(), []firestore.Update{
		{Path: "status", Value: "unread"},
		{Path: "read_at", Value: nil},
	})
	return err
}

func (s *MessagingStore) MarkAllInboxMessagesRead(inbox string) (int64, error) {
	ctx := context.Background()
	q := s.client.Collection(collInbox).
		Where("status", "==", "unread")
	if inbox != "" {
		q = q.Where("to_inbox", "==", inbox)
	}

	iter := q.Documents(ctx)
	defer iter.Stop()

	now := timeToFirestore(time.Now())
	var count int64
	for {
		doc, err := iter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return count, err
		}
		if _, err := doc.Ref.Update(ctx, []firestore.Update{
			{Path: "status", Value: "read"},
			{Path: "read_at", Value: now},
		}); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

func (s *MessagingStore) ForwardInboxMessage(id string, toInbox string) error {
	_, err := s.client.Doc(collInbox, id).Update(context.Background(), []firestore.Update{
		{Path: "to_inbox", Value: toInbox},
	})
	return err
}

func (s *MessagingStore) InboxMessageExistsByGitHub(repo string, issueNumber int) (bool, error) {
	ctx := context.Background()
	iter := s.client.Collection(collInbox).
		Where("github_repo", "==", repo).
		Where("github_issue", "==", issueNumber).
		Limit(1).
		Documents(ctx)
	defer iter.Stop()

	_, err := iter.Next()
	if err == iterator.Done {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (s *MessagingStore) InboxMessageExistsByTitle(inbox string, title string) (string, error) {
	ctx := context.Background()
	iter := s.client.Collection(collInbox).
		Where("to_inbox", "==", inbox).
		Where("title", "==", title).
		Limit(1).
		Documents(ctx)
	defer iter.Stop()

	doc, err := iter.Next()
	if err == iterator.Done {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return mapval.String(doc.Data(), "id"), nil
}

func (s *MessagingStore) UpdateInboxMessageGitHub(messageID string, issueNumber int, repo string) error {
	_, err := s.client.Doc(collInbox, messageID).Update(context.Background(), []firestore.Update{
		{Path: "github_issue", Value: issueNumber},
		{Path: "github_repo", Value: repo},
	})
	return err
}

func (s *MessagingStore) CleanupInboxMessages(olderThan time.Duration, expiredOnly bool) (int64, error) {
	ctx := context.Background()
	cutoff := time.Now().Add(-olderThan)

	var q firestore.Query
	if expiredOnly {
		q = s.client.Collection(collInbox).
			Where("expires_at", "<=", timeToFirestore(time.Now()))
	} else {
		q = s.client.Collection(collInbox).
			Where("created_at", "<=", timeToFirestore(cutoff))
	}

	iter := q.Documents(ctx)
	defer iter.Stop()

	var count int64
	for {
		doc, err := iter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return count, err
		}
		if _, err := doc.Ref.Delete(ctx); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

func (s *MessagingStore) CountInboxMessagesByStatus(inbox string) (map[string]int64, error) {
	ctx := context.Background()
	q := s.client.Collection(collInbox).Query
	if inbox != "" {
		q = q.Where("to_inbox", "==", inbox)
	}

	iter := q.Documents(ctx)
	defer iter.Stop()

	counts := make(map[string]int64)
	for {
		doc, err := iter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, err
		}
		st := mapval.String(doc.Data(), "status")
		if st != "" {
			counts[st]++
		}
	}
	return counts, nil
}

func (s *MessagingStore) GetMessageFlowEdges() ([]messaging.MessageFlowEdge, error) {
	if cached, ok := s.messageFlowCache.get(); ok {
		return cached, nil
	}

	ctx := context.Background()
	iter := s.client.Collection(collInbox).Documents(ctx)
	defer iter.Stop()

	type edgeKey struct{ from, to string }
	edges := make(map[edgeKey]*messaging.MessageFlowEdge)

	for {
		doc, err := iter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, err
		}
		data := doc.Data()
		from := mapval.String(data, "from_agent")
		to := mapval.String(data, "to_inbox")
		if from == "" || to == "" {
			continue
		}
		key := edgeKey{from, to}
		if e, ok := edges[key]; ok {
			e.MessageCount++
		} else {
			edges[key] = &messaging.MessageFlowEdge{
				FromAgent:    from,
				ToInbox:      to,
				MessageCount: 1,
			}
		}
	}

	result := make([]messaging.MessageFlowEdge, 0, len(edges))
	for _, e := range edges {
		result = append(result, *e)
	}

	s.messageFlowCache.set(result)
	return result, nil
}

func (s *MessagingStore) GetActiveAgents() ([]messaging.ActiveAgent, error) {
	if cached, ok := s.activeAgentsCache.get(); ok {
		return cached, nil
	}

	ctx := context.Background()
	iter := s.client.Collection(collInbox).Documents(ctx)
	defer iter.Stop()

	agents := make(map[string]*messaging.ActiveAgent)

	for {
		doc, err := iter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, err
		}
		data := doc.Data()
		from := mapval.String(data, "from_agent")
		to := mapval.String(data, "to_inbox")

		if from != "" {
			if a, ok := agents[from]; ok {
				a.MessagesSent++
			} else {
				agents[from] = &messaging.ActiveAgent{ID: from, Label: from, MessagesSent: 1}
			}
		}
		if to != "" {
			if a, ok := agents[to]; ok {
				a.MessagesRecv++
			} else {
				agents[to] = &messaging.ActiveAgent{ID: to, Label: to, MessagesRecv: 1}
			}
		}
	}

	result := make([]messaging.ActiveAgent, 0, len(agents))
	for _, a := range agents {
		result = append(result, *a)
	}

	s.activeAgentsCache.set(result)
	return result, nil
}
