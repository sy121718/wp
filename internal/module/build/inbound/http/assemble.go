package buildhttp

import (
	"context"
	"errors"

	buildcontract "go_wp/internal/module/build/contract"
	pagecontract "go_wp/internal/module/page/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/wiring"
)

// Assemble 是 build 模块的装配入口：构造队列、挂自己的路由、登记执行器与 worker。
func Assemble(caps *wiring.Caps) {
	svc := SetupBuildRoutes(wiring.AuthorizedAPI(caps), wiring.DB(caps))
	caps.Provide(buildcontract.CapBuildService, svc)

	// 构建 worker 领取队列；收尾时入口统一 cancel + 等待在途一轮结束。
	caps.AddTasks(lifecycle.BackgroundTask{Name: "build.workers", Start: func(ctx context.Context) func() {
		return svc.StartWorkers(ctx, 2)
	}})

	// 执行体在 page / presentation 里：两者都比 build 晚装配，延迟到 Resolve 连接。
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
}
