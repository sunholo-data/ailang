package main

import (
	"flag"
	"fmt"
	"github.com/sunholo-data/ailang/internal/runner"
	"log"
	"os"
	"path/filepath"

	"github.com/sunholo-data/ailang/internal/apiserver"
	"github.com/sunholo-data/ailang/internal/effects"
)

func serveAPICommand(args []string) error {
	fs := flag.NewFlagSet("serve-api", flag.ExitOnError)
	portFlag := fs.String("port", "8080", "HTTP server port")
	bindFlag := fs.String("bind", "", "Host to listen on (default: 127.0.0.1, or 0.0.0.0 when the PORT env var is set)")
	corsFlag := fs.Bool("cors", false, "Allow cross-origin requests from every origin (Access-Control-Allow-Origin: *)")
	var corsOrigins multiFlag
	fs.Var(&corsOrigins, "cors-origin", "Allow cross-origin requests from this exact origin (scheme://host[:port]); repeatable. Unlisted origins get 403 on non-GET requests")
	frontendFlag := fs.String("frontend", "", "Path to React/Vite project (proxies non-/api/ requests to Vite dev server)")
	var staticHeaders multiFlag
	fs.Var(&staticHeaders, "static-header", "Static response header Name: value (repeatable, last wins)")
	noStaticSecurity := fs.Bool("no-static-security-headers", false, "Disable default static security headers")
	staticFlag := fs.String("static", "", "Path to built frontend files (serve as static files)")
	watchFlag := fs.Bool("watch", false, "Watch .ail files for changes and hot-reload")
	capsFlag := fs.String("caps", "", "Capabilities to grant (comma-separated: "+runner.CapsList+")")
	aiModelFlag := fs.String("ai", "", "AI model for AI effect (e.g., gemini-2-5-flash, claude-sonnet-4-6)")
	aiStubFlag := fs.Bool("ai-stub", false, "Use stub AI handler (for testing)")
	aiMaxTokensFlag := fs.Int("ai-max-tokens", 0, "Cap per-call AI output tokens across providers (also AILANG_AI_MAX_TOKENS)")
	verifyContractsFlag := fs.Bool("verify-contracts", false, "Enable runtime contract validation (requires/ensures)")
	mcpFlag := fs.Bool("mcp", false, "Run as MCP stdio server (for Claude Desktop, Cursor, etc.)")
	mcpHTTPFlag := fs.Bool("mcp-http", false, "Enable MCP HTTP endpoint at /mcp/")
	a2aFlag := fs.Bool("a2a", false, "Enable A2A protocol endpoints (/.well-known/agent.json, /a2a/)")
	a2aMessageFlag := fs.String("a2a-message", "", "With --a2a: the export (fn or module/path.fn, one string param) that answers A2A v0.3 message/send and message/stream")
	maxUploadFlag := fs.Int64("max-upload-size", 0, "Maximum upload size in bytes (default: 50MB)")
	apiKeyHeaderFlag := fs.String("api-key-header", "", "HTTP header name for API key authentication")
	apiKeyEnvFlag := fs.String("api-key-env", "", "Environment variable containing the expected API key")
	routesOnlyFlag := fs.Bool("routes-only", false, "Only expose @route-annotated functions as HTTP endpoints")
	noIntrospectionFlag := fs.Bool("no-introspection", false, "Serve no /api/_meta/* (module list, OpenAPI, Swagger UI, ReDoc) and no /api/_health")
	staticCacheFlag := fs.String("static-cache", "", "Cache-Control for --static files: 'immutable' (public, max-age=31536000, immutable) or a max-age in seconds")
	noFeedbackToolFlag := fs.Bool("no-feedback-tool", false, "Suppress the built-in submit_feedback MCP tool (exact tool surface)")
	oauthIssuerFlag := fs.String("oauth-issuer", "", "OAuth authorization server for @mcp_auth(\"oauth2\") tools on /mcp/connect/")
	serverInfoFlag := fs.String("server-info", "", "Service identity for MCP serverInfo, the A2A card and OpenAPI info.version: name=N,title=T,version=V,icon=/path-or-https-URL (default name ailang-api, version = this binary)")
	mcpConnectOnlyFlag := fs.Bool("mcp-connect-only", false, "Serve tools only on /mcp/connect/, each behind the OAuth Bearer gate: no /mcp/, and plain HTTP serves @nomcp routes only")
	mcpSubjectRPMFlag := fs.Int("mcp-subject-rpm", 0, "Gated /mcp/connect/ tool calls allowed per verified subject per minute (429 + Retry-After beyond it; needs an identity @mcp_token_verifier). 0 = off")
	mcpSubjectBurstFlag := fs.Int("mcp-subject-burst", 0, "Burst for --mcp-subject-rpm (default: the rpm value)")
	helpFlag := fs.Bool("help", false, "Show help for serve-api command")
	maxMemoryFlag := fs.String("max-memory", "", "Go soft memory limit: a size (256MB, 1GB) or 'cgroup' (the container limit x 0.9). Unset = AILANG_MEMLIMIT, else none.")
	logLevelFlag := fs.String("log-level", "", "Minimum log level for Debug output (debug, info, warn, error, none)")
	processTimeoutFlag := fs.String("process-timeout", "", "Process exec timeout (e.g. 90s); default 30s. Needs --caps Process")
	processAllowlistFlag := fs.String("process-allowlist", "", "Commands Process may exec (comma-separated, cmd or cmd:sub); default any on PATH. Needs --caps Process")
	netDest := registerNetDestFlags(fs) // --net-allow-domains, --net-timeout, --net-max-bytes, --stream-allow-domains: shared with run
	ws := registerServeAPIWSFlags(fs)

	if err := parseNormalizedFlags(fs, args); err != nil {
		return err
	}

	if *helpFlag {
		printServeAPIHelp()
		return nil
	}

	// Set log level filter for Debug ghost effect output
	if *logLevelFlag != "" {
		debugLogLevel = parseLogLevel(*logLevelFlag)
	}

	// Apply memory limit early (process-wide setting)
	if _, err := applyResolvedMemoryLimit(*maxMemoryFlag, false); err != nil {
		return fmt.Errorf("invalid --max-memory: %w", err)
	}

	if err := apiserver.ValidateCORSConfig(*corsFlag, corsOrigins); err != nil {
		return err
	}

	if _, err := apiserver.ParseStaticHeaders(*staticFlag, *noStaticSecurity, staticHeaders); err != nil {
		return err
	}
	staticCache, err := apiserver.ParseStaticCache(*staticCacheFlag)
	if err != nil {
		return err
	}
	if staticCache != "" && *staticFlag == "" {
		return fmt.Errorf("--static-cache needs --static")
	}
	serverInfo, err := apiserver.ParseServerInfo(*serverInfoFlag)
	if err != nil {
		return err
	}
	if *mcpConnectOnlyFlag && *mcpFlag {
		return fmt.Errorf("--mcp-connect-only is an HTTP mode; it cannot be combined with --mcp (stdio)")
	}
	if (*mcpSubjectRPMFlag != 0 || *mcpSubjectBurstFlag != 0) && *mcpFlag {
		return fmt.Errorf("--mcp-subject-rpm limits gated /mcp/connect/ calls; it cannot be combined with --mcp (stdio)")
	}

	if fs.NArg() < 1 {
		fmt.Fprintf(os.Stderr, "%s: missing path argument\n", red("Error"))
		printServeAPIHelp()
		os.Exit(1)
	}

	// Resolve all paths to absolute
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("failed to get working directory: %w", err)
	}

	paths := make([]string, fs.NArg())
	for i := 0; i < fs.NArg(); i++ {
		p := fs.Arg(i)
		if !filepath.IsAbs(p) {
			p = filepath.Join(cwd, p)
		}
		paths[i] = p
	}

	// The project root: the directory given on the command line, moved
	// outward only when a module header requires it (e.g. api/handlers.ail
	// declaring "module api/handlers" under `serve-api ./api/` gives the
	// directory above api/). M-SERVEAPI-OPERATOR-SURFACE D5.
	basePath := apiserver.ResolveBasePath(paths, cwd)

	// Set up effect context if capabilities, AI, or contract flags are provided
	// Always construct the effect context: NewEffContext grants only the
	// ghost Debug capability, and without it serve-api silently dropped
	// every Debug.log line when no --caps/--ai-*/--verify-contracts flag was
	// set (M-DEBUG-SINK-STRUCTURED-LINES D5). Real capabilities stay gated.
	effCtx := effects.NewEffContext(nil)
	if *capsFlag != "" || *aiModelFlag != "" || *aiStubFlag || *verifyContractsFlag {
		if err := runner.GrantCapabilities(effCtx, *capsFlag); err != nil {
			return err
		}
		// serve-api does not expose --routing-* flags today (no routing per request);
		// pass nil for the routing policy so the handler matches the run/exec shape.
		if err := setupAIHandler(effCtx, aiSetup{Stub: *aiStubFlag, Model: *aiModelFlag, MaxTokens: *aiMaxTokensFlag}, nil, nil); err != nil {
			return fmt.Errorf("AI handler setup failed: %w", err)
		}

		// Enable contract verification if requested
		if *verifyContractsFlag {
			effCtx.Contracts = effects.NewContractContextWithMode(effects.ContractModePanic)
			log.Println("Contract verification enabled (panic mode)")
		}

		initServeAPIStores(effCtx)

	}

	if err := setupServeAPINetStream(effCtx, netDest); err != nil {
		return err
	}

	// --process-* mirror `ailang run`: without them serve-api's Process cap
	// ran any PATH binary under a fixed 30s timeout (M-AILANG-EXECUTOR-GE).
	if !effCtx.HasCap("Process") && (*processTimeoutFlag != "" || *processAllowlistFlag != "") {
		return fmt.Errorf("--process-timeout and --process-allowlist need --caps Process")
	}
	if err := runner.SetupProcessHandler(effCtx, *processTimeoutFlag, *processAllowlistFlag, 0); err != nil {
		return err
	}

	if err := ws.apply(effCtx); err != nil {
		return err
	}
	wsCfg, err := ws.config(*apiKeyHeaderFlag)
	if err != nil {
		return err
	}

	cfg := apiserver.Config{
		Port:           *portFlag,
		Bind:           *bindFlag,
		CORS:           *corsFlag,
		CORSOrigins:    corsOrigins,
		FrontendPath:   *frontendFlag,
		StaticPath:     *staticFlag,
		Watch:          *watchFlag,
		EffCtx:         effCtx,
		MCP:            *mcpHTTPFlag,
		MCPOnly:        *mcpFlag,
		A2A:            *a2aFlag,
		A2AMessage:     *a2aMessageFlag,
		MaxUploadSize:  *maxUploadFlag,
		APIKeyHeader:   *apiKeyHeaderFlag,
		APIKeyEnv:      *apiKeyEnvFlag,
		LogLevel:       debugLogLevel,
		RoutesOnly:     *routesOnlyFlag,
		NoFeedbackTool: *noFeedbackToolFlag,
		OAuthIssuer:    *oauthIssuerFlag,
		MCPConnectOnly: *mcpConnectOnlyFlag,
		ServerInfo:     serverInfo,
		WS:             wsCfg,

		MCPSubjectRPM:   *mcpSubjectRPMFlag,
		MCPSubjectBurst: *mcpSubjectBurstFlag,

		NoIntrospection: *noIntrospectionFlag,
		StaticCache:     staticCache,
		StaticHeaders:   apiserver.StaticHeaderOptions{Disabled: *noStaticSecurity, Headers: staticHeaders},
	}

	srv := apiserver.New(basePath, cfg)
	defer srv.Close()

	log.Println("Loading AILANG modules...")
	if err := srv.LoadModules(paths); err != nil {
		return fmt.Errorf("failed to load modules: %w", err)
	}

	// M-SERVEAPI-SURFACE-DROPS: fail-fast if any @route-bearing module
	// was dropped by the under-basePath filter. Operators previously had
	// no signal that their handler module's imports landed outside
	// basePath (the docparse v0.14.1 billing bug). The escape hatch
	// AILANG_SERVE_API_ALLOW_DROPS=1 demotes this to a WARN.
	if err := srv.ValidateRegistration(); err != nil {
		fmt.Fprintln(os.Stderr)
		fmt.Fprintln(os.Stderr, "Error: serve-api refuses to start with @route-bearing modules dropped:")
		fmt.Fprintln(os.Stderr, err.Error())
		fmt.Fprintln(os.Stderr, "Resolution options:")
		fmt.Fprintln(os.Stderr, "  1. Move basePath outward (use a project root that contains all imports)")
		fmt.Fprintln(os.Stderr, "  2. Replace relative ./X imports with canonical pkg/... imports")
		fmt.Fprintln(os.Stderr, "  3. Set AILANG_SERVE_API_ALLOW_DROPS=1 to start anyway (NOT recommended)")
		os.Exit(1)
	}

	// Wire FnCaller/FnCallerN for stream event handler dispatch and iterative builtins
	if effCtx != nil {
		effCtx.FnCallerN = srv.GetEngine().GetCallValueN()
		if effCtx.Stream != nil {
			effCtx.FnCaller = srv.GetEngine().GetCallValue()
			log.Println("Stream FnCaller wired for event handler dispatch")
		}
	}

	return srv.Start()
}

