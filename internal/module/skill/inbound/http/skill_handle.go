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

	return h.svc.Page(c.Context(), query.Project)
}

// Toggle 启停技能。
func (h *SkillHandle) Toggle(c *web.Ctx) error {
	req, err := binding.Form[skilldto.SkillToggleReq](c)
	if err != nil {
		return err
	}

	return h.svc.Toggle(c.Context(), req)
}

// Run 执行原生技能。
func (h *SkillHandle) Run(c *web.Ctx) (any, error) {
	req, err := binding.Form[skilldto.SkillRunReq](c)
	if err != nil {
		return nil, err
	}

	return h.svc.Run(c.Context(), req, builtin.CurrentUserID(c))
}

// PreviewRepository 严格绑定公开仓库地址及可选离线归档。
func (h *SkillHandle) PreviewRepository(c *web.Ctx) (any, error) {
	req, err := binding.Form[skilldto.RepositoryPreviewReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.PreviewRepository(c.Context(), req, builtin.CurrentUserID(c))
}

func (h *SkillHandle) InstallRepository(c *web.Ctx) error {
	req, err := binding.Form[skilldto.RepositoryActivateReq](c)
	if err != nil {
		return err
	}
	return h.svc.ActivateRepository(c.Context(), req, builtin.CurrentUserID(c), false)
}

func (h *SkillHandle) RestoreRepository(c *web.Ctx) error {
	req, err := binding.Form[skilldto.RepositoryActivateReq](c)
	if err != nil {
		return err
	}
	return h.svc.ActivateRepository(c.Context(), req, builtin.CurrentUserID(c), true)
}
