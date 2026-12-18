package main

import (
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/stdlibroot"
)

// moduleDoc represents documentation for a stdlib module
type moduleDoc struct {
	Name        string      // e.g., "std/io"
	Description string      // First meaningful header line (one-liner for --list)
	Header      []string    // Whole header block minus the file-name line — the module page shows it all
	Types       []typeDoc   // Exported type declarations
	Exports     []exportDoc // Exported functions
	Examples    []string    // Usage examples from comments
	FileName    string      // Slash path of the .ail file inside the stdlib root
}

// exportDoc represents an exported function
type exportDoc struct {
	Name      string // Function name
	Signature string // Full signature line
	DocLine   string // Comment line above export
}

// typeDoc represents an exported type declaration (record or sum type).
// The shape of a returned record is often the single most important thing a
// caller needs — `std/process.exec` is useless without knowing ProcessOutput
// has .stdout/.stderr/.exitCode and that .stdout is bytes, not string.
type typeDoc struct {
	Name    string   // Type name, e.g. "ProcessOutput"
	Decl    []string // Declaration lines, as written (multi-line shapes preserved)
	DocLine string   // Summary line from the comment block above
}

// docsCommand implements `ailang docs` command
func docsCommand() {
	// Check for subcommands first
	args := flag.Args()[1:]
	if len(args) == 1 && args[0] == "package-authoring" {
		fmt.Print(packageAuthoringGuide)
		return
	}
	if len(args) > 0 && args[0] == "search" {
		docsSearchCommand(args[1:])
		return
	}
	if len(args) > 0 && args[0] == "embed-warmup" {
		docsEmbedWarmupCommand(args[1:])
		return
	}

	// Parse subcommand flags (interleaved so `ailang docs pkg/v/n --all-functions`
	// and `ailang docs std/io --examples` work regardless of flag position).
	docsFlags := flag.NewFlagSet("docs", flag.ExitOnError)
	listFlag := docsFlags.Bool("list", false, "List all available stdlib modules")
	examplesFlag := docsFlags.Bool("examples", false, "Show usage examples")
	allFunctionsFlag := docsFlags.Bool("all-functions", false, "Dump every stdlib export (module.func: sig -- doc), one grep-able line each")
	signaturesFlag := docsFlags.Bool("signatures", false, "Dump every exported module's interface for a package target")
	helpFlag := docsFlags.Bool("help", false, "Show help for docs command")

	positional, err := parseInterleaved(docsFlags, args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		os.Exit(1)
	}

	if *helpFlag {
		printDocsHelp()
		return
	}

	// `ailang docs pkg/<vendor>/<name>/<module>` or `ailang docs <vendor>/<name>/<module>`
	// (or `<vendor>/<name> --signatures`): the package twin of `ailang docs std/x`,
	// served by the same code as `ailang pkg docs` (M-PKG-PARALLEL-AGENTS C7).
	if len(positional) > 0 && isPkgDocsTarget(positional[0], *signaturesFlag) {
		cwd, err := os.Getwd()
		if err == nil {
			err = runPkgModuleDocs(os.Stdout, cwd, positional[0], *allFunctionsFlag || *signaturesFlag)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
			os.Exit(1)
		}
		return
	}

	// `ailang docs prelude` needs no stdlib files: the prelude is not a
	// std/*.ail file — it is rendered from live mechanisms (loader
	// implicit-import accessors + pipeline.InjectPrelude). It is handled before
	// the stdlib root is resolved so it works everywhere. With --all-functions a
	// trailing "prelude" is a filter, and --list ignores positionals.
	if !*allFunctionsFlag && !*listFlag {
		if len(positional) == 0 {
			printDocsHelp()
			return
		}
		if positional[0] == "prelude" {
			renderPreludeDocs()
			return
		}
	}

	// The one stdlib root every command uses (internal/stdlibroot): an explicit
	// AILANG_STDLIB_PATH, else ./std, the installed copies, and finally the
	// stdlib built into this binary — so this works from any directory. Only an
	// explicit AILANG_STDLIB_PATH that holds no stdlib fails, naming what it tried.
	root, err := stdlibroot.Resolve("")
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		os.Exit(1)
	}
	stdlib := root.FS

	// All-functions mode: one grep-able line per stdlib export (+ prelude),
	// deterministic order, signatures rendered from the AST. Handled before
	// --list and before the module-view positional so its optional trailing
	// positional (the filter) is not treated as a module name.
	if *allFunctionsFlag {
		filter := ""
		if len(positional) > 0 {
			filter = positional[0]
		}
		allFunctionsCommand(stdlib, filter)
		return
	}

	// List mode
	if *listFlag {
		listModules(stdlib)
		return
	}

	// View specific module
	showModuleDocs(stdlib, positional[0], *examplesFlag)
}

