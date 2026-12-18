package runner

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/effects"
)

func TestSetupNetPrivateAllowlist_FlagsAndEnv(t *testing.T) {
	t.Run("CLI flags populate NetContext", func(t *testing.T) {
		t.Setenv(config.EnvNetAllowPrivateCIDRs, "")
		t.Setenv(config.EnvNetAllowPrivateHosts, "")
		ctx := effects.NewEffContext(nil)
		ctx.Grant(effects.NewCapability("Net"))
		err := SetupNet(ctx, NetOptions{
			AllowPrivateCIDRs: "10.20.0.0/16, fd12:3456::/32",
			AllowPrivateHosts: "*.privatelink.blob.core.windows.net, storage.internal",
		})
		if err != nil {
			t.Fatalf("SetupNet: %v", err)
		}
		if got := strings.Join(ctx.Net.AllowedPrivateCIDRs, ","); got != "10.20.0.0/16,fd12:3456::/32" {
			t.Errorf("AllowedPrivateCIDRs = %q", got)
		}
		if got := strings.Join(ctx.Net.AllowedPrivateHosts, ","); got != "*.privatelink.blob.core.windows.net,storage.internal" {
			t.Errorf("AllowedPrivateHosts = %q", got)
		}
	})

	t.Run("env fallback when flags unset", func(t *testing.T) {
		t.Setenv(config.EnvNetAllowPrivateCIDRs, "10.30.0.0/16")
		t.Setenv(config.EnvNetAllowPrivateHosts, "*.internal.example")
		ctx := effects.NewEffContext(nil)
		ctx.Grant(effects.NewCapability("Net"))
		if err := SetupNet(ctx, NetOptions{}); err != nil {
			t.Fatalf("SetupNet: %v", err)
		}
		if got := strings.Join(ctx.Net.AllowedPrivateCIDRs, ","); got != "10.30.0.0/16" {
			t.Errorf("AllowedPrivateCIDRs = %q", got)
		}
		if got := strings.Join(ctx.Net.AllowedPrivateHosts, ","); got != "*.internal.example" {
			t.Errorf("AllowedPrivateHosts = %q", got)
		}
	})

	t.Run("rejects malformed CIDR and host", func(t *testing.T) {
		t.Setenv(config.EnvNetAllowPrivateCIDRs, "")
		t.Setenv(config.EnvNetAllowPrivateHosts, "")
		ctx := effects.NewEffContext(nil)
		ctx.Grant(effects.NewCapability("Net"))
		if err := SetupNet(ctx, NetOptions{AllowPrivateCIDRs: "not-a-cidr"}); err == nil {
			t.Error("expected error for malformed CIDR")
		}
		if err := SetupNet(ctx, NetOptions{AllowPrivateHosts: "10.20.1.5"}); err == nil {
			t.Error("expected error for IP literal in private hosts")
		}
	})

	t.Run("requires Net capability when flags set", func(t *testing.T) {
		ctx := effects.NewEffContext(nil)
		if err := SetupNet(ctx, NetOptions{AllowPrivateCIDRs: "10.20.0.0/16"}); err == nil || !strings.Contains(err.Error(), "needs --caps Net") {
			t.Errorf("expected needs --caps Net, got %v", err)
		}
		if err := SetupNet(ctx, NetOptions{AllowPrivateHosts: "storage.internal"}); err == nil || !strings.Contains(err.Error(), "needs --caps Net") {
			t.Errorf("expected needs --caps Net, got %v", err)
		}
	})
}
