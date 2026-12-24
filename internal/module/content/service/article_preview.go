package contentservice

import (
	"context"
	"net/http"
	"strings"

	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	pagecontract "go_wp/internal/module/page/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/builder/richdoc"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	seoscore "go_wp/pkg/seo"
	"go_wp/pkg/seo/scoreview"
)

// ArticleScore 统一编辑页、实时评分和已保存文章抽屉的分析结果。
func ArticleScore(data map[string]any, articleURL, lang string) scoreview.View {
	sv := scoreview.Of(seoscore.ScoreArticle(data, articleURL, lang))
	if !sv.OK {
		return sv
	}

	sv.SerpTitle = articleStr(data, "title")
	sv.HasSerpTitle = strings.TrimSpace(sv.SerpTitle) != ""
	sv.SerpDesc = articleStr(data, "excerpt")
	sv.HasSerpDesc = strings.TrimSpace(sv.SerpDesc) != ""
	sv.SerpURL = articleURL
	sv.HasSerpURL = strings.TrimSpace(sv.SerpURL) != ""
	return sv
}

// ArticleByID 只接受指定工程的文章，不能用其他内容类型代替。
func ArticleByID(ctx context.Context, svc contentcontract.ContentService, projectID, id string) (*contentdto.ContentResp, error) {
	item, err := svc.Get(ctx, &contentdto.GetReq{ProjectID: projectID, ID: id})
	if err != nil {
		return nil, err
	}
	if item == nil || item.ID != id || item.EntityType != contentcontract.EntityTypeArticle {
		return nil, facing.WithStatus(contentenums.Err(contentenums.ErrNotFound), http.StatusNotFound)
	}
	return item, nil
}

// ArticlePageDraft 在源工程内重新核对目标站点，只复制保存过的正文；来源 ID 仅作溯源。
func ArticlePageDraft(ctx context.Context, sites projectcontract.SiteReader, item *contentdto.ContentResp, form *contentdto.ArticleImportReq) (*pagecontract.CreateReq, error) {
	site, err := sites.GetSite(ctx, form.ProjectID, form.SiteID)
	if err != nil {
		return nil, err
	}
	if site == nil || site.ProjectID != form.ProjectID || site.ID != form.SiteID {
		return nil, facing.WithStatus(contentenums.Err(contentenums.ErrNotFound), http.StatusNotFound)
	}
	res, err := articleCopyNodes(item.Data)
	if err != nil {
		return nil, err
	}
	if len(res.Nodes) == 0 {
		return nil, facing.WithStatus(contentenums.Err(contentenums.ImportErrEmptyBody), http.StatusBadRequest)
	}
	doc, err := articleImportDocument(item.Data, res.Nodes)
	if err != nil {
		return nil, err
	}
	return &pagecontract.CreateReq{
		ProjectID:         site.ProjectID,
		SiteID:            site.ID,
		Kind:              "home",
		ContentTargetType: "none",
		SourceArticleID:   &item.ID,
		DraftPath:         form.DraftPath,
		DraftDocument:     doc,
	}, nil
}

// articleCopyNodes 供转换预览和建页共用。复制已保存的文字和图片值，不留下指向原文章的动态绑定。
func articleCopyNodes(data map[string]any) (*richdoc.Result, error) {
	res, err := richdoc.HTMLToNodes(articleStr(data, "body"))
	if err != nil || len(res.Nodes) == 0 {
		return res, err
	}
	var intro []*core.Node
	if title := articleStr(data, "title"); title != "" {
		props, err := json.Marshal(map[string]string{"text": title, "tag": "h1"})
		if err != nil {
			return nil, err
		}
		intro = append(intro, &core.Node{ID: "copy-title", Type: "core.heading", Props: props})
	}
	if cover := articleStr(data, "featuredImage"); cover != "" {
		props, err := json.Marshal(map[string]string{"src": cover, "alt": articleStr(data, "featuredImageAlt")})
		if err != nil {
			return nil, err
		}
		intro = append(intro, &core.Node{ID: "copy-cover", Type: "core.image", Props: props})
	}
	res.Nodes = append(intro, res.Nodes...)
	return res, nil
}

