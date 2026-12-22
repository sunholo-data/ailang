// Package cloudrun implements the CloudDispatcher interface using
// the Cloud Run Jobs Admin API v2. It triggers job executions with
// per-execution environment variable overrides.
package cloudrun

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	run "cloud.google.com/go/run/apiv2"
	runpb "cloud.google.com/go/run/apiv2/runpb"
	"github.com/googleapis/gax-go/v2"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/modelreg"
	"github.com/sunholo-data/ailang/internal/ops/coordinator"
	"github.com/sunholo-data/ailang/internal/ops/messaging"
	"github.com/sunholo-data/ailang/internal/platform/gcptls"
)

// jobRunner abstracts the Cloud Run Jobs API client for testing.
type jobRunner interface {
	RunJob(ctx context.Context, req *runpb.RunJobRequest, opts ...gax.CallOption) (*run.RunJobOperation, error)
}

// Dispatcher implements coordinator.CloudDispatcher using Cloud Run Jobs API.
type Dispatcher struct {
	creditRelease   func(context.Context, coordinator.CloudCreditCapability) error
	creditAdmission func(context.Context, coordinator.DispatchParams) (coordinator.CloudCreditCapability, error)
	client          jobRunner
	directives      DirectiveWriter
	projectID       string
	region          string
	prefix          string
}

// DirectiveWriter persists a task's directive where the job reads it
// (fsstore.TaskDirectiveStore). The directive does not ride an env var: Cloud
// Run caps one value at 32,768 bytes, and a 43 KB Daneel request (2026-09-30)
// was refused on every dispatch. See internal/storage/firestore/task_directives.go.
type DirectiveWriter interface {
	PutDirective(ctx context.Context, taskID, directive string) error
}

// maxEnvValueBytes is Cloud Run's limit on one env override value. A value over
// it is refused by the API with InvalidArgument, identically on every retry.
const maxEnvValueBytes = 32768

// inlineDirectiveMax bounds the copy of the directive still sent as
// AILANG_DIRECTIVE, for a job image older than the Firestore read. Only while
// images roll: a job that sees AILANG_DIRECTIVE_SOURCE=firestore ignores it.
const inlineDirectiveMax = 16 * 1024

// Compile-time check that Dispatcher implements CloudDispatcher.
var _ coordinator.CloudDispatcher = (*Dispatcher)(nil)

// NewDispatcher creates a new Cloud Run Jobs dispatcher.
// It creates a gRPC client to the Cloud Run Admin API.
func NewDispatcher(ctx context.Context, projectID, region, prefix string, directives DirectiveWriter) (*Dispatcher, error) {
	if directives == nil {
		return nil, fmt.Errorf("cloud run dispatcher: a directive store is required (the job reads its directive from it)")
	}
	opts, err := gcptls.ClientOptions()
	if err != nil {
		return nil, fmt.Errorf("failed to create Cloud Run Jobs client: %w", err)
	}
	client, err := run.NewJobsClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to create Cloud Run Jobs client: %w", err)
	}

	return &Dispatcher{
		client:     client,
		directives: directives,
		projectID:  projectID,
		region:     region,
		prefix:     prefix,
	}, nil
}

// knownVariants is the set of valid executor_variant values.
// Each variant corresponds to a separate Cloud Run Job template in Terraform with the
// matching Docker image baked in. The Cloud Run Jobs API does not support per-execution
// image overrides, so variant selection happens via job name, not ContainerOverride.
// Job naming: {prefix}-agent-executor[-{variant}] (plus the -claude-credit jobs
// of the guarded credit lane; the *-apikey jobs were retired 2026-11-10).
var knownVariants = map[string]bool{
	"":         true, // defaults to "default"
	"default":  true,
	"go":       true,
	"codex":    true,
	"codex-go": true,
	"agy":      true, // M-AGY-CLOUD: Dockerfile.agent-agy + job ailang-agent-executor-agy
	"agy-go":   true, // FROM agent-agy, adds the Go toolchain
	"opencode": true,
	"pi":       true,
	"pi-go":    true, // Dockerfile.agent-pi-go + job ailang-agent-executor-pi-go both exist
	"motoko":   true, // M-MOTOKO-EXECUTOR-ADAPTER (v0.18.0): AILANG-native agent
	"eval":     true,
	"eval-go":  true,
}

