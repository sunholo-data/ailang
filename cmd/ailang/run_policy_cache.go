package main

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/pkg/policy"
)

// startPolicyWorker allocates only after the caller has set up all pipes
// and registered the worker lifetime. The caller sets cmd.Env (workerEnv with
// no default cache) before runlife.Prepare appends its lifetime metadata, so
// the private cache is APPENDED here rather than replacing the environment;
// start is the lifetime's admission (cmd.Start + AfterStart). Its errors are
// safe to pass to refusePolicy, which exits without defers.
func startPolicyWorker(cmd *exec.Cmd, res *policy.Resolved, start func() error) (string, error) {
	var cache string
	if res.Restricted() && config.CacheDir() == "" {
		var err error
		cache, err = os.MkdirTemp("", "ailang-policy-cache-*")
		if err != nil {
			return "", fmt.Errorf("cannot create worker compile cache: %w", err)
		}
		if res.Root != "" && entryInsideSandbox(res.Root, cache) {
			_ = os.RemoveAll(cache)
			return "", fmt.Errorf("temporary compile cache is inside fs_sandbox; choose a TMPDIR outside the sandbox")
		}
	}
	if cmd.Env == nil {
		cmd.Env = workerEnv(res, "")
	}
	if cache != "" {
		// exec dedups by key, last wins: this overrides an empty operator value.
		cmd.Env = append(cmd.Env, "AILANG_CACHE_DIR="+cache)
	}
	if err := start(); err != nil {
		if cache != "" {
			_ = os.RemoveAll(cache)
		}
		return "", fmt.Errorf("cannot start the worker: %w", err)
	}
	return cache, nil
}

// cacheInsideSandbox resolves symbolic links as far as the path exists, so a
// missing leaf below one cannot hide an operator cache inside the sandbox.
func cacheInsideSandbox(root, path string) bool {
	_, inside := policy.RelInSandbox(root, path)
	return inside
}
