package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/sunholo-data/ailang/pkg/pkgmsg"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/check"
	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/parser"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/pkg"
	"github.com/sunholo-data/ailang/internal/runner"
	"github.com/sunholo-data/ailang/internal/smt"
	ailangTesting "github.com/sunholo-data/ailang/internal/testing"
	"github.com/sunholo-data/ailang/internal/verification"
)

// M-PKG-QUALITY-LADDER M3 — `ailang pkg quality [--json] [--strict] [--no-run] <dir>`.
//
// The publisher-side measurement runner. Everything `server`-sourced is
// measured exactly as the validator measures it (same check config, the same
// `verify --package` report, the same InterfaceHashV2); tests and _smoke.ail
// are executed HERE and only here, and travel to the validator as an attested
// block it banks but never gates on.

// pkgQualityCommand is the CLI arm.
func pkgQualityCommand(args []string) error {
	fs := flag.NewFlagSet("pkg quality", flag.ContinueOnError)
	jsonOut := fs.Bool("json", false, "Emit the report as JSON (schema ailang.package-quality/v1)")
	strict := fs.Bool("strict", false, "Promote warn-level badges to gates (exit 2)")
	noRun := fs.Bool("no-run", false, "Skip executing tests and _smoke.ail (server-side view only)")
	timeout := fs.Duration("timeout", 5*time.Second, "Per-function Z3 timeout")
	help := fs.Bool("help", false, "Show help")
	if err := parseNormalizedFlags(fs, args); err != nil {
		return err
	}
	if *help {
		fmt.Println("Usage: ailang pkg quality [--json] [--strict] [--no-run] [<package-dir>]")
		fmt.Println()
		fmt.Println("Static evidence inventory for a package — the same checks the registry")
		fmt.Println("validator runs on upload, plus the tests and _smoke.ail the validator")
		fmt.Println("never executes (they are attested by you, not proved by the registry).")
		fmt.Println()
		fmt.Println("Sections: compile · contracts (Z3) · interface identity (v2) · effects ·")
		fmt.Println("          release · docs · style (pure-export ratio) · tests · smoke")
		fmt.Println("Exit: 0 clean · 2 one or more gates (PUBnnn) · 1 usage/infra error")
		fmt.Println()
		fmt.Println("  --json      machine output; identical `server` sections to the validator's")
		fmt.Println("  --strict    warn-level badges become gates")
		fmt.Println("  --no-run    do not execute tests/smoke")
		return nil
	}
	dir := "."
	if fs.NArg() > 0 {
		dir = fs.Arg(0)
	}

	manifest, inputs, err := measurePackageQuality(dir, qualityMeasureOptions{RunAttested: !*noRun, Z3Timeout: *timeout})
	if err != nil {
		return err
	}
	report := pkg.BuildQualityReport(manifest, pkg.ModePublisher, inputs, *strict)
	if *jsonOut {
		data, mErr := json.MarshalIndent(report, "", "  ")
		if mErr != nil {
			return mErr
		}
		fmt.Println(string(data))
	} else {
		printQualityHuman(report)
	}
	if report.HasGates() {
		os.Exit(2)
	}
	return nil
}

type qualityMeasureOptions struct {
	RunAttested bool
	Z3Timeout   time.Duration
}

