//go:build !ailang_lang

package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/observatory"
	"github.com/sunholo-data/ailang/internal/sqliteopen"
	"github.com/sunholo-data/ailang/internal/statedir"
)

// coordinatorDBWarned remembers which coordinator.db paths have already been
// reported unopenable, so a chain with twenty stages warns once, not twenty
// times. The helpers below are best-effort enrichers with fallbacks — but a
// best-effort read that fails must SAY so, or an empty tree is indistinguishable
// from a chain that ran nothing (M-V1-SIMPLIFY-S3 M3: these used a bare
// sql.Open and returned nil on every error).
var coordinatorDBWarned sync.Map

// openCoordinatorDBReadOnly opens coordinator.db for the chains views, or
// returns nil after warning once. Read-only, so a machine with no coordinator
// does not grow an empty coordinator.db by looking at a chain.
func openCoordinatorDBReadOnly() *sql.DB {
	dbPath, err := statedir.Path("coordinator.db")
	if err == nil {
		var db *sql.DB
		db, err = sqliteopen.Open(dbPath, sqliteopen.Options{ReadOnly: true})
		if err == nil {
			return db
		}
	}
	if _, already := coordinatorDBWarned.LoadOrStore(dbPath, struct{}{}); !already {
		fmt.Fprintf(os.Stderr, "chains: coordinator.db unavailable, task events and session ranges omitted: %v\n", err)
	}
	return nil
}

// taskEvent represents an event from coordinator task_events table (basic)
type taskEvent struct {
	StreamType string
	TurnNum    int
	Text       string
	ToolName   string
	ToolInput  string
}

// taskSessionInfo contains session_id and time range for filtering
type taskSessionInfo struct {
	SessionID   string
	StartedAt   time.Time
	CompletedAt time.Time
}

// chatMessageExport represents a chat message with full tool data (CLI presentation type)
type chatMessageExport struct {
	ID         string         `json:"id"`
	SessionID  string         `json:"session_id"`
	TurnNumber int            `json:"turn_number"`
	Role       string         `json:"role"`
	Model      string         `json:"model,omitempty"`
	TokensIn   int            `json:"tokens_in,omitempty"`
	TokensOut  int            `json:"tokens_out,omitempty"`
	Timestamp  string         `json:"timestamp"`
	Content    []contentBlock `json:"content"` // Parsed content blocks with tools
}

// contentBlock represents a content block from Claude Code
type contentBlock struct {
	Type string `json:"type"` // "text", "thinking", "tool_use", "tool_result"

	// For type="text"
	Text string `json:"text,omitempty"`

	// For type="thinking"
	Thinking string `json:"thinking,omitempty"`

	// For type="tool_use"
	ToolUse *toolUseBlock `json:"tool_use,omitempty"`

	// For type="tool_result"
	ToolResult *toolResultBlock `json:"tool_result,omitempty"`
}

type toolUseBlock struct {
	ID    string      `json:"id"`
	Name  string      `json:"name"`
	Input interface{} `json:"input"` // Full tool input (varies by tool)
}

type toolResultBlock struct {
	ToolUseID string `json:"tool_use_id"`
	Content   string `json:"content"` // Full tool output
	IsError   bool   `json:"is_error"`
}

// --- Coordinator.db queries (kept as direct SQL - separate database) ---

// getTaskEvents queries coordinator.db for basic task events (for tree display)
func getTaskEvents(taskID string) []taskEvent {
	db := openCoordinatorDBReadOnly()
	if db == nil {
		return nil
	}
	defer db.Close()

	rows, err := db.Query(`
		SELECT stream_type, turn_num, COALESCE(text, ''), COALESCE(tool_name, ''), COALESCE(tool_input, '')
		FROM task_events
		WHERE task_id = ?
		ORDER BY id ASC
	`, taskID)
	if err != nil {
		return nil
	}
	defer rows.Close()

	var events []taskEvent
	for rows.Next() {
		var e taskEvent
		if err := rows.Scan(&e.StreamType, &e.TurnNum, &e.Text, &e.ToolName, &e.ToolInput); err != nil {
			continue
		}
		events = append(events, e)
	}
	return events
}

// getSessionInfoFromTask looks up session_id and time range from coordinator.db tasks table
func getSessionInfoFromTask(taskID string) *taskSessionInfo {
	db := openCoordinatorDBReadOnly()
	if db == nil {
		return nil
	}
	defer db.Close()

	var sessionID sql.NullString
	var startedAt, completedAt sql.NullTime
	err := db.QueryRow(`
		SELECT session_id, started_at, completed_at
		FROM tasks WHERE id = ?
	`, taskID).Scan(&sessionID, &startedAt, &completedAt)
	if err != nil || !sessionID.Valid {
		return nil
	}

	info := &taskSessionInfo{SessionID: sessionID.String}
	if startedAt.Valid {
		info.StartedAt = startedAt.Time
	}
	if completedAt.Valid {
		info.CompletedAt = completedAt.Time
	}
	return info
}

