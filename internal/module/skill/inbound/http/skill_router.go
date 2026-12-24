package skillhttp

import (
	"context"
	knowledgecontract "go_wp/internal/module/knowledge/contract"
	projectcontract "go_wp/internal/module/project/contract"
	skillservice "go_wp/internal/module/skill/service"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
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
	adminPages.GET("/ai/skills", mw.PageAuthz("/admin/ai/skills"), h.Page).Page("admin/ai/skills.html")
	adminPages.Group("").Scene("skill.write").POST("/ai/skills/toggle", mw.CasbinMiddlewareForPath("/admin/ai/skills/toggle"), h.Toggle)
	adminPages.Group("").Scene("skill.write").POST("/ai/skills/run", mw.CasbinMiddlewareForPath("/admin/ai/skills/run"), h.Run).Fragment("admin/ai/components/skill_result.html")
}
