// Package messaging provides the collaboration hub's messaging infrastructure.
// Pure inbox-addressing helpers live in internal/pkgmsg (M-PLATFORM-SPLIT S8)
// and are re-exported here alongside store-backed listing methods.
package messaging

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/pkgmsg"
)

type (
	InboxAddressType = pkgmsg.InboxAddressType
	InboxAddress     = pkgmsg.InboxAddress
)

const (
	InboxAddrPackage   = pkgmsg.InboxAddrPackage
	InboxAddrWorkspace = pkgmsg.InboxAddrWorkspace
	InboxAddrTeam      = pkgmsg.InboxAddrTeam
	InboxAddrPlain     = pkgmsg.InboxAddrPlain
)

func ParseInboxAddress(addr string) InboxAddress {
	return pkgmsg.ParseInboxAddress(addr)
}

func FormatPackageInbox(pkgName string) string {
	return pkgmsg.FormatPackageInbox(pkgName)
}

func FormatWorkspaceInbox(workspaceName string) string {
	return pkgmsg.FormatWorkspaceInbox(workspaceName)
}

// ListPackageInboxes returns distinct package-scoped inboxes from the store.
func (s *Store) ListPackageInboxes() ([]string, error) {
	return s.listInboxesByPrefix("pkg:%")
}

// ListWorkspaceInboxes returns distinct workspace-scoped inboxes from the store.
func (s *Store) ListWorkspaceInboxes() ([]string, error) {
	return s.listInboxesByPrefix("workspace:%")
}

func (s *Store) listInboxesByPrefix(prefix string) ([]string, error) {
	rows, err := s.db.Query(
		`SELECT DISTINCT to_inbox FROM inbox_messages WHERE to_inbox LIKE ? ORDER BY to_inbox`,
		prefix,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to query inboxes: %w", err)
	}
	defer rows.Close()

	var inboxes []string
	for rows.Next() {
		var inbox string
		if err := rows.Scan(&inbox); err != nil {
			return nil, fmt.Errorf("failed to scan inbox: %w", err)
		}
		inboxes = append(inboxes, inbox)
	}
	return inboxes, rows.Err()
}