// measurePackageQuality performs every measurement the report needs. Server
// measurements never execute package code; attested ones do, and only when
// RunAttested is set.
func measurePackageQuality(dir string, opts qualityMeasureOptions) (*pkg.PackageManifest, pkg.QualityInputs, error) {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, pkg.QualityInputs{}, err
	}
	manifest, err := pkg.LoadManifest(absDir)
	if err != nil {
		return nil, pkg.QualityInputs{}, fmt.Errorf("cannot load ailang.toml in %s: %w", absDir, err)
	}
	var in pkg.QualityInputs

	// PUB024: leftover `ailang test` body copies from an older binary (#1502).
	if in.NamedTestBodyFiles, err = pkg.FindNamedTestBodyFiles(absDir); err != nil {
		return nil, in, fmt.Errorf("scan for stale named-test bodies: %w", err)
	}

	// compile — the check --package path, same config.
	os.Setenv("AILANG_QUIET_WARNINGS", "1")
	sourceFiles, _, err := check.DiscoverPackageSources(absDir)
	if err != nil {
		return nil, in, fmt.Errorf("discover package sources: %w", err)
	}
	// PUB027: validate stdlib imports against the declared [package] ailang
	// floor (#2685). Pure AST scan — runs even when compile fails so a removed
	// pre-1.0 stdlib name surfaces its removal release and replacement here too.
	if manifest.Package.AILANG != "" {
		viols, fErr := pkg.AuditStdlibFloorFiles(absDir, manifest.Package.AILANG, sourceFiles)
		if fErr != nil {
			in.StdlibFloorErr = fErr.Error()
		} else {
			in.StdlibFloorViolations = viols
		}
	}
	checkOpts := check.PackageOptions{Timeout: 60 * time.Second}
	var modules map[string]*iface.Iface
	if len(manifest.Bin) > 0 {
		modules = make(map[string]*iface.Iface)
		checkOpts.OnInterface = func(path string, module *iface.Iface) {
			modules[path] = module
		}
	}
	cr := check.CheckPackageFiles(absDir, manifest, sourceFiles, checkOpts)
	in.CompileOK = cr.Failed == 0
	in.CompileFiles = cr.Passed + cr.Failed
	if len(cr.Errors) > 0 {
		in.CompileError = cr.Errors[0]
	}

	// contracts — the same `verify --package` report the validator decodes.
	if in.CompileOK {
		in.BinCapsErrors = checkBinCaps(absDir, manifest, modules)
		if !smt.Z3Available() {
			in.VerifyErr = "z3 not available"
		} else if report, vErr := verifyPackage(absDir, verifyPackageOptions{Timeout: opts.Z3Timeout, RecursiveDepth: 2, WallCap: 120 * time.Second}); vErr != nil {
			in.VerifyErr = vErr.Error()
		} else {
			in.Verify = report
		}
		// PUB029: vacuous ensures detector on exported functions.
		if vac, vacErr := pkg.AuditVacuousContracts(absDir, sourceFiles); vacErr == nil {
			in.VacuousContracts = vac
		}
		// PUB030: strict-bytecode (BC001) coverage check on package sources.
		in.StrictBytecode = measureStrictBytecode(absDir, sourceFiles)
	}

	// interface identity
	in.InterfaceHashV1 = pkg.InterfaceHash(manifest)
	if in.CompileOK {
		v2Limits := pkg.DefaultPublishLimits()
		v2Limits.Overall = 180 * time.Second
		hash, sigs, v2Err := pkg.InterfaceHashV2(context.Background(), absDir, manifest, v2Limits)
		if v2Err != nil {
			in.InterfaceV2Err = v2Err.Error()
		} else {
			in.InterfaceHashV2, in.Signatures = hash, sigs
		}
	}

	if content, readErr := os.ReadFile(filepath.Join(absDir, "AGENT.md")); readErr == nil {
		in.HasAgentDoc, in.AgentDocContent = true, string(content)
	}
	client := pkg.NewRegistryClient()
	if index, indexErr := client.FetchIndex(); indexErr != nil {
		in.OverlapErr = indexErr.Error()
	} else {
		in.Overlap = pkg.ExportOverlap(index, manifest.Package.Name, manifest.Exports.Modules)
		in.MeasuredChangeClass, in.MeasuredAgainst = measureAgainstPrevious(client, index, manifest, in.Signatures)
	}
	in.ChangelogNotes, in.HasChangelogSection = pkg.ChangelogSection(absDir, manifest.Package.Version)
	in.ReleaseGatesHard = pkg.ReleaseGatesHard(Version)
	in.ReleaseKindGatesHard = pkg.ReleaseKindGatesHard(Version)
	in.Licence = pkg.MeasureLicences(absDir, manifest)
	in.AttributionGatesHard = pkg.AttributionGatesHard(Version)

	if opts.RunAttested {
		in.Attested = runAttestedChecks(absDir, manifest)
	} else {
		// --no-run: still DISCOVER tests and the smoke file so the report says
		// "not run" rather than "none" — a badge that lies is worse than none.
		in.Attested = discoverAttestedChecks(absDir)
	}
	return manifest, in, nil
}

// checkBinCaps applies the installed shim's strict preflight to each entry,
// including commands that share a module but select different functions.
func checkBinCaps(dir string, manifest *pkg.PackageManifest, modules map[string]*iface.Iface) []string {
	names := make([]string, 0, len(manifest.Bin))
	for name := range manifest.Bin {
		names = append(names, name)
	}
	sort.Strings(names)
	var failures []string
	for _, name := range names {
		spec := manifest.Bin[name]
		path, err := pkg.ResolveBinFile(dir, manifest, name, spec)
		if err == nil {
			err = checkBinEntryCaps(modules[path], spec)
		}
		if err != nil {
			failures = append(failures, fmt.Sprintf("[bin].%s (%s): %v", name, spec.Module, err))
		}
	}
	return failures
}

