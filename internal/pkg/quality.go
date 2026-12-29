package pkg

import (
	"fmt"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/stdlibhistory"
	"github.com/sunholo-data/ailang/internal/verification"
)

// M-PKG-QUALITY-LADDER M3 — the ONE quality report behind `ailang pkg quality`,
// `ailang publish --dry-run` and the registry validator.
//
// Two provenances, one report. Fields marked "server" are static and bounded
// (compile, Z3, interface identity, manifest checks) and are recomputed by the
// validator; only they can ever be registry gates. Fields marked "attested"
// (tests, smoke) EXECUTE package code and therefore run only on the
// publisher's machine — the validator banks what the upload claimed, stamped
// with who claimed it, and never gates on it. This keeps the validator free of
// arbitrary-code execution (round-1 quorum objection, design §Architecture).
//
// The report is assembled from QualityInputs rather than measured here so the
// package stays import-cycle-free (internal/pipeline imports internal/pkg) and
// so publisher and validator provably assemble identical `server` sections
// from identical measurements (seam test in quality_test.go).

// QualitySchema tags the report JSON.
const QualitySchema = "ailang.package-quality/v1"

// AttestedFormField is the multipart field the publisher uses to send its
// attested block alongside the tarball.
const AttestedFormField = "attested"

// PublisherVersionHeader carries the publisher's ailang version next to its
// v2 identity, so a PUB005 refusal can say whether the two sides even ran
// different versions.
const PublisherVersionHeader = "X-Ailang-Version"

// Provenance labels a report section.
const (
	SourceServer   = "server"
	SourceAttested = "attested"
)

// QualityMode says which side is assembling the report.
type QualityMode int

const (
	// ModePublisher: `ailang pkg quality` / `publish` on the author's machine.
	ModePublisher QualityMode = iota
	// ModeServer: the registry validator; attested sections come from the upload.
	ModeServer
)

// QualityInputs are the measurements the caller made before assembling.
type QualityInputs struct {
	CompileOK    bool
	CompileFiles int
	CompileError string

	Verify    *PackageVerifyReport // nil when the run itself failed
	VerifyErr string

	InterfaceHashV1 string
	InterfaceHashV2 string
	Signatures      []string
	InterfaceV2Err  string

	HasAgentDoc     bool
	AgentDocContent string
	Overlap         []string
	OverlapErr      string

	// ChangelogNotes / HasChangelogSection come from ChangelogSection(dir, version).
	ChangelogNotes      string
	HasChangelogSection bool
	// ReleaseGatesHard: PUB001/PUB002 block (true from ReleaseGateHardFrom,
	// see ReleaseGatesHard); false = grace window, badges only.
	ReleaseGatesHard bool

	// MeasuredChangeClass is the v2 signature-set class of this version against
	// MeasuredAgainst, the previous published version (A/B/C/U, the classifier
	// the cascade uses). "" = not measured (first publish, registry
	// unreachable, or no local signatures). It is what PUB025 checks the
	// declared [release] kind against (M-PKG-PARALLEL-AGENTS C4).
	MeasuredChangeClass string
	MeasuredAgainst     string
	// ReleaseKindGatesHard: PUB025 blocks (true from ReleaseKindGateHardFrom).
	ReleaseKindGatesHard bool

	// Attested is nil when the publisher did not run tests/smoke (or the
	// upload carried none).
	Attested *AttestedBlock

	// NamedTestBodyFiles are leftover `_namedtest_body_<n>.ail` copies that an
	// interrupted `ailang test` of an older binary left in the package
	// (#1502), relative to the package dir (FindNamedTestBodyFiles). Any → PUB024.
	NamedTestBodyFiles []string

	// StdlibFloorViolations are stdlib imports incompatible with the package's
	// declared [package] ailang floor (AuditStdlibFloor, #2685). Any → PUB027.
	StdlibFloorViolations []stdlibhistory.Violation
	StdlibFloorErr        string

	// VacuousContracts are tautological `ensures` clauses detected on exported
	// functions (AuditVacuousContracts). Any → PUB029 (warn).
	VacuousContracts []VacuousContract

	// StrictBytecode is the optional --strict-bytecode (BC001) coverage check
	// result. Nil means not checked. Failures → PUB030 (warn).
	StrictBytecode *StrictBytecodeResult

	// KernelEligibility is optional WASM numeric kernel eligibility data.
	// Nil (or Total == 0) means skipped with zero overhead. Present → PUB032 (info).
	KernelEligibility *KernelEligibility

	// Licence is what PUB033 to PUB039 read (MeasureLicences); nil = not measured.
	Licence *LicenceInputs
	// AttributionGatesHard: PUB033 to PUB037 block (see AttributionGateHardFrom).
	AttributionGatesHard bool

	// MovedToTargetMissing is true when [stability].moved_to was checked against
	// a reachable registry index and the target package does not exist yet
	// (M-PKG-NAMESPACE-MIGRATION). Emits a warn badge (DEP002), never a hard gate
	// by default.
	MovedToTargetMissing bool
}

