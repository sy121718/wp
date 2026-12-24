package contenthttp

import (
	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	contentservice "go_wp/internal/module/content/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

// ArticleVisualBodyOpen 把文章正文切为可视化模式：首次调用时将现有富文本等比转为可视化区块，
// 写入 bodyMode=visual 与 bodyBlockId，返回工作台跳转片段供表单 data-write-nav 导航。
func (h *Handle) ArticleVisualBodyOpen(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[contentdto.ArticleVisualBodyReq](c)
	if err != nil {
		return nil, err
	}
	blockID, err := contentservice.OpenArticleVisualBody(c.Request().Context(), h.svc, h.blocks, req.ProjectID, req.ID)
	if err != nil {
		return nil, err
	}
	return c.Fragment(ArticleVisualBodyTemplate, contentdto.ArticleCreatedView{ID: req.ID, ProjectID: req.ProjectID, BlockID: blockID}), nil
}

// ArticleBodyModeSwitch 在富文本（rich）与可视化正文（visual）之间切换，保留两端已有内容互不丢弃。
func (h *Handle) ArticleBodyModeSwitch(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[contentdto.ArticleBodyModeReq](c)
	if err != nil {
		return nil, err
	}
	if err := contentservice.SwitchArticleBodyMode(c.Request().Context(), h.svc, req); err != nil {
		return nil, err
	}
	return web.SuccessMessage(contentenums.OkSaved, "已保存。"), nil
}
