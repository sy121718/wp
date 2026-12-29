package contenthttp

import (
	contentdto "go_wp/internal/module/content/dto"
	contentservice "go_wp/internal/module/content/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

// ArticleVisualBodyOpen 把文章正文切为可视化模式：首次调用时将现有富文本等比转为可视化区块，
// 写入 bodyMode=visual 与 bodyBlockId，返回工作台跳转片段供表单 data-write-nav 导航。
func (h *Handle) ArticleVisualBodyOpen(c *web.Ctx) (any, error) {
	req, err := binding.Form[contentdto.ArticleVisualBodyReq](c)
	if err != nil {
		return nil, err
	}
	if req.SiteID != "" {
		if _, err := contentservice.ArticleSiteID(c.Context(), h.sites, req.ProjectID, req.SiteID); err != nil {
			return nil, err
		}
	}
	blockID, err := contentservice.OpenArticleVisualBody(c.Context(), h.editor, req.ProjectID, req.ID)
	if err != nil {
		return nil, err
	}
	return contentdto.ArticleCreatedView{ID: req.ID, ProjectID: req.ProjectID, BlockID: blockID, SiteID: req.SiteID}, nil
}

// ArticleBodyModeSwitch 切回富文本（rich），保留已绑定的画布。
func (h *Handle) ArticleBodyModeSwitch(c *web.Ctx) error {
	req, err := binding.Form[contentdto.ArticleBodyModeReq](c)
	if err != nil {
		return err
	}
	return contentservice.SwitchArticleBodyMode(c.Context(), h.editor, req)
}
