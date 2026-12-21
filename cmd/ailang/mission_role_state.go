//go:build !ailang_lang

package main

import (
	"context"
	"github.com/sunholo-data/ailang/internal/modelreg"
	"github.com/sunholo-data/ailang/internal/ops/mission/dispatch"
	"github.com/sunholo-data/ailang/internal/ops/mission/iteration"
	"time"
)

func runDurableMissionRole(ctx context.Context, req dispatch.Request, receipt, dbPath string, models *modelreg.ModelsConfig, factory dispatch.Factory) (*dispatch.Report, error) {
	return runMissionRoleWithHeartbeat(ctx, req, receipt, dbPath, models, factory, 10*time.Second)
}
func runMissionRoleWithHeartbeat(ctx context.Context, req dispatch.Request, receipt, dbPath string, models *modelreg.ModelsConfig, factory dispatch.Factory, heartbeatInterval time.Duration) (*dispatch.Report, error) {
	return iteration.RunRoleWithHeartbeat(ctx, req, receipt, dbPath, models, factory, heartbeatInterval)
}