func checkBinEntryCaps(module *iface.Iface, spec pkg.BinSpec) error {
	entry := spec.EffectiveEntry()
	if module == nil {
		return fmt.Errorf("no compiled interface for entry %q", entry)
	}
	if _, ok := module.GetExport(entry); !ok {
		return fmt.Errorf("entry %q is not exported", entry)
	}
	raw := spec.EffectiveCaps()
	if raw == "none" {
		raw = "" // shimBody omits --caps for this spelling.
	}
	caps, _, err := runner.ExpandCapsFlag(module, entry, raw)
	if err != nil {
		return err
	}
	// CheckMissingEntryCaps deliberately leaves typos to GrantCapabilities.
	if _, err := runner.ParseCapabilities(caps); err != nil {
		return err
	}
	return runner.CheckMissingEntryCaps(module, entry, caps)
}

// discoverAttestedTests counts files contributing to ordinary "ailang test".
// The explicitly requested --package mode excludes contract-only modules.
// Parse failures count too, since runTestFile reports them as failed tests.
func discoverAttestedTests(absDir string) *pkg.TestsSection {
	files, err := collectTestFiles([]string{absDir})
	if err != nil {
		return &pkg.TestsSection{Notes: "test discovery failed: " + err.Error()}
	}
	tests := &pkg.TestsSection{}
	for _, path := range files {
		if strings.HasSuffix(path, "_test.ail") {
			tests.Files++
			continue
		}
		source, err := os.ReadFile(path)
		if err != nil {
			// runTestFiles records an unreadable file as a failure.
			tests.Files++
			continue
		}
		p := parser.New(lexer.New(string(source), path))
		file := p.ParseFile()
		if len(p.Errors()) > 0 {
			tests.Files++
			continue
		}
		suite := ailangTesting.NewCollector(path).Collect(file)
		if len(suite.Tests)+len(suite.Properties) > 0 {
			tests.Files++
		}
	}
	return tests
}

// discoverAttestedChecks counts test files and the smoke file without
// executing anything (the --no-run / server-side view).
func discoverAttestedChecks(absDir string) *pkg.AttestedBlock {
	tests := discoverAttestedTests(absDir)
	if tests.Notes == "" {
		tests.Notes = "not run (--no-run)"
	}
	smoke := &pkg.SmokeSection{}
	if st, err := os.Stat(filepath.Join(absDir, pkg.SmokeFile)); err == nil && !st.IsDir() {
		smoke.Present, smoke.NotRun, smoke.Notes = true, true, "not run (--no-run)"
	}
	return &pkg.AttestedBlock{Tests: tests, Smoke: smoke}
}

// runAttestedChecks executes the package's tests and _smoke.ail on THIS
// machine. AttestedBy is left empty here: the validator stamps the API-key
// owner, which the client cannot know.
func runAttestedChecks(absDir string, manifest *pkg.PackageManifest) *pkg.AttestedBlock {
	block := &pkg.AttestedBlock{}
	bin, err := os.Executable()
	if err != nil {
		return block
	}

	// Match "ailang test" in the package directory, including its derived
	// property seeds, file order and skip/failure accounting (#3027).
	tests := discoverAttestedTests(absDir)
	if tests.Files > 0 {
		cmd := exec.Command(bin, "test", "--format", "json", ".")
		cmd.Dir = absDir
		cmd.Env = append(os.Environ(), "AILANG_QUIET_WARNINGS=1")
		out, _ := cmd.Output() // exit 1 on failures still prints the report
		var summary struct {
			Passed  int `json:"passed_tests"`
			Failed  int `json:"failed_tests"`
			Skipped int `json:"skipped_tests"`
		}
		if jErr := json.Unmarshal(out, &summary); jErr != nil {
			tests.Notes = "test run produced no report: " + strings.TrimSpace(string(out))
		} else {
			tests.Passed, tests.Failed, tests.Skipped = summary.Passed, summary.Failed, summary.Skipped
		}
	} else if tests.Notes == "" {
		tests.Notes = "no tests or properties discovered"
	}
	block.Tests = tests

	// smoke — the existing publish gate, reported rather than only enforced.
	smoke := &pkg.SmokeSection{}
	if st, sErr := os.Stat(filepath.Join(absDir, pkg.SmokeFile)); sErr == nil && !st.IsDir() {
		smoke.Present = true
		timeout := pkg.DefaultSmokeTimeout
		if manifest.Smoke.TimeoutSeconds > 0 {
			timeout = time.Duration(manifest.Smoke.TimeoutSeconds) * time.Second
		}
		res, rErr := pkg.RunSmokeInTempDir(absDir, bin, timeout)
		if res != nil {
			smoke.Passed = res.Passed && rErr == nil
			smoke.Seconds = res.Duration.Seconds()
		}
		if rErr != nil || res == nil || !res.Passed {
			smoke.Notes = pkg.SmokeFailureNotes(res, rErr, timeout)
		}
	}
	block.Smoke = smoke
	return block
}