// isPkgDocsTarget reports whether a positional `ailang docs` argument names a
// package or package module rather than a stdlib module.
func isPkgDocsTarget(arg string, signaturesFlag bool) bool {
	if strings.HasPrefix(arg, "pkg/") {
		return true
	}
	if strings.HasPrefix(arg, "std/") {
		return false
	}
	slashes := strings.Count(arg, "/")
	if slashes >= 2 {
		return true
	}
	return signaturesFlag && slashes == 1
}

// listModules lists all available stdlib modules
func listModules(stdlib fs.FS) {
	modules := discoverModules(stdlib)

	fmt.Println("Available stdlib modules:")
	fmt.Println()

	for _, mod := range modules {
		desc := mod.Description
		if len(desc) > 60 {
			desc = desc[:57] + "..."
		}
		fmt.Printf("  %-14s %s\n", mod.Name, desc)
	}

	fmt.Println()
	fmt.Printf("Use 'ailang docs <module>' for details (e.g., ailang docs std/io)\n")
	fmt.Printf("Use 'ailang docs prelude' for functions available without import (entry modules)\n")
	fmt.Printf("Use 'ailang docs --all-functions [filter]' to dump every stdlib export (grep-able)\n")
}

// discoverModules finds all top-level stdlib modules of a stdlib root.
func discoverModules(stdlib fs.FS) []moduleDoc {
	var modules []moduleDoc

	entries, err := fs.ReadDir(stdlib, ".")
	if err != nil {
		return modules
	}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".ail") {
			continue
		}

		mod := parseModuleFile(stdlib, entry.Name())
		if mod.Name != "" {
			modules = append(modules, mod)
		}
	}

	// Sort by name
	sort.Slice(modules, func(i, j int) bool {
		return modules[i].Name < modules[j].Name
	})

	return modules
}

