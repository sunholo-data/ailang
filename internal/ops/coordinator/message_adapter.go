package coordinator

import (
	"github.com/sunholo-data/ailang/internal/ops/messaging"
)

// InboxMessageAdapter adapts messaging.MessageStore (inbox_messages table) to the coordinator's MessageStore interface
type InboxMessageAdapter struct {
	store messaging.MessageStore
	inbox string // Target inbox (e.g., "user", "coordinator")
}

// NewInboxMessageAdapter creates a new adapter that watches a specific inbox
func NewInboxMessageAdapter(store messaging.MessageStore, inbox string) *InboxMessageAdapter {
	if inbox == "" {
		inbox = "user"
	}
	return &InboxMessageAdapter{
		store: store,
		inbox: inbox,
	}
}

// ListUnread returns unread messages for the configured inbox
func (a *InboxMessageAdapter) ListUnread() ([]*Message, error) {
	// Use the inbox_messages table via ListInboxMessages
	msgs, err := a.store.ListInboxMessages(messaging.InboxListOptions{
		Inbox:      a.inbox,
		UnreadOnly: true,
		Collapsed:  true, // Hide duplicates
		Limit:      100,
	})
	if err != nil {
		return nil, err
	}

	// Convert to coordinator Message type
	result := make([]*Message, 0, len(msgs))
	for _, m := range msgs {
		msg := &Message{
			ID:        m.ID,
			Kind:      m.MessageType, // directive, question
			CreatedAt: m.CreatedAt,
		}
		hydrateFromInbox(msg, &m)
		result = append(result, msg)
	}

	return result, nil
}

// hydrateFromInbox copies a stored message's content and its links into the
// coordinator's Message. It is the ONE place that mapping lives: the local
// adapter (above) and the cloud Pub/Sub adapter both call it.
//
// They used to map it separately, and the cloud copy carried only the content —
// title, body, sender, category, inputs, inbox. It dropped ParentTaskID,
// Iteration, ChainID and the GitHub issue link, so every cloud handoff task was
// an orphan: measured 2026-11-04, six sprint-evaluator tasks in prod, each
// handed off by a named executor task, each with an empty parent_task_id, so
// not one verdict could reach the approval it was written for. The local
// adapter had carried those fields all along.
//
// Identity (ID), the message kind and the receipt time are the caller's: the
// cloud adapter takes them from the Pub/Sub notification.
func hydrateFromInbox(dst *Message, m *messaging.InboxMessage) {
	dst.Inputs = m.Inputs
	dst.Title = m.Title
	dst.Content = m.Payload
	dst.From = m.FromAgent
	dst.Type = m.Category // bug, feature, general
	dst.Inbox = m.ToInbox
	dst.GithubIssue = 0
	if m.GitHubIssue != nil {
		dst.GithubIssue = *m.GitHubIssue // M-COORD-GITHUB-AUTO-ROUTING
	}
	dst.GithubRepo = m.GitHubRepo     // M-COORD-GITHUB-CLOSE-ON-MERGE
	dst.ParentTaskID = m.ParentTaskID // M-TASK-HIERARCHY
	dst.ChainID = m.ChainID           // M-CHAINS-SIMPLIFY
	dst.Iteration = m.Iteration       // M-TASK-HIERARCHY: feedback-loop iteration
}

// MarkAsRead marks a message as read
func (a *InboxMessageAdapter) MarkAsRead(id string) error {
	return a.store.MarkInboxMessageRead(id)
}

// Compile-time check that InboxMessageAdapter implements MessageStore
var _ MessageStore = (*InboxMessageAdapter)(nil)

// OpenDefaultInboxAdapter opens the default collaboration database and creates an adapter
func OpenDefaultInboxAdapter(targetInbox string) (*InboxMessageAdapter, messaging.MessageStore, error) {
	dbPath := messaging.GetDefaultDatabasePath()
	store, err := messaging.OpenStore(dbPath)
	if err != nil {
		return nil, nil, err
	}

	if targetInbox == "" {
		targetInbox = "user"
	}

	adapter := NewInboxMessageAdapter(store, targetInbox)
	return adapter, store, nil
}