// --- Observatory.db queries (via Backend Store methods) ---

// getChatMessagesForTask fetches chat messages by task_id directly (M-DETERMINISTIC-CHAT-LINKING)
// Uses observatory.Backend Store methods instead of raw SQL.
func getChatMessagesForTask(taskID string) []chatMessageExport {
	if taskID == "" {
		return nil
	}

	backend, err := getObservatoryBackend("")
	if err != nil {
		return nil
	}
	defer backend.Close()

	msgs, err := backend.GetChatMessagesByTaskID(context.Background(), taskID)
	if err != nil {
		return nil
	}
	return convertChatMessages(msgs)
}

// getChatMessages fetches chat messages from observatory.db with full content
func getChatMessages(sessionID string, remoteFlag ...string) []chatMessageExport {
	return getChatMessagesInRange(sessionID, time.Time{}, time.Time{}, remoteFlag...)
}

// getChatMessagesInRange fetches chat messages within a time range
func getChatMessagesInRange(sessionID string, startTime, endTime time.Time, remoteFlag ...string) []chatMessageExport {
	mode := ""
	if len(remoteFlag) > 0 {
		mode = remoteFlag[0]
	}
	backend, err := getObservatoryBackend(mode)
	if err != nil {
		return nil
	}
	defer backend.Close()

	msgs, err := backend.GetChatMessagesBySession(context.Background(), sessionID, startTime, endTime)
	if err != nil {
		return nil
	}
	return convertChatMessages(msgs)
}

// getObservatoryBackend opens the observatory backend (caller must Close)
func getObservatoryBackend(remoteFlag string) (observatory.Backend, error) {
	backend, closeBackend, err := openChainsReadBackend(context.Background(), remoteFlag)
	if err != nil {
		return nil, err
	}
	return &chainsReadBackend{Backend: backend, close: closeBackend}, nil
}

type chainsReadBackend struct {
	observatory.Backend
	close func()
}

func (b *chainsReadBackend) Close() error {
	b.close()
	return nil
}

// convertChatMessages converts Store ChatMessage types to CLI export types
func convertChatMessages(msgs []*observatory.ChatMessage) []chatMessageExport {
	if len(msgs) == 0 {
		return nil
	}
	exports := make([]chatMessageExport, 0, len(msgs))
	for _, msg := range msgs {
		export := chatMessageExport{
			ID:         msg.ID,
			SessionID:  msg.SessionID,
			TurnNumber: msg.TurnNumber,
			Role:       msg.Role,
			Model:      msg.Model,
			TokensIn:   msg.TokensIn,
			TokensOut:  msg.TokensOut,
			Timestamp:  msg.Timestamp.Format(time.RFC3339),
		}
		if msg.ContentJSON != "" {
			export.Content = parseContentJSON(msg.ContentJSON)
		}
		exports = append(exports, export)
	}
	return exports
}

// parseContentJSON parses the content_json into structured blocks
func parseContentJSON(jsonStr string) []contentBlock {
	// The actual structure has nested tool_use/tool_result objects
	var rawBlocks []struct {
		Type     string `json:"type"`
		Text     string `json:"text,omitempty"`
		Thinking string `json:"thinking,omitempty"`
		// Nested structure for tool_use
		ToolUse *struct {
			ID    string      `json:"id"`
			Name  string      `json:"name"`
			Input interface{} `json:"input"`
		} `json:"tool_use,omitempty"`
		// Nested structure for tool_result
		ToolResult *struct {
			ToolUseID string `json:"tool_use_id"`
			Content   string `json:"content"`
			IsError   bool   `json:"is_error"`
		} `json:"tool_result,omitempty"`
	}

	if err := json.Unmarshal([]byte(jsonStr), &rawBlocks); err != nil {
		return nil
	}

	blocks := make([]contentBlock, 0, len(rawBlocks))
	for _, raw := range rawBlocks {
		block := contentBlock{Type: raw.Type}

		switch raw.Type {
		case "text":
			block.Text = raw.Text
		case "thinking":
			block.Thinking = raw.Thinking
		case "tool_use":
			if raw.ToolUse != nil {
				block.ToolUse = &toolUseBlock{
					ID:    raw.ToolUse.ID,
					Name:  raw.ToolUse.Name,
					Input: raw.ToolUse.Input,
				}
			}
		case "tool_result":
			if raw.ToolResult != nil {
				block.ToolResult = &toolResultBlock{
					ToolUseID: raw.ToolResult.ToolUseID,
					Content:   raw.ToolResult.Content,
					IsError:   raw.ToolResult.IsError,
				}
			}
		}

		blocks = append(blocks, block)
	}

	return blocks
}
