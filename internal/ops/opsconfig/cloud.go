package opsconfig

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Environment variables this package owns. Nothing else reads them.
const (
	EnvCloudProject       = "AILANG_CLOUD_PROJECT"
	EnvGoogleCloudProject = "GOOGLE_CLOUD_PROJECT"
	EnvCloudRegion        = "AILANG_CLOUD_REGION"
	EnvGoogleCloudRegion  = "GOOGLE_CLOUD_REGION"
	EnvNoMetadata         = "AILANG_NO_METADATA"
	EnvConfigFile         = "AILANG_CONFIG"
)

// ErrNoCloudProject is returned by CloudProject when every source is empty.
// Callers that want to keep running on a legacy default must say so through
// DeprecatedDefault; nothing in this package guesses.
var ErrNoCloudProject = errors.New("no cloud project: set " + EnvCloudProject +
	" (or " + EnvGoogleCloudProject + ", or pubsub.project_id in ~/.ailang/config.yaml)")

// Source names where a resolved value came from, so a command that acts on a
// plane can print it: a silently-discovered project is the same failure class
// as a silently-guessed store.
type Source string

// The sources CloudProject can report.
const (
	SourceAilangEnv  Source = EnvCloudProject
	SourceGoogleEnv  Source = EnvGoogleCloudProject
	SourceConfigFile Source = "config.yaml pubsub.project_id"
	SourceMetadata   Source = "gce-metadata"
)

// CloudProject resolves the GCP project this process acts on. See the package
// comment for the precedence. It never returns a default.
func CloudProject(ctx context.Context) (string, error) {
	p, _, err := CloudProjectSource(ctx)
	return p, err
}

// CloudProjectSource is CloudProject plus the Source the value came from.
func CloudProjectSource(ctx context.Context) (string, Source, error) {
	if v := strings.TrimSpace(os.Getenv(EnvCloudProject)); v != "" {
		return v, SourceAilangEnv, nil
	}
	if v := strings.TrimSpace(os.Getenv(EnvGoogleCloudProject)); v != "" {
		return v, SourceGoogleEnv, nil
	}
	if v := projectFromConfigFile(); v != "" {
		return v, SourceConfigFile, nil
	}
	if v := projectFromMetadata(ctx); v != "" {
		return v, SourceMetadata, nil
	}
	return "", "", ErrNoCloudProject
}

// PrepareCloudProjectResolver freezes configured project sources without
// consulting metadata. The returned resolver performs default discovery only
// when no configured override was present; later env/config writes cannot
// replace that startup choice.
func PrepareCloudProjectResolver() func(context.Context) (string, error) {
	project := strings.TrimSpace(get(EnvCloudProject))
	if project == "" {
		project = strings.TrimSpace(get(EnvGoogleCloudProject))
	}
	if project == "" {
		project = projectFromConfigFile()
	}
	noMetadata := get(EnvNoMetadata) != ""
	return func(ctx context.Context) (string, error) {
		if project != "" {
			return project, nil
		}
		if !noMetadata {
			if p := projectFromMetadataAllowed(ctx); p != "" {
				return p, nil
			}
		}
		return "", ErrNoCloudProject
	}
}

// Region resolves the cloud region: AILANG_CLOUD_REGION, then
// GOOGLE_CLOUD_REGION, then the deprecated fleet default (D3).
func Region() (string, error) {
	if v := strings.TrimSpace(os.Getenv(EnvCloudRegion)); v != "" {
		return v, nil
	}
	if v := strings.TrimSpace(os.Getenv(EnvGoogleCloudRegion)); v != "" {
		return v, nil
	}
	return DeprecatedDefault(EnvCloudRegion, "europe-west1")
}

// FilePath is the user config file: AILANG_CONFIG when set, else
// ~/.ailang/config.yaml. It returns "" when the home directory is unresolvable
// and no override is set — a config file is optional, so that is not an error
// here; callers that need the file decide.
func FilePath() string {
	if p := os.Getenv(EnvConfigFile); p != "" {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".ailang", "config.yaml")
}

// projectFromConfigFile reads pubsub.project_id through the one loader. A
// missing or unreadable file, or one without the key, is simply "not set".
func projectFromConfigFile() string {
	f, err := Load()
	if err != nil {
		return ""
	}
	var ps struct {
		ProjectID string `yaml:"project_id"`
	}
	if _, err := f.Section("pubsub", &ps); err != nil {
		return ""
	}
	return strings.TrimSpace(ps.ProjectID)
}

// metadataBaseURL is the GCE metadata server; tests point it at an httptest
// server. The project-id path is appended.
var metadataBaseURL = "http://metadata.google.internal"

