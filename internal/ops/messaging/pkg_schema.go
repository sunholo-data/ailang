// Package messaging provides the collaboration hub's messaging infrastructure.
// Pure package coordination schemas live in internal/pkgmsg (M-PLATFORM-SPLIT S8)
// and are re-exported here via type aliases so ops callers need no changes.
package messaging

import (
	"encoding/json"
	"fmt"

	"github.com/sunholo-data/ailang/internal/pkgmsg"
)

const PackageMessageSchema = pkgmsg.PackageMessageSchema

type (
	PackageMessageKind     = pkgmsg.PackageMessageKind
	PackageMessageEnvelope = pkgmsg.PackageMessageEnvelope
	PackageRef             = pkgmsg.PackageRef
	PackageRefs            = pkgmsg.PackageRefs
	CompatEvidence         = pkgmsg.CompatEvidence
)

const (
	PkgMsgUpgradeAvailable    = pkgmsg.PkgMsgUpgradeAvailable
	PkgMsgInterfaceChange     = pkgmsg.PkgMsgInterfaceChange
	PkgMsgEffectWidening      = pkgmsg.PkgMsgEffectWidening
	PkgMsgCompatibilityReq    = pkgmsg.PkgMsgCompatibilityReq
	PkgMsgCompatibilityReport = pkgmsg.PkgMsgCompatibilityReport
	PkgMsgContractRegression  = pkgmsg.PkgMsgContractRegression
	PkgMsgMigrationRequest    = pkgmsg.PkgMsgMigrationRequest
	PkgMsgDeprecationNotice   = pkgmsg.PkgMsgDeprecationNotice
	PkgMsgUpgradeComplete     = pkgmsg.PkgMsgUpgradeComplete
	PkgMsgBlocked             = pkgmsg.PkgMsgBlocked
	PkgMsgSuperseded          = pkgmsg.PkgMsgSuperseded
)

var AllPackageMessageKinds = pkgmsg.AllPackageMessageKinds

func ValidatePackageMessage(env *PackageMessageEnvelope) error {
	return pkgmsg.ValidatePackageMessage(env)
}

func PackageEnvelopeToJSON(env *PackageMessageEnvelope) (string, error) {
	return pkgmsg.PackageEnvelopeToJSON(env)
}

func PackageEnvelopeFromJSON(data string) (*PackageMessageEnvelope, error) {
	return pkgmsg.PackageEnvelopeFromJSON(data)
}

// EnvelopeToInboxMessage converts a PackageMessageEnvelope to an InboxMessage
// suitable for storage in the messaging system. The envelope is serialized
// into the Payload field as JSON.
func EnvelopeToInboxMessage(env *PackageMessageEnvelope) (*InboxMessage, error) {
	payload, err := PackageEnvelopeToJSON(env)
	if err != nil {
		return nil, err
	}

	msg := &InboxMessage{
		FromAgent:   env.From,
		ToInbox:     env.To[0], // Primary recipient; additional recipients sent separately
		MessageType: InboxTypeNotification,
		Title:       fmt.Sprintf("[%s] %s", env.Kind, env.Package.Name),
		Payload:     payload,
		Category:    CategoryGeneral,
		Status:      InboxStatusUnread,
		CreatedAt:   env.Timestamp,
	}

	switch env.Kind {
	case PkgMsgContractRegression, PkgMsgBlocked:
		msg.Category = CategoryBug
	case PkgMsgUpgradeAvailable, PkgMsgInterfaceChange, PkgMsgDeprecationNotice:
		msg.Category = CategoryFeature
	}

	return msg, nil
}

// ExtractPackageEnvelope attempts to parse a PackageMessageEnvelope from
// an InboxMessage's Payload. Returns nil, nil if the payload is not a
// package message (no schema field or wrong schema).
func ExtractPackageEnvelope(msg *InboxMessage) (*PackageMessageEnvelope, error) {
	if msg.Payload == "" {
		return nil, nil
	}

	var peek struct {
		Schema string `json:"schema"`
	}
	if err := json.Unmarshal([]byte(msg.Payload), &peek); err != nil {
		return nil, nil
	}
	if peek.Schema != PackageMessageSchema {
		return nil, nil
	}

	env, err := PackageEnvelopeFromJSON(msg.Payload)
	if err != nil {
		return nil, fmt.Errorf("payload has package schema but failed to parse: %w", err)
	}
	return env, nil
}
