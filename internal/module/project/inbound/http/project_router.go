package projecthttp

import (
	"context"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"go_wp/internal/middleware/builtin"
	blockcontract "go_wp/internal/module/block/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	pagecontract "go_wp/internal/module/page/contract"
	projectcontract "go_wp/internal/module/project/contract"
	projectservice "go_wp/internal/module/project/service"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
)

// SetupProjectRoutes 只挂端点：工程服务由应用启动层构造后传入。
func SetupProjectRoutes(g *mw.RouteGroup, svc *projectservice.Service) {
	if g == nil || svc == nil {
		return
	}
	handle := NewHandle(svc)

	theme := &ThemeHandle{svc: svc}
	themeGroup := g.Group("/theme", builtin.SessionAuthMiddleware())
	themeGroup.GET("/list", theme.List)
	themeGroup.POST("/create", theme.Create)
	themeGroup.POST("/update", theme.Update)
	themeGroup.POST("/activate", theme.Activate)
	themeGroup.POST("/delete", theme.Delete)
	themeGroup.GET("/active", theme.Active)

	group := g.Group("/project", builtin.SessionAuthMiddleware())
	group.POST("/create", handle.Create)
	group.GET("/list", handle.List)
	group.GET("/detail", handle.Detail)
	group.POST("/update", handle.Update)
}

// BackgroundTasks 交出启动期一次性的默认主题补齐；失败只记日志、不阻断启动。
// 启动与停止由应用启动层统一负责。
func BackgroundTasks(svc *projectservice.Service) []lifecycle.BackgroundTask {
	if svc == nil {
		return nil
	}
	return []lifecycle.BackgroundTask{{
		Name: "project.default-themes",
		Start: func(ctx context.Context) func() {
			fixed, err := svc.EnsureDefaultThemes(ctx)
			if err != nil {
				logger.Scene("init").Error(err, "默认主题补齐失败（不阻断启动）")
			} else if fixed > 0 {
				logger.Scene("init").With("count", fixed).Info("已为无主题工程补默认主题（后台风格色值）")
			}
			return nil
		},
	}}
}

// ProjectConfig 是 project 模块构造自身所需的依赖。
type ProjectConfig struct {
	DB *gorm.DB
}

// ProjectModule 是 project 模块的装配结果。
type ProjectModule struct {
	Service *projectservice.Service
}

// NewProjectModule 构造 project 服务。
func NewProjectModule(c ProjectConfig) *ProjectModule {
	return &ProjectModule{Service: projectservice.NewService(c.DB)}
}

// ProjectLinkDeps 是 project 模块的晚接依赖。
type ProjectLinkDeps struct {
	StructureTemplates projectcontract.StructureTemplateOptionsPort
	TemplateExistence  contenttemplatecontract.TemplateExistenceTxReader
	LocaleRetire       projectcontract.LocaleRetirePort
}

// Link 接齐 project 的晚接端口。
func (m *ProjectModule) Link(d ProjectLinkDeps) {
	if d.StructureTemplates != nil {
		m.Service.SetStructureTemplateOptionsPort(d.StructureTemplates)
	}
	if d.TemplateExistence != nil {
		m.Service.SetTemplateExistencePort(d.TemplateExistence)
	}
	if d.LocaleRetire != nil {
		m.Service.SetLocaleRetirePort(d.LocaleRetire)
	}
}

// ProjectSetupDeps 是挂载 project 入口时需要的平台句柄与页面读口。
type ProjectSetupDeps struct {
	API            *mw.RouteGroup
	AdminPages     *gin.RouterGroup
	WorkbenchPages *gin.RouterGroup
	Pages          pagecontract.PageService
	Blocks         blockcontract.BlockService
	Dict           sysconfigcontract.DictReader
}

// Setup 挂载 project 的 API 与后台/工作台页面。
func (m *ProjectModule) Setup(d ProjectSetupDeps) {
	SetupProjectRoutes(d.API, m.Service)
	SetupProjectPages(d.AdminPages, d.WorkbenchPages, m.Service, d.Pages, d.Blocks, d.Dict)
}

// Tasks 交出 project 的后台循环。
func (m *ProjectModule) Tasks() []lifecycle.BackgroundTask {
	return BackgroundTasks(m.Service)
}
