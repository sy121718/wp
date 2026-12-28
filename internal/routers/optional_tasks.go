package routers

import (
	"context"
	"sync"

	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/lifecycle"
)

// bindOptionalTasks 仅订阅配置变更。首站启用才启动循环，末站关闭时取消并等待在途工作。
func bindOptionalTasks(features projectcontract.FeatureReader, tasks []lifecycle.BackgroundTask) {
	scopes := map[string]projectcontract.FeatureSet{
		"media.optimization":              projectcontract.FeatureMediaOptimize,
		"presentation.form-notifications": projectcontract.FeatureFormNotify,
		"cart.abandoned_recovery":         projectcontract.FeatureRecovery,
		"loyalty.orders":                  projectcontract.FeatureLoyalty,
		"affiliate.orders":                projectcontract.FeatureAffiliate,
		"subscription.renewal":            projectcontract.FeatureSubscription,
		"funnel.conversions":              projectcontract.FeatureFunnel,
	}
	for i, task := range tasks {
		mask := scopes[task.Name]
		if mask == 0 || task.Start == nil {
			continue
		}
		tasks[i].Start = func(ctx context.Context) func() {
			var mu sync.Mutex
			var stop func()
			var closed bool
			update := func(on bool) {
				mu.Lock()
				defer mu.Unlock()
				if closed {
					return
				}
				if on && ctx.Err() == nil {
					if stop != nil {
						return
					}
					child, cancel := context.WithCancel(ctx)
					wait := task.Start(child)
					stop = func() {
						cancel()
						if wait != nil {
							wait()
						}
					}
				} else if stop != nil {
					stop()
					stop = nil
				}
			}
			unsubscribe := features.WatchFeatures(mask, update)
			return sync.OnceFunc(func() {
				unsubscribe()
				mu.Lock()
				closed = true
				if stop != nil {
					stop()
				}
				mu.Unlock()
			})
		}
	}

}
