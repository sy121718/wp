package membershipservice

import (
	"context"

	"go_wp/pkg/lifecycle"
)

// BackgroundTasks 交出会员模块的后台循环（归属重算日结）。
//
// 启动层统一 Start，取消后 stop 会等带在途一轮结束；未注入消费额来源时
// StartRecalcScheduler 自己返回空停止函数并打 Warn。
func BackgroundTasks(svc *Service) []lifecycle.BackgroundTask {
	if svc == nil {
		return nil
	}
	return []lifecycle.BackgroundTask{{Name: "membership.recalc", Start: func(ctx context.Context) func() {
		return svc.StartRecalcScheduler(ctx)
	}}}
}
