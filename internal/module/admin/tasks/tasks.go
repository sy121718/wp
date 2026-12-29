package admintasks

import (
	"context"

	adminservice "go_wp/internal/module/admin/service"
	"go_wp/pkg/lifecycle"
)

// Tasks 交出 admin 的后台循环；启动与停止由应用启动层负责。
func Tasks(svc *adminservice.Service) []lifecycle.BackgroundTask {
	if svc == nil {
		return nil
	}
	return []lifecycle.BackgroundTask{
		{Name: "admin.side_effect", Start: func(ctx context.Context) func() {
			return svc.StartSideEffectWorker(ctx, 0)
		}},
		{Name: "admin.data_rule_snapshot", Start: func(ctx context.Context) func() {
			return svc.StartDataRuleSnapshotAutoRefresh(ctx)
		}},
	}
}
