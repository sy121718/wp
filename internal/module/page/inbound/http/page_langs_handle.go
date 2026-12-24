package pagehttp

import (
	"context"
	"strings"

	pagedto "go_wp/internal/module/page/dto"
	pageenums "go_wp/internal/module/page/enums"
	pageservice "go_wp/internal/module/page/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

func (h *pagesAdminHandle) PageLangExclude(c *web.Ctx) (web.Result, error) {
	return h.applyPageLangChange(c, false)
}

func (h *pagesAdminHandle) PageLangRestore(c *web.Ctx) (web.Result, error) {
	return h.applyPageLangChange(c, true)
}

func (h *pagesAdminHandle) PageLangRepublish(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[pagedto.PageLangFormReq](c)
	if err != nil {
		return nil, pageInvalidParamErr()
	}
	pageID := strings.TrimSpace(req.PageID)
	lang := strings.TrimSpace(req.Lang)
	if lang == "" {
		return nil, pageMsgErr(pageErrMsg(c, pageservice.ErrInvalidParam))
	}
	if rerr := h.republishLang(c.Request().Context(), pageID, lang); rerr != nil {
		return nil, pageMsgErr(pageErrMsg(c, rerr))
	}
	return web.SuccessMessage(pageenums.LangRepublished,
		"已重新发布该语言：产物已上线，切换器 / hreflang / sitemap 同步恢复"), nil
}

func (h *pagesAdminHandle) republishLang(ctx context.Context, pageID, lang string) error {
	if _, err := h.pages.Build(ctx, &pagedto.BuildReq{ID: pageID, Lang: lang}); err != nil {
		return err
	}
	_, err := h.pages.Publish(ctx, &pagedto.PublishReq{ID: pageID, Lang: lang})
	return err
}

func (h *pagesAdminHandle) applyPageLangChange(c *web.Ctx, restore bool) (web.Result, error) {
	req, err := binding.Form[pagedto.PageLangFormReq](c)
	if err != nil {
		return nil, pageInvalidParamErr()
	}
	pageID := strings.TrimSpace(req.PageID)
	lang := strings.TrimSpace(req.Lang)
	if restore {
		err = h.pages.RestorePageLang(c.Request().Context(), pageID, lang)
	} else {
		_, err = h.pages.ExcludePageLang(c.Request().Context(), pageID, lang)
	}
	if err != nil {
		return nil, pageMsgErr(pageErrMsg(c, err))
	}
	if restore {
		return web.SuccessMessage(pageenums.LangRestored,
			"已解除排除：该语言重新参与本页的产出（重新发布走常规发布入口）"), nil
	}
	return web.SuccessMessage(pageenums.LangExcluded, "已排除该语言并下线其产物"), nil
}
