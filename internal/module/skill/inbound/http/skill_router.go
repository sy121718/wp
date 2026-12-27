package skillhttp

import (
	"context"
	knowledgecontract "go_wp/internal/module/knowledge/contract"
	projectcontract "go_wp/internal/module/project/contract"
	skillservice "go_wp/internal/module/skill/service"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"
)

// SkillDeps 是技能模块依赖。
type SkillDeps struct {
	Platform  *platform.Platform
	Projects  projectcontract.ProjectReader
	Knowledge knowledgecontract.SearchService
}

// SkillModule 是技能模块装配结果。
type SkillModule struct {
	Service *skillservice.Service

	platform *platform.Platform
}

// NewSkillModule 构造技能服务。
func NewSkillModule(d SkillDeps) *SkillModule {
	return &SkillModule{
		Service:  skillservice.New(d.Platform.DB, d.Knowledge, d.Projects),
		platform: d.Platform,
	}
}

// Setup 幂等登记内置技能并挂载页面与运行入口。
func (m *SkillModule) Setup() {
	if m == nil || m.Service == nil || m.platform == nil {
		return
	}
	p := m.platform
	if err := m.Service.EnsureBuiltins(context.Background()); err != nil {
		logger.Scene("skill").Error(err, "内置技能登记失败")
	}
	h := NewSkillHandle(m.Service)
	adminPages := p.AdminPages.Scene("skill")
	adminPages.GET("/ai/skills", mw.PageAuthz("/admin/ai/skills"), mw.PageAuthz("/api/project/list"), h.Page)

	write := adminPages.Scene("skill.write")
	manage := mw.CasbinMiddlewareForPathAs("/admin/ai/skills/toggle", "POST")
	read := mw.CasbinMiddlewareForPathAs("/admin/ai/skills", "GET")
	projects := mw.CasbinMiddlewareForPathAs("/api/project/list", "GET")
	write.POST("/ai/skills/toggle", manage, projects, h.Toggle)
	write.POST("/ai/skills/run", mw.CasbinMiddlewareForPath("/admin/ai/skills/run"), projects, h.Run).Fragment()
	write.POST("/ai/skills/preview", web.PrivateNoStore, manage, read, projects, mw.AllowUploadBody, mw.NoWriteTimeout, h.PreviewRepository).Fragment()
	write.POST("/ai/skills/install", manage, read, projects, h.InstallRepository)
	write.POST("/ai/skills/restore", manage, read, projects, h.RestoreRepository)
}
