package pagehttp

import (
	"context"
	pageenums "go_wp/internal/module/page/enums"
	"strings"

	pagedto "go_wp/internal/module/page/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

func (h *pagesAdminHandle) PageLangExclude(c *web.Ctx) error {
	return h.applyPageLangChange(c, false)
}

func (h *pagesAdminHandle) PageLangRestore(c *web.Ctx) error {
	return h.applyPageLangChange(c, true)
}

func (h *pagesAdminHandle) PageLangRepublish(c *web.Ctx) error {
	req, err := binding.Form[pagedto.PageLangFormReq](c)
	if err != nil {
		return err
	}
	pageID := strings.TrimSpace(req.PageID)
	lang := strings.TrimSpace(req.Lang)
	if lang == "" {
		return pageenums.Err(pageenums.ErrInvalidParam)
	}
	return h.republishLang(c.Context(), pageID, lang)
}

func (h *pagesAdminHandle) republishLang(ctx context.Context, pageID, lang string) error {
	if _, err := h.service.Build(ctx, &pagedto.BuildReq{ID: pageID, Lang: lang}); err != nil {
		return err
	}
	_, err := h.service.Publish(ctx, &pagedto.PublishReq{ID: pageID, Lang: lang})
	return err
}

func (h *pagesAdminHandle) applyPageLangChange(c *web.Ctx, restore bool) error {
	req, err := binding.Form[pagedto.PageLangFormReq](c)
	if err != nil {
		return err
	}
	pageID := strings.TrimSpace(req.PageID)
	lang := strings.TrimSpace(req.Lang)
	if restore {
		return h.service.RestorePageLang(c.Context(), pageID, lang)
	}
	_, err = h.service.ExcludePageLang(c.Context(), pageID, lang)
	return err
}