// providersForVariant maps an executor variant to the executor binaries baked
// into that variant's image. Ground truth is docker/Dockerfile.agent-<variant>:
// the Cloud Run Jobs API cannot override an image per execution, so the variant
// IS the image, and the image decides which binary exists on $PATH.
//
// A nil value means "any provider" — only agent-eval installs every CLI.
var providersForVariant = map[string][]string{
	"":         {"claude"},   // Dockerfile.agent: @anthropic-ai/claude-code
	"default":  {"claude"},   //   ditto
	"go":       {"claude"},   // Dockerfile.agent-go: FROM agent
	"codex":    {"codex"},    // Dockerfile.agent-codex: @openai/codex
	"codex-go": {"codex"},    // FROM agent-codex
	"agy":      {"agy"},      // Dockerfile.agent-agy: pinned agy (tools/agy/install.sh)
	"agy-go":   {"agy"},      // FROM agent-agy
	"opencode": {"opencode"}, // Dockerfile.agent-opencode: opencode-ai
	"pi":       {"pi"},       // Dockerfile.agent-pi: @mariozechner/pi-coding-agent
	"pi-go":    {"pi"},       // FROM agent-pi
	"motoko":   {"motoko"},   // Dockerfile.agent-motoko
	// agent-eval: the four CLIs Dockerfile.agent-eval installs. Listed rather than
	// nil ("any provider") since 2026-11-24: nil accepted motoko and agy too, and
	// neither binary is in the image (M-AGY-CLOUD).
	"eval":    {"claude", "codex", "opencode", "pi"},
	"eval-go": {"claude", "codex", "opencode", "pi"}, // FROM agent-eval
}

// binarylessProviders reach a remote API and shell out to nothing, so they are
// runnable in any image and must never be refused on image grounds.
var binarylessProviders = map[string]bool{
	"managed_agents": true,
	"gemini_agents":  true, // Gemini Developer API; edits return as a patch over HTTP
}

// checkVariantProviderAgreement refuses a dispatch whose executor binary cannot
// exist in the image it would run in.
//
// ExecutorVariant selects the Cloud Run Job, and therefore the image. The
// separate AILANG_PROVIDER env var selects which executor runs INSIDE it
// (cmd/ailang/coordinator_cloud.go passes it to executor.GetExecutor). Nothing
// tied the two together, so a mismatch was discoverable only by the container,
// at the END of its setup. Measured 2026-08-28: task-a0628a5f dispatched to
// ailang-agent-executor-codex, logged "running opencode executor (unified path)"
// and died on
//
//	exec: "opencode": executable file not found in $PATH
//
// AFTER cloning 24,032 files and cutting its branch. Every such dispatch burns a
// full container start and repo clone to learn something knowable before launch.
// Refusing here turns a silent late failure into a loud early one.
func checkVariantProviderAgreement(variant, provider string) error {
	if provider == "" || binarylessProviders[provider] {
		return nil
	}
	allowed, known := providersForVariant[variant]
	if !known || allowed == nil {
		// Unknown variants are rejected by jobSuffixForVariant; nil means the
		// image carries every CLI.
		return nil
	}
	for _, p := range allowed {
		if p == provider {
			return nil
		}
	}
	return fmt.Errorf("executor_variant %q runs image agent-%s, which has %v on $PATH, but provider is %q: "+
		"the job would clone the repo and then fail with %q: executable file not found in $PATH. "+
		"Fix the agent's provider/executor_variant pair in config.cloud.yaml",
		variant, variantImageName(variant), allowed, provider, provider)
}

// variantImageName renders the image basename for a variant, for error text.
func variantImageName(variant string) string {
	if variant == "" || variant == "default" {
		return "agent"
	}
	return variant
}

