package pi

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/pkg/executor"
)

// microragExtension is the extension `--microrag on` works through.
const microragExtension = "microrag-context"

// evalExtraNames lists the machine extensions this eval switched on by name.
// An explicit μRAG "on" counts as naming its extension; without that, the ON
// arm of a μRAG comparison would run without μRAG. Nil outside evals.
func evalExtraNames(task *executor.Task) ([]string, error) {
	if task == nil || !task.EvalRun {
		return nil, nil
	}
	names, err := executor.EvalExtras("pi")
	if err != nil {
		return nil, err
	}
	micro, ok := task.ExtraEnv[config.EnvMicroRAGEnabled]
	if !ok {
		micro = config.MicroRAGEnabled()
	}
	switch strings.ToLower(strings.TrimSpace(micro)) {
	case "1", "true", "on", "yes", "enabled":
		if !task.MinimalHarnessContext && !slices.Contains(names, microragExtension) {
			names = append(names, microragExtension)
			slices.Sort(names)
		}
	}
	return names, nil
}

// evalExtensionArgs keeps the machine's own extensions out of an eval and loads
// only the ones named in AILANG_EVAL_EXTRAS. so far holds the arguments built
// already: a lane that turned discovery off itself is not given the flag twice.
//
// Measured on the rig 2026-12-28 with pi 0.85.1: an ordinary eval gave the model
// 12 tools beyond read/bash/edit/write, among them web_search, web_fetch,
// ailang_check and examples_search. --approve keeps the workspace trusted, which
// the machine's workspace-trust extension did until now (see isolationArgs).
//
// Pi eval baseline boundary: 2026-12-28.
func evalExtensionArgs(task *executor.Task, soFar []string) ([]string, error) {
	if task == nil || !task.EvalRun {
		return nil, nil
	}
	names, err := evalExtraNames(task)
	if err != nil {
		return nil, err
	}
	var args []string
	if !slices.Contains(soFar, "--no-extensions") {
		args = append(args, "--no-extensions", "--approve")
	}
	for _, name := range names {
		path, err := installedExtension(name)
		if err != nil {
			return nil, err
		}
		args = append(args, "-e", path)
	}
	return args, nil
}

// installedExtension finds an extension by name: a file in pi's extensions
// folder, or a package pi installed from npm.
func installedExtension(name string) (string, error) {
	models := piModelsPath(os.Environ())
	if models == "" {
		return "", fmt.Errorf("pi: cannot find the pi agent folder to load eval extra %q", name)
	}
	dir := filepath.Dir(models)
	candidates := []string{
		filepath.Join(dir, "extensions", name+".ts"),
		filepath.Join(dir, "npm", "node_modules", filepath.FromSlash(name)),
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("pi: eval extra %q is not installed (looked for %s)", name, strings.Join(candidates, " and "))
}
