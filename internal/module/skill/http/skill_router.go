package skillhttp

import (
	"context"
	"net/http"

	knowledgecontract "go_wp/internal/module/knowledge/contract"
	skillservice "go_wp/internal/module/skill/service"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"
)

// SkillDeps 是技能模块依赖。
type SkillDeps struct {
	Platform  *platform.Platform
	Projects  skillservice.ProjectDirectory
	Knowledge knowledgecontract.SearchService
}

// SkillModule 是技能模块装配结果。
type SkillModule struct {
	Service *skillservice.Service

	platform *platform.Platform
}

// NewSkillModule 构造技能服务。
func NewSkillModule(d SkillDeps) *SkillModule {
	svc := skillservice.New(d.Platform.DB, d.Knowledge, d.Projects)
	svc.Link(func(uid int64) (skillservice.Access, error) {
		projects, err := mw.EnforceForUser(uid, "/api/project/list", http.MethodGet)
		if err != nil {
			return skillservice.Access{}, err
		}
		knowledge, err := mw.EnforceForUser(uid, "/admin/knowledge", http.MethodGet)
		return skillservice.Access{ListProjects: projects, ReadKnowledge: knowledge}, err
	})
	return &SkillModule{
		Service:  svc,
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
	adminPages.GET("/ai/skills", mw.PageAuthz("/admin/ai/skills"), h.Page)

	write := adminPages.Scene("skill.write")
	manage := mw.CasbinMiddlewareForPathAs("/admin/ai/skills/toggle", "POST")
	read := mw.CasbinMiddlewareForPathAs("/admin/ai/skills", "GET")
	write.POST("/ai/skills/toggle", manage, h.Toggle)
	write.POST("/ai/skills/run", mw.CasbinMiddlewareForPath("/admin/ai/skills/run"), h.Run).Fragment()
	write.POST("/ai/skills/preview", web.PrivateNoStore, manage, read, mw.AllowUploadBody, mw.NoWriteTimeout, h.PreviewRepository).Fragment()
	write.POST("/ai/skills/install", manage, read, h.InstallRepository)
	write.POST("/ai/skills/restore", manage, read, h.RestoreRepository)
}