// parseModuleFile parses a stdlib .ail file for documentation.
//
// Reads the whole file up front and scans by index: both the multi-line
// `export func` signature and the multi-line `export type` declaration need
// to look ahead, and a bufio.Scanner can only over-read.
func parseModuleFile(stdlib fs.FS, fileName string) moduleDoc {
	data, err := fs.ReadFile(stdlib, fileName)
	if err != nil {
		return moduleDoc{}
	}

	mod := moduleDoc{FileName: fileName}
	lines := strings.Split(string(data), "\n")

	var headerComments []string
	var currentDoc string
	inHeaderBlock := true
	exampleBlock := false
	var examples []string

	// Regex patterns
	moduleRe := regexp.MustCompile(`^module\s+(std/\w+)`)
	exportFuncRe := regexp.MustCompile(`^export\s+(?:pure\s+)?func\s+(\w+)`)
	// Match both short form (export func f(x) = ...) and block form (export func f(x) -> T { ... })
	exportSigRe := regexp.MustCompile(`^export\s+(?:pure\s+)?func\s+\w+\s*(?:\[[^\]]+\])?\s*\([^)]*\)(?:\s*->\s*[^{=]+)?`)
	exportTypeRe := regexp.MustCompile(`^export\s+type\s+(\w+)`)

	for i := 0; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])

		// Track example blocks
		if strings.Contains(trimmed, "Usage:") || strings.Contains(trimmed, "Example") {
			exampleBlock = true
		}

		// Collect header comments (module description)
		if inHeaderBlock && strings.HasPrefix(trimmed, "--") {
			comment := strings.TrimSpace(strings.TrimPrefix(trimmed, "--"))
			headerComments = append(headerComments, comment)

			if exampleBlock && comment != "" && !strings.HasPrefix(comment, "=") {
				examples = append(examples, comment)
			}
			continue
		}

		// Module declaration
		if match := moduleRe.FindStringSubmatch(trimmed); match != nil {
			mod.Name = match[1]
			inHeaderBlock = false
			exampleBlock = false

			// Build description from header comments
			if len(headerComments) > 0 {
				// Skip file name comment (e.g., "-- std/io.ail")
				for _, c := range headerComments {
					if c != "" && !strings.HasPrefix(c, "std/") && !strings.HasPrefix(c, "=") {
						mod.Description = c
						break
					}
				}
				// The rest of the header is the part a reader actually needs
				// — security flags, completion semantics, "use std/io.exit to
				// set THIS program's exit code". Showing only the first line
				// hid all of it, so std/process read as if exit lived nowhere.
				for _, c := range headerComments {
					if strings.HasPrefix(c, "std/") && strings.HasSuffix(c, ".ail") || strings.HasPrefix(c, "std/") && strings.Contains(c, " - ") {
						continue
					}
					mod.Header = append(mod.Header, c)
				}
				for len(mod.Header) > 0 && mod.Header[0] == "" {
					mod.Header = mod.Header[1:]
				}
				for len(mod.Header) > 0 && mod.Header[len(mod.Header)-1] == "" {
					mod.Header = mod.Header[:len(mod.Header)-1]
				}
			}
			continue
		}

		// Documentation comment before an export.
		//
		// The FIRST meaningful line of the contiguous comment block is the
		// summary. Taking the last line instead — which this did until the
		// std/process report — makes the description whatever the block
		// happened to end on: `exec` documented itself as "}", the closing
		// brace of the `match` in its own example, and `spawnProcess`
		// documented itself as a call to `closeProcessStdin`.
		if strings.HasPrefix(trimmed, "--") {
			comment := strings.TrimSpace(strings.TrimPrefix(trimmed, "--"))
			if currentDoc == "" && isSummaryLine(comment) {
				currentDoc = comment
			}
			continue
		}

		// An annotation (@experimental, @deprecated("x"), @verify(...)) sits
		// between an export's doc comment and its declaration; it must not
		// end the pending comment block. The marks themselves are read from
		// the parsed declaration (docs_tiers.go), not from this line.
		if strings.HasPrefix(trimmed, "@") {
			continue
		}

		// A blank line ends a comment block, so a section banner cannot leak
		// its text onto the next export.
		if trimmed == "" {
			currentDoc = ""
			continue
		}

		// Exported type declaration. The shape of a returned record is often
		// the one thing a caller cannot proceed without: `exec` is unusable
		// without knowing ProcessOutput carries .stdout/.stderr/.exitCode and
		// that .stdout is bytes rather than string.
		if match := exportTypeRe.FindStringSubmatch(trimmed); match != nil {
			decl := []string{trimmed}
			for typeDeclContinues(decl, lines, i+1) {
				i++
				decl = append(decl, strings.TrimSpace(lines[i]))
			}
			mod.Types = append(mod.Types, typeDoc{
				Name:    match[1],
				Decl:    decl,
				DocLine: currentDoc,
			})
			currentDoc = ""
			continue
		}

		// Export declaration
		if match := exportFuncRe.FindStringSubmatch(trimmed); match != nil {
			funcName := match[1]

			// Join continuation lines for multi-line declarations
			// (e.g., params spanning multiple lines)
			fullLine := trimmed
			for strings.Count(fullLine, "(") > strings.Count(fullLine, ")") {
				if i+1 >= len(lines) {
					break
				}
				i++
				fullLine += " " + strings.TrimSpace(lines[i])
			}

			// Extract full signature from joined line
			sig := ""
			if sigMatch := exportSigRe.FindString(fullLine); sigMatch != "" {
				sig = sigMatch
			}

			mod.Exports = append(mod.Exports, exportDoc{
				Name:      funcName,
				Signature: sig,
				DocLine:   currentDoc,
			})
			currentDoc = ""
			continue
		}

		// Any other code line ends the pending comment block.
		currentDoc = ""
	}

	mod.Examples = examples
	return mod
}

// isSummaryLine reports whether a comment line can serve as an export summary.
// Section banners ("-- =====") and blank comment lines cannot.
func isSummaryLine(c string) bool {
	if c == "" {
		return false
	}
	return strings.Trim(c, "=-") != ""
}

// typeDeclContinues reports whether lines[next] belongs to the `export type`
// declaration accumulated so far. Records continue while a brace is unbalanced;
// sum types continue while the following line opens with `|`.
func typeDeclContinues(decl []string, lines []string, next int) bool {
	if next >= len(lines) {
		return false
	}
	joined := strings.Join(decl, " ")
	if strings.Count(joined, "{") > strings.Count(joined, "}") {
		return true
	}
	return strings.HasPrefix(strings.TrimSpace(lines[next]), "|")
}

