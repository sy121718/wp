package skillhttp

import (
	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	skilldto "go_wp/internal/module/skill/dto"
	skillservice "go_wp/internal/module/skill/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/view"
)

// SkillHandle 是 Skills 页面与运行入口。
type SkillHandle struct {
	svc *skillservice.Service
}

// NewSkillHandle 构造 Skills 句柄。
func NewSkillHandle(svc *skillservice.Service) *SkillHandle {
	return &SkillHandle{svc: svc}
}

// Page 渲染 Skills 页。
func (h *SkillHandle) Page(c *gin.Context) {
	query, err := binding.ParseQuery[skilldto.SkillPageQuery](c)
	if err != nil {
		view.FailParam(c, "skill")
		return
	}
	data, err := h.svc.Page(c.Request.Context(), query.Project)
	if err != nil {
		view.FailScene(c, "skill", err)
		return
	}
	view.RenderPage(c, "admin/ai/skills.html", data)
}

// Toggle 启停技能。
func (h *SkillHandle) Toggle(c *gin.Context) {
	req, err := binding.ParseForm[skilldto.SkillToggleReq](c)
	if err != nil {
		view.FailParam(c, "skill.write")
		return
	}
	if err := h.svc.Toggle(c.Request.Context(), req); err != nil {
		view.FailScene(c, "skill.write", err)
		return
	}
	view.Success(c)
}

// Run 执行原生技能。
func (h *SkillHandle) Run(c *gin.Context) {
	req, err := binding.ParseForm[skilldto.SkillRunReq](c)
	if err != nil {
		view.FailParam(c, "skill.write")
		return
	}
	data, err := h.svc.Run(c.Request.Context(), req, builtin.CurrentUserID(c))
	if err != nil {
		view.FailScene(c, "skill.write", err)
		return
	}
	view.RenderFragment(c, "admin/ai/components/skill_result.html", data)
}
