package contenthttp

import (
	"context"
	"strings"

	contentdto "go_wp/internal/module/content/dto"
	"go_wp/pkg/binding"
	seoscore "go_wp/pkg/seo/scoring"
	"go_wp/pkg/web"
)

const articleLinkIndexSize = 100

// ArticleLinkSuggestions 是可选的编辑建议。输入或候选索引不可用时沿用空数组协议。
func (h *Handle) ArticleLinkSuggestions(c *web.Ctx) (any, error) {
	form, err := binding.Form[contentdto.ArticleLinkReq](c)
	if err != nil {
		return []seoscore.LinkSuggestion{}, nil
	}
	form.Normalize()
	ctx := c.Context()
	projectID, ok := h.linkSuggestProjectID(ctx, form.ProjectID)
	if !ok {
		return []seoscore.LinkSuggestion{}, nil
	}
	suggestions := articleLinkSuggestions(ctx, h, projectID, form)
	if suggestions == nil {
		suggestions = []seoscore.LinkSuggestion{}
	}
	return suggestions, nil
}

// articleLinkSuggestions 是内链建议的取数组合：候选文章 → 已发布路径 → 建议。
//
// 这是查询编排，不是入口：控制器只绑定、调用与写响应（分层判据见 AGENTS.md）。
func articleLinkSuggestions(ctx context.Context, h *Handle, projectID string,
	form *contentdto.ArticleLinkReq) []seoscore.LinkSuggestion {
	rows, err := h.svc.List(ctx, &contentdto.ListReq{ProjectID: projectID, EntityType: "article", Limit: articleLinkIndexSize})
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

func (h *Handle) linkSuggestProjectID(ctx context.Context, formProjectID string) (string, bool) {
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
