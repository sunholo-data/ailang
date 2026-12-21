//go:build !ailang_lang

package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/ops/coordinator"
	"github.com/sunholo-data/ailang/internal/ops/executor"
)

// childGitAppAPIBase is the GitHub REST root the read-only app mints against;
// a variable so tests can point it at a fake.
var childGitAppAPIBase = "https://api.github.com"

// childGitAppMintTimeout bounds the two mint calls: a slow GitHub must fail
// the dispatch, not hang the job.
const childGitAppMintTimeout = 30 * time.Second

// childReadToken is read mode's token for repoURL. With AILANG_CHILD_GIT_APP_ID
// set it is minted per task by that app, for this repository and contents:read
// only; otherwise it is AILANG_CHILD_GIT_READ_TOKEN. Every failure is an
// ineligible_child_credential refusal: there is no fallback from a failed mint
// to the static token, and none from either to GITHUB_TOKEN.
func childReadToken(repoURL string) (string, error) {
	refuse := func(format string, args ...any) error {
		return &coordinator.IntentRefusal{Code: "ineligible_child_credential", Detail: fmt.Sprintf(format, args...)}
	}
	appID := config.ChildGitAppID()
	if appID == "" {
		if t := config.ChildGitReadToken(); t != "" {
			return t, nil
		}
		return "", refuse("%s=read but neither %s nor %s is set; the child is never given GITHUB_TOKEN instead",
			config.EnvChildGitCredentials, config.EnvChildGitAppID, config.EnvChildGitReadToken)
	}
	key, err := executor.ParseGitHubAppKey(config.ChildGitAppKey())
	if err != nil {
		return "", refuse("%s is set but %s is unusable: %v", config.EnvChildGitAppID, config.EnvChildGitAppKey, err)
	}
	host, owner, name, ok := executor.GitHubRepoCoordinates(repoURL)
	if !ok || host != "github.com" {
		return "", refuse("the read-only app mints for github.com repositories only, not %q", repoURL)
	}
	m := &executor.GitHubAppMinter{
		Issuer:  appID,
		Key:     key,
		APIBase: childGitAppAPIBase,
		Client:  &http.Client{Timeout: childGitAppMintTimeout},
	}
	ctx, cancel := context.WithTimeout(context.Background(), childGitAppMintTimeout)
	defer cancel()
	token, expires, err := m.MintRepoReadToken(ctx, owner, name)
	if errors.Is(err, executor.ErrAppNotInstalled) {
		return "", refuse("GitHub App %s is not installed on %s/%s: install it there, or this agent cannot read its repository", appID, owner, name)
	}
	if err != nil {
		return "", refuse("minting a read token for %s/%s: %v", owner, name, err)
	}
	fmt.Printf("execute-job: child read token minted by app %s for %s/%s (contents:read, expires %s)\n",
		appID, owner, name, expires.UTC().Format(time.RFC3339))
	return token, nil
}
