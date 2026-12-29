package mailhttp

import (
	maildto "go_wp/internal/module/mail/dto"
	mailservice "go_wp/internal/module/mail/service"
	"go_wp/pkg/binding"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/web"
)

type mailOpenAPIHandle struct{ svc *mailservice.Service }

func (h *mailOpenAPIHandle) CampaignCatalog(c *web.Ctx) (any, error) {
	q, err := binding.Query[maildto.CampaignCatalogQuery](c)
	if err != nil {
		return nil, err
	}
	if err = mw.RequireDelegateScope(c, ""); err != nil {
		return nil, err
	}
	return h.svc.CampaignCatalog(c.Context(), q)
}

func (h *mailOpenAPIHandle) CampaignOptions(c *web.Ctx) (any, error) {
	q, err := binding.Query[maildto.CampaignCatalogQuery](c)
	if err != nil {
		return nil, err
	}
	if err = mw.RequireDelegateScope(c, ""); err != nil {
		return nil, err
	}
	return h.svc.CampaignOptions(c.Context(), q)
}

func (h *mailOpenAPIHandle) CampaignDraft(c *web.Ctx) (any, error) {
	q, err := binding.JSON[maildto.CampaignDraftReq](c)
	if err != nil {
		return nil, err
	}
	if err = mw.RequireDelegateScope(c, ""); err != nil {
		return nil, err
	}
	return h.svc.CampaignDraft(c.Context(), q, mw.IsDryRun(c))
}

func (h *mailOpenAPIHandle) ReviseCampaignDraft(c *web.Ctx) (any, error) {
	q, err := binding.JSON[maildto.CampaignSubjectReq](c)
	if err != nil {
		return nil, err
	}
	if err = mw.RequireDelegateScope(c, ""); err != nil {
		return nil, err
	}
	return h.svc.ReviseCampaignDraft(c.Context(), q, mw.IsDryRun(c))
}