// metadataTimeout bounds the lookup. Off GCE the host does not resolve, which
// fails fast; on a network that black-holes it, this is the ceiling.
const metadataTimeout = 500 * time.Millisecond

var metadata struct {
	mu      sync.Mutex
	done    bool
	project string
}

// projectFromMetadata asks the metadata server once per process and caches
// the answer, empty or not.
func projectFromMetadata(ctx context.Context) string {
	if os.Getenv(EnvNoMetadata) != "" {
		return ""
	}
	return projectFromMetadataAllowed(ctx)
}

func projectFromMetadataAllowed(ctx context.Context) string {
	metadata.mu.Lock()
	defer metadata.mu.Unlock()
	if metadata.done {
		return metadata.project
	}
	metadata.done = true
	metadata.project = fetchMetadataProject(ctx)
	return metadata.project
}

func fetchMetadataProject(ctx context.Context) string {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, metadataTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		metadataBaseURL+"/computeMetadata/v1/project/project-id", nil)
	if err != nil {
		return ""
	}
	req.Header.Set("Metadata-Flavor", "Google")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(body))
}

// resetMetadataForTest clears the per-process metadata cache.
func resetMetadataForTest() {
	metadata.mu.Lock()
	defer metadata.mu.Unlock()
	metadata.done = false
	metadata.project = ""
}

// EnvTraceProject is the ONE switch that enables Cloud Trace export, and the
// project it targets.
const EnvTraceProject = "OTLP_GOOGLE_CLOUD_PROJECT"

// TraceProjectOverride returns OTLP_GOOGLE_CLOUD_PROJECT alone, "" when
// unset — for a caller that falls through to CloudProject itself and must
// not let GOOGLE_CLOUD_PROJECT jump ahead of AILANG_CLOUD_PROJECT.
func TraceProjectOverride() string { return get(EnvTraceProject) }

// TraceProjectFromEnv returns the project Cloud Trace export should target, or
// "" when export is not enabled. Enabling export is an explicit act, so only
// the telemetry-specific OTLP_GOOGLE_CLOUD_PROJECT counts:
//
//   - not GOOGLE_CLOUD_PROJECT: it is the general cloud identity (Gemini,
//     Vertex, Pub/Sub, Firestore), and a process that set it for that work
//     got trace export too, with no way to keep one without the other. A
//     launchd eparse sync whose identity lacked cloudtrace.traces.patch logged
//     ~37,000 PermissionDenied lines that way (ailang-core report, 2026-11-30);
//   - not CloudProject's yaml/metadata fallbacks, which would switch export on
//     for every process on a GCE box or every machine with a config file.
//
// OTEL_SDK_DISABLED=true or OTEL_TRACES_EXPORTER=none wins over the project.
func TraceProjectFromEnv() string {
	if TraceExportDisabled() {
		return ""
	}
	return get(EnvTraceProject)
}

// cloudVars documents the cloud-identity variables. See the package comment
// for CloudProject's precedence.
var cloudVars = []Var{
	{EnvCloudProject, "", AreaCloud, "GCP project this process acts on; first of AILANG_CLOUD_PROJECT, GOOGLE_CLOUD_PROJECT, pubsub.project_id in the config file, then the GCE metadata server. No default: unresolved is an error."},
	{EnvGoogleCloudProject, "", AreaCloud, "Project set by Cloud Run, GKE and App Engine; second source for CloudProject. It does NOT enable Cloud Trace export (set OTLP_GOOGLE_CLOUD_PROJECT for that)."},
	{EnvCloudRegion, "europe-west1", AreaCloud, "Cloud region; falls through GOOGLE_CLOUD_REGION to a deprecated default that warns once and is refused under AILANG_STRICT_CONFIG=1."},
	{EnvGoogleCloudRegion, "", AreaCloud, "Region alias read after AILANG_CLOUD_REGION."},
	{EnvNoMetadata, "", AreaCloud, "Set to anything to skip the GCE metadata server when resolving the project (a laptop pays the 500ms timeout once per process otherwise)."},
	{EnvConfigFile, "~/.ailang/config.yaml", AreaCloud, "Path of the user config file that Load parses; every section reader goes through it."},
	{EnvTraceProject, "", AreaCloud, "Project Cloud Trace export targets, and the only variable that turns that export on (GOOGLE_CLOUD_PROJECT, the config file and the metadata server deliberately do not). OTEL_SDK_DISABLED=true or OTEL_TRACES_EXPORTER=none overrides it."},
	{EnvStrict, "0", AreaCloud, "1 or true makes every deprecated production default a hard error instead of a one-time warning — the v1.0.0 behaviour, rehearsable today."},
}
