package producttasks

import (
	"context"
	"time"

	productcontract "go_wp/internal/module/product/contract"
	"go_wp/pkg/lifecycle"
)

// Tasks 交出商品的后台循环。
//
// outbox 消费依赖失效事件：应用启动层必须把它排在任务列表末尾启动，保证其它
// 模块的失效来源都已就绪。
func Tasks(svc productcontract.ProductService) []lifecycle.BackgroundTask {
	starter, ok := svc.(interface {
		StartOutboxWorker(ctx context.Context, interval time.Duration) func()
	})
	if !ok {
		panic("商品模块未提供依赖事件消费入口（StartOutboxWorker）")
	}
	return []lifecycle.BackgroundTask{{
		Name: "product.outbox",
		Start: func(ctx context.Context) func() {
			return starter.StartOutboxWorker(ctx, 0)
		},
	}}
}
