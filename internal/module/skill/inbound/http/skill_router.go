package skillhttp

import (
	"context"

	"gorm.io/gorm"

	"go_wp/internal/middleware/builtin"
	knowledgecontract "go_wp/internal/module/knowledge/contract"
	projectcontract "go_wp/internal/module/project/contract"
	skillservice "go_wp/internal/module/skill/service"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/view"
)

// SkillConfig 是技能模块依赖。
type SkillConfig struct {
	DB        *gorm.DB
	Knowledge knowledgecontract.SearchService
	Projects  projectcontract.ProjectService
}

// SkillModule 是技能模块装配结果。
type SkillModule struct {
	Service *skillservice.Service
}

// NewSkillModule 构造技能服务。
func NewSkillModule(c SkillConfig) *SkillModule {
	return &SkillModule{Service: skillservice.New(c.DB, c.Knowledge, c.Projects)}
}

// Setup 幂等登记内置技能并挂载页面与运行入口。
func (m *SkillModule) Setup(p *platform.Platform) {
	if m == nil || m.Service == nil || p == nil {
		return
	}
	if err := m.Service.EnsureBuiltins(context.Background()); err != nil {
		logger.Scene("skill").Error(err, "内置技能登记失败")
	}
	h := NewSkillHandle(m.Service)
	p.AdminPages.GET("/ai/skills", mw.PageAuthz("/admin/ai/skills"), h.Page)
	p.AdminPages.POST("/ai/skills/toggle", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/admin/ai/skills/toggle"), h.Toggle)
	p.AdminPages.POST("/ai/skills/run", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/admin/ai/skills/run"), h.Run)
}