// StrictBytecodeResult records the outcome of checking package modules under
// --strict-bytecode (BC001).
type StrictBytecodeResult struct {
	Checked bool     `json:"checked"`
	OK      bool     `json:"ok"`
	Issues  []string `json:"issues,omitempty"`
	Error   string   `json:"error,omitempty"`
}

// KernelEligibility records optional WASM numeric kernel eligibility counts.
type KernelEligibility struct {
	Eligible int      `json:"eligible"`
	Total    int      `json:"total"`
	Reasons  []string `json:"reasons,omitempty"`
}

// AttestedBlock is what the publisher executed and vouches for.
type AttestedBlock struct {
	AttestedBy string        `json:"attested_by"`
	Tests      *TestsSection `json:"tests,omitempty"`
	Smoke      *SmokeSection `json:"smoke,omitempty"`
}

// QualityReport is the assembled document.
type QualityReport struct {
	Schema         string                 `json:"schema"`
	Package        string                 `json:"package"`
	Version        string                 `json:"version"`
	Stability      string                 `json:"stability"`
	Mode           string                 `json:"mode"`
	Compile        CompileSection         `json:"compile"`
	Contracts      ContractsSection       `json:"contracts"`
	Tests          *TestsSection          `json:"tests,omitempty"`
	Smoke          *SmokeSection          `json:"smoke,omitempty"`
	Interface      InterfaceSection       `json:"interface"`
	Effects        EffectsSection         `json:"effects"`
	Release        ReleaseSection         `json:"release"`
	Docs           DocsSection            `json:"docs"`
	Style          StyleSection           `json:"style"`
	StdlibFloor    *StdlibFloorSection    `json:"stdlib_floor,omitempty"`
	StrictBytecode *StrictBytecodeSection `json:"strict_bytecode,omitempty"`
	Kernels        *KernelsSection        `json:"kernels,omitempty"`
	Licence        *LicenceSection        `json:"licensing,omitempty"`
	Gates          []Finding              `json:"gates"`
	Badges         []Finding              `json:"badges"`
}

// Finding is one PUBnnn observation.
type Finding struct {
	Code  string `json:"code"`
	Level string `json:"level"` // "gate" | "warn" | "info"
	Msg   string `json:"msg"`

	advisory bool // stays a badge under --strict
}

type CompileSection struct {
	Source string `json:"source"`
	OK     bool   `json:"ok"`
	Files  int    `json:"files,omitempty"`
	Error  string `json:"error,omitempty"`
}

type ContractsSection struct {
	Source string `json:"source"`
	verification.Evidence
	ReasonCounts        map[verification.ReasonCode]int `json:"reason_counts"`
	ModuleIssues        []verification.ModuleIssue      `json:"module_issues,omitempty"`
	Verified            int                             `json:"verified"`
	Total               int                             `json:"total"`
	Counterexample      int                             `json:"counterexample"`
	Skipped             int                             `json:"skipped"`
	Errors              int                             `json:"errors"`
	UncontractedExports int                             `json:"uncontracted_exports"`
	ProofTier           string                          `json:"proof_tier,omitempty"`
	VacuousContracts    []VacuousContract               `json:"vacuous_contracts,omitempty"`
	WallSeconds         float64                         `json:"wall_seconds,omitempty"`
	Error               string                          `json:"error,omitempty"`
}

