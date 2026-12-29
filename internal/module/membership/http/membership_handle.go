package membershiphttp

import (
	"context"

	"go_wp/internal/middleware/builtin"
	membershipcontract "go_wp/internal/module/membership/contract"
	membershipdto "go_wp/internal/module/membership/dto"
	membershipenums "go_wp/internal/module/membership/enums"
	membershipservice "go_wp/internal/module/membership/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
	"go_wp/pkg/web/actor"
)

func (h *Handle) listProjects(ctx context.Context) ([]projectcontract.ProjectResp, error) {
	if h.projects == nil {
		return nil, nil
	}
	return h.projects.List(ctx)
}

// pickProject 在未指定工程时回落到第一个工程。
func (h *Handle) pickProject(raw string, projects []projectcontract.ProjectResp) string {
	return projectcontract.PickSelected(raw, projects)
}

// MembershipPage 渲染会员等级与权益页。
func (h *Handle) MembershipPage(c *web.Ctx) (any, error) {
	query, err := binding.Query[membershipdto.TiersPageQuery](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Context()

	projects, err := h.listProjects(ctx)
	if err != nil {
		return nil, err
	}
	selected := h.pickProject(query.Project, projects)
	rows := []*membershipdto.TierResp{}
	if selected != "" {
		rows, err = h.svc.ListTiers(ctx, &membershipdto.ListTiersReq{ProjectID: selected})
		if err != nil {
			return nil, err
		}

	}

	return &membershipdto.MembershipTiersPageResp{
		Projects:        projects,
		SelectedProject: selected,
		Tiers:           rows,
		HasTiers:        len(rows) > 0,
	}, nil
}

// MembershipTierNewDrawer 渲染新建等级抽屉。
func (h *Handle) MembershipTierNewDrawer(c *web.Ctx) (any, error) {
	query, err := binding.Query[membershipdto.TiersPageQuery](c)
	if err != nil {
		return nil, err
	}
	return h.tierDrawerData(c.Context(), query.Project, 0)
}

func (h *Handle) MembershipTierEditDrawer(c *web.Ctx) (any, error) {
	query, err := binding.Query[membershipdto.TierEditQuery](c)
	if err != nil {
		return nil, err
	}
	return h.tierDrawerData(c.Context(), query.Project, query.Edit)
}

func (h *Handle) tierDrawerData(ctx context.Context, project string, tierID int64) (*membershipdto.MembershipTierFormDrawerResp, error) {
	projects, err := h.listProjects(ctx)
	if err != nil {
		return nil, err
	}
	selected := h.pickProject(project, projects)
	if selected == "" {
		return nil, membershipenums.Err(membershipenums.ErrInvalidParam)
	}
	data := &membershipdto.MembershipTierFormDrawerResp{SelectedProject: selected}
	if tierID > 0 {
		tier, err := h.getTier(ctx, &membershipdto.GetTierReq{ProjectID: selected, TierID: tierID})
		if err != nil {
			return nil, err
		}
		data.Tier, data.IsEdit = tier, true
	}
	return data, nil
}

const membershipErrScene = "membership"

type Handle struct {
	getTier          func(context.Context, *membershipdto.GetTierReq) (*membershipdto.TierResp, error)
	createTier       func(context.Context, *membershipdto.CreateTierReq) (*membershipdto.TierResp, error)
	updateTier       func(context.Context, *membershipdto.UpdateTierReq) (*membershipdto.TierResp, error)
	deleteTier       func(context.Context, *membershipdto.DeleteTierReq) error
	saveEntitlements func(context.Context, *membershipdto.SaveEntitlementsReq) (*membershipdto.SaveEntitlementsResp, error)
	assignManual     func(context.Context, *membershipdto.AssignManualReq) (*membershipdto.AssignmentResp, error)
	unlockManual     func(context.Context, *membershipdto.UnlockManualReq) error
	resolve          func(context.Context, string, uint64) (*membershipcontract.Membership, error)
	svc              *membershipservice.Service
	projects         projectcontract.ProjectLister
}

// NewHandle 构造会员控制器：projects 只服务后台页面的工程筛选。
func NewHandle(svc *membershipservice.Service, projects projectcontract.ProjectLister) *Handle {
	return &Handle{svc: svc, projects: projects,
		getTier: svc.GetTier, createTier: svc.CreateTier, updateTier: svc.UpdateTier, deleteTier: svc.DeleteTier, saveEntitlements: svc.SaveEntitlements, assignManual: svc.AssignManual, unlockManual: svc.UnlockManual, resolve: svc.Resolve,
	}
}

func (h *Handle) GetTier(c *web.Ctx) (any, error) {
	req, err := binding.Query[membershipdto.GetTierReq](c)
	if err != nil {
		return nil, err
	}

	return h.getTier(c.Context(), req)
}

func (h *Handle) CreateTier(c *web.Ctx) error {
	form, err := binding.Form[membershipdto.TierFormReq](c)
	if err != nil {
		return err
	}
	req, err := membershipservice.CreateReq(form)
	if err != nil {
		return err
	}
	_, err = h.createTier(c.Context(), req)
	return err
}

func (h *Handle) UpdateTier(c *web.Ctx) error {
	form, err := binding.Form[membershipdto.TierFormReq](c)
	if err != nil {
		return err
	}
	req, err := membershipservice.UpdateReq(form)
	if err != nil {
		return err
	}
	_, err = h.updateTier(c.Context(), req)
	return err
}

func (h *Handle) DeleteTier(c *web.Ctx) error {
	form, err := binding.Form[membershipdto.DeleteTierFormReq](c)
	if err != nil {
		return err
	}
	req, err := membershipservice.DeleteReq(form)
	if err != nil {
		return err
	}
	return h.deleteTier(c.Context(), req)
}

func (h *Handle) SaveEntitlements(c *web.Ctx) error {
	form, err := binding.Form[membershipdto.EntitlementFormReq](c)
	if err != nil {
		return err
	}
	req, err := membershipservice.SaveReq(form)
	if err != nil {
		return err
	}
	_, err = h.saveEntitlements(c.Context(), req)
	return err
}

func (h *Handle) ListAssignments(c *web.Ctx) (any, error) {
	req, err := binding.Query[membershipdto.ListAssignmentsReq](c)
	if err != nil {
		return nil, err
	}

	res, err := h.svc.ListAssignmentsPage(c.Context(), req)
	if err != nil {
		return nil, err
	}

	return map[string]any{"list": res.Items, "total": res.Total}, nil
}

func (h *Handle) AssignSet(c *web.Ctx) error {
	form, err := binding.Form[membershipdto.AssignFormReq](c)
	if err != nil {
		return err
	}
	req, err := membershipservice.AssignReq(form)
	if err != nil {
		return err
	}
	_, err = h.assignManual(c.Context(), req)
	return err
}

func (h *Handle) AssignUnlock(c *web.Ctx) error {
	form, err := binding.Form[membershipdto.UnlockFormReq](c)
	if err != nil {
		return err
	}
	req, err := membershipservice.UnlockReq(form)
	if err != nil {
		return err
	}
	return h.unlockManual(c.Context(), req)
}

func (h *Handle) Resolve(c *web.Ctx) (any, error) {
	req, err := binding.Query[membershipdto.ResolveReq](c)
	if err != nil {
		return nil, err
	}

	return h.resolve(c.Context(), req.ProjectID, req.UserID)
}

func (h *Handle) Recalc(c *web.Ctx) (any, error) {
	req, err := binding.Form[membershipdto.RecalcProjectReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.RecalcProject(c.Context(), req)
	if err != nil {
		return nil, err
	}
	return web.Data{
		"Scanned": res.Scanned,
		"Changed": res.Changed,
		"Skipped": res.Skipped,
	}, nil
}

func (h *Handle) ContentCatalog(c *web.Ctx) (any, error) {
	req, err := binding.Query[membershipdto.ContentQuery](c)
	if err != nil {
		return nil, err
	}
	projects, err := h.listProjects(c.Context())
	if err != nil {
		return nil, err
	}
	return h.svc.ContentCatalog(c.Context(), req, projects)
}

func (h *Handle) SaveContent(c *web.Ctx) error {
	req, err := binding.Form[membershipdto.ContentSaveReq](c)
	if err != nil {
		return err
	}
	return h.svc.SaveContent(c.Context(), req)
}

func (h *Handle) Library(c *web.Ctx) (any, error) {
	req, err := binding.Query[membershipdto.LibraryQuery](c)
	if err != nil {
		return nil, err
	}
	project, site, _, _, ok := builtin.SiteScopeFromCtx(c)
	if !ok {
		return nil, membershipenums.Err(membershipenums.ErrContentDenied)
	}
	return h.svc.Library(c.Context(), project, site, actor.VisitorID(c.Context()), req)
}
