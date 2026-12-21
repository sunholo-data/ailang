//go:build !ailang_lang

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/ops/messaging"
	"github.com/sunholo-data/ailang/internal/ops/pubsub"
	"github.com/sunholo-data/ailang/internal/pkg"
	"github.com/sunholo-data/ailang/internal/pkgmsg"
)

func init() {
	// S8 (M-PLATFORM-SPLIT): register ops-side package notification and inbox
	// hooks so cmd/ailang/pkg_{publish,msg,commands}.go stay independent of
	// internal/messaging and internal/pubsub.
	pkgEmitPublishMessagesHook = opsEmitPublishMessages
	pkgSendUpgradeEnvelopeHook = opsSendUpgradeEnvelope
	pkgCheckRatchetInboxHook = opsCheckRatchetInbox
}

// openPkgMsgStore is the ONLY opener of the messaging store for package
// commands (authority_boundary_test enforces it). Opening creates
// ~/.ailang/state/collaboration.db, so it is home-write authority (#1720).
func openPkgMsgStore(mode msgStoreMode) (*messaging.Store, error) {
	if err := pkg.Require(pkg.AuthHomeWrite, "writing the package messaging store", pkg.OperatorRemedy); err != nil {
		if mode == msgStoreBestEffort {
			return nil, errSkippedConfined
		}
		return nil, err
	}
	return messaging.OpenStore(messaging.GetDefaultDatabasePath())
}

// newCascadePublisher constructs a Pub/Sub publisher targeting the cascade
// topic. Returns nil (with no error logged) when running outside cloud mode
// or when no cloud project resolves — the legacy inbox path still fires in
// those cases. This keeps `ailang publish` working unchanged for local
// laptop use.
func newCascadePublisher() *pubsub.Publisher {
	// #1720: Pub/Sub is network authority. The legacy inbox path is gated by
	// openPkgMsgStore; this publisher must not dial out either.
	if err := pkg.Require(pkg.AuthNetwork, "publishing cascade notifications", pkg.OperatorRemedy); err != nil {
		fmt.Fprintf(os.Stderr, "note: cascade topic skipped: %v\n", err)
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	projectID, err := config.CloudProject(ctx)
	if err != nil {
		return nil
	}
	prefix := pubsub.TopicPrefixFromEnv()
	client, err := pubsub.NewClient(ctx, projectID, prefix)
	if err != nil {
		fmt.Printf("%s Cascade publisher init failed: %v (continuing without cascade topic)\n", yellow("⚠"), err)
		return nil
	}
	return pubsub.NewPublisher(client)
}

func opsEmitPublishMessages(manifest *pkg.PackageManifest, cwd, contentHash, interfaceHash string, signatures []string) {
	store, err := openPkgMsgStore(msgStoreWrite)
	if err != nil {
		return // No messaging store available
	}
	defer store.Close()

	pkgName := manifest.Package.Name
	newInfo := pkgmsg.PackageVersionInfo{
		Name:          pkgName,
		Version:       manifest.Package.Version,
		InterfaceHash: interfaceHash,
		ContentHash:   contentHash,
		Effects:       manifest.Effects.Max,
		Exports:       manifest.Exports.Modules,
	}

	var oldInfo pkgmsg.PackageVersionInfo
	lf, err := pkg.LoadLockFile(cwd)
	if err == nil {
		for _, lp := range lf.Packages {
			if lp.Name == pkgName {
				oldInfo = pkgmsg.PackageVersionInfo{
					Name:          lp.Name,
					Version:       lp.Version,
					InterfaceHash: lp.InterfaceHash,
					ContentHash:   lp.ContentHash,
					Effects:       lp.Effects,
					Exports:       lp.Exports,
				}
				break
			}
		}
	}

	recipients := []string{pkgmsg.FormatPackageInbox(pkgName)}

	if msgID, err := messaging.EmitUpgradeAvailable(store, oldInfo, newInfo, recipients); err == nil && msgID != "" {
		fmt.Printf("%s Emitted upgrade-available (ID: %s)\n", green("✓"), msgID)
	}

	if msgID, err := messaging.EmitInterfaceChangeNotice(store, oldInfo, newInfo, recipients); err == nil && msgID != "" {
		fmt.Printf("%s Emitted interface-change-notice (ID: %s)\n", green("✓"), msgID)
	}

	if msgID, err := messaging.EmitEffectWideningWarning(store, pkgName, oldInfo, newInfo, recipients); err == nil && msgID != "" {
		fmt.Printf("%s Emitted effect-widening-warning (ID: %s)\n", yellow("⚠"), msgID)
	}

	if count, err := store.SupersedeOlderMessages(pkgName, manifest.Package.Version); err == nil && count > 0 {
		fmt.Printf("%s Superseded %d older message(s)\n", cyan("→"), count)
	}

	opsEmitDependentNotifications(store, manifest, contentHash, interfaceHash, signatures)
}

func opsEmitDependentNotifications(store *messaging.Store, manifest *pkg.PackageManifest, contentHash, interfaceHash string, signatures []string) {
	client := pkg.NewRegistryClient()
	index, err := client.FetchIndex()
	if err != nil {
		return
	}

	pkgName := manifest.Package.Name
	newVersion := manifest.Package.Version

	dependents := index.FindDependents(pkgName)
	if len(dependents) == 0 {
		return
	}

	changeClass := "patch"
	lf, lfErr := pkg.LoadLockFile(".")
	if lfErr == nil {
		for _, lp := range lf.Packages {
			if lp.Name == pkgName && lp.InterfaceHash != "" && lp.InterfaceHash != interfaceHash {
				changeClass = "minor"
				break
			}
		}
	}

	cascadePublisher := newCascadePublisher()
	defer func() {
		if cascadePublisher != nil {
			cascadePublisher.Stop()
		}
	}()

	rootRef := pkgName + "@" + newVersion

	oldInfo := pkgmsg.PackageVersionInfo{Name: pkgName, Version: pkg.PreviousPublishedVersion(index, pkgName, newVersion)}
	if oldInfo.Version != "" {
		if oldMeta, mErr := client.FetchMetadata(pkgName, oldInfo.Version); mErr == nil && oldMeta != nil {
			oldInfo.InterfaceHash = oldMeta.InterfHash
			oldInfo.ContentHash = oldMeta.ContentHash
			oldInfo.Effects = oldMeta.Manifest.EffectsMax
			oldInfo.Exports = oldMeta.Manifest.Exports
			oldInfo.Signatures = oldMeta.InterfaceSignatures
		}
	}

	depEffects := manifest.Effects.Max
	depExports := manifest.Exports.Modules

	for _, depName := range dependents {
		recipients := []string{pkgmsg.FormatPackageInbox(depName)}
		depInfo := pkgmsg.PackageVersionInfo{
			Name:          pkgName,
			Version:       newVersion,
			InterfaceHash: interfaceHash,
			ContentHash:   contentHash,
			Effects:       depEffects,
			Exports:       depExports,
			Signatures:    signatures,
		}
		msgID, err := messaging.EmitUpgradeAvailable(store, oldInfo, depInfo, recipients)
		if err == nil && msgID != "" {
			fmt.Printf("%s Notified dependent %s (ID: %s, class: %s, legacy inbox)\n", cyan("→"), depName, msgID, changeClass)
		} else if err != nil {
			fmt.Printf("%s Legacy inbox notify failed for %s: %v\n", yellow("⚠"), depName, err)
		}

		cascadeMsgID := msgID
		if cascadeMsgID == "" {
			cascadeMsgID = fmt.Sprintf("cascade-%s-%s", strings.ReplaceAll(rootRef, "/", "_"), strings.ReplaceAll(depName, "/", "_"))
		}
		if cascadePublisher != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			attrs := pubsub.MessageAttributes{
				Inbox:       pkgmsg.FormatPackageInbox(depName),
				FromAgent:   "coordinator",
				Category:    changeClass,
				MessageType: "upgrade-available",
			}
			schemaClass := mapChangeClassToSchema(changeClass, oldInfo, depInfo)
			env := &pubsub.CascadeEnvelopeFields{
				RootPackage:       rootRef,
				ChangeClass:       schemaClass,
				FromVersion:       oldInfo.Version,
				ToVersion:         depInfo.Version,
				FromInterfaceHash: oldInfo.InterfaceHash,
				ToInterfaceHash:   depInfo.InterfaceHash,
				FromContentHash:   oldInfo.ContentHash,
				ToContentHash:     depInfo.ContentHash,
				EffectsWidened:    effectsWidened(oldInfo.Effects, depInfo.Effects),
				PrevEffectCeiling: oldInfo.Effects,
				NewEffectCeiling:  depInfo.Effects,
			}
			if cascadeErr := cascadePublisher.PublishCascadeWithEnvelope(ctx, cascadeMsgID, attrs, env); cascadeErr != nil {
				fmt.Printf("%s Cascade publish failed for %s: %v\n", yellow("⚠"), depName, cascadeErr)
			} else {
				fmt.Printf("%s Cascade-topic notification published for %s (root=%s, class=%s)\n", cyan("→"), depName, rootRef, schemaClass)
			}
			cancel()
		}
	}
}