type TestsSection struct {
	Source     string `json:"source"`
	AttestedBy string `json:"attested_by,omitempty"`
	Files      int    `json:"files"`
	Passed     int    `json:"passed"`
	Failed     int    `json:"failed"`
	Skipped    int    `json:"skipped,omitempty"`
	Notes      string `json:"notes,omitempty"`
}

type SmokeSection struct {
	Source     string  `json:"source"`
	AttestedBy string  `json:"attested_by,omitempty"`
	Present    bool    `json:"present"`
	Passed     bool    `json:"passed"`
	Seconds    float64 `json:"seconds,omitempty"`
	// NotRun marks a smoke file that was discovered but deliberately not
	// executed (`pkg quality --no-run`): Passed=false then means "unknown",
	// not "failed", so it badges instead of raising PUB015 (#1305). Zero value
	// = it ran, so attested blocks from older clients keep their meaning.
	NotRun bool   `json:"not_run,omitempty"`
	Notes  string `json:"notes,omitempty"`
}

type InterfaceSection struct {
	Source     string `json:"source"`
	HashV1     string `json:"hash_v1,omitempty"`
	HashV2     string `json:"hash_v2,omitempty"`
	Signatures int    `json:"signatures"`
	Error      string `json:"error,omitempty"`
}

type EffectsSection struct {
	Source          string   `json:"source"`
	Max             []string `json:"max"`
	CeilingDeclared bool     `json:"ceiling_declared"`
	RankMax         string   `json:"rank_max,omitempty"`
}

// ReleaseSection is filled by M4 ([release] + CHANGELOG); present from M3 so
// the schema is stable.
type ReleaseSection struct {
	Source           string `json:"source"`
	Kind             string `json:"kind,omitempty"`
	ChangelogSection bool   `json:"changelog_section"`
	Notes            string `json:"notes,omitempty"`
	// MeasuredClass / MeasuredAgainst: see QualityInputs.MeasuredChangeClass.
	MeasuredClass   string `json:"measured_class,omitempty"`
	MeasuredAgainst string `json:"measured_against,omitempty"`
}

type DocsSection struct {
	AgentMD                bool     `json:"agent_md"`
	AISummary              bool     `json:"ai_summary"`
	AgentDocExportsCovered int      `json:"agent_doc_exports_covered,omitempty"`
	ExportOverlap          []string `json:"export_overlap,omitempty"`
	ExportOverlapError     string   `json:"export_overlap_error,omitempty"`
	InspiredBy             []string `json:"inspired_by,omitempty"`
}

type StrictBytecodeSection struct {
	Source string   `json:"source"`
	OK     bool     `json:"ok"`
	Issues []string `json:"issues,omitempty"`
	Error  string   `json:"error,omitempty"`
}

type KernelsSection struct {
	Source   string   `json:"source"`
	Eligible int      `json:"eligible"`
	Total    int      `json:"total"`
	Reasons  []string `json:"reasons,omitempty"`
}

type StyleSection struct {
	ExportedFuncs int     `json:"exported_funcs"`
	PureExports   int     `json:"pure_exports"`
	PureRatio     float64 `json:"pure_ratio"`
}

// StdlibFloorSection records the result of validating stdlib imports against
// the package's declared [package] ailang floor (M-PKG-VERSION-FLOOR-CONTRACT).
type StdlibFloorSection struct {
	Source         string                    `json:"source"`
	DeclaredFloor  string                    `json:"declared_floor,omitempty"`
	SuggestedFloor string                    `json:"suggested_floor,omitempty"`
	Violations     []stdlibhistory.Violation `json:"violations,omitempty"`
	Error          string                    `json:"error,omitempty"`
}

// EffectPrivilegeRank orders effects by the authority they confer (design D4,
// ratified 2026-09-17): a widening TOWARD a higher-ranked effect is an
// escalation. Declassify is a taint sink, not a capability, and is always
// Tier 3; it is ranked above everything so RankMax surfaces it.
var EffectPrivilegeRank = []string{"Declassify", "Process", "Net", "FS", "Env", "AI", "SharedMem", "Stream", "IO", "Clock", "Rand"}