// measureStrictBytecode checks each source file for BC001 evaluator-only
// functions reachable from the module's declarations under --strict-bytecode.
func measureStrictBytecode(absDir string, sourceFiles []string) *pkg.StrictBytecodeResult {
	res := &pkg.StrictBytecodeResult{Checked: true, OK: true}
	seen := make(map[string]bool)
	for _, file := range sourceFiles {
		content, err := os.ReadFile(file)
		if err != nil {
			res.OK = false
			res.Error = fmt.Sprintf("read %s: %v", file, err)
			return res
		}
		cfg := pipeline.Config{
			DryLink:      true,
			RelaxModules: true,
			PackageDir:   absDir,
		}
		pr, err := pipeline.Run(cfg, pipeline.Source{Code: string(content), Filename: file})
		if err != nil {
			res.OK = false
			res.Error = fmt.Sprintf("%s: %v", filepath.Base(file), err)
			return res
		}
		if len(pr.Errors) > 0 {
			res.OK = false
			res.Error = fmt.Sprintf("%s: %v", filepath.Base(file), pr.Errors[0])
			return res
		}
		entries, sbErr := runner.StrictBytecodeReport(pr)
		if sbErr != nil {
			res.OK = false
			res.Error = fmt.Sprintf("%s: %v", filepath.Base(file), sbErr)
			return res
		}
		for _, e := range entries {
			loc := e.File
			if rel, rerr := filepath.Rel(absDir, e.File); rerr == nil && e.File != "" {
				loc = filepath.ToSlash(rel)
			}
			item := e.Name
			if loc != "" && e.Line > 0 {
				item = fmt.Sprintf("%s (%s:%d): %s", e.Name, loc, e.Line, e.Reason)
			} else if e.Reason != "" {
				item = fmt.Sprintf("%s: %s", e.Name, e.Reason)
			}
			if !seen[item] {
				seen[item] = true
				res.Issues = append(res.Issues, item)
			}
		}
	}
	if len(res.Issues) > 0 {
		sort.Strings(res.Issues)
		res.OK = false
	}
	return res
}