// showModuleDocs displays documentation for a specific module
func showModuleDocs(stdlib fs.FS, moduleName string, showExamples bool) {
	// Normalize module name (allow both "std/io" and "io")
	if !strings.HasPrefix(moduleName, "std/") {
		moduleName = "std/" + moduleName
	}

	// Find the file
	fileName := strings.TrimPrefix(moduleName, "std/") + ".ail"

	if _, err := fs.Stat(stdlib, fileName); err != nil {
		fmt.Fprintf(os.Stderr, "%s: module '%s' not found\n", red("Error"), moduleName)
		fmt.Fprintf(os.Stderr, "\nUse 'ailang docs --list' to see available modules\n")
		os.Exit(1)
	}

	mod := parseModuleFile(stdlib, fileName)

	// Signatures are rendered from the AST (fixes V16: the exportSigRe regex
	// truncated effect rows at `{`, so `now() -> int ! {Clock}` printed as
	// `now() -> int ! `). A parse failure fails loudly — stdlib must always
	// parse (CI's contract). The regex-derived exp.Signature is kept only as a
	// fallback should the AST somehow lack an export.
	astSigs, _, err := parseExportSignatures(stdlib, fileName)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		os.Exit(1)
	}
	marks, modTier, err := parseExportMarks(stdlib, fileName)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		os.Exit(1)
	}

	// Print module header
	fmt.Printf("# %s\n", mod.Name)
	if modTier != "" {
		fmt.Printf("Tier: %s (see docs/reference/stability)\n", modTier)
	}
	if len(mod.Header) > 0 {
		for _, line := range mod.Header {
			fmt.Println(line)
		}
	} else if mod.Description != "" {
		fmt.Printf("%s\n", mod.Description)
	}
	fmt.Println()

	// Print exported types before the functions that return them: a caller
	// reading `exec(...) -> Result[ProcessOutput, ProcessError]` needs the
	// shape of ProcessOutput to do anything with the result.
	if len(mod.Types) > 0 {
		fmt.Println("## Types")
		fmt.Println()
		for _, t := range mod.Types {
			if t.DocLine != "" {
				fmt.Printf("  %s\n", dim(t.DocLine))
			}
			for j, d := range t.Decl {
				if j == 0 || d == "}" {
					fmt.Printf("  %s\n", d)
				} else {
					fmt.Printf("    %s\n", d)
				}
			}
			fmt.Println()
		}
	}

	// Print exports
	if len(mod.Exports) > 0 {
		fmt.Println("## Exports")
		fmt.Println()

		for _, exp := range mod.Exports {
			// Prefer the AST-rendered signature (full effect rows); fall back to
			// the regex signature only if the AST is missing this export.
			sig, ok := astSigs[exp.Name]
			if !ok {
				sig = formatExportSignature(exp.Signature)
			}
			if tag := marks[exp.Name].tag(modTier); tag != "" {
				sig += "  " + tag
			}
			fmt.Printf("  %s\n", sig)
			if exp.DocLine != "" {
				fmt.Printf("    %s\n", exp.DocLine)
			}
			fmt.Println()
		}
	}

	// Print usage hint
	fmt.Println("## Usage")
	fmt.Println()
	shortName := strings.TrimPrefix(mod.Name, "std/")
	if len(mod.Exports) > 0 {
		// Show first export name
		firstExport := mod.Exports[0].Name
		fmt.Printf("  import %s (%s)\n", mod.Name, firstExport)
	}
	fmt.Printf("  -- or --\n")
	fmt.Printf("  import %s as %s\n", mod.Name, capitalize(shortName))

	// Print examples if requested
	if showExamples && len(mod.Examples) > 0 {
		fmt.Println()
		fmt.Println("## Examples")
		fmt.Println()
		for _, ex := range mod.Examples {
			fmt.Printf("  %s\n", ex)
		}
	}

	// Print a "Try it" section of registered runnable examples that import this
	// module (additive; only when --examples is passed).
	if showExamples {
		printTryItSection(mod.Name)
	}
}

