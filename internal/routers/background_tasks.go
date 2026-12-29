package routers

import (
	"context"
	"errors"
	"sync"
	"time"

	"go_wp/pkg/lifecycle"
	"go_wp/pkg/schedule"
	"go_wp/pkg/web"
)

// Assembly 是一次路由装配的对外句柄。
//
// 后台任务的停止函数归**这个实例**持有，不落包级全局：多实例（测试装配、
// 审计工具）各自停止自己的任务，互不污染；进程收尾只停自己那次装配启动的东西。
type Assembly struct {
	inner *assembly
	// bgCancel 取消本次装配的后台任务上下文；Stop 先取消再等待，避免库先关、
	// worker 还在跑。nil 表示调用方没有提供装配级 ctx（测试直接构造）。
	bgCancel context.CancelFunc

	startOnce    sync.Once
	stopBgOnce   sync.Once
	stopWaitOnce sync.Once
	stops        []func()
}

// StartBackground 在端口监听就绪后再启动本次装配收集到的后台循环，
// 防止端口冲突时后台任务已经抢先运行一轮。重复调用幂等。
func (r *Assembly) StartBackground() {
	if r == nil || r.inner == nil {
		return
	}
	r.startOnce.Do(func() {
		r.inner.startBackgroundTasks()
		if r.inner.backgroundStop != nil {
			r.stops = append(r.stops, r.inner.backgroundStop)
		}
	})
}

// StopBackground 取消装配上下文并逆序停止后台循环，但暂不关闭依赖扇出（fanout），
// 供主进程在 HTTP 排空前停止后台任务、排空后再调用 WaitAfterHTTP。重复调用幂等。
func (r *Assembly) StopBackground() {
	if r == nil {
		return
	}
	r.stopBgOnce.Do(func() {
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

// WaitAfterHTTP 等待在途 HTTP 请求投递的依赖扇出重建任务完成，并注销 CDN 观察器。
// 必须在 HTTP 排空之后、关闭数据库/缓存之前调用。重复调用幂等。
func (r *Assembly) WaitAfterHTTP(ctx context.Context) error {
	if r == nil || r.inner == nil {
		return nil
	}
	var err error
	r.stopWaitOnce.Do(func() {
		if r.inner.fanout != nil {
			err = r.inner.fanout.Wait(ctx)
		}
		if r.inner.unregisterCDNObserver != nil {
			r.inner.unregisterCDNObserver()
		}
		if r.inner.securityService != nil {
			err = errors.Join(err, r.inner.securityService.Flush(ctx), r.inner.securityService.CloseSpool())
		}
		if r.inner.securityGeoIP != nil {
			err = errors.Join(err, r.inner.securityGeoIP.Close())
		}
	})
	return err
}

// Stop 取消并等待本次装配启动的全部后台任务与依赖扇出任务退出。
//
// Stop 会先取消装配的 bgCtx 并停止后台轮次，再等待扇出重建退出；调用方随后关闭数据库。
// 重复调用是幂等等待，不重复执行停止函数。
func (r *Assembly) Stop() {
	if r == nil {
		return
	}
	r.StopBackground()
	waitCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	_ = r.WaitAfterHTTP(waitCtx)
	cancel()
}

// startBackgroundTasks 在全部装配完成后启动模块登记的后台循环。
//
// 组合根收集任务，接齐全部服务端口后统一启动，停止函数交给装配句柄。
func (a *assembly) startBackgroundTasks() {
	if a == nil || a.bgCtx.Err() != nil {
		return
	}
	a.backgroundStop = lifecycle.StartBackground(a.bgCtx, a.tasks...)
}

// RuntimeOptions 传递运行期基础设施状态读口与受控动作（如黑匣子与调度器）。
type RuntimeOptions struct {
	FlightRecorder func() (lifecycle.FlightRecorderStatus, bool)
	CaptureTrace   func(reason string) (string, error)
	ScheduleStatus func() (schedule.SchedulerStatus, bool)
}

// BuildAssembly 显式完成全模块路由与契约装配并返回错误，但暂不启动后台循环；
// 主程序应在 net.Listen 成功拿到端口后再调用 StartBackground()。
func BuildAssembly(ctx context.Context, router *web.Router, ready func() error) (*Assembly, error) {
	return BuildAssemblyWithOptions(ctx, router, ready, RuntimeOptions{})
}

// BuildAssemblyWithOptions 与 BuildAssembly 相同，额外接入主进程显式构造的运行期基础设施读口。
func BuildAssemblyWithOptions(ctx context.Context, router *web.Router, ready func() error, opts RuntimeOptions) (*Assembly, error) {
	if router == nil {
		return nil, errors.New("routers: router 不能为空")
	}
	a := newAssemblyWithOptions(ctx, router, opts)
	if err := runAssembly(a, ready, false); err != nil {
		return a.handle(), err
	}
	return a.handle(), nil
}

// StartAssembly 装配路由并立即启动后台循环（供测试与审计工具便捷调用）。
func StartAssembly(ctx context.Context, router *web.Router, ready func() error) *Assembly {
	if router == nil {
		return nil
	}
	a := newAssembly(ctx, router)
	if err := runAssembly(a, ready, true); err != nil && !errors.Is(err, ErrPlatformNotReady) {
		panic(err)
	}
	h := a.handle()
	if h != nil && a.backgroundStop != nil {
		h.stops = append(h.stops, a.backgroundStop)
	}
	return h
}