func printQualityHuman(r *pkg.QualityReport) {
	tick := func(ok bool) string {
		if ok {
			return green("✓")
		}
		return red("✗")
	}
	fmt.Printf("%s quality %s@%s (%s)\n", cyan("→"), r.Package, r.Version, orDash(r.Stability))
	fmt.Printf("  compile:   %s %d files\n", tick(r.Compile.OK), r.Compile.Files)
	if r.Contracts.Error != "" {
		fmt.Printf("  contracts: %s not run — %s\n", yellow("·"), r.Contracts.Error)
	} else {
		tierSuffix := ""
		if r.Contracts.ProofTier != "" {
			tierSuffix = " [" + r.Contracts.ProofTier + "]"
		}
		marker := packageProofMarker(r.Contracts.Verified, r.Contracts.Total, r.Contracts.Counterexample > 0 || r.Contracts.Errors > 0)
		fmt.Printf("  contracts: %s %d/%d verified, %d refuted, %d uncontracted exports (%.1fs)%s\n", marker, r.Contracts.Verified, r.Contracts.Total, r.Contracts.Counterexample, r.Contracts.UncontractedExports, r.Contracts.WallSeconds, tierSuffix)
	}
	fmt.Printf("  proof scope: verifier reported verified under the encoded model; %s\n", r.Contracts.Evidence.Summary())
	fmt.Printf("    function reasons: %s\n", verification.ReasonSummary(r.Contracts.ReasonCounts))
	for _, issue := range r.Contracts.ModuleIssues {
		fmt.Printf("    module %s [%s]: %s\n", issue.Module, issue.ReasonCode, issue.Reason)
	}
	if r.Interface.Error != "" {
		fmt.Printf("  interface: %s v2 not built — %s\n", yellow("⚠"), r.Interface.Error)
	} else {
		fmt.Printf("  interface: %s v2 %s (%d signatures)\n", green("✓"), shortHash(r.Interface.HashV2), r.Interface.Signatures)
	}
	fmt.Printf("  effects:   max %v  rank_max %s  ceiling_declared %v\n", r.Effects.Max, orDash(r.Effects.RankMax), r.Effects.CeilingDeclared)
	fmt.Printf("  release:   kind %s  changelog_section %v  measured %s\n", orDash(r.Release.Kind), r.Release.ChangelogSection, measuredLabel(r.Release))
	fmt.Printf("  docs:      AGENT.md %v  ai_summary %v\n", r.Docs.AgentMD, r.Docs.AISummary)
	if len(r.Docs.InspiredBy) > 0 {
		fmt.Printf("  inspired:  %s\n", strings.Join(r.Docs.InspiredBy, ", "))
	}
	printLicences(os.Stdout, r.Licence)
	if r.StrictBytecode != nil {
		if r.StrictBytecode.Error != "" {
			fmt.Printf("  bytecode:  %s strict-bytecode error — %s\n", yellow("⚠"), r.StrictBytecode.Error)
		} else if r.StrictBytecode.OK {
			fmt.Printf("  bytecode:  %s strict-bytecode clean\n", green("✓"))
		} else {
			fmt.Printf("  bytecode:  %s %d strict-bytecode issue(s)\n", yellow("⚠"), len(r.StrictBytecode.Issues))
		}
	}
	if r.Kernels != nil {
		fmt.Printf("  kernels:   %d/%d WASM numeric kernel eligible\n", r.Kernels.Eligible, r.Kernels.Total)
	}
	fmt.Printf("  style:     %d exported funcs, %d pure (%.0f%%)\n", r.Style.ExportedFuncs, r.Style.PureExports, r.Style.PureRatio*100)
	if r.Tests != nil {
		fmt.Printf("  tests:     [attested] %d files, %d passed, %d failed, %d skipped%s\n", r.Tests.Files, r.Tests.Passed, r.Tests.Failed, r.Tests.Skipped, noteSuffix(r.Tests.Notes))
	}
	if r.Smoke != nil {
		if r.Smoke.NotRun {
			fmt.Printf("  smoke:     [attested] present %v, %s\n", r.Smoke.Present, r.Smoke.Notes)
		} else {
			fmt.Printf("  smoke:     [attested] present %v passed %v\n", r.Smoke.Present, r.Smoke.Passed)
		}
	}
	fmt.Println()
	for _, g := range r.Gates {
		fmt.Printf("  %s %s %s\n", red("✗"), g.Code, g.Msg)
	}
	for _, b := range r.Badges {
		mark := yellow("·")
		if b.Level == "warn" {
			mark = yellow("⚠")
		}
		fmt.Printf("  %s %s %s\n", mark, b.Code, b.Msg)
	}
	if r.HasGates() {
		fmt.Printf("\n%s %d gate(s) — publish would be refused\n", red("✗"), len(r.Gates))
	} else {
		fmt.Printf("\n%s no gates\n", green("✓"))
	}
}

func noteSuffix(s string) string {
	if s == "" {
		return ""
	}
	return " — " + s
}

func shortHash(h string) string {
	h = strings.TrimPrefix(h, "sha256:ifacev2:")
	if len(h) > 12 {
		return h[:12] + "…"
	}
	return h
}

// measureAgainstPrevious classifies this version's v2 signature set against the
// previous published version's, with the classifier the cascade uses, so
// PUB025 checks the declared [release] kind against the same class dependents
// will see. Best-effort: no local signatures, no previous version, or an
// unreadable metadata.json leaves it unmeasured ("").
func measureAgainstPrevious(client *pkg.RegistryClient, index *pkg.RegistryIndex, manifest *pkg.PackageManifest, signatures []string) (class, against string) {
	if len(signatures) == 0 {
		return "", ""
	}
	prev := pkg.PreviousPublishedVersion(index, manifest.Package.Name, manifest.Package.Version)
	if prev == "" {
		return "", ""
	}
	meta, err := client.FetchMetadata(manifest.Package.Name, prev)
	if err != nil || meta == nil {
		return "", ""
	}
	old := pkgmsg.PackageVersionInfo{InterfaceHash: meta.InterfHash, Signatures: meta.InterfaceSignatures}
	return pkgmsg.ClassifyVersionChange(old, pkgmsg.PackageVersionInfo{Signatures: signatures}), prev
}

// measuredLabel renders the measured class next to the declared kind.
func measuredLabel(rel pkg.ReleaseSection) string {
	if rel.MeasuredClass == "" {
		return "-"
	}
	return rel.MeasuredClass + " vs " + rel.MeasuredAgainst
}