// printTryItSection prints registered runnable examples that import moduleName
// (e.g. "std/gzip"), read from examples/manifest.json's `modules` field. It
// reuses loadExamplesManifest -> findExamplesDir resolution, so it works both
// in-repo and from an installed binary (AILANG_EXAMPLES / ~/.ailang/examples).
//
// Behavior is never silently identical to flagless output:
//   - resolution failure -> prints the explicit findExamplesDir error as a note
//     under the doc (the doc is still shown above);
//   - no matches -> says so explicitly.
func printTryItSection(moduleName string) {
	fmt.Println()
	fmt.Println("## Try it")
	fmt.Println()

	m, err := loadExamplesManifest()
	if err != nil {
		// Explicit note, never a silent fallback (see findExamplesDir error text).
		fmt.Printf("  (could not load registered examples: %v)\n", err)
		return
	}

	var matches []ExampleEntry
	for _, e := range m.Examples {
		if e.Status != "working" {
			continue
		}
		for _, mod := range e.Modules {
			if mod == moduleName {
				matches = append(matches, e)
				break
			}
		}
	}

	if len(matches) == 0 {
		fmt.Printf("  No registered examples import %s yet\n", moduleName)
		return
	}

	// Deterministic order.
	sort.Slice(matches, func(i, j int) bool { return matches[i].Path < matches[j].Path })

	shown := 0
	for _, e := range matches {
		if shown >= 3 {
			break
		}
		path := exampleRunPath(e.Path)
		desc := e.Description
		if desc != "" {
			fmt.Printf("  %s — %s\n", path, desc)
		} else {
			fmt.Printf("  %s\n", path)
		}
		fmt.Printf("    ailang run %s\n", path)
		shown++
	}
	if len(matches) > shown {
		short := strings.TrimPrefix(moduleName, "std/")
		fmt.Printf("\n  (%d more: ailang examples search %s)\n", len(matches)-shown, short)
	}
}

// exampleRunPath normalizes a manifest entry path to a `examples/...`-rooted
// path suitable for `ailang run`. Legacy bare-name entries live under runnable/.
// Always slash-form: this is a display/run-command string, and `ailang run`
// accepts slash paths on every platform (Windows renders backslashes otherwise).
func exampleRunPath(entryPath string) string {
	if strings.HasPrefix(entryPath, "runnable/") ||
		strings.HasPrefix(entryPath, "experimental/") ||
		strings.Contains(entryPath, "/") {
		return filepath.ToSlash(filepath.Join("examples", entryPath))
	}
	return filepath.ToSlash(filepath.Join("examples", "runnable", entryPath))
}

// formatExportSignature formats an export signature for display
func formatExportSignature(sig string) string {
	// Remove "export" and "pure" keywords, keep just the function signature
	sig = strings.TrimPrefix(sig, "export ")
	sig = strings.TrimPrefix(sig, "pure ")
	sig = strings.TrimPrefix(sig, "func ")
	return sig
}

// printDocsHelp prints help for docs command
func printDocsHelp() {
	fmt.Println("Usage: ailang docs [options] [module]")
	fmt.Println()
	fmt.Println("Show documentation for AILANG stdlib modules.")
	fmt.Println("  ailang docs package-authoring  Offline package style, evidence and publishing guide")
	fmt.Println()
	fmt.Println("Options:")
	fmt.Println("  --list             List all available stdlib modules")
	fmt.Println("  --all-functions    Dump every stdlib export (module.func: sig -- doc),")
	fmt.Println("                     one grep-able line each. Optional trailing positional")
	fmt.Println("                     filters case-insensitively over the full line.")
	fmt.Println("  --signatures       Dump every exported module's interface for a package target")
	fmt.Println("  --examples         Also print a 'Try it' section of registered runnable")
	fmt.Println("                     examples that import the module (with run commands)")
	fmt.Println("  --help             Show this help message")
	fmt.Println()
	fmt.Println("Examples:")
	fmt.Println("  ailang docs --list                    List all modules")
	fmt.Println("  ailang docs --all-functions           Dump every stdlib export")
	fmt.Println("  ailang docs --all-functions timestamp Filter exports by substring")
	fmt.Println("  ailang docs prelude                   Functions available without import")
	fmt.Println("  ailang docs std/io                    Show std/io documentation")
	fmt.Println("  ailang docs io                        Short form (same as std/io)")
	fmt.Println("  ailang docs --examples gzip           Show std/gzip docs + runnable examples")
	fmt.Println("  ailang docs pkg/vendor/name/module    A package module's interface, at the")
	fmt.Println("                                        version your ailang.lock pins (= ailang pkg docs)")
	fmt.Println("  ailang docs vendor/name/module        Short form for a package module")
	fmt.Println("  ailang docs vendor/name --signatures  Dump every exported module of a package")
}

// capitalize makes the first letter uppercase.
func capitalize(s string) string {
	if len(s) == 0 {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
