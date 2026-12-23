package pkgmsg

import "strings"

// InboxAddressType classifies inbox address prefixes.
type InboxAddressType string

const (
	InboxAddrPackage   InboxAddressType = "pkg"
	InboxAddrWorkspace InboxAddressType = "workspace"
	InboxAddrTeam      InboxAddressType = "team"
	InboxAddrPlain     InboxAddressType = "plain"
)

// InboxAddress is a parsed inbox address with type and name.
type InboxAddress struct {
	Type InboxAddressType
	Name string // The part after the prefix (e.g., "sunholo/auth" from "pkg:sunholo/auth")
	Raw  string // Original full address string
}

// ParseInboxAddress parses an inbox address string into its type and name.
func ParseInboxAddress(addr string) InboxAddress {
	for _, prefix := range []InboxAddressType{InboxAddrPackage, InboxAddrWorkspace, InboxAddrTeam} {
		pfx := string(prefix) + ":"
		if strings.HasPrefix(addr, pfx) {
			return InboxAddress{
				Type: prefix,
				Name: strings.TrimPrefix(addr, pfx),
				Raw:  addr,
			}
		}
	}
	return InboxAddress{
		Type: InboxAddrPlain,
		Name: addr,
		Raw:  addr,
	}
}

// FormatPackageInbox returns the canonical inbox address for a package.
func FormatPackageInbox(pkgName string) string {
	return "pkg:" + pkgName
}

// FormatWorkspaceInbox returns the canonical inbox address for a workspace.
func FormatWorkspaceInbox(workspaceName string) string {
	return "workspace:" + workspaceName
}
