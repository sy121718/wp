package skillhttp

import (
	"go_wp/internal/middleware/builtin"
	skilldto "go_wp/internal/module/skill/dto"
	skillservice "go_wp/internal/module/skill/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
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
func (h *SkillHandle) Page(c *web.Ctx) (any, error) {
	query, err := binding.Query[skilldto.SkillPageQuery](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	data, err := h.svc.Page(ctx, query.Project)
	if err != nil {
		return nil, err
	}

	return data, nil
}

// Toggle 启停技能。
func (h *SkillHandle) Toggle(c *web.Ctx) error {
	req, err := binding.Form[skilldto.SkillToggleReq](c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()

	err = h.svc.Toggle(ctx, req)
	if err != nil {
		return err
	}

	return nil
}

// Run 执行原生技能。
func (h *SkillHandle) Run(c *web.Ctx) (any, error) {
	req, err := binding.Form[skilldto.SkillRunReq](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	data, err := h.svc.Run(ctx, req, builtin.CurrentUserID(c))
	if err != nil {
		return nil, err
	}

	return data, nil
}