func printServeAPIHelp() {
	fmt.Println("Usage: ailang serve-api [options] <path...>")
	fmt.Println()
	fmt.Println("Start an HTTP server that exposes AILANG module exports as REST endpoints.")
	fmt.Println("Each exported function becomes a POST endpoint at /api/{module}/{function}.")
	fmt.Println()
	fmt.Println("Arguments:")
	fmt.Println("  <path...>            One or more .ail files or directories to load. The project root is")
	fmt.Println("                       the directory given, or further out when a module header requires it")
	fmt.Println()
	fmt.Println("Options:")
	fmt.Println("  --port PORT          HTTP server port (default: 8080)")
	fmt.Println("  --bind ADDR          Host to listen on (default: 127.0.0.1; 0.0.0.0 when PORT env is set)")
	fmt.Println("  --cors               Allow cross-origin requests from every origin (default: off)")
	fmt.Println("  --cors-origin ORIGIN Allow one exact origin, e.g. https://app.example.com (repeatable);")
	fmt.Println("                       unlisted origins get 403 on POST/PUT/DELETE and preflights")
	fmt.Println("  --frontend PATH      Path to React/Vite project for dev proxy")
	fmt.Println("  --static PATH        Path to built frontend files")
	fmt.Println("  --static-header H    Static response header 'Name: value' (repeatable, last wins)")
	fmt.Println("  --no-static-security-headers  Disable default nosniff/framing/referrer headers")
	fmt.Println("  --static-cache V     Cache-Control on --static 2xx/304: 'immutable' or a max-age in seconds")
	fmt.Println("  --watch              Watch .ail files for changes and hot-reload")
	fmt.Printf("  --caps CAPS          Capabilities to grant (comma-separated: %s)\n", runner.CapsList)
	fmt.Println("  --ai MODEL           AI model for AI effect (e.g., gemini-2-5-flash, claude-sonnet-4-6)")
	fmt.Println("  --ai-stub            Use stub AI handler (for testing)")
	fmt.Println("  --verify-contracts   Enable runtime contract validation (requires/ensures)")
	fmt.Println("  --mcp                Run as MCP stdio server (for Claude Desktop, Cursor)")
	fmt.Println("  --mcp-http           Enable MCP HTTP endpoint at /mcp/")
	fmt.Println("  --a2a                Enable A2A protocol (/.well-known/agent.json, /a2a/)")
	fmt.Println("  --a2a-message FN     With --a2a: the export (one string param) answering A2A v0.3")
	fmt.Println("                       message/send and message/stream: the caller's text in, the answer out.")
	fmt.Println("                       Makes the card an agent with one streamed skill (Gemini Enterprise).")
	fmt.Println("  --max-upload-size N  Maximum file upload size in bytes (default: 50MB)")
	fmt.Println("  --api-key-header H   HTTP header name for API key authentication")
	fmt.Println("  --api-key-env VAR    Environment variable containing the expected API key")
	fmt.Println("  --routes-only        Only expose @route-annotated functions (skip auto-generated endpoints)")
	fmt.Println("  --no-introspection   Serve no /api/_meta/* and no /api/_health (the paths stay reserved)")
	fmt.Println("  --no-feedback-tool   Suppress the built-in submit_feedback MCP tool (exact tool surface)")
	fmt.Println("  --oauth-issuer URL   OAuth authorization server for @mcp_auth(\"oauth2\") tools on /mcp/connect/")
	fmt.Println("  --mcp-connect-only   Tools only on /mcp/connect/, all behind the Bearer gate (no /mcp/; HTTP serves @nomcp routes only)")
	fmt.Println("  --mcp-subject-rpm N  Gated /mcp/connect/ calls per verified subject per minute; beyond it 429 + Retry-After")
	fmt.Println("                       before the tool runs. Needs a verifier returning Option[{subject, client_id, scopes}]")
	fmt.Println("  --mcp-subject-burst N  Burst for --mcp-subject-rpm (default: the rpm value)")
	fmt.Println("  --process-timeout D  Process exec timeout (default 30s; needs --caps Process)")
	fmt.Println("  --process-allowlist L  Commands Process may exec: cmd or cmd:sub, comma-separated (default: any on PATH)")
	fmt.Println("  --server-info S      Service identity: name=N,title=T,version=V,icon=I (any subset; values without commas).")
	fmt.Println("                       Sets MCP serverInfo on /mcp/ and /mcp/connect/, the A2A card (icon = its")
	fmt.Println("                       iconUrl: a /path on this server or an https URL) and OpenAPI info.version.")
	fmt.Println("                       Default: name ailang-api, version = this binary")
	fmt.Println("  --net-max-bytes N    Cap on each Net response body, e.g. 50MB (default 5MB, or AILANG_NET_MAX_BYTES;")
	fmt.Println("                       needs --caps Net). Bodies are buffered whole: budget >= 2x N per in-flight fetch")
	fmt.Println("  --net-allow-domains L  Hosts Net may reach: host or host:PORT, *.example.com, comma-separated")
	fmt.Println("                       (default: any public host). It also governs localhost and the metadata")
	fmt.Println("                       server: list them (e.g. metadata.google.internal) to keep reaching them")
	fmt.Println("  --net-timeout D      Per-request Net timeout, e.g. 300s or 5m (default 30s)")
	fmt.Println("  --stream-allow-domains L  Hosts Stream may connect to, same syntax (default: any public host)")
	printServeAPIWSHelp()
	fmt.Println("  --help               Show this help message")
	fmt.Println()
	fmt.Println("Route annotations:")
	fmt.Println("  Use @route(\"METHOD\", \"/path\") on exported functions for custom URL paths:")
	fmt.Println("    @route(\"POST\", \"/api/v1/parse\")")
	fmt.Println("    export func parse(content: string) -> Result ! {IO}")
	fmt.Println()
	fmt.Println("  Use @raw with @route to receive full HTTP request context (headers, body, etc.):")
	fmt.Println("    import std/json (Json, getString)")
	fmt.Println("    @raw")
	fmt.Println("    @route(\"POST\", \"/webhooks/stripe\")")
	fmt.Println("    export func handle(req: {body: string, headers: Json, method: string}) -> string ! {IO}")
	fmt.Println("  Headers/query are Json — use getString(req.headers, \"Stripe-Signature\")")
	fmt.Println()
	fmt.Println("  Use @route(\"WS\", \"/path\") for a WebSocket route (needs --caps Stream); the handler")
	fmt.Println("  runs once per connection and gets the browser leg as a StreamConn:")
	fmt.Println("    @route(\"WS\", \"/live\")")
	fmt.Println("    export func live(client: StreamConn) -> unit ! {Stream}")
	fmt.Println()
	fmt.Println("  Use @noexpose to hide exported functions from HTTP (still importable by other modules):")
	fmt.Println("    @noexpose")
	fmt.Println("    export func generateApiKey(userId: string) -> string ! {IO}")
	fmt.Println()
	fmt.Println("  Use --routes-only to limit the API surface to @route-annotated functions only:")
	fmt.Println("    ailang serve-api --routes-only ./api/")
	fmt.Println()
	fmt.Println("Examples:")
	fmt.Println("  ailang serve-api api/handlers.ail")
	fmt.Println("  ailang serve-api ./api/ --port 3000")
	fmt.Println("  ailang serve-api --bind 0.0.0.0 ./api/                 # reachable from the LAN")
	fmt.Println("  ailang serve-api --cors-origin https://app.example.com ./api/")
	fmt.Println("  ailang serve-api ./api/ --frontend ./ui")
	fmt.Println("  ailang serve-api ./api/ --static ./ui/dist")
	fmt.Println("  ailang serve-api --watch ./api/")
	fmt.Println("  ailang serve-api --caps IO,AI --ai gemini-2-5-flash ./api/")
	fmt.Println("  ailang serve-api --mcp ./api/                        # MCP stdio server")
	fmt.Println("  ailang serve-api --mcp-http ./api/                   # HTTP + MCP at /mcp/")
	fmt.Println("  ailang serve-api --a2a ./api/                        # HTTP + A2A protocol")
	fmt.Println("  ailang serve-api --api-key-header x-api-key --api-key-env API_KEY ./api/")
	fmt.Println("  ailang serve-api --routes-only ./api/                   # Only @route endpoints")
	fmt.Println()
	fmt.Println("Concurrency:")
	fmt.Println("  serve-api handles concurrent requests safely (per-request evaluator isolation).")
	fmt.Println("  Deploy to Cloud Run with default concurrency (80 requests per instance).")
	fmt.Println("  Test with: ./tools/test-concurrency.sh ./api/")
	fmt.Println("  Debug with: DEBUG_CONCURRENCY=1 ailang serve-api ./api/")
	fmt.Println()
	fmt.Println("Endpoints generated for each exported function:")
	fmt.Println("  POST /api/{module}/{function}")
	fmt.Println("    Body: {\"args\": [arg1, arg2, ...]}  OR  single JSON value")
	fmt.Println("    Response: {\"result\": ..., \"module\": \"...\", \"func\": \"...\", \"elapsed_ms\": 5}")
	fmt.Println()
	fmt.Println("Introspection endpoints:")
	fmt.Println("  GET  /api/_meta/modules           List all loaded modules and exports")
	fmt.Println("  GET  /api/_meta/openapi.json      OpenAPI 3.1 spec")
	fmt.Println("  GET  /api/_meta/docs              Swagger UI (interactive API explorer)")
	fmt.Println("  GET  /api/_meta/redoc             ReDoc (API reference documentation)")
	fmt.Println("  GET  /api/_meta/modules/{path}    Details for a specific module")
	fmt.Println("  GET  /api/_health                 Health check")
	fmt.Println("  (all off with --no-introspection; with --routes-only they list only @route exports)")
	fmt.Println()
	fmt.Println("Protocol endpoints (opt-in via flags):")
	fmt.Println("  GET  /.well-known/agent.json      A2A Agent Card (with --a2a)")
	fmt.Println("  POST /a2a/                        A2A JSON-RPC task endpoint (with --a2a)")
	fmt.Println("  POST /mcp/                        MCP streamable HTTP (with --mcp-http)")
}

