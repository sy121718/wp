package routers

import (
	"context"
	"sync"

	"github.com/gin-gonic/gin"

	"go_wp/pkg/lifecycle"
	mw "go_wp/pkg/middleware"
)

// Assembly 是一次路由装配的对外句柄。
//
// 后台任务的停止函数归**这个实例**持有，不落包级全局：多实例（测试装配、
// 审计工具）各自停止自己的任务，互不污染；进程收尾只停自己那次装配启动的东西。
type Assembly struct {
	registry *mw.Registry
	gate     *startupGate

	// bgCancel 取消本次装配的后台任务上下文；Stop 先取消再等待，避免库先关、
	// worker 还在跑。nil 表示调用方没有提供装配级 ctx（测试直接构造）。
	bgCancel context.CancelFunc

	stopOnce sync.Once
	stops    []func()
}

// Stop 取消并等待本次装配启动的全部后台任务退出。
//
// Stop 会先取消装配的 bgCtx，再等待在途轮次退出；调用方随后关闭数据库。
// 重复调用是幂等等待，不重复执行停止函数。
func (r *Assembly) Stop() {
	if r == nil {
		return
	}
	r.stopOnce.Do(func() {
		if r.bgCancel != nil {
			r.bgCancel()
		}
		// 逆序停止：后启动的先停，缩短任务之间的依赖窗口。
		for i := len(r.stops) - 1; i >= 0; i-- {
			if r.stops[i] != nil {
				r.stops[i]()
			}
		}
	})
}

// addBackgroundTask 登记一个后台循环；启动统一发生在 runAssembly 的收尾阶段，
// 路由装配只登记，不提前启动。
func (a *assembly) addBackgroundTask(name string, start func(context.Context) func()) {
	if a == nil || start == nil {
		return
	}
	a.backgroundTasks = append(a.backgroundTasks, lifecycle.BackgroundTask{Name: name, Start: start})
}

func (a *assembly) addBackgroundTasks(tasks ...lifecycle.BackgroundTask) {
	if a == nil {
		return
	}
	for _, task := range tasks {
		if task.Start == nil {
			continue
		}
		a.backgroundTasks = append(a.backgroundTasks, task)
	}
}

// startBackgroundTasks 在全部装配完成后启动登记的任务，并保存合并后的停止函数。
func (a *assembly) startBackgroundTasks() {
	if a == nil {
		return
	}
	a.backgroundStop = lifecycle.StartBackground(a.bgCtx, a.backgroundTasks...)
}

// Registry 返回本次装配的权限登记索引。
func (r *Assembly) Registry() *mw.Registry {
	if r == nil {
		return nil
	}
	return r.registry
}

// StartAssembly 装配路由并返回句柄；句柄的 Stop 必须在关闭数据库之前调用。
//
// 与 SetupRoutesWithRegistry 走同一条装配链（newAssembly + runAssembly），
// 区别只在于把实例句柄交回调用方。
func StartAssembly(ctx context.Context, router *gin.Engine, ready func() error) *Assembly {
	if router == nil {
		return nil
	}
	a := newAssembly(ctx, router)
	runAssembly(a, ready)
	return a.handle()
}