// jobSuffixForVariant returns the Cloud Run Job name suffix for a variant.
// Examples:
//
//	""      → "agent-executor"
//	"go"    → "agent-executor-go"
//	"codex" → "agent-executor-codex"
func jobSuffixForVariant(variant string) (string, error) {
	if err := coordinator.RetiredVariantError(variant); err != nil {
		return "", err
	}
	if !knownVariants[variant] {
		return "", fmt.Errorf("unknown executor_variant %q — check config.cloud.yaml", variant)
	}
	suffix := "agent-executor"
	if variant != "" && variant != "default" {
		suffix += "-" + variant
	}
	return suffix, nil
}

// retiredAPIKeyAuthMode is the auth_mode that once selected a *-apikey job.
const retiredAPIKeyAuthMode = "apikey"

// errRetiredAPIKeyJobs names the retirement so the failed task says why.
var errRetiredAPIKeyJobs = errors.New(`auth_mode "apikey" without credit_account selected a *-apikey Cloud Run job; ` +
	`those jobs were retired 2026-11-10 (per-request API keys, M-CLOUD-DUAL-AUTH). ` +
	`Drop auth_mode from the agent, or add credit_account for the guarded Claude credit lane`)

// Dispatch triggers a Cloud Run Job execution with per-execution env var overrides.
// The job is identified by the pattern: projects/{project}/locations/{region}/jobs/{prefix}-agent-executor
// This matches the Terraform-defined job name in cloud_run_jobs.tf.
func (d *Dispatcher) Dispatch(ctx context.Context, params coordinator.DispatchParams) (returnErr error) {
	if err := (&coordinator.AgentConfig{AutoMerge: params.AutoMerge, AutoMergeCode: params.AutoMergeCode, AutoMergeRequiredChecks: params.AutoMergeRequiredChecks, AutoMergeApproverSecret: params.AutoMergeApproverSecret, AutoMergeApproverIdentity: params.AutoMergeApproverIdentity, ArtifactPatterns: params.ArtifactPatterns, SkipApproval: params.PushBranch != ""}).ValidateAutoMergeCode(); err != nil {
		return fmt.Errorf("%w: %v", coordinator.ErrDispatchPermanent, err)
	}
	// The *-apikey jobs (M-CLOUD-DUAL-AUTH) were retired 2026-11-10. auth_mode
	// apikey survives only as the guarded credit lane's marker, which routes to
	// its own -claude-credit job below; anywhere else it named a job that no
	// longer exists, so refuse it here rather than launch the OAuth job with an
	// API-key marker and no key.
	if params.AuthMode == retiredAPIKeyAuthMode && params.CreditAccount == "" {
		return fmt.Errorf("%w: %v", coordinator.ErrDispatchPermanent, errRetiredAPIKeyJobs)
	}
	// M-EXECUTOR-VARIANTS: select the Cloud Run Job template. Each variant has
	// its own job with the corresponding Docker image baked in. Both are
	// registry misconfigurations: every retry fails the same way until someone
	// edits the agent, so they fail the task rather than requeue it.
	jobSuffix, err := jobSuffixForVariant(params.ExecutorVariant)
	if err != nil {
		return fmt.Errorf("%w: %v", coordinator.ErrDispatchPermanent, err)
	}
	if err := checkVariantProviderAgreement(params.ExecutorVariant, params.Provider); err != nil {
		return fmt.Errorf("%w: %v", coordinator.ErrDispatchPermanent, err)
	}
	if params.CreditAccount != "" {
		switch params.ExecutorVariant {
		case "", "default":
			jobSuffix = "agent-executor-claude-credit"
		case "go":
			jobSuffix = "agent-executor-go-claude-credit"
		default:
			return fmt.Errorf("%w: guarded Claude requires a dedicated default or go credit job", coordinator.ErrDispatchPermanent)
		}
	}
	jobName := fmt.Sprintf("projects/%s/locations/%s/jobs/%s-%s",
		d.projectID, d.region, d.prefix, jobSuffix)

	if err := coordinator.ValidateCloudCreditLane(params); err != nil {
		return fmt.Errorf("%w: credit budget blocked: %v", coordinator.ErrDispatchPermanent, err)
	}
	var credit coordinator.CloudCreditCapability
	if params.CreditAccount != "" {
		if d.creditAdmission != nil {
			credit, err = d.creditAdmission(ctx, params)
		} else {
			credit, err = coordinator.AdmitCloudCreditTask(ctx, params, nil, nil)
		}
		if err != nil {
			return fmt.Errorf("%w: credit budget blocked: %v", coordinator.ErrDispatchPermanent, err)
		}
	}
	launchMayHaveStarted := false
	defer func() {
		if params.CreditAccount == "" || credit.Capability == "" || launchMayHaveStarted {
			return
		}
		releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		var releaseErr error
		if d.creditRelease != nil {
			releaseErr = d.creditRelease(releaseCtx, credit)
		} else {
			releaseErr = coordinator.ReleaseCloudCreditTask(releaseCtx, credit, nil, nil)
		}
		if releaseErr != nil {
			if returnErr != nil {
				returnErr = fmt.Errorf("%w (credit lease release failed; exposure retained: %v)", returnErr, releaseErr)
			} else {
				returnErr = fmt.Errorf("credit lease release failed; exposure retained: %w", releaseErr)
			}
		}
	}()
	envOverrides := []*runpb.EnvVar{
		{Name: "AILANG_TASK_ID", Values: &runpb.EnvVar_Value{Value: params.TaskID}},
		{Name: "AILANG_AGENT_ID", Values: &runpb.EnvVar_Value{Value: params.AgentID}},
		{Name: "AILANG_WORKSPACE", Values: &runpb.EnvVar_Value{Value: params.Workspace}},
		// M-COORDINATOR-EXECUTION-TRUST M1a: the permission tier the session-protocol
		// gate runs under. Resolved by coordinator.ResolveWorkTier from the trusted
		// agent registry — never from message content (design doc V18).
		{Name: "AILANG_WORK_TIER", Values: &runpb.EnvVar_Value{Value: params.WorkTier}},
		// M2: was this run supposed to produce a diff? Trusted metadata, not the
		// content-derived task type. Only an explicit "true" suppresses the
		// no_changes outcome, so an unset value stays loud.
		{Name: "AILANG_ACKNOWLEDGE_ONLY", Values: &runpb.EnvVar_Value{Value: strconv.FormatBool(params.AcknowledgeOnly)}},
		// Always sent, so a shadow's flag is never left to an image default.
		{Name: config.EnvTaskShadow, Values: &runpb.EnvVar_Value{Value: strconv.FormatBool(params.Shadow)}},
	}
	envOverrides = append(envOverrides, shiftFactsEnv(params)...)
	if params.JobMode != "" {
		envOverrides = append(envOverrides,
			&runpb.EnvVar{Name: config.EnvJobMode, Values: &runpb.EnvVar_Value{Value: params.JobMode}},
			&runpb.EnvVar{Name: config.EnvShadowParent, Values: &runpb.EnvVar_Value{Value: params.ShadowParent}},
			&runpb.EnvVar{Name: config.EnvShadowPhase, Values: &runpb.EnvVar_Value{Value: params.ShadowPhase}})
	}
	envOverrides = append(envOverrides, []*runpb.EnvVar{
		{Name: "AILANG_PROVIDER", Values: &runpb.EnvVar_Value{Value: params.Provider}},
		{Name: config.EnvDirectiveSource, Values: &runpb.EnvVar_Value{Value: config.DirectiveSourceFirestore}},
		// The human description, so the job need not reverse-engineer one from a
		// template-wrapped prompt. See DispatchParams.TaskTitle.
		{Name: "AILANG_TASK_TITLE", Values: &runpb.EnvVar_Value{Value: params.TaskTitle}},
		{Name: "AILANG_REPO_URL", Values: &runpb.EnvVar_Value{Value: params.RepoURL}},
		{Name: "AILANG_BRANCH", Values: &runpb.EnvVar_Value{Value: params.Branch}},
	}...)
	if err := messaging.ValidateTaskInputs(params.Inputs); err != nil {
		return fmt.Errorf("%w: %v", coordinator.ErrDispatchPermanent, err)
	}
	if len(params.Inputs) > 0 {
		raw, err := json.Marshal(params.Inputs)
		if err != nil {
			return fmt.Errorf("%w: inputs: %v", coordinator.ErrDispatchPermanent, err)
		}
		envOverrides = append(envOverrides, &runpb.EnvVar{Name: config.EnvTaskInputs, Values: &runpb.EnvVar_Value{Value: string(raw)}})
	}
	// For skip_approval agents, push directly to target branch instead of coordinator/{taskID}.
	if params.PushBranch != "" {
		envOverrides = append(envOverrides, &runpb.EnvVar{
			Name: "AILANG_PUSH_BRANCH", Values: &runpb.EnvVar_Value{Value: params.PushBranch},
		})
	}
	// Pass plugin repo for shared skills (M-CLOUD-PLUGIN-SKILLS, v0.9.1)
	if params.PluginRepo != "" {
		envOverrides = append(envOverrides, &runpb.EnvVar{
			Name: "AILANG_PLUGIN_REPO", Values: &runpb.EnvVar_Value{Value: params.PluginRepo},
		})
	}
	// Pass model override from agent config so cloud executor uses the right model
	// (without this, the executor defaults to "haiku" which is too weak for coding)
	if params.Model != "" {
		envOverrides = append(envOverrides, &runpb.EnvVar{
			Name: "AILANG_MODEL", Values: &runpb.EnvVar_Value{Value: params.Model},
		})
	}
	// Pass executor timeout from agent config (M-CLOUD-OAUTH)
	// Without this, the executor defaults to 5m which is too short for complex tasks
	if params.Timeout != "" {
		envOverrides = append(envOverrides, &runpb.EnvVar{
			Name: "AILANG_TIMEOUT", Values: &runpb.EnvVar_Value{Value: params.Timeout},
		})
	}
	// Idle kill, distinct from the hard ceiling above. Absent, the job uses the
	// executor default (3m) and the agent's declared idle_timeout is dead config.
	if params.IdleTimeout != "" {
		envOverrides = append(envOverrides, &runpb.EnvVar{
			Name: config.EnvIdleTimeout, Values: &runpb.EnvVar_Value{Value: params.IdleTimeout},
		})
	}
	// M-CLOUD-PROGRESS-TRACKING: Pass per-task cost budget for mid-execution enforcement.
	if params.MaxCostUSD > 0 {
		budget := fmt.Sprintf("%.4f", params.MaxCostUSD)
		if params.CreditAccount != "" {
			budget = fmt.Sprintf("%.6f", math.Floor(params.MaxCostUSD*1e6)/1e6)
		}
		envOverrides = append(envOverrides, &runpb.EnvVar{
			Name: "AILANG_MAX_COST_USD", Values: &runpb.EnvVar_Value{Value: budget},
		})
	}
	// M-GIT-GUARDRAILS: Pass per-agent git mode for PreToolUse hook enforcement.
	// When set, overrides the Terraform-level AILANG_GIT_MODE default.
	if params.GitMode != "" {
		envOverrides = append(envOverrides, &runpb.EnvVar{
			Name: "AILANG_GIT_MODE", Values: &runpb.EnvVar_Value{Value: params.GitMode},
		})
	}
	// M-HARNESS-COMMIT-CONTRACT: Pass site metadata for structured commit messages.
	if params.SiteSlug != "" {
		envOverrides = append(envOverrides, &runpb.EnvVar{
			Name: "AILANG_SITE_SLUG", Values: &runpb.EnvVar_Value{Value: params.SiteSlug},
		})
	}
	if params.BriefID != "" {
		envOverrides = append(envOverrides, &runpb.EnvVar{
			Name: "AILANG_BRIEF_ID", Values: &runpb.EnvVar_Value{Value: params.BriefID},
		})
	}
	// M-PKG-AUTONOMOUS-UPDATES: Pass monorepo subdirectory for package agents.
	if params.Subdirectory != "" {
		envOverrides = append(envOverrides, &runpb.EnvVar{
			Name: "AILANG_SUBDIRECTORY", Values: &runpb.EnvVar_Value{Value: params.Subdirectory},
		})
	}
	// Only set when true: an absent variable and "0" must mean the same thing, so
	// a wrapper reading it cannot accidentally treat "false" as enabled.
	if params.AutoMerge {
		envOverrides = append(envOverrides, &runpb.EnvVar{
			Name: "AILANG_AUTO_MERGE", Values: &runpb.EnvVar_Value{Value: "1"},
		})
		// Newline-separated: a pattern may legitimately contain a comma, and a
		// separator that can appear in the data is how a scope guard silently
		// widens.
		if len(params.ArtifactPatterns) > 0 {
			envOverrides = append(envOverrides, &runpb.EnvVar{
				Name:   "AILANG_ARTIFACT_PATTERNS",
				Values: &runpb.EnvVar_Value{Value: strings.Join(params.ArtifactPatterns, "\n")},
			})
		}
	}
	envOverrides = append(envOverrides, codeAutoMergeEnv(params)...)
	envOverrides = append(envOverrides, prMetaEnv(params)...)
	// M-AGENT-AILANG-ONLY-EXECUTION: the tool lane, and the program policy by
	// CONTENT (the Job cannot read the coordinator's disk). full = no override.
	if params.ToolPolicy != "" && params.ToolPolicy != "full" {
		envOverrides = append(envOverrides, &runpb.EnvVar{
			Name: "AILANG_TOOL_POLICY", Values: &runpb.EnvVar_Value{Value: params.ToolPolicy},
		})
	}
	if params.PolicyTOML != "" {
		envOverrides = append(envOverrides, &runpb.EnvVar{
			Name: "AILANG_AGENT_POLICY_TOML", Values: &runpb.EnvVar_Value{Value: params.PolicyTOML},
		})
	}
	if params.SSHKeySecret != "" {
		envOverrides = append(envOverrides, &runpb.EnvVar{
			Name: "AILANG_SSH_KEY_SECRET", Values: &runpb.EnvVar_Value{Value: params.SSHKeySecret},
		})
		alias := params.SSHHostAlias
		if alias == "" {
			alias = "agent-repo"
		}
		envOverrides = append(envOverrides, &runpb.EnvVar{
			Name: "AILANG_SSH_HOST_ALIAS", Values: &runpb.EnvVar_Value{Value: alias},
		})
	}
	if params.GitAuthorName != "" {
		envOverrides = append(envOverrides, &runpb.EnvVar{
			Name: "AILANG_GIT_AUTHOR_NAME", Values: &runpb.EnvVar_Value{Value: params.GitAuthorName},
		})
	}
	if params.GitAuthorEmail != "" {
		envOverrides = append(envOverrides, &runpb.EnvVar{
			Name: "AILANG_GIT_AUTHOR_EMAIL", Values: &runpb.EnvVar_Value{Value: params.GitAuthorEmail},
		})
	}
	// M-PKG-CASCADE-DETERMINISTIC-FIRST: cascade envelope env vars. The Cloud
	// Run Job wrapper reads these to choose deterministic-bump vs AI-escalation.
	if params.RootPackage != "" {
		envOverrides = append(envOverrides, &runpb.EnvVar{
			Name: "AILANG_CASCADE_ROOT_PACKAGE", Values: &runpb.EnvVar_Value{Value: params.RootPackage},
		})
	}
	if params.RootChangeClass != "" {
		envOverrides = append(envOverrides, &runpb.EnvVar{
			Name: "AILANG_CASCADE_CHANGE_CLASS", Values: &runpb.EnvVar_Value{Value: params.RootChangeClass},
		})
	}
	if params.FromVersion != "" {
		envOverrides = append(envOverrides, &runpb.EnvVar{
			Name: "AILANG_CASCADE_FROM_VERSION", Values: &runpb.EnvVar_Value{Value: params.FromVersion},
		})
	}
	if params.ToVersion != "" {
		envOverrides = append(envOverrides, &runpb.EnvVar{
			Name: "AILANG_CASCADE_TO_VERSION", Values: &runpb.EnvVar_Value{Value: params.ToVersion},
		})
	}
	if params.FromInterfaceHash != "" {
		envOverrides = append(envOverrides, &runpb.EnvVar{
			Name: "AILANG_CASCADE_FROM_INTERFACE_HASH", Values: &runpb.EnvVar_Value{Value: params.FromInterfaceHash},
		})
	}
	if params.ToInterfaceHash != "" {
		envOverrides = append(envOverrides, &runpb.EnvVar{
			Name: "AILANG_CASCADE_TO_INTERFACE_HASH", Values: &runpb.EnvVar_Value{Value: params.ToInterfaceHash},
		})
	}
	if params.EffectsWidened {
		envOverrides = append(envOverrides, &runpb.EnvVar{
			Name: "AILANG_CASCADE_EFFECTS_WIDENED", Values: &runpb.EnvVar_Value{Value: "true"},
		})
	}
	// M-CLOUD-PROGRESS-TRACKING M4: Inject W3C trace context for Cloud Trace linking.
	// This propagates the coordinator's span context to the Cloud Run Job so
	// job spans appear as children of the coordinator dispatch span.
	traceCarrier := make(map[string]string)
	otel.GetTextMapPropagator().Inject(ctx, propagation.MapCarrier(traceCarrier))
	for key, value := range traceCarrier {
		envKey := strings.ToUpper(strings.ReplaceAll(key, "-", "_"))
		envOverrides = append(envOverrides, &runpb.EnvVar{
			Name: envKey, Values: &runpb.EnvVar_Value{Value: value},
		})
	}

	if params.CreditAccount != "" {
		for name, value := range map[string]string{
			"AILANG_CLAUDE_CREDIT_ACCOUNT":             credit.AccountID,
			"ANTHROPIC_BASE_URL":                       credit.GatewayURL,
			"ANTHROPIC_API_KEY":                        credit.Capability,
			"ANTHROPIC_DEFAULT_HAIKU_MODEL":            modelreg.ClaudeCreditModel,
			"ANTHROPIC_DEFAULT_SONNET_MODEL":           modelreg.ClaudeCreditModel,
			"ANTHROPIC_DEFAULT_OPUS_MODEL":             modelreg.ClaudeCreditModel,
			"CLAUDE_CODE_DISABLE_EXPERIMENTAL_BETAS":   "1",
			"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1",
		} {
			envOverrides = append(envOverrides, &runpb.EnvVar{Name: name, Values: &runpb.EnvVar_Value{Value: value}})
		}
	}
	// The guarded credit lane runs Claude on its task-scoped gateway key, so
	// AILANG_AUTH_MODE tells the executor to skip OAuth credentials file writing.
	// (Reached only with CreditAccount set; plain apikey is refused above.)
	if params.AuthMode == retiredAPIKeyAuthMode {
		envOverrides = append(envOverrides, &runpb.EnvVar{
			Name: "AILANG_AUTH_MODE", Values: &runpb.EnvVar_Value{Value: "apikey"},
		})
	}

	// Transitional: an older job image reads only AILANG_DIRECTIVE. Sent when it
	// fits comfortably; a new image ignores it (AILANG_DIRECTIVE_SOURCE above).
	if len(params.Directive) <= inlineDirectiveMax {
		envOverrides = append(envOverrides, &runpb.EnvVar{
			Name: config.EnvDirective, Values: &runpb.EnvVar_Value{Value: params.Directive},
		})
	}

	// Refuse here, not at the API: Cloud Run answers an oversized value with
	// InvalidArgument, the daemon read that as transient, and task-68771ff3
	// was re-dispatched every five minutes while looking merely "pending".
	for _, ev := range envOverrides {
		if n := len(ev.GetValue()); n > maxEnvValueBytes {
			return fmt.Errorf("%w: env %s is %d bytes, over Cloud Run's %d-byte limit",
				coordinator.ErrDispatchPermanent, ev.GetName(), n, maxEnvValueBytes)
		}
	}

	// The job reads its directive from here, keyed by AILANG_TASK_ID. Written
	// before RunJob so the job can never start ahead of it.
	if len(params.Directive) > coordinator.MaxDirectiveBytes {
		return fmt.Errorf("%w: directive is %d bytes, over the %d-byte limit",
			coordinator.ErrDispatchPermanent, len(params.Directive), coordinator.MaxDirectiveBytes)
	}
	if err := d.directives.PutDirective(ctx, params.TaskID, params.Directive); err != nil {
		return fmt.Errorf("store directive for %s: %w", params.TaskID, err)
	}

	req := &runpb.RunJobRequest{
		Name: jobName,
		Overrides: &runpb.RunJobRequest_Overrides{
			ContainerOverrides: []*runpb.RunJobRequest_Overrides_ContainerOverride{{
				Env: envOverrides,
			}},
		},
	}

	// RunJob returns a long-running operation. We only check the initial error —
	// job completion is reported via Pub/Sub completions topic, not by polling.
	launchMayHaveStarted = true
	_, err = d.client.RunJob(ctx, req)
	if params.CreditAccount != "" && (status.Code(err) == codes.InvalidArgument || status.Code(err) == codes.NotFound || status.Code(err) == codes.PermissionDenied) {
		launchMayHaveStarted = false
		return fmt.Errorf("%w: guarded Cloud Run launch rejected: %v", coordinator.ErrDispatchPermanent, err)
	}
	if status.Code(err) == codes.InvalidArgument {
		// The request itself is malformed; the same request fails the same way
		// on every retry, so say so rather than queue it again.
		return fmt.Errorf("%w: failed to trigger Cloud Run Job %s: %v", coordinator.ErrDispatchPermanent, jobName, err)
	}
	if err != nil {
		return fmt.Errorf("failed to trigger Cloud Run Job %s: %w", jobName, err)
	}

	return nil
}

