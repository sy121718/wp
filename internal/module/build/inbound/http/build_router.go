package buildhttp

import (
	"context"
	"errors"
	buildcontract "go_wp/internal/module/build/contract"
	buildenums "go_wp/internal/module/build/enums"
	buildtasks "go_wp/internal/module/build/inbound/tasks"
	buildservice "go_wp/internal/module/build/service"
	pagecontract "go_wp/internal/module/page/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	"go_wp/pkg/lifecycle"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
)

// RegisterExecutors 在 page / presentation 构造完成后接上三个构建执行体：
// PageBuildExecutorPort 是 build 模块注册页面与菜单失效执行器所需的最小页面端口。
type PageBuildExecutorPort interface {
	pagecontract.PageDependencyLookup
	RunPageBuildJob(ctx context.Context, req *pagecontract.PageBuildJobReq) error
}

// RegisterExecutors 在构建队列上挂齐所有受支持任务类型的执行体：
// 页面自动发布、实例重建与菜单失效重建。调用顺序与失败处理归应用启动层。
func RegisterExecutors(svc *buildservice.Service,
	pages PageBuildExecutorPort,
	instances presentationcontract.PresentationService) error {
	if svc == nil {
		return nil
	}
	if pages == nil {
		return errors.New("缺少 page.PageService：页面构建执行体无法注册")
	}
	svc.RegisterExecutor("page", func(ctx context.Context, job *buildcontract.Job) error {
		return pages.RunPageBuildJob(ctx, &pagecontract.PageBuildJobReq{
			ID: job.SourceID, Lang: job.Lang, Intent: job.Intent,
			DraftVersion: job.DraftVersion, BuildInputHash: job.BuildInputHash,
		})
	})

	if instances == nil {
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

	svc.RegisterMenuStaleExecutor(pages, instances)
	return nil
}

// BuildDeps 是 build 模块构造与挂载所需的依赖。
type BuildDeps struct {
	Platform *platform.Platform
}

// BuildModule 是 build 模块的装配结果。
type BuildModule struct {
	Service *buildservice.Service

	platform *platform.Platform
	tasks    []lifecycle.BackgroundTask
}

// NewBuildModule 构造 build 服务。
func NewBuildModule(d BuildDeps) *BuildModule {
	svc := buildservice.NewService(d.Platform.DB)
	return &BuildModule{
		Service:  svc,
		platform: d.Platform,
		tasks:    buildtasks.Tasks(svc),
	}
}

// Setup 是 build 模块唯一入口：后台 API 在这里挂完。
func (m *BuildModule) Setup() {
	if m == nil || m.Service == nil || m.platform == nil || m.platform.API == nil {
		return
	}
	handle := NewHandle(m.Service)
	build := m.platform.API.Group("/build", mw.SessionAuthMiddleware()).Scene("build").JSON()
	build.GET("/queue", handle.Queue).OnSuccess(buildenums.MsgQueueFound)
	build.GET("/jobs", handle.List)
	build.POST("/retry", handle.Retry).OnSuccess(buildenums.MsgJobRetried)
}

// RegisterExecutors 在 page/presentation 就位后接上构建执行体。
func (m *BuildModule) RegisterExecutors(pages PageBuildExecutorPort,
	instances presentationcontract.PresentationService) error {
	return RegisterExecutors(m.Service, pages, instances)
}

// Tasks 交出 build 的后台循环。
func (m *BuildModule) Tasks() []lifecycle.BackgroundTask {
	return m.tasks
}
