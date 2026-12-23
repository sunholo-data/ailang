package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/executor"
	_ "github.com/sunholo-data/ailang/internal/ops/executor/managed_agents"
)

// RunDoctorManagedAgents verifies the Vertex AI Managed Agents API is reachable
// via Application Default Credentials. Wired into cmd/ailang via ops_default.go.
func RunDoctorManagedAgents() {
	jsonOutput := false
	for _, arg := range flag.Args()[2:] {
		if arg == "--format=json" || arg == "-format=json" {
			jsonOutput = true
		}
	}

	type doctorResult struct {
		OK          bool   `json:"ok"`
		Subcommand  string `json:"subcommand"`
		Executor    string `json:"executor"`
		Detail      string `json:"detail"`
		ErrorString string `json:"error,omitempty"`
	}

	emit := func(r doctorResult) {
		if jsonOutput {
			enc := json.NewEncoder(os.Stdout)
			enc.SetEscapeHTML(false)
			_ = enc.Encode(r)
			return
		}
		if r.OK {
			fmt.Printf("✅ %s: %s\n", r.Executor, r.Detail)
		} else {
			fmt.Printf("❌ %s: %s\n", r.Executor, r.Detail)
			if r.ErrorString != "" {
				fmt.Printf("   %s\n", r.ErrorString)
			}
			fmt.Println()
			fmt.Println("Likely fixes:")
			fmt.Println("  1. Run: gcloud auth application-default login")
			fmt.Println("  2. Verify: gcloud auth application-default print-access-token")
			fmt.Println("  3. Ensure GOOGLE_CLOUD_PROJECT is set (or use a models.yml entry with gcp_project)")
		}
	}

	factory := executor.GlobalFactory()
	exec, err := factory.GetExecutor("managed_agents")
	if err != nil {
		emit(doctorResult{
			OK:          false,
			Subcommand:  "managed_agents",
			Executor:    "managed_agents",
			Detail:      "executor not registered in factory",
			ErrorString: err.Error(),
		})
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := exec.HealthCheck(ctx); err != nil {
		emit(doctorResult{
			OK:          false,
			Subcommand:  "managed_agents",
			Executor:    exec.Name(),
			Detail:      "ADC health check failed",
			ErrorString: err.Error(),
		})
		os.Exit(1)
	}

	emit(doctorResult{
		OK:         true,
		Subcommand: "managed_agents",
		Executor:   exec.Name(),
		Detail:     "ADC token acquired; ready for Vertex Managed Agents API calls",
	})
}
