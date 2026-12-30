// Package errors provides centralized error code definitions for AILANG.
// All error codes follow a consistent taxonomy for AI-friendly error reporting.
package errors

// Error code constants organized by phase.
// Each constant represents a specific error condition with structured reporting.
const (
	// TST001 rejects unsupported inline-row syntax.
	TST001 = "TST001"
	// TST002 rejects operators requiring elaboration in inline rows.
	TST002 = "TST002"

	// ============================================================================
	// Parser Errors (PAR###)
	// ============================================================================

	// PAR001 indicates an unexpected token was encountered during parsing
	PAR001 = "PAR001"

	// PAR002 indicates a missing closing delimiter (paren, bracket, brace)
	PAR002 = "PAR002"

	// PAR003 indicates invalid function declaration syntax
	PAR003 = "PAR003"

	// PAR004 indicates invalid module declaration syntax
	PAR004 = "PAR004"

	// PAR005 indicates invalid import statement syntax
	PAR005 = "PAR005"

	// PAR006 indicates invalid test block syntax
	PAR006 = "PAR006"

	// PAR007 indicates invalid property block syntax
	PAR007 = "PAR007"

	// PAR008 indicates invalid pattern match syntax
	PAR008 = "PAR008"

	// PAR009 indicates invalid type annotation syntax
	PAR009 = "PAR009"

	// PAR010 indicates unexpected token after func signature (likely missing {)
	PAR010 = "PAR010"

	// PAR011 indicates missing ) in parameter list
	PAR011 = "PAR011"

	// PAR012 indicates reserved keyword used as identifier
	PAR012 = "PAR012"

	// PAR013 indicates unexpected token before tests/properties (common missing })
	PAR013 = "PAR013"

	// PAR014 indicates 'const' keyword used (JavaScript/TypeScript pattern)
	PAR014 = "PAR014"

	// PAR015 indicates bare assignment without 'let' keyword (Python pattern)
	PAR015 = "PAR015"

	// PAR022 indicates a for/while/loop/do loop: AILANG has no loops — iterate
	// with recursion or a std/list function (map, foldl, forEachE). The words are
	// not keywords; only never-valid shapes (`for x in`, `while cond {`) match.
	PAR022 = "PAR022"

	// PAR999 indicates internal parser error/panic
	PAR999 = "PAR999"

	// ============================================================================
	// Module System Errors (MOD###)
	// ============================================================================

	// MOD001 indicates module name doesn't match file path
	MOD001 = "MOD001"

	// MOD002 indicates multiple module declarations in single file
	MOD002 = "MOD002"

	// MOD004 indicates duplicate export in module
	MOD004 = "MOD004"

	// MOD005 indicates invalid module path format
	MOD005 = "MOD005"

	// MOD006 indicates attempted export of underscore-prefixed (private) name
	MOD006 = "MOD006"

	// MOD007 indicates a duplicate module-scope binding: a module-level let/letrec
	// and a func (or two lets) declared with the same name. Silent shadowing was a
	// soundness trap once module lets and funcs share one declaration space
	// (M-MODULE-LET-FUNC-RESOLUTION, #366) — now a loud compile error.
	MOD007 = "MOD007"

	// MOD008-MOD009 reserved for future use

	// MOD010 indicates module/path mismatch (e.g., module foo/bar but file is foo/baz.ail)
	MOD010 = "MOD010"

	// MOD011 indicates a cross-FILE module-name collision (two files declaring the
	// same module path), detected in the module pipeline. NOTE: per-file duplicate
	// module declarations are a PARSE-time diagnostic (MOD002 /
	// PAR_MODULE_PLACEMENT), not MOD011 — the old "multiple module declarations per
	// file" comment here was stale (M-PROMPT-FOOTGUNS).
	MOD011 = "MOD011"

	// MOD012 indicates implicit module (file without module declaration)
	MOD012 = "MOD012"

	// MOD013 indicates two packages share the same module_prefix, causing
	// ambiguous import resolution when one of them is the root project
	MOD013 = "MOD013"

	// MOD015 indicates an ambiguous module-scope name: a selectively imported name
	// (import M (x) or import M (y as x)) that a module-level func, let or
	// constructor also defines, or that two imports bind to different exports.
	// The import used to win silently; now a compile error naming both sites
	// (#1467). MOD014 is the module-less-file error raised inline by the pipeline.
	MOD015 = "MOD015"

	// MOD016 indicates a re-export cycle: `export import` lines whose chain of
	// re-exported names returns to a name already on it (M-PKG-PARALLEL-AGENTS C1).
	MOD016 = "MOD016"

	// MOD017 indicates a top-level expression in a module (a file with any
	// declaration): a module binds its `let x = …` / `letrec f = …` and runs
	// its functions, it evaluates no top-level expression. The checker and the
	// runtime disagreed on what one meant (#2372, #2548).
	MOD017 = "MOD017"

	// MOD018 indicates an import of a script: a file whose top level evaluates
	// an expression (no declaration makes it a module). An importer would bind
	// or evaluate that expression at module level, which the runtime and the
	// REPL/WASM registry cannot do (#2548 review).
	MOD018 = "MOD018"

	// MOD019 indicates a missing package checkpoint: a dependency locked with
	// resolve = "checkpoint" names a store directory that does not exist
	// (M-PKG-PARALLEL-AGENTS C2). Nothing falls back to live source.
	MOD019 = "MOD019"

	// MOD020 indicates a corrupt package checkpoint: the stored directory does
	// not hash to its digest, lacks CHECKPOINT.json, or pins a dependency
	// checkpoint that is gone. Nothing is compiled from it.
	MOD020 = "MOD020"

	// MOD021 indicates that `ailang pkg checkpoint` found a path dependency
	// that would resolve live; a checkpoint pins its whole closure immutably.
	MOD021 = "MOD021"

	// MOD022 indicates multiple result expressions in one script.
	MOD022 = "MOD022"

	// ============================================================================
	// Extern Errors (EXT###)
	// ============================================================================

	// EXT004 indicates an `extern func` declaration. Extern functions were
	// implemented only in Go emitted by `ailang compile --emit-go`, which was
	// removed (#2389); no engine can run one, so the declaration itself is an
	// error, called or not (#2390). EXT001-EXT003 were the parser's shape
	// checks for the same declaration and are retired with it.
	EXT004 = "EXT004"

	// ============================================================================
	// Bytecode Errors (BC###)
	// ============================================================================

	// BC001 indicates a function the bytecode compiler tagged evaluator-only
	// (EvalOnly) is reachable under --strict-bytecode, where no evaluator
	// bridge is wired. Reported by `ailang check --strict-bytecode` and by a
	// strict run or test before dispatch, instead of a mid-run VM CALL trap
	// (M-BYTECODE-STRICT-256-REG-CEILING Phase A).
	BC001 = "BC001"

	// ============================================================================
	// Contract Errors (CTR###)
	// ============================================================================

	// CTR004 refused `run --verify-contracts` on the bytecode VM until v1.7.0.
	// Nothing raises it now that the VM checks contracts (#2616). It stays
	// because error codes are a stable surface.
	CTR004 = "CTR004"

	// ============================================================================
	// Loader Errors (LDR###)
	// ============================================================================

	// LDR001 indicates module file not found
	LDR001 = "LDR001"

	// LDR002 indicates circular module dependency detected
	LDR002 = "LDR002"

	// LDR003 indicates duplicate module definition: one module file loaded
	// under two identities in one build (M1b, canonical module identity)
	LDR003 = "LDR003"

	// LDR004 indicates import of non-existent export
	LDR004 = "LDR004"

	// LDR005 indicates ambiguous import (multiple modules export same name, or
	// two declared dependencies provide one module_prefix spelling)
	LDR005 = "LDR005"

	// LDR006 indicates an import satisfied only by a package the importing
	// package does not declare (or a dependency importing the root package)
	LDR006 = "LDR006"

	// ============================================================================
	// Import Errors (IMP###)
	// ============================================================================

	// IMP001 indicates invalid import syntax
	IMP001 = "IMP001"

	// IMP002 indicates import of non-existent module
	IMP002 = "IMP002"

	// IMP003 indicates cyclic import dependency
	IMP003 = "IMP003"

	// IMP004 indicates invalid selective import syntax
	IMP004 = "IMP004"

	// IMP005 indicates importing from non-module file
	IMP005 = "IMP005"

	// IMP006-IMP009 reserved for future use

	// IMP010 indicates unknown import form (reject aliasing for MVP)
	IMP010 = "IMP010"

	// IMP011 indicates unknown symbol in selective import
	IMP011 = "IMP011"

	// IMP012 indicates duplicate binding introduced by import
	IMP012 = "IMP012"

	// ============================================================================
	// Desugaring Errors (DSG###)
	// ============================================================================

	// DSG001 indicates invalid desugaring transformation
	DSG001 = "DSG001"

	// DSG002 indicates alpha-renaming conflict
	DSG002 = "DSG002"

	// DSG003 indicates recursive function without proper binding
	DSG003 = "DSG003"

	// DSG004-DSG009 reserved for future use

	// DSG010 indicates pure func calls effectful things (warning placeholder)
	DSG010 = "DSG010"

	// ============================================================================
	// Type Checking Errors (TC###) - Already defined in json_encoder.go
	// ============================================================================
	// TC001-TC007 defined in json_encoder.go

	// TC008 indicates recursive type without base case
	TC008 = "TC008"

	// TC009 indicates effect constraint violation
	TC009 = "TC009"

	// TC010 indicates missing type class instance
	TC010 = "TC010"

	// ============================================================================
	// Elaboration Errors (ELB###) - Already defined in json_encoder.go
	// ============================================================================
	// ELB001-ELB004 defined in json_encoder.go

	// ELB005 indicates invalid Core AST structure after elaboration
	ELB005 = "ELB005"

	// ELB006 indicates failed ANF normalization
	ELB006 = "ELB006"

	// ============================================================================
	// Linking Errors (LNK###) - Already defined in json_encoder.go
	// ============================================================================
	// LNK001-LNK004 defined in json_encoder.go

	// LNK005 indicates version mismatch in linked modules
	LNK005 = "LNK005"

	// ============================================================================
	// Evaluation Errors (EVA###)
	// ============================================================================

	// EVA001 indicates unbound variable at runtime
	EVA001 = "EVA001"

	// EVA002 indicates pattern match failure at runtime
	EVA002 = "EVA002"

	// EVA003 indicates type assertion failed
	EVA003 = "EVA003"

	// EVA004 indicates effect capability not provided
	EVA004 = "EVA004"

	// EVA005 indicates infinite recursion detected
	EVA005 = "EVA005"

	// ============================================================================
	// Runtime Errors (RT###) - Already defined in json_encoder.go
	// ============================================================================
	// RT001-RT006 defined in json_encoder.go

	// RT007 indicates out of memory
	RT007 = "RT007"

	// RT008 indicates timeout exceeded
	RT008 = "RT008"

	// RT009 indicates value initialization cycle detected
	RT009 = "RT009"
)

