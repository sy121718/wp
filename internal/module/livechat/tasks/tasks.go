package livechattasks

import (
	"context"
	"time"

	livechatservice "go_wp/internal/module/livechat/service"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
)

// Tasks 返回 livechat 的定时超时巡检与自动兜底任务。
func Tasks(svc *livechatservice.Service) []lifecycle.BackgroundTask {
	if svc == nil {
		return nil
	}
	return []lifecycle.BackgroundTask{
		{
			Name: "livechat.timeouts",
			Start: func(ctx context.Context) func() {
				return lifecycle.PeriodicTask{
					Interval: 10 * time.Second,
					Timeout:  9 * time.Second,
					OnPanic: func(r any) {
						logger.Scene("livechat").With("panic", r).Warn("在线客服超时巡检轮次发生 panic")
					},
					Round: func(roundCtx context.Context) {
						if err := svc.ProcessTimeouts(roundCtx); err != nil {
							logger.Scene("livechat").Error(err, "在线客服超时重派失败")
						}
					},
				}.Start(ctx)
			},
		},
	}
}