// RankOf returns the privilege rank (0 = highest) or -1 for unknown effects.
func RankOf(effect string) int {
	for i, e := range EffectPrivilegeRank {
		if e == effect {
			return i
		}
	}
	return -1
}

// HighestRanked returns the most privileged effect in the set ("" if none).
func HighestRanked(effects []string) string {
	best, bestRank := "", len(EffectPrivilegeRank)+1
	for _, e := range effects {
		r := RankOf(e)
		if r < 0 {
			r = len(EffectPrivilegeRank) // unknown effects sort last
		}
		if r < bestRank {
			best, bestRank = e, r
		}
	}
	return best
}

// StabilityGates reports whether badges become gates at this stability
// (design D3: stable and frozen are held to the full table).
func StabilityGates(level string) bool {
	return level == "stable" || level == "frozen"
}

// BuildQualityReport assembles the report from measurements. strict promotes
// every warn-level badge except advice to a gate (the publisher-local `--strict`).
func BuildQualityReport(m *PackageManifest, mode QualityMode, in QualityInputs, strict bool) *QualityReport {
	r := &QualityReport{
		Schema:    QualitySchema,
		Package:   m.Package.Name,
		Version:   m.Package.Version,
		Stability: m.Stability.Level,
		Mode:      map[QualityMode]string{ModePublisher: "publisher", ModeServer: "server"}[mode],
		Gates:     []Finding{},
		Badges:    []Finding{},
	}
	hard := StabilityGates(m.Stability.Level) || strict

	// compile (server)
	r.Compile = CompileSection{Source: SourceServer, OK: in.CompileOK, Files: in.CompileFiles, Error: in.CompileError}
	if !in.CompileOK {
		r.gate("PUB000", "compile failed: "+firstLine(in.CompileError))
	}
	// A leftover `ailang test` body copy (#1502) is a full copy of a test
	// module. Tarball, hash and staging already skip it; refusing it here
	// keeps it out of `git add -A` too, because the author has to delete it.
	if len(in.NamedTestBodyFiles) > 0 {
		r.gate("PUB024", fmt.Sprintf("%d stale named-test body file(s) left by an interrupted `ailang test` of an older binary: %s — delete them (they are not package source) and add `%s` to .gitignore",
			len(in.NamedTestBodyFiles), strings.Join(in.NamedTestBodyFiles, ", "), NamedTestBodyGitignore))
	}

	// stdlib floor (server, #2685): every stdlib import must exist across the
	// entire release range admitted by [package] ailang. When AILANG_DEV_STDLIB=1
	// is set, unreleased symbols present in the installed binary's embedded std/
	// are reported as a non-blocking info badge instead of blocking PUB027.
	floorViolations := in.StdlibFloorViolations
	var devOverlayViolations []stdlibhistory.Violation
	if in.StdlibFloorErr == "" && len(floorViolations) > 0 && DevStdlibOverlayEnabled() {
		floorViolations, devOverlayViolations = FilterDevStdlibViolations(floorViolations)
	}
	if m.Package.AILANG != "" || len(floorViolations) > 0 || in.StdlibFloorErr != "" {
		r.StdlibFloor = &StdlibFloorSection{
			Source:         SourceServer,
			DeclaredFloor:  m.Package.AILANG,
			SuggestedFloor: stdlibhistory.MaxSuggestedFloor(floorViolations),
			Violations:     floorViolations,
			Error:          in.StdlibFloorErr,
		}
	}
	if len(devOverlayViolations) > 0 {
		var syms []string
		for _, v := range devOverlayViolations {
			syms = append(syms, v.Module+"."+v.Name)
		}
		sort.Strings(syms)
		r.badge("PUB027", "info", fmt.Sprintf("allowed %d unreleased stdlib symbol(s) from embedded std/ via %s=1: %s",
			len(devOverlayViolations), DevStdlibOverlayEnv, strings.Join(syms, ", ")))
	}
	if in.StdlibFloorErr != "" {
		r.gate("PUB027", "stdlib floor audit failed: "+firstLine(in.StdlibFloorErr))
	} else if len(floorViolations) > 0 {
		var lines []string
		for _, v := range floorViolations {
			lines = append(lines, stdlibhistory.FormatViolation(v))
		}
		r.gate("PUB027", fmt.Sprintf("stdlib import below declared floor (%d violation(s)):\n    %s",
			len(floorViolations), strings.Join(lines, "\n    ")))
	}

	// root [overrides] check (#2687): local/git overrides are never reproducible
	// for downstream consumers (hard gate PUB028); version-only overrides are
	// ignored by consumers (advisory warn PUB028).
	if len(m.Overrides) > 0 {
		var localKeys, regKeys []string
		for k, ov := range m.Overrides {
			if ov.IsLocal() {
				localKeys = append(localKeys, k)
			} else {
				regKeys = append(regKeys, k)
			}
		}
		sort.Strings(localKeys)
		sort.Strings(regKeys)
		if len(localKeys) > 0 {
			r.gate("PUB028", fmt.Sprintf("package manifest declares local/git [overrides] (%s) — remove local overrides before publishing (not reproducible for consumers)", strings.Join(localKeys, ", ")))
		} else {
			r.badge("PUB028", "warn", fmt.Sprintf("package manifest declares [overrides] (%s) — dependency [overrides] are ignored by downstream consumers", strings.Join(regKeys, ", ")))
		}
	}

	// contracts (server)
	r.Contracts = ContractsSection{Source: SourceServer, Error: in.VerifyErr}
	if in.Verify != nil {
		r.Contracts.Evidence = in.Verify.Evidence
		if in.Verify.ReasonCounts != nil {
			r.Contracts.ReasonCounts = make(map[verification.ReasonCode]int, len(in.Verify.ReasonCounts))
			for code, n := range in.Verify.ReasonCounts {
				r.Contracts.ReasonCounts[code] = n
			}
		}
		for _, m := range in.Verify.Modules {
			r.Contracts.ModuleIssues = append(r.Contracts.ModuleIssues, m.Issues...)
		}
		r.Contracts.Verified = in.Verify.Verified
		r.Contracts.Total = in.Verify.Total
		r.Contracts.Counterexample = in.Verify.Counterexample
		r.Contracts.Skipped = in.Verify.Skipped
		r.Contracts.Errors = in.Verify.Errors
		r.Contracts.UncontractedExports = in.Verify.Uncontracted
		r.Contracts.ProofTier = ContractProofTier(in.Verify.Verified, in.Verify.Total)
		r.Contracts.WallSeconds = in.Verify.WallSeconds
		if in.Verify.Counterexample > 0 {
			r.gate("PUB006", fmt.Sprintf("%d contract(s) refuted by Z3", in.Verify.Counterexample))
		}
		if in.Verify.Skipped > 0 {
			// Skips include missing postconditions and encoding limitations;
			// neither is a proof or evidence that a runtime assertion ran.
			r.badge("PUB016", "info", fmt.Sprintf("%d contract(s) skipped by the verifier — not proved; `ailang verify --package .` lists the reason per function", in.Verify.Skipped))
		}
		if in.Verify.Uncontracted > 0 {
			r.finding("PUB011", hard && m.Stability.Level == "frozen", "warn",
				fmt.Sprintf("%d exported function(s) carry no contract", in.Verify.Uncontracted))
		}
		// PUB031: pure packages ([effects] max = []) should not leave
		// missing_postcondition or verifier_error outcomes unresolved.
		// Legitimate unsupported_encoding (Array/Map) skips remain PUB016 info.
		if m.Effects.Max != nil && len(m.Effects.Max) == 0 {
			missingPost := in.Verify.ReasonCounts[verification.MissingPostcondition]
			verifierErr := in.Verify.ReasonCounts[verification.VerifierError]
			if missingPost > 0 || verifierErr > 0 {
				var parts []string
				if missingPost > 0 {
					parts = append(parts, fmt.Sprintf("missing_postcondition=%d", missingPost))
				}
				if verifierErr > 0 {
					parts = append(parts, fmt.Sprintf("verifier_error=%d", verifierErr))
				}
				r.badge("PUB031", "warn", fmt.Sprintf("pure package has %s — add meaningful ensures clauses or fix verifier errors (`ailang verify --package .`); encoding skips stay PUB016 info", strings.Join(parts, ", ")))
			}
		}
	} else if in.CompileOK {
		r.badge("PUB011", "warn", "contract verification did not run: "+firstLine(in.VerifyErr))
	}
	if len(in.VacuousContracts) > 0 {
		r.Contracts.VacuousContracts = append([]VacuousContract{}, in.VacuousContracts...)
		locs := make([]string, 0, len(in.VacuousContracts))
		for _, v := range in.VacuousContracts {
			locs = append(locs, v.String())
		}
		r.badge("PUB029", "warn", fmt.Sprintf("%d vacuous ensures contract(s) on exported function(s): %s", len(in.VacuousContracts), strings.Join(locs, "; ")))
	}

	// strict-bytecode (server, PUB030)
	if in.StrictBytecode != nil && in.StrictBytecode.Checked {
		sb := in.StrictBytecode
		r.StrictBytecode = &StrictBytecodeSection{
			Source: SourceServer,
			OK:     sb.OK && sb.Error == "" && len(sb.Issues) == 0,
			Issues: append([]string{}, sb.Issues...),
			Error:  sb.Error,
		}
		if sb.Error != "" {
			r.badge("PUB030", "warn", "strict-bytecode check failed: "+firstLine(sb.Error))
		} else if !sb.OK || len(sb.Issues) > 0 {
			msg := "strict-bytecode check failed"
			if len(sb.Issues) > 0 {
				msg = fmt.Sprintf("%d module/function(s) failed --strict-bytecode: %s", len(sb.Issues), strings.Join(sb.Issues, "; "))
			}
			r.badge("PUB030", "warn", msg)
		}
	}

	// kernels (server, PUB032 — optional, zero overhead when skipped)
	if in.KernelEligibility != nil && in.KernelEligibility.Total > 0 {
		k := in.KernelEligibility
		r.Kernels = &KernelsSection{
			Source:   SourceServer,
			Eligible: k.Eligible,
			Total:    k.Total,
			Reasons:  append([]string{}, k.Reasons...),
		}
		r.badge("PUB032", "info", fmt.Sprintf("WASM numeric kernels: %d/%d function(s) eligible", k.Eligible, k.Total))
	}

	// interface (server)
	r.Interface = InterfaceSection{Source: SourceServer, HashV1: in.InterfaceHashV1, HashV2: in.InterfaceHashV2, Signatures: len(in.Signatures), Error: in.InterfaceV2Err}
	if in.InterfaceV2Err != "" && in.CompileOK {
		// Shadow mode (design D6): a badge until the D6 streak flips it.
		r.badge("PUB005", "warn", "interface identity (v2) could not be built: "+firstLine(in.InterfaceV2Err))
	}

	// effects (server) — measured footprint and scopes are Sprint 3.
	r.Effects = EffectsSection{Source: SourceServer, Max: append([]string{}, m.Effects.Max...), CeilingDeclared: m.Effects.Max != nil, RankMax: HighestRanked(m.Effects.Max)}
	sort.Strings(r.Effects.Max)
	if m.Effects.Max == nil {
		r.finding("PUB010", hard, "warn", "no [effects] ceiling declared — an absent ceiling is UNLIMITED; declare max = [] for a pure package")
	}

	// release (server) — design D2. Grace: badges below ReleaseGateHardFrom.
	r.Release = ReleaseSection{Source: SourceServer, Kind: m.Release.Kind, ChangelogSection: in.HasChangelogSection, Notes: in.ChangelogNotes,
		MeasuredClass: in.MeasuredChangeClass, MeasuredAgainst: in.MeasuredAgainst}
	if !in.HasChangelogSection {
		r.finding("PUB001", in.ReleaseGatesHard, "warn",
			fmt.Sprintf("%s has no non-empty `## %s` section — describe what this version changes", ChangelogFile, m.Package.Version))
	}
	if m.Release.Kind == "" {
		r.finding("PUB002", in.ReleaseGatesHard, "warn",
			"[release] kind is not declared — one of "+strings.Join(ReleaseKinds, "|"))
	}
	releaseKindVsMeasured(r, m.Release.Kind, in)

	// docs
	_, hasSummary := m.Metadata["ai_summary"]
	covered := agentDocExportsCovered(in.AgentDocContent, m.Exports.Modules)
	inspiredBy := MetadataStringSlice(m.Metadata, "inspired_by")
	r.Docs = DocsSection{AgentMD: in.HasAgentDoc, AISummary: hasSummary, AgentDocExportsCovered: covered, ExportOverlap: append([]string{}, in.Overlap...), ExportOverlapError: in.OverlapErr, InspiredBy: inspiredBy}
	sort.Strings(r.Docs.ExportOverlap)
	if len(r.Docs.ExportOverlap) > 5 {
		r.Docs.ExportOverlap = r.Docs.ExportOverlap[:5]
	}
	if !hasSummary {
		r.badge("PUB018", "warn", "[metadata] ai_summary is missing — registry search results have no package summary")
	}
	licenseURL, _ := m.Metadata["license_url"].(string)
	if strings.TrimSpace(licenseURL) == "" {
		r.badge("PUB008", "info", "[metadata] license_url is missing — registry consumers cannot inspect the package license")
	}
	licenceFindings(r, m, mode, in.Licence, in.AttributionGatesHard)
	if !in.HasAgentDoc {
		r.badge("PUB020", "info", "no AGENT.md — agents get no usage guidance for this package")
	} else if len(m.Exports.Modules) > 0 && covered == 0 {
		r.badge("PUB022", "warn", "AGENT.md mentions none of the package's exported modules — update the guide to match the public API")
	}
	if in.OverlapErr != "" {
		r.badge("PUB023", "info", "registry export-overlap check did not run: "+firstLine(in.OverlapErr))
	} else if len(r.Docs.ExportOverlap) > 0 {
		r.badge("PUB023", "info", "exports overlap existing package(s): "+strings.Join(r.Docs.ExportOverlap, ", "))
	}
	if m.Stability.MovedTo != "" && in.MovedToTargetMissing {
		r.finding("DEP002", strict, "warn", fmt.Sprintf("[stability] moved_to target %q is not in the registry index yet — publish %s before deprecating %s", m.Stability.MovedTo, m.Stability.MovedTo, m.Package.Name))
	}
	// M6: the package's inbox agent is DERIVED from metadata.repository; without
	// a GitHub tree URL no agent is derived and messages to pkg:<name> are
	// accepted but never worked.
	repoURL, _ := m.Metadata["repository"].(string)
	if _, ok := ParseRepositoryURL(repoURL); !ok {
		r.badge("PUB021", "warn", "[metadata] repository is not a GitHub tree URL — no agent will serve the pkg:"+m.Package.Name+" inbox until it is set (https://github.com/<owner>/<repo>/tree/<branch>[/<subdir>])")
	}

	// style — from the signature set: `mod:func:name:type:<effects>`; an
	// empty trailing field is a pure function.
	r.Style = styleFromSignatures(in.Signatures)

	// attested — executed by the publisher, never by the server.
	if in.Attested != nil {
		if in.Attested.Tests != nil {
			t := *in.Attested.Tests
			t.Source, t.AttestedBy = SourceAttested, in.Attested.AttestedBy
			r.Tests = &t
			if t.Failed > 0 {
				r.finding("PUB012", mode == ModePublisher, "warn", fmt.Sprintf("%d test(s) failed", t.Failed))
			}
		}
		if in.Attested.Smoke != nil {
			s := *in.Attested.Smoke
			s.Source, s.AttestedBy = SourceAttested, in.Attested.AttestedBy
			r.Smoke = &s
			switch {
			case s.Present && s.NotRun:
				r.badge("PUB015", "info", SmokeFile+" present but "+orNotRun(s.Notes))
			case s.Present && !s.Passed:
				message := "_smoke.ail failed"
				if first := strings.SplitN(strings.TrimSpace(s.Notes), "\n", 2)[0]; first != "" {
					message += ": " + first
				}
				r.finding("PUB015", mode == ModePublisher, "warn", message)
			}
		}
	}
	switch {
	case r.Tests == nil || r.Tests.Files+r.Tests.Passed+r.Tests.Failed == 0:
		// Publisher-local gate at stable/frozen; always a badge on the server.
		r.finding("PUB012", hard && mode == ModePublisher, "info", "no tests discovered (*_test.ail or inline test blocks)")
	case r.Tests.Passed+r.Tests.Failed == 0:
		r.badge("PUB012", "info", fmt.Sprintf("%d test file(s) present but not run (%s)", r.Tests.Files, orNotRun(r.Tests.Notes)))
	}
	if r.Smoke == nil || !r.Smoke.Present {
		// M-EXT-PORTABILITY-GATE (v0.19.0): extension packages MUST ship a
		// smoke test; publisher-local gate, badge elsewhere.
		if HasExtensionBlock(m) {
			r.finding("PUB014", mode == ModePublisher, "warn", "package declares [extension] but has no "+SmokeFile+" (required for extension packages)")
		} else {
			r.badge("PUB014", "info", "no "+SmokeFile+" — publish runs no boot check in a clean workdir")
		}
	}
	if strict {
		// --strict: every warn-level badge blocks, except advice; info stays informational.
		kept := r.Badges[:0]
		for _, b := range r.Badges {
			if b.Level == "warn" && !b.advisory {
				r.gate(b.Code, b.Msg)
				continue
			}
			kept = append(kept, b)
		}
		r.Badges = kept
	}
	return r
}

