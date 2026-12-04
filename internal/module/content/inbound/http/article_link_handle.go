package contenthttp

import (
	"context"
	"strings"

	"github.com/gin-gonic/gin"

	contentdto "go_wp/internal/module/content/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/response"
	seoscore "go_wp/pkg/seo/scoring"
)

const articleLinkIndexSize = 100

func (h *articlePageHandle) ArticleLinkSuggestions(c *gin.Context) {
	ctx := c.Request.Context()
	form, ok := bindArticleLinkRequest(c)
	if !ok {
		response.Success(c, []seoscore.LinkSuggestion{})
		return
	}
	projectID, ok := h.linkSuggestProjectID(ctx, form.ProjectID)
	if !ok {
		response.Success(c, []seoscore.LinkSuggestion{})
		return
	}
	suggestions := articleLinkSuggestions(ctx, h, projectID, form)
	if suggestions == nil {
		suggestions = []seoscore.LinkSuggestion{}
	}
	response.Success(c, suggestions)
}

// articleLinkSuggestions 是内链建议的取数组合：候选文章 → 已发布路径 → 建议。
//
// 这是查询编排，不是入口：控制器只绑定、调用与写响应（分层判据见 AGENTS.md）。
func articleLinkSuggestions(ctx context.Context, h *articlePageHandle, projectID string,
	form *contentdto.ArticleLinkReq) []seoscore.LinkSuggestion {
	rows, err := h.contents.List(ctx, &contentdto.ListReq{ProjectID: projectID, EntityType: "article", Limit: articleLinkIndexSize})
	if err != nil {
		return nil
	}
	ids := make([]string, 0, len(rows))
	rowByd := make(map[string]*contentdto.ContentResp, len(rows))
	for _, r := range rows {
		if r == nil || r.ID == "" {
			continue
		}
		ids = append(ids, r.ID)
		rowByd[r.ID] = r
	}
	cands := make([]seoscore.LinkCandidate, 0, len(ids))
	if h.linkLocator != nil && len(ids) > 0 {
		if paths, perr := h.linkLocator.PublishedEntityPaths(ctx, projectID, "article", "", ids); perr == nil {
			for id, path := range paths {
				r := rowByd[id]
				if r == nil {
					continue
				}
				cands = append(cands, seoscore.LinkCandidate{
					ID:           id,
					Title:        firstNonEmptyString(contentText(r.Data, "title"), r.Slug),
					URL:          path,
					FocusKeyword: contentText(r.Data, "focusKeyword"),
				})
			}
		}
	}

	linked := make(map[string]bool)
	for _, u := range strings.FieldsFunc(form.Linked, func(r rune) bool { return r == '\n' || r == '\r' }) {
		if u = strings.TrimSpace(u); u != "" {
			linked[u] = true
		}
	}
	return seoscore.InternalLinkSuggestions(&seoscore.LinkDocument{
		SelfID: form.ID, FocusKeyword: form.FocusKeyword, LinkedURLs: linked,
	}, cands, 0)
}

// bindArticleLinkRequest 绑定内链建议表单；失败按「没有建议」的既有口径兜底。
func bindArticleLinkRequest(c *gin.Context) (*contentdto.ArticleLinkReq, bool) {
	form, err := binding.ParseForm[contentdto.ArticleLinkReq](c)
	if err != nil {
		return nil, false
	}
	form.Normalize()
	return form, true
}

func (h *articlePageHandle) linkSuggestProjectID(ctx context.Context, formProjectID string) (string, bool) {
	if formProjectID != "" {
		return formProjectID, true
	}
	if h.projects == nil {
		return "", false
	}
	list, err := h.projects.List(ctx)
	if err != nil || len(list) != 1 {
		return "", false
	}
	return list[0].ID, true
}

func firstNonEmptyString(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func contentText(data map[string]any, key string) string {
	s, _ := data[key].(string)
	return strings.TrimSpace(s)
}
