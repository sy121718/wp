package businessentityhttp

import (
	d "go_wp/internal/module/businessentity/dto"
	s "go_wp/internal/module/businessentity/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

type Handle struct{ svc *s.Service }

func (h *Handle) Index(c *web.Ctx) (any, error) {
	req, err := binding.Query[d.SubjectQuery](c)
	if err != nil {
		return nil, err
	}
	return h.svc.ListGovernance(c.Context(), req)
}
func (h *Handle) Detail(c *web.Ctx) (any, error) {
	return h.svc.GetGovernance(c.Context(), c.QueryValue("subjectId"))
}
func (h *Handle) Create(c *web.Ctx) error {
	req, err := binding.Form[d.CreateSubjectReq](c)
	if err != nil {
		return err
	}
	_, err = h.svc.CreateSubject(c.Context(), req)
	return err
}
func (h *Handle) BindProject(c *web.Ctx) error {
	req, err := binding.Form[d.BindProjectReq](c)
	if err != nil {
		return err
	}
	return h.svc.BindProject(c.Context(), req)
}
func (h *Handle) SaveMember(c *web.Ctx) error {
	req, err := binding.Form[d.MemberReq](c)
	if err != nil {
		return err
	}
	return h.svc.SetMember(c.Context(), req)
}
func (h *Handle) SaveSiteGrant(c *web.Ctx) error {
	req, err := binding.Form[d.SiteGrantReq](c)
	if err != nil {
		return err
	}
	return h.svc.SetSiteGrant(c.Context(), req)
}
func (h *Handle) Status(c *web.Ctx) error {
	req, err := binding.Form[d.SubjectStatusReq](c)
	if err != nil {
		return err
	}
	return h.svc.SetStatus(c.Context(), req)
}
