package contenthttp

import (
	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	contentservice "go_wp/internal/module/content/service"
	"go_wp/pkg/binding"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
	"net/http"
)

// ArticleVisualBodyOpen 把文章正文切为可视化模式：首次调用时将现有富文本等比转为可视化区块，
// 写入 bodyMode=visual 与 bodyBlockId，返回工作台跳转片段供表单 data-write-nav 导航。
func (h *Handle) ArticleVisualBodyOpen(c *web.Ctx) {
	req, err := binding.ParseForm[contentdto.ArticleVisualBodyReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	blockID, err := contentservice.OpenArticleVisualBody(c.Request().Context(), h.svc, h.blocks, req.ProjectID, req.ID)
	if err != nil {
		pageview.FailScene(c, articleErrScene, err)
		return
	}
	pageview.RenderFragment(c, ArticleVisualBodyTemplate, contentdto.ArticleCreatedView{ID: req.ID, ProjectID: req.ProjectID, BlockID: blockID})
}

// ArticleBodyModeSwitch 在富文本（rich）与可视化正文（visual）之间切换，保留两端已有内容互不丢弃。
func (h *Handle) ArticleBodyModeSwitch(c *web.Ctx) {
	req, err := binding.ParseForm[contentdto.ArticleBodyModeReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	if _, err := h.svc.Update(c.Request().Context(), &contentdto.UpdateReq{PatchArticle: true, ProjectID: req.ProjectID, ID: req.ID, Data: map[string]any{"bodyMode": req.BodyMode}}); err != nil {
		pageview.FailScene(c, articleErrScene, err)
		return
	}
	pageview.SuccessMessage(c, contentenums.OkSaved, "已保存。")
}
