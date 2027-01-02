package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"time"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/pkg"
	"github.com/sunholo-data/ailang/pkg/pkgmsg"
)

// The package message plane lives in ailang-ops since the platform split.
// These functions hand it the facts of a publish, upgrade notice or lockfile
// change as JSON on stdin of `ailang-ops pkg-hook <kind>`. The structs are the
// wire format: ailang-ops/internal/cli/pkg_hook.go reads the same field names.

// pkgHookTimeout bounds a hook. The publish has already succeeded by then, so
// a stalled message plane must not hold the terminal.
const pkgHookTimeout = 2 * time.Minute

type pkgHookPublish struct {
	Name          string   `json:"name"`
	Version       string   `json:"version"`
	EffectsMax    []string `json:"effects_max"`
	Exports       []string `json:"exports"`
	Dir           string   `json:"dir"`
	ContentHash   string   `json:"content_hash"`
	InterfaceHash string   `json:"interface_hash"`
	Signatures    []string `json:"signatures"`
}

type pkgHookRatchetChange struct {
	Name     string `json:"name"`
	Version  string `json:"version"`
	Previous string `json:"previous"`
}

type pkgHookRatchet struct {
	Changed []pkgHookRatchetChange `json:"changed"`
}

// runPkgHook runs one ailang-ops hook and returns an error that says why the
// message plane was not reached.
func runPkgHook(selfExe, kind string, payload any) error {
	opsPath, ok := findOpsBinary(selfExe)
	if !ok {
		return fmt.Errorf("ailang-ops not found beside ailang or on PATH")
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encoding %s hook: %w", kind, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), pkgHookTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, opsPath, "pkg-hook", kind)
	cmd.Stdin = bytes.NewReader(data)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = append(os.Environ(), config.EnvDelegatedFrom+"=ailang")
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("%s pkg-hook %s: stopped after %s", opsPath, kind, pkgHookTimeout)
		}
		return fmt.Errorf("%s pkg-hook %s: %w (an ailang-ops from before this command needs an update)", opsPath, kind, err)
	}
	return nil
}

func currentExecutable() string {
	self, _ := os.Executable()
	return self
}

// emitPublishMessages tells the message plane about a finished publish. The
// version is already in the registry, so a failure is reported, not returned.
func emitPublishMessages(manifest *pkg.PackageManifest, cwd, contentHash, interfaceHash string, signatures []string) {
	err := runPkgHook(currentExecutable(), "publish", pkgHookPublish{
		Name:          manifest.Package.Name,
		Version:       manifest.Package.Version,
		EffectsMax:    manifest.Effects.Max,
		Exports:       manifest.Exports.Modules,
		Dir:           cwd,
		ContentHash:   contentHash,
		InterfaceHash: interfaceHash,
		Signatures:    signatures,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s %s@%s is published, but its dependents were not notified: %v\n",
			yellow("⚠"), manifest.Package.Name, manifest.Package.Version, err)
	}
}

func sendUpgradeEnvelope(env *pkgmsg.PackageMessageEnvelope) error {
	return runPkgHook(currentExecutable(), "upgrade", env)
}

func checkRatchetInbox(changed []pkg.ResolvedPackage, prevVersions map[string]string) {
	payload := pkgHookRatchet{}
	for _, r := range changed {
		payload.Changed = append(payload.Changed, pkgHookRatchetChange{Name: r.Name, Version: r.Version, Previous: prevVersions[r.Name]})
	}
	if err := runPkgHook(currentExecutable(), "ratchet", payload); err != nil {
		fmt.Fprintf(os.Stderr, "note: silent-ratchet inbox check skipped: %v\n", err)
	}
}
