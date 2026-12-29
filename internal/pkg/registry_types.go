package pkg

// RegistryIndex is the top-level index.json from the registry.
type RegistryIndex struct {
	Schema    string       `json:"schema"`
	UpdatedAt string       `json:"updated_at"`
	Packages  []IndexEntry `json:"packages"`
}

// IndexEntry is a package listing in the registry index.
type IndexEntry struct {
	Name              string   `json:"name"`
	Latest            string   `json:"latest"`
	Versions          []string `json:"versions"`
	AISummary         string   `json:"ai_summary"`
	Tags              []string `json:"tags"`
	Effects           []string `json:"effects"`
	Stability         string   `json:"stability"`
	MovedTo           string   `json:"moved_to,omitempty"`
	DeprecationNote   string   `json:"deprecation_note,omitempty"`
	Exports           []string `json:"exports"`
	ContractsVerified int      `json:"contracts_verified"`
	ContractsTotal    int      `json:"contracts_total,omitempty"` // M-PKG-QUALITY-LADDER
	ReleaseKind       string   `json:"release_kind,omitempty"`    // M-PKG-QUALITY-LADDER M4: latest version's [release] kind
	HasAgentDoc       bool     `json:"has_agent_doc"`
	Dependencies      []string `json:"dependencies,omitempty"`   // Package names this depends on (M-PKG-AUTONOMOUS-UPDATES)
	LastUpdated       string   `json:"last_updated,omitempty"`   // When latest version was published
	UpdatedBy         string   `json:"updated_by,omitempty"`     // "human", "agent", or agent ID
	LatestSummary     string   `json:"latest_summary,omitempty"` // From history.json summary
	Repository        string   `json:"repository,omitempty"`     // Source code URL (M-PKG-METADATA-URLS)
	Homepage          string   `json:"homepage,omitempty"`       // Documentation/project homepage
	LicenseURL        string   `json:"license_url,omitempty"`    // Full license text URL
	// Latest version, as declared by its author (M-REGISTRY-LICENCE-PROVENANCE).
	// Absent attribution means "not declared".
	License     string              `json:"license,omitempty"`
	Attribution *AttributionSummary `json:"attribution,omitempty"`
	// Withdrawn holds the hidden and removed versions. They are not in Versions
	// and never Latest, so clients that do not know the field are not offered
	// them. Latest is "" when nothing else is left.
	Withdrawn map[string]StatusChange `json:"withdrawn,omitempty"`
}

// PackageMetadata is the per-version metadata.json from the registry.
type PackageMetadata struct {
	Schema      string           `json:"schema"`
	Name        string           `json:"name"`
	Version     string           `json:"version"`
	PublishedAt string           `json:"published_at"`
	PublishedBy string           `json:"published_by"`
	ContentHash string           `json:"content_hash"`
	InterfHash  string           `json:"interface_hash"`
	TarballHash string           `json:"tarball_hash"`
	TarballSize int64            `json:"tarball_size_bytes"`
	Validation  ValidationResult `json:"validation"`
	Manifest    MetadataManifest `json:"manifest"`
	Provenance  *ProvenanceInfo  `json:"provenance,omitempty"` // M-PKG-AUTONOMOUS-UPDATES

	// M-PKG-QUALITY-LADDER (schema v2). All omitempty so v1 readers and v1
	// records interoperate: a v1 record simply has no signature identity.
	InterfaceHashV2     string   `json:"interface_hash_v2,omitempty"`
	InterfaceSignatures []string `json:"interface_signatures,omitempty"`
	// InterfaceV2Error records WHY the signature identity could not be built
	// (shadow mode, D6): a refusal reason today, a PUB005 gate later.
	InterfaceV2Error string `json:"interface_v2_error,omitempty"`
	// Quality is the server-assembled quality report (M3): server-sourced
	// sections recomputed here, attested sections as the publisher sent them.
	Quality *QualityReport `json:"quality,omitempty"`
	// LicenseFiles are the licence and notice files in the tarball, with hashes.
	LicenseFiles []LicenceFile `json:"license_files,omitempty"`
}

// PackageMetadataSchemaV1 is the pre-ladder metadata schema tag; V2 adds the
// signature identity fields. Readers accept both.
const (
	PackageMetadataSchemaV1 = "ailang.package-metadata/v1"
	PackageMetadataSchemaV2 = "ailang.package-metadata/v2"
)

