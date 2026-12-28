package routers

import (
	"context"
	"testing"

	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/lifecycle"
)

type taskWatcher struct {
	projectcontract.FeatureReader
	notify  func(bool)
	stopped bool
	mask    projectcontract.FeatureSet
}

func (w *taskWatcher) WatchFeatures(mask projectcontract.FeatureSet, notify func(bool)) func() {
	w.mask = mask
	w.notify = notify
	notify(false)
	return func() { w.stopped = true }
}

func TestFeatureTaskLifecycle(t *testing.T) {
	for name, mask := range map[string]projectcontract.FeatureSet{
		"media.optimization":              projectcontract.FeatureMediaOptimize,
		"presentation.form-notifications": projectcontract.FeatureFormNotify,
		"cart.abandoned_recovery":         projectcontract.FeatureRecovery,
		"loyalty.orders":                  projectcontract.FeatureLoyalty,
		"affiliate.orders":                projectcontract.FeatureAffiliate,
		"subscription.renewal":            projectcontract.FeatureSubscription,
		"funnel.conversions":              projectcontract.FeatureFunnel,
	} {
		t.Run(name, func(t *testing.T) {
			w := new(taskWatcher)
			starts, stops, regular := 0, 0, 0
			tasks := []lifecycle.BackgroundTask{
				{Name: name, Start: func(ctx context.Context) func() {
					starts++
					return func() {
						if ctx.Err() == nil {
							t.Error("未取消上下文")
						}
						stops++
					}
				}},
				{Name: "media.reconcile", Start: func(context.Context) func() { regular++; return func() { regular-- } }},
			}
			bindOptionalTasks(w, tasks)
			stop := lifecycle.StartBackground(t.Context(), tasks...)
			if starts != 0 || regular != 1 || w.mask != mask {
				t.Fatal("关闭时启动了定时任务，或干扰基础任务")
			}
			w.notify(true)
			w.notify(true)
			if starts != 1 || stops != 0 {
				t.Fatal("重复启动")
			}
			w.notify(false)
			w.notify(false)
			if stops != 1 {
				t.Fatal("重复停止")
			}
			w.notify(true)
			stop()
			stop()
			w.notify(true)
			if starts != 2 || stops != 2 || regular != 0 || !w.stopped {
				t.Fatal("停止后任务被重新启动")
			}
		})
	}
}