func articleImportDocument(data map[string]any, nodes []*core.Node) (json.RawMessage, error) {
	seo := map[string]any{"schemaType": "article"}
	if v := articleStr(data, "title"); v != "" {
		seo["title"] = v
	}
	if v := articleStr(data, "excerpt"); v != "" {
		seo["description"] = v
	}
	if v := articleStr(data, "focusKeyword"); v != "" {
		seo["focusKeyword"] = v
	}
	doc := map[string]any{
		"settings": map[string]any{

			"layout": map[string]any{"mode": "full"},
			"seo":    seo,
		},
		"root": nodes,
	}
	return json.Marshal(doc)
}

func ArticleImportPreview(data map[string]any) (*contentdto.ArticleImportPreviewView, error) {
	res, err := articleCopyNodes(data)
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	order := make([]string, 0, len(res.Nodes))
	for _, n := range res.Nodes {
		if n == nil {
			continue
		}
		if _, seen := counts[n.Type]; !seen {
			order = append(order, n.Type)
		}
		counts[n.Type]++
	}

	view := &contentdto.ArticleImportPreviewView{NodeCount: len(res.Nodes), Lossless: len(res.Warnings) == 0}
	for _, t := range order {
		view.Types = append(view.Types, contentdto.ArticleImportTypeView{Type: t, Count: counts[t]})
	}
	for _, w := range res.Warnings {
		view.Warnings = append(view.Warnings, contentdto.ArticleImportWarningView{Tag: w.Tag, Action: string(w.Action), Detail: w.Detail})
	}
	return view, nil
}

func ArticleImportBlock(pages pagecontract.ArticleCopyReader, item *contentdto.ContentResp, id string, sites []projectcontract.SiteResp) contentdto.ArticleImportBlockResp {
	if id == "" || item == nil || pages == nil || len(sites) == 0 {
		return contentdto.ArticleImportBlockResp{}
	}
	slug := item.Slug
	if slug == "" {
		slug = "new"
	}
	return contentdto.ArticleImportBlockResp{ImportAvailable: true, ImportDefaultPath: "/article-" + slug, ImportHasPublished: articleStr(item.Data, "body") != ""}
}

// ArticleCopies 只查来源工程的副本，保留查询失败和无副本两种结果。
func ArticleCopies(ctx context.Context, pages pagecontract.ArticleCopyReader, id, projectID string, projects []contentdto.OptionResp) contentdto.ArticleCopyListBlockResp {
	if id == "" || pages == nil || projectID == "" {
		return contentdto.ArticleCopyListBlockResp{}
	}
	out := contentdto.ArticleCopyListBlockResp{Visible: true}
	rows, err := pages.ListArticleCopies(ctx, &pagecontract.ArticleCopyListReq{ProjectID: projectID, ArticleID: id})
	if err != nil {
		out.QueryFailed = true
		return out
	}
	var name string
	for _, p := range projects {
		if p.ID == projectID {
			name = p.Name
			break
		}
	}
	for _, row := range rows {
		if row.ProjectID == projectID {
			out.Rows = append(out.Rows, articleCopyRowOf(row, name))
		}
	}
	return out
}

func articleCopyRowOf(row pagecontract.ArticleCopyResp, projectName string) contentdto.ArticleCopyRowResp {
	pubs := make([]contentdto.ArticleCopyPublicPath, 0, len(row.Publications))
	for _, pub := range row.Publications {
		if pub.ArtifactID == nil || *pub.ArtifactID == "" || strings.TrimSpace(pub.ActivePath) == "" {
			continue
		}
		pubs = append(pubs, contentdto.ArticleCopyPublicPath{Lang: pub.Lang, Path: pub.ActivePath})
	}
	return contentdto.ArticleCopyRowResp{
		PageID:       row.PageID,
		ProjectID:    row.ProjectID,
		ProjectName:  projectName,
		DraftPath:    row.DraftPath,
		Published:    row.Published,
		Publications: pubs,
	}
}

// ArticleEditScore 取编辑表单的主分类和文章路径作为评测上下文。
func ArticleEditScore(item *contentdto.ContentResp, form contentdto.ArticleEditFormResp, lang string) scoreview.View {
	if item == nil {
		return ArticleScore(nil, "", lang)
	}
	return ArticleScore(item.Data, ArticlePreviewURL(form.CategorySlug, form.Slug), lang)
}
