package buildhttp

import (
	"context"
	"errors"

	"go_wp/internal/middleware/builtin"
	buildcontract "go_wp/internal/module/build/contract"
	buildmodel "go_wp/internal/module/build/model"
	buildservice "go_wp/internal/module/build/service"
	pagecontract "go_wp/internal/module/page/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/wiring"
)

// init 登记本模块的构造配方：容器第一次取用构建能力时才真正构造。
func init() {
	wiring.Register[buildcontract.BuildService](buildcontract.CapBuildService, SetupBuildRoutes)
}

// SetupBuildRoutes 是构建模块唯一入口：构造队列、挂路由、登记 worker 与执行器接线。
func SetupBuildRoutes(caps *wiring.Caps) buildcontract.BuildService {
	var svc buildcontract.BuildService = buildservice.NewService(buildmodel.NewModel(wiring.DB(caps)))
	handle := NewHandle(svc)

	g := wiring.AuthorizedAPI(caps).Group("/build", builtin.SessionAuthMiddleware())
	g.GET("/queue", handle.Queue)
	g.GET("/jobs", handle.List)
	g.POST("/retry", handle.Retry)

	// 构建 worker 领取队列；收尾时入口统一 cancel + 等待在途一轮结束。
	caps.AddTasks(lifecycle.BackgroundTask{Name: "build.workers", Start: func(ctx context.Context) func() {
		return svc.StartWorkers(ctx, 2)
	}})

	// 执行体在 page / presentation 里：构造它们要反过来取构建队列，所以只能等
	// 构造完成后由 Resolve 注入。
	wiring.Require[pagecontract.PageService](caps, pagecontract.CapPageService,
		"构建执行器需要页面构建作业与自动发布实例重建", func(pages pagecontract.PageService) error {
			svc.RegisterExecutor("page", func(ctx context.Context, job *buildcontract.Job) error {
				return pages.RunPageBuildJob(ctx, &pagecontract.PageBuildJobReq{
					ID: job.SourceID, Lang: job.Lang, Intent: job.Intent,
					DraftVersion: job.DraftVersion, BuildInputHash: job.BuildInputHash,
				})
			})

			instances, ok := wiring.Try[presentationcontract.PresentationService](caps, presentationcontract.CapPresentationService)
			if !ok {
				return errors.New("缺少 presentation.PresentationService：自动发布实例构建执行器无法注册")
			}
			rebuilder, ok := instances.(interface {
				RebuildInstance(ctx context.Context, instanceID string) error
			})
			if !ok {
				return errors.New("自动发布实例模块未提供实例重建执行体（RebuildInstance）")
			}
			svc.RegisterExecutor("presentation", func(ctx context.Context, job *buildcontract.Job) error {
				return rebuilder.RebuildInstance(ctx, job.SourceID)
			})

			registrar, ok := svc.(interface {
				RegisterMenuStaleExecutor(pagecontract.PageService, presentationcontract.PresentationService)
			})
			if !ok {
				return errors.New("构建模块未提供 menu_stale 执行器注册入口（RegisterMenuStaleExecutor）")
			}
			registrar.RegisterMenuStaleExecutor(pages, instances)
			return nil
		})

	caps.Provide(buildcontract.CapBuildService, svc)
	return svc
}