// ValidationResult records what the validator checked.
type ValidationResult struct {
	Compiles          bool   `json:"compiles"`
	EffectsValid      bool   `json:"effects_valid"`
	ContractsVerified int    `json:"contracts_verified"`
	ContractsTotal    int    `json:"contracts_total"`
	ContractsSkipped  int    `json:"contracts_skipped"`
	AILANGVersion     string `json:"ailang_version"`
	// ContractsError is set when the package-level verify run itself failed
	// (binary missing, decode drift, timeout) — the counts above are then 0
	// because nothing ran, not because nothing is contracted. Never silent.
	ContractsError string `json:"contracts_error,omitempty"`
	// ContractsCounterexample counts contracts Z3 REFUTED (v2).
	ContractsCounterexample int `json:"contracts_counterexample,omitempty"`
}

// FindDependents returns the names of all packages in the index that
// list the given package as a dependency.
func (idx *RegistryIndex) FindDependents(pkgName string) []string {
	var dependents []string
	for _, entry := range idx.Packages {
		if entry.Name == pkgName {
			continue
		}
		for _, dep := range entry.Dependencies {
			if dep == pkgName {
				dependents = append(dependents, entry.Name)
				break
			}
		}
	}
	return dependents
}

// FindEntry returns the index entry matching name, or nil if absent.
func (idx *RegistryIndex) FindEntry(name string) *IndexEntry {
	if idx == nil {
		return nil
	}
	for i := range idx.Packages {
		if idx.Packages[i].Name == name {
			return &idx.Packages[i]
		}
	}
	return nil
}

// MetadataManifest is the manifest section of metadata.json.
type MetadataManifest struct {
	Edition         string   `json:"edition"`
	AILANG          string   `json:"ailang,omitempty"` // Minimum AILANG version (e.g., ">=0.9.5")
	EffectsMax      []string `json:"effects_max"`
	Exports         []string `json:"exports"`
	Stability       string   `json:"stability"`
	MovedTo         string   `json:"moved_to,omitempty"`
	DeprecationNote string   `json:"deprecation_note,omitempty"`
	AISummary       string   `json:"ai_summary"`
	HasAgentDoc     bool     `json:"has_agent_doc"`
	Repository      string   `json:"repository,omitempty"`  // Source code URL (M-PKG-METADATA-URLS)
	Homepage        string   `json:"homepage,omitempty"`    // Documentation/project homepage
	LicenseURL      string   `json:"license_url,omitempty"` // Full license text URL
	// For writing the index entry again from this record alone. Null in records
	// older than the fields, which is why empty lists are written out.
	Tags         []string `json:"tags"`
	Dependencies []string `json:"dependencies"`
	// As declared by the author (M-REGISTRY-LICENCE-PROVENANCE).
	License     string       `json:"license,omitempty"`
	Attribution *Attribution `json:"attribution,omitempty"`
}

// ProvenanceInfo records who/what triggered a package version and the approval chain.
// Stored in PackageMetadata for audit trail. All fields optional for backward compat.
type ProvenanceInfo struct {
	TriggerMessageID string   `json:"trigger_message_id,omitempty"` // Message that started this update
	CorrelationIDs   []string `json:"correlation_ids,omitempty"`    // Full message chain
	AgentTraceID     string   `json:"agent_trace_id,omitempty"`     // OTEL trace ID
	ChainID          string   `json:"chain_id,omitempty"`           // Observatory chain ID
	ApprovedBy       string   `json:"approved_by,omitempty"`        // Human approver GitHub handle
	ApprovedAt       string   `json:"approved_at,omitempty"`        // ISO 8601 timestamp
	AutoApproved     bool     `json:"auto_approved"`                // true for class A
	ChangeClass      string   `json:"change_class,omitempty"`       // "A", "B", or "C"
	PreviousVersion  string   `json:"previous_version,omitempty"`   // Version before this update
}

// VersionHistory records the full message and action trail for a published version.
// Stored as history.json in the registry, surfaced on the website for package discovery.
type VersionHistory struct {
	Schema    string         `json:"schema"`     // "ailang.version-history/v1"
	Package   string         `json:"package"`    // "sunholo/auth"
	Version   string         `json:"version"`    // "0.2.0"
	Previous  string         `json:"previous"`   // "0.1.0"
	CreatedAt string         `json:"created_at"` // ISO 8601
	Messages  []HistoryEntry `json:"messages"`   // Ordered message trail
	Summary   string         `json:"summary"`    // AI-generated 1-line summary
}

// HistoryEntry is a single event in the version's message/action trail.
type HistoryEntry struct {
	Timestamp string `json:"timestamp"`
	Kind      string `json:"kind"`   // Message kind or action type
	From      string `json:"from"`   // Who sent/did it
	Title     string `json:"title"`  // Brief description
	Detail    string `json:"detail"` // Full content
	Status    string `json:"status"` // "received", "acknowledged", "completed", "failed"
}

// VersionHistorySchema is the canonical schema identifier for history.json.
const VersionHistorySchema = "ailang.version-history/v1"
