package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/sunholo-data/ailang/internal/builtins"
)

var doctorManagedAgentsHook func()

// runDoctor implements `ailang doctor <subcommand>` commands.
func runDoctor() {
	subcommand := ""
	if flag.NArg() >= 2 {
		subcommand = flag.Arg(1)
	}

	switch subcommand {
	case "builtins":
		// fall through to existing builtins-validation logic below
	case "managed_agents", "managed-agents":
		if doctorManagedAgentsHook != nil {
			doctorManagedAgentsHook()
			return
		}
		fmt.Fprintln(os.Stderr, "ailang doctor managed_agents: requires ailang-ops (not linked in -tags ailang_lang build)")
		os.Exit(2)
	case "memory":
		runDoctorMemory()
		return
	default:
		fmt.Println("Usage: ailang doctor <subcommand>")
		fmt.Println()
		fmt.Println("Available subcommands:")
		fmt.Println("  builtins         Validate the builtin function registry")
		fmt.Println("  managed_agents   Check ADC for the Vertex AI Managed Agents API")
		fmt.Println("  memory           Show the memory controls a run would resolve (limit, source, GOGC)")
		os.Exit(1)
	}

	// Validate builtins from new spec-based registry (M-DX1 complete in v0.3.10)
	errors := builtins.ValidateBuiltins()

	if len(errors) == 0 {
		fmt.Println("✅ All builtins are valid!")

		// Show stats
		stats := builtins.GetRegistryStats()
		fmt.Printf("\nRegistry Statistics:\n")
		fmt.Printf("  Total:      %d builtins\n", stats.Total)
		fmt.Printf("  Pure:       %d\n", stats.Pure)
		fmt.Printf("  Effectful:  %d\n", stats.Effect)
		fmt.Printf("\nBy Effect:\n")
		for effect, count := range stats.ByEffect {
			fmt.Printf("  %-10s %d\n", effect+":", count)
		}
		fmt.Printf("\nBy Module:\n")
		for module, count := range stats.ByModule {
			fmt.Printf("  %-20s %d\n", module+":", count)
		}
		return
	}

	// Report errors
	errorCount := 0
	warningCount := 0
	for _, err := range errors {
		if err.Severity == "error" {
			errorCount++
		} else {
			warningCount++
		}
	}

	fmt.Printf("❌ Found %d errors, %d warnings\n\n", errorCount, warningCount)

	for i, err := range errors {
		icon := "⚠️"
		if err.Severity == "error" {
			icon = "❌"
		}

		fmt.Printf("%d. %s %s: %s\n", i+1, icon, err.Builtin, err.Message)
		fmt.Printf("   Location: %s\n", err.Location)
		fmt.Printf("   Fix: %s\n", err.Fix)
		fmt.Println()
	}

	// Exit with error if any errors found
	if errorCount > 0 {
		os.Exit(1)
	}
}
