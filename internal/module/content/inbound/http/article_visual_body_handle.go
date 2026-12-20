package contenthttp

import (
	"context"
	"maps"
	"net/http"
	"net/url"
	"strings"

	blockdto "go_wp/internal/module/block/dto"
	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder/richdoc"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

func articleVisualBodyWorkbenchURL(blockID, articleID, projectID string) string {
	blockID = strings.TrimSpace(blockID)
	if blockID == "" {
		return ""
	}
	ret := url.Values{}
	if articleID != "" {
		ret.Set("id", articleID)
	}
	if projectID != "" {
		ret.Set("projectId", projectID)
	}
	returnPath := "/admin/articles/edit"
	if encoded := ret.Encode(); encoded != "" {
		returnPath += "?" + encoded
	}
	q := url.Values{}
	q.Set("block", blockID)
	if articleID != "" {
		q.Set("entityType", "article")
		q.Set("entityId", articleID)
	}
	if projectID != "" {
		q.Set("projectId", projectID)
	}
	q.Set("returnUrl", returnPath)
	return "/workbench?" + q.Encode()
}

func visualBodyBlockName(title, slug string) string {
	base := strings.TrimSpace(title)
	if base == "" {
		base = strings.TrimSpace(slug)
	}
	if base == "" {
		base = "未命名"
	}
	runes := []rune("文章正文 · " + base)
	if len(runes) > 90 {
		runes = runes[:90]
	}
	return string(runes)
}

func (h *Handle) openArticleVisualBody(ctx context.Context, projectID, articleID string) (string, error) {
	if h.blocks == nil {
		return "", contentenums.Err(contentenums.ErrInvalidParam)
	}
	item, err := h.svc.Get(ctx, &contentdto.GetReq{ProjectID: projectID, ID: articleID})
	if err != nil {
		return "", err
	}
	nextData := make(map[string]any, len(item.Data)+2)
	maps.Copy(nextData, item.Data)
	blockID := articleStr(nextData, "bodyBlockId")
	if blockID == "" {
		docRaw, derr := richdoc.BuildVisualBodyDocument(articleStr(nextData, "body"))
		if derr != nil {
			return "", derr
		}
		created, cerr := h.blocks.Create(ctx, &blockdto.CreateReq{
			ProjectID: projectID,
			Name:      visualBodyBlockName(articleStr(nextData, "title"), item.Slug),
			Document:  docRaw,
		})
		if cerr != nil {
			return "", cerr
		}
		blockID = created.ID
		nextData["bodyBlockId"] = blockID
	}
	nextData["bodyMode"] = "visual"
	if _, uerr := h.svc.Update(ctx, &contentdto.UpdateReq{
		ProjectID: projectID,
		ID:        articleID,
		Data:      nextData,
	}); uerr != nil {
		return "", uerr
	}
	return articleVisualBodyWorkbenchURL(blockID, articleID, projectID), nil
}

func (h *Handle) switchArticleBodyMode(ctx context.Context, projectID, articleID, mode string) error {
	item, err := h.svc.Get(ctx, &contentdto.GetReq{ProjectID: projectID, ID: articleID})
	if err != nil {
		return err
	}
	nextData := make(map[string]any, len(item.Data)+1)
	maps.Copy(nextData, item.Data)
	nextData["bodyMode"] = mode
	_, uerr := h.svc.Update(ctx, &contentdto.UpdateReq{
		ProjectID: projectID,
		ID:        articleID,
		Data:      nextData,
	})
	return uerr
}

// ArticleVisualBodyOpen 把文章正文切为可视化模式：首次调用时将现有富文本等比转为可视化区块，
// 写入 bodyMode=visual 与 bodyBlockId，返回工作台跳转片段供表单 data-write-nav 导航。
func (h *Handle) ArticleVisualBodyOpen(c *web.Ctx) {
	req, err := binding.ParseForm[contentdto.ArticleVisualBodyReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	workbenchURL, err := h.openArticleVisualBody(c.Request().Context(), req.ProjectID, req.ID)
	if err != nil {
		pageview.FailScene(c, articleErrScene, err)
		return
	}
	pageview.RenderFragment(c, ArticleVisualBodyTemplate, contentdto.ArticleVisualBodyView{
		WorkbenchURL: workbenchURL,
	})
}

// ArticleBodyModeSwitch 在富文本（rich）与可视化正文（visual）之间切换，保留两端已有内容互不丢弃。
func (h *Handle) ArticleBodyModeSwitch(c *web.Ctx) {
	req, err := binding.ParseForm[contentdto.ArticleBodyModeReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	if err := h.switchArticleBodyMode(c.Request().Context(), req.ProjectID, req.ID, req.BodyMode); err != nil {
		pageview.FailScene(c, articleErrScene, err)
		return
	}
	pageview.SuccessMessage(c, contentenums.OkSaved, "已保存。")
}