// ErrorInfo provides structured information about an error code
type ErrorInfo struct {
	Code        string
	Phase       string
	Category    string
	Description string
}

// ErrorRegistry maps error codes to their information
var ErrorRegistry = map[string]ErrorInfo{
	TST001: {TST001, "typecheck", "testing", "Unsupported inline test row expression"},
	TST002: {TST002, "typecheck", "testing", "Inline test row operator requires elaboration"},
	// Parser errors
	PAR001: {PAR001, "parser", "syntax", "Unexpected token"},
	PAR002: {PAR002, "parser", "syntax", "Missing closing delimiter"},
	PAR003: {PAR003, "parser", "syntax", "Invalid function declaration"},
	PAR004: {PAR004, "parser", "syntax", "Invalid module declaration"},
	PAR005: {PAR005, "parser", "syntax", "Invalid import statement"},
	PAR006: {PAR006, "parser", "syntax", "Invalid test block"},
	PAR007: {PAR007, "parser", "syntax", "Invalid property block"},
	PAR008: {PAR008, "parser", "syntax", "Invalid pattern match"},
	PAR009: {PAR009, "parser", "syntax", "Invalid type annotation"},
	PAR010: {PAR010, "parser", "syntax", "Unexpected token after func signature"},
	PAR011: {PAR011, "parser", "syntax", "Missing ) in parameter list"},
	PAR012: {PAR012, "parser", "syntax", "Reserved keyword as identifier"},
	PAR013: {PAR013, "parser", "syntax", "Unexpected token before tests/properties"},
	PAR014: {PAR014, "parser", "compat", "JS/TS 'const' keyword — use 'let' instead"},
	PAR015: {PAR015, "parser", "compat", "Python bare assignment — use 'let x = ...' instead"},
	PAR022: {PAR022, "parser", "compat", "for/while loop — AILANG has no loops; use recursion or std/list map/foldl/forEachE"},
	PAR999: {PAR999, "parser", "internal", "Internal parser error (please file a bug)"},

	// Module errors
	MOD001: {MOD001, "module", "structure", "Module name/path mismatch"},
	MOD002: {MOD002, "module", "structure", "Multiple modules per file"},
	MOD004: {MOD004, "module", "namespace", "Duplicate export"},
	MOD005: {MOD005, "module", "syntax", "Invalid module path"},
	MOD010: {MOD010, "module", "validation", "Module/path mismatch"},
	MOD011: {MOD011, "module", "structure", "Cross-file module-name collision"},
	MOD012: {MOD012, "module", "structure", "Implicit module warning"},
	MOD013: {MOD013, "module", "package", "Shared module_prefix between root and dependency"},
	MOD006: {MOD006, "module", "validation", "Export of private (underscore) name"},
	MOD007: {MOD007, "module", "namespace", "Duplicate module-scope binding (let/func same name)"},
	MOD015: {MOD015, "module", "namespace", "Imported name collides with a module-level definition or another import"},
	MOD016: {MOD016, "module", "namespace", "Re-export cycle (export import chain returns to itself)"},
	MOD017: {MOD017, "module", "structure", "Top-level expression in a module (a file with declarations)"},
	MOD018: {MOD018, "module", "structure", "Import of a script (a file whose top level evaluates an expression)"},
	MOD019: {MOD019, "module", "package", "Package checkpoint missing from the store"},
	MOD020: {MOD020, "module", "package", "Package checkpoint corrupt (altered, no metadata, or a pinned dependency gone)"},
	MOD021: {MOD021, "module", "package", "pkg checkpoint: a path dependency would resolve live"},
	MOD022: {MOD022, "module", "structure", "Multiple top-level expressions in a script"},

	// Extern errors
	EXT004: {EXT004, "elaborate", "removed", "extern func is not supported (the Go emitter that implemented it was removed)"},

	// Bytecode errors
	BC001: {BC001, "bytecode", "coverage", "Function is evaluator-only under --strict-bytecode"},

	// Contract errors
	CTR004: {CTR004, "runtime", "contract", "--verify-contracts was not enforced on the bytecode VM (before v1.7.0)"},

	// Loader errors
	LDR001: {LDR001, "loader", "resolution", "Module not found"},
	LDR002: {LDR002, "loader", "dependency", "Circular dependency"},
	LDR003: {LDR003, "loader", "namespace", "Duplicate module"},
	LDR004: {LDR004, "loader", "resolution", "Import not exported"},
	LDR005: {LDR005, "loader", "resolution", "Ambiguous import"},
	LDR006: {LDR006, "loader", "resolution", "Import from an undeclared package"},

	// Import errors
	IMP001: {IMP001, "import", "syntax", "Invalid import syntax"},
	IMP002: {IMP002, "import", "resolution", "Module not found"},
	IMP003: {IMP003, "import", "dependency", "Cyclic import"},
	IMP004: {IMP004, "import", "syntax", "Invalid selective import"},
	IMP005: {IMP005, "import", "validation", "Non-module import"},
	IMP010: {IMP010, "import", "feature", "Unknown import form"},
	IMP011: {IMP011, "import", "resolution", "Unknown symbol in import"},
	IMP012: {IMP012, "import", "namespace", "Duplicate binding from import"},

	// Desugar errors
	DSG001: {DSG001, "desugar", "transform", "Invalid desugaring"},
	DSG002: {DSG002, "desugar", "scope", "Alpha-renaming conflict"},
	DSG003: {DSG003, "desugar", "recursion", "Invalid recursive binding"},
	DSG010: {DSG010, "desugar", "purity", "Pure func calls effectful (warning)"},

	// Type checking errors
	TC001: {TC001, "typecheck", "type", "Type mismatch"},
	TC002: {TC002, "typecheck", "scope", "Unbound variable"},
	TC003: {TC003, "typecheck", "constraint", "Constraint solving failed"},
	TC004: {TC004, "typecheck", "unification", "Occurs check failed"},
	TC005: {TC005, "typecheck", "kind", "Kind mismatch"},
	TC006: {TC006, "typecheck", "annotation", "Missing type annotation"},
	TC007: {TC007, "typecheck", "defaulting", "Defaulting ambiguity"},
	TC008: {TC008, "typecheck", "recursion", "Non-terminating type"},
	TC009: {TC009, "typecheck", "effect", "Effect constraint violated"},
	TC010: {TC010, "typecheck", "instance", "Missing type class instance"},

	// Elaboration errors
	ELB001: {ELB001, "elaborate", "structure", "Invalid AST structure"},
	ELB002: {ELB002, "elaborate", "dictionary", "Dictionary resolution failed"},
	ELB003: {ELB003, "elaborate", "transform", "ANF transformation error"},
	ELB004: {ELB004, "elaborate", "pattern", "Non-exhaustive pattern"},
	ELB005: {ELB005, "elaborate", "validation", "Invalid Core AST"},
	ELB006: {ELB006, "elaborate", "normalize", "ANF normalization failed"},

	// Linking errors
	LNK001: {LNK001, "link", "instance", "Missing dictionary instance"},
	LNK002: {LNK002, "link", "instance", "Ambiguous instance"},
	LNK003: {LNK003, "link", "module", "Module not found"},
	LNK004: {LNK004, "link", "dependency", "Circular dependency"},
	LNK005: {LNK005, "link", "version", "Version mismatch"},

	// Evaluation errors
	EVA001: {EVA001, "eval", "scope", "Unbound variable"},
	EVA002: {EVA002, "eval", "pattern", "Pattern match failure"},
	EVA003: {EVA003, "eval", "type", "Type assertion failed"},
	EVA004: {EVA004, "eval", "effect", "Missing capability"},
	EVA005: {EVA005, "eval", "recursion", "Infinite recursion"},

	// Runtime errors
	RT001: {RT001, "runtime", "arithmetic", "Division by zero"},
	RT002: {RT002, "runtime", "pattern", "Pattern match failure"},
	RT003: {RT003, "runtime", "bounds", "Index out of bounds"},
	RT004: {RT004, "runtime", "null", "Null pointer"},
	RT005: {RT005, "runtime", "stack", "Stack overflow"},
	RT006: {RT006, "runtime", "type", "Type assertion failed"},
	RT007: {RT007, "runtime", "memory", "Out of memory"},
	RT008: {RT008, "runtime", "timeout", "Timeout exceeded"},
	RT009: {RT009, "runtime", "cycle", "Value initialization cycle detected"},
	RT010: {RT010, "runtime", "unreachable", "unreachable(msg) was evaluated"},
}