// setupServeAPINetStream configures Net and Stream through the SAME setup as
// `ailang run` (runner.SetupNet / runner.SetupStreamHandler). serve-api
// differs only in its defaults: http://, loopback and (Net) the metadata
// server are on, for internal APIs, local development and Cloud Run's
// metadata server (169.254.169.254). --net-allow-domains /
// --stream-allow-domains narrow every destination, those included.
func setupServeAPINetStream(effCtx *effects.EffContext, netDest *netDestFlags) error {
	if err := runner.SetupNet(effCtx, netDest.netOptions(true, true, true)); err != nil {
		return err
	}
	if effCtx.Net != nil && (len(effCtx.Net.AllowedPrivateCIDRs) > 0 || len(effCtx.Net.AllowedPrivateHosts) > 0) {
		log.Printf("Net private allowlist enabled: cidrs=%v hosts=%v (cloud metadata and loopback remain blocked in Net[scope=public])",
			effCtx.Net.AllowedPrivateCIDRs, effCtx.Net.AllowedPrivateHosts)
	}
	if err := runner.SetupStreamHandler(effCtx, runner.StreamOptions{
		AllowHTTP:      true,
		AllowLocalhost: true,
		AllowDomains:   *netDest.streamAllowDomains,
	}); err != nil {
		return err
	}
	if effCtx.Stream != nil {
		log.Println("Stream capability enabled (SSE/WebSocket client)")
	}
	return nil
}

// initServeAPIStores initialises the SharedMem and SharedIndex effect contexts
// when granted, through the SAME setup `ailang run` uses
// (internal/runner/run.go). serve-api used to accept --caps SharedMem and then
// fail every call with "SharedMem effect not enabled", because only the run
// path called these (found 2026-10-02 by the sunholo/mcp_oauth e2e).
func initServeAPIStores(effCtx *effects.EffContext) {
	runner.SetupSharedMemHandler(effCtx)
	runner.SetupSharedIndexHandler(effCtx)
}