// ProvidersForVariant exposes the variant/provider table for cross-package drift
// checks (M-COMPLETION-PATH-PARITY follow-up, 2026-09-03).
//
// The coordinator's startup audit needs this table but cannot import it — this
// package already imports the coordinator's types, so the reverse edge would be
// a cycle. It therefore keeps a copy, and a drift arm compares the two. A
// duplicated table that silently diverges is worse than no table at all: the
// audit would clear an agent the dispatcher then refuses.
func ProvidersForVariant() map[string][]string {
	out := make(map[string][]string, len(providersForVariant))
	for k, v := range providersForVariant {
		if v == nil {
			out[k] = nil
			continue
		}
		out[k] = append([]string(nil), v...)
	}
	return out
}

// prMetaEnv carries what the job's PR should say it is (its needs-*-approval
// label) and what merging it starts (the approval's handoff targets).
// Comma-separated: label and agent ids never contain a comma.
func prMetaEnv(params coordinator.DispatchParams) []*runpb.EnvVar {
	var env []*runpb.EnvVar
	if len(params.PRLabels) > 0 {
		env = append(env, &runpb.EnvVar{
			Name: "AILANG_PR_LABELS", Values: &runpb.EnvVar_Value{Value: strings.Join(params.PRLabels, ",")},
		})
	}
	if len(params.MergeStarts) > 0 {
		env = append(env, &runpb.EnvVar{
			Name: "AILANG_MERGE_STARTS", Values: &runpb.EnvVar_Value{Value: strings.Join(params.MergeStarts, ",")},
		})
	}
	return env
}

// shiftFactsEnv hands the job the shift-facts header and its version
// (M-COUNTING-HOUSE-DISCIPLINE M9) under the names the job reads. None when
// the dispatch has no header.
func shiftFactsEnv(params coordinator.DispatchParams) []*runpb.EnvVar {
	if params.ShiftFacts == "" {
		return nil
	}
	return []*runpb.EnvVar{
		{Name: config.EnvShiftFacts, Values: &runpb.EnvVar_Value{Value: params.ShiftFacts}},
		{Name: config.EnvShiftFactsVersion, Values: &runpb.EnvVar_Value{Value: params.ShiftFactsVersion}},
	}
}