// GetErrorInfo returns information about an error code
func GetErrorInfo(code string) (ErrorInfo, bool) {
	info, exists := ErrorRegistry[code]
	return info, exists
}

// IsParserError checks if the error code is a parser error
func IsParserError(code string) bool {
	info, exists := GetErrorInfo(code)
	return exists && info.Phase == "parser"
}

// IsModuleError checks if the error code is a module error
func IsModuleError(code string) bool {
	info, exists := GetErrorInfo(code)
	return exists && info.Phase == "module"
}

// IsLoaderError checks if the error code is a loader error
func IsLoaderError(code string) bool {
	info, exists := GetErrorInfo(code)
	return exists && info.Phase == "loader"
}

// IsTypeError checks if the error code is a type checking error
func IsTypeError(code string) bool {
	info, exists := GetErrorInfo(code)
	return exists && info.Phase == "typecheck"
}

// IsRuntimeError checks if the error code is a runtime error
func IsRuntimeError(code string) bool {
	info, exists := GetErrorInfo(code)
	return exists && (info.Phase == "runtime" || info.Phase == "eval")
}

// IsImportError checks if the error code is an import error
func IsImportError(code string) bool {
	info, exists := GetErrorInfo(code)
	return exists && info.Phase == "import"
}

// IsDesugarError checks if the error code is a desugaring error
func IsDesugarError(code string) bool {
	info, exists := GetErrorInfo(code)
	return exists && info.Phase == "desugar"
}

// IsElaborationError checks if the error code is an elaboration error
func IsElaborationError(code string) bool {
	info, exists := GetErrorInfo(code)
	return exists && info.Phase == "elaborate"
}

// IsLinkError checks if the error code is a linking error
func IsLinkError(code string) bool {
	info, exists := GetErrorInfo(code)
	return exists && info.Phase == "link"
}
