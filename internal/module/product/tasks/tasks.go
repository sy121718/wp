package producttasks

import (
	"context"
	productservice "go_wp/internal/module/product/service"

	"go_wp/pkg/lifecycle"
)

// Tasks 交出商品的后台循环。
//
// outbox 消费依赖失效事件：应用启动层必须把它排在任务列表末尾启动，保证其它
// 模块的失效来源都已就绪。
func Tasks(svc *productservice.Service) []lifecycle.BackgroundTask {
	return []lifecycle.BackgroundTask{{
		Name: "product.outbox",
		Start: func(ctx context.Context) func() {
			return svc.StartOutboxWorker(ctx, 0)
		},
	}}
}