func opsSendUpgradeEnvelope(env *pkgmsg.PackageMessageEnvelope) error {
	store, err := openPkgMsgStore(msgStoreWrite)
	if err != nil {
		return err
	}
	defer store.Close()

	for _, recipient := range env.To {
		envCopy := *env
		envCopy.To = []string{recipient}
		msg, err := messaging.EnvelopeToInboxMessage(&envCopy)
		if err != nil {
			return fmt.Errorf("failed to create inbox message: %w", err)
		}
		if err := store.InsertInboxMessage(msg); err != nil {
			return fmt.Errorf("failed to send to %s: %w", recipient, err)
		}
		fmt.Printf("%s Sent upgrade-available to %s (ID: %s)\n", green("✓"), recipient, msg.MessageID)
	}
	return nil
}

func opsCheckRatchetInbox(changed []pkg.ResolvedPackage, prevVersions map[string]string) {
	store, err := openPkgMsgStore(msgStoreBestEffort)
	if errors.Is(err, errSkippedConfined) {
		fmt.Fprintln(os.Stderr, "note: silent-ratchet check skipped (confined)")
		return
	}
	if err != nil {
		return
	}
	defer store.Close()

	for _, r := range changed {
		prev := prevVersions[r.Name]

		msgs, listErr := store.ListInboxMessages(messaging.InboxListOptions{
			Inbox:       pkgmsg.FormatPackageInbox(r.Name),
			IncludeRead: true,
			Limit:       50,
		})
		if listErr != nil {
			continue
		}

		found := false
		for _, msg := range msgs {
			env, extractErr := messaging.ExtractPackageEnvelope(&msg)
			if extractErr != nil || env == nil {
				continue
			}
			if env.Kind == pkgmsg.PkgMsgUpgradeAvailable && env.Package.ToVersion == r.Version {
				found = true
				break
			}
		}

		if !found {
			fmt.Fprintf(os.Stderr, "%s %s resolved to %s (was %s in lockfile)\n",
				yellow("⚠"), r.Name, r.Version, prev)
			fmt.Fprintf(os.Stderr, "   No upgrade-available message found. Run 'ailang publish' in the\n")
			fmt.Fprintf(os.Stderr, "   package directory to announce this change and trigger cascade tests.\n")
		}
	}
}