func agentDocExportsCovered(content string, exports []string) int {
	content = strings.ToLower(content)
	covered := 0
	for _, module := range exports {
		if strings.Contains(content, strings.ToLower(module)) {
			covered++
		}
	}
	return covered
}

// HasGates reports whether anything blocks.
func (r *QualityReport) HasGates() bool { return len(r.Gates) > 0 }

func (r *QualityReport) gate(code, msg string) {
	r.Gates = append(r.Gates, Finding{Code: code, Level: "gate", Msg: msg})
}
func (r *QualityReport) badge(code, level, msg string) {
	r.Badges = append(r.Badges, Finding{Code: code, Level: level, Msg: msg})
}

// advice is a warning that no setting turns into a gate: it asks a person to look.
func (r *QualityReport) advice(code, msg string) {
	r.Badges = append(r.Badges, Finding{Code: code, Level: "warn", Msg: msg, advisory: true})
}

// finding routes to gates when hard, else to badges at the given level.
func (r *QualityReport) finding(code string, hard bool, level, msg string) {
	if hard {
		r.gate(code, msg)
		return
	}
	r.badge(code, level, msg)
}

func styleFromSignatures(sigs []string) StyleSection {
	var s StyleSection
	for _, sig := range sigs {
		parts := strings.Split(sig, ":")
		if len(parts) < 5 || parts[1] != "func" {
			continue
		}
		s.ExportedFuncs++
		if parts[len(parts)-1] == "" {
			s.PureExports++
		}
	}
	if s.ExportedFuncs > 0 {
		s.PureRatio = float64(s.PureExports) / float64(s.ExportedFuncs)
	}
	return s
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func orNotRun(s string) string {
	if s == "" {
		return "not run"
	}
	return s
}

// ContractProofTier summarizes Z3 verification coverage for ContractsSection.
func ContractProofTier(verified, total int) string {
	switch {
	case total > 0 && verified == total:
		return "proved"
	case verified > 0:
		return "partial"
	default:
		return "runtime-only"
	}
}

// MetadataStringSlice reads a non-empty list of trimmed strings from a manifest
// [metadata] map (e.g. "inspired_by"). Handles []interface{} (TOML decode) and
// []string (Go callers).
func MetadataStringSlice(meta map[string]interface{}, key string) []string {
	if meta == nil {
		return nil
	}
	raw, ok := meta[key]
	if !ok {
		return nil
	}
	var out []string
	switch v := raw.(type) {
	case []string:
		for _, s := range v {
			if t := strings.TrimSpace(s); t != "" {
				out = append(out, t)
			}
		}
	case []interface{}:
		for _, item := range v {
			if s, ok := item.(string); ok {
				if t := strings.TrimSpace(s); t != "" {
					out = append(out, t)
				}
			}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
