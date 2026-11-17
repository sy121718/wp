package buildhttp

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"go_wp/internal/middleware/builtin"
	buildcontract "go_wp/internal/module/build/contract"
	buildservice "go_wp/internal/module/build/service"
	pagecontract "go_wp/internal/module/page/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	"go_wp/pkg/lifecycle"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
)

// SetupBuildRoutes 挂构建队列的后台 API。服务由应用启动层构造后传入。
func SetupBuildRoutes(g *mw.RouteGroup, svc *buildservice.Service) {
	if g == nil || svc == nil {
		return
	}
	handle := NewHandle(svc)

	build := g.Group("/build", builtin.SessionAuthMiddleware())
	build.GET("/queue", handle.Queue)
	build.GET("/jobs", handle.List)
	build.POST("/retry", handle.Retry)
}

// RegisterExecutors 在 page / presentation 构造完成后接上三个构建执行体：
// 页面自动发布、实例重建与菜单失效重建。调用顺序与失败处理归应用启动层。
func RegisterExecutors(svc *buildservice.Service,
	pages pagecontract.PageService,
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

// BackgroundTasks 交出构建 worker 循环；启动与收尾由应用启动层负责。
func BackgroundTasks(svc *buildservice.Service) []lifecycle.BackgroundTask {
	if svc == nil {
		return nil
	}
	return []lifecycle.BackgroundTask{
		{Name: "build.workers", Start: func(ctx context.Context) func() {
			return svc.StartWorkers(ctx, 2)
		}},
	}
}

// BuildConfig 是 build 模块构造自身所需的依赖。
type BuildConfig struct {
	DB *gorm.DB
}

// BuildModule 是 build 模块的装配结果。
type BuildModule struct {
	Service *buildservice.Service

	tasks []lifecycle.BackgroundTask
}

// NewBuildModule 构造 build 服务。
func NewBuildModule(c BuildConfig) *BuildModule {
	svc := buildservice.NewService(c.DB)
	return &BuildModule{
		Service: svc,
		tasks:   BackgroundTasks(svc),
	}
}

// Setup 挂载 build 的 HTTP 入口。
func (m *BuildModule) Setup(p *platform.Platform) {
	SetupBuildRoutes(p.API, m.Service)
}

// RegisterExecutors 在 page/presentation 就位后接上构建执行体。
func (m *BuildModule) RegisterExecutors(pages pagecontract.PageService,
	instances presentationcontract.PresentationService) error {
	return RegisterExecutors(m.Service, pages, instances)
}

// Tasks 交出 build 的后台循环。
func (m *BuildModule) Tasks() []lifecycle.BackgroundTask {
	return m.tasks
}
