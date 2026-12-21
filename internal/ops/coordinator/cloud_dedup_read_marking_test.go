package coordinator

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/ops/messaging"
	"github.com/sunholo-data/ailang/internal/ops/pubsub"
)

// TestCloudDedupMarksStoreRowRead: a message the cloud drain skips as a
// duplicate has been handled, so its STORE row must be marked read — exactly
// as the dispatch path and the local dedup path already do.
//
// Measured in prod 2026-12-03..04: the same --reference-doc request was sent
// twice to pkg:sunholo/ailang_parse. The second copy was deduplicated but its
// row stayed unread, so every backstop sweep pass re-found it, re-enqueued it,
// deduplicated it again and posted another "Task task-50b43607: deduplicated"
// notice — 61 of them in ~25h, until a human read the message.
func TestCloudDedupMarksStoreRowRead(t *testing.T) {
	const inbox = "pkg:sunholo/x"
	d := newTestDaemonWithMsgStore(t)
	d.ctx = context.Background()
	d.analyzer = NewTaskAnalyzer(0.8)
	d.agentRegistry = NewAgentRegistry()
	if err := d.agentRegistry.Register(&AgentConfig{ID: "pkg-sunholo-x", Inbox: inbox, Workspace: "org/x"}); err != nil {
		t.Fatal(err)
	}
	store, err := NewSQLiteStore(filepath.Join(t.TempDir(), "tasks.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	d.taskStore = store
	d.cloudInboxAdapter = NewPubSubInboxAdapter(nil, "", inbox, d.msgStore, d.logger)

	deliver := func(id string) {
		t.Helper()
		msg := &messaging.InboxMessage{ID: id, ToInbox: inbox, FromAgent: "claude-code", MessageType: "request",
			Title: "--reference-doc: set header text", Payload: "same request body, sent twice"}
		if err := d.msgStore.InsertInboxMessage(msg); err != nil {
			t.Fatal(err)
		}
		data, _ := json.Marshal(pubsub.MessageNotification{MessageID: id})
		if err := d.cloudInboxAdapter.HandleNotification(data, map[string]string{"inbox": inbox}); err != nil {
			t.Fatal(err)
		}
		if err := d.pollAndProcessTasks(); err != nil {
			t.Fatal(err)
		}
	}
	dedupNotices := func() int {
		t.Helper()
		msgs, err := d.msgStore.ListInboxMessages(messaging.InboxListOptions{Inbox: inbox, Limit: 100})
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, m := range msgs {
			if strings.HasSuffix(m.Title, ": deduplicated") {
				n++
			}
		}
		return n
	}

	deliver("inbox_1_aaaaaaaa")
	deliver("inbox_2_bbbbbbbb")

	tasks, err := store.ListTasks(d.ctx, &TaskFilter{})
	if err != nil || len(tasks) != 1 {
		t.Fatalf("want 1 task (second copy deduplicated), got %d: %v", len(tasks), err)
	}
	if n := dedupNotices(); n != 1 {
		t.Fatalf("want 1 dedup notice after the duplicate, got %d", n)
	}
	dup, err := d.msgStore.GetInboxMessage("inbox_2_bbbbbbbb")
	if err != nil {
		t.Fatal(err)
	}
	if dup.Status == messaging.InboxStatusUnread {
		t.Fatalf("deduplicated message left unread: the backstop sweep will re-dispatch it forever")
	}

	// The loop itself: a sweep pass must not resurrect the handled duplicate.
	sweep := NewBackstopSweep(d.msgStore, d.agentRegistry, d.cloudInboxAdapter, d.logger)
	sweep.mode = BackstopDispatch
	for i := 0; i < 3; i++ {
		sweep.SweepOnce(d.ctx)
		if err := d.pollAndProcessTasks(); err != nil {
			t.Fatal(err)
		}
	}
	if n := dedupNotices(); n != 1 {
		t.Fatalf("sweep re-dispatched a handled duplicate: %d dedup notices after 3 passes, want 1", n)
	}
}
