package contenthttp

import (
	"context"
	"errors"
	"net/http"

	blockenums "go_wp/internal/module/block/enums"
	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	contentservice "go_wp/internal/module/content/service"
	pagecontract "go_wp/internal/module/page/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/l10n"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

const (
	ArticlesPageTemplate   = "admin/content/articles.html"
	ArticleNewPageTemplate = "admin/content/article_new.html"

	ArticleEditPageTemplate = "admin/content/article_edit.html"

	// ArticleDetailPageTemplate 是文章详情（只读 + 发布 / 预览 / 复制）整页模板。
	ArticleDetailPageTemplate = "admin/content/article_detail.html"

	ArticleCreatedTemplate = "admin/content/components/article_created.html"

	ArticleVisualBodyTemplate = "admin/content/components/article_visual_body.html"

	ArticleStaleDrawerTemplate = "admin/partials/stale_pages_drawer.html"
)

const (
	articleEntityType = "article"
)

type articlePublishPort interface {
	ActiveInstancePaths(siteID string, publications []presentationdto.InstancePublicationResp) ([]presentationdto.ActiveInstancePath, error)
	GetByEntity(ctx context.Context, req *presentationdto.GetByEntityReq) (res *presentationdto.InstanceResp, err error)
	CreateInstance(ctx context.Context, req *presentationdto.CreateInstanceReq) (res *presentationdto.InstanceResp, err error)
	Rebuild(ctx context.Context, req *presentationdto.RebuildReq) (res *presentationdto.InstanceResp, err error)

	UpdateURL(ctx context.Context, req *presentationdto.UpdateURLReq) (res *presentationdto.InstanceResp, err error)

	PreviewInstance(ctx context.Context, req *presentationdto.PreviewInstanceReq) (res *presentationdto.PreviewInstanceResp, err error)

	// ReapplyPreset 按指定模板（空串则按绑定默认）重新发布，切换模板与切回跟随模板共用。
	ReapplyPreset(ctx context.Context, req *presentationdto.ReapplyPresetReq) (res *presentationdto.InstanceResp, err error)

	presentationcontract.DetailBatchPort
}

// ArticlePagePort 是文章后台页面所需的最小页面端口。
type ArticlePagePort interface {
	Create(ctx context.Context, req *pagecontract.CreateReq) (res *pagecontract.PageResp, err error)
	ListArticleCopies(ctx context.Context, req *pagecontract.ArticleCopyListReq) (res []pagecontract.ArticleCopyResp, err error)
	ListStalePages(ctx context.Context, req *pagecontract.StalePageListReq) (res *pagecontract.StalePageListResp, err error)
}

// ArticleProjectPort 是文章后台页面所需的最小工程端口（选择器 + 详情页路径解析）。
// ArticleProjectPort 是文章页与发布路径派生共用的工程读口，直接复用契约里的 ProjectReader。
type ArticleProjectPort = projectcontract.ProjectReader

// ArticlePublishTargetPort 是文章编辑页多站投放的最小读写端口，由组合根注入以避免引入依赖环。
type ArticlePublishTargetPort interface {
	ListTargetSiteIDs(ctx context.Context, projectID, entityType, entityID string) ([]string, error)
	ReplaceTargets(ctx context.Context, projectID, entityType, entityID string, siteIDs []string) ([]string, error)
}

func (h *Handle) ArticlesPage(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[contentdto.ArticleListQuery](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	projectID, projects, err := contentservice.ArticleProjects(ctx, h.projects, q.ProjectID)
	if err != nil {
		return nil, err
	}
	cats, err := contentservice.ArticleCategoryOptions(ctx, h.svc, projectID)
	if err != nil {
		return nil, err
	}
	list, err := contentservice.ReadArticles(ctx, h.svc, h.publishedEntities, projectID, q, cats)
	if err != nil {
		return nil, err
	}
	return c.View(ArticlesPageTemplate, &contentdto.ArticleListPageResp{ArticleListResult: *list, Projects: projects, StaleImpact: articleStaleImpact(ctx, h)}), nil
}

func (h *Handle) ArticleNewPage(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[contentdto.ArticleIDQuery](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	projectID, _, err := contentservice.ArticleProjects(ctx, h.projects, q.ProjectID)
	if err != nil {
		return nil, err
	}
	cats, err := contentservice.ArticleCategoryOptions(ctx, h.svc, projectID)
	if err != nil {
		return nil, err
	}
	return c.View(ArticleNewPageTemplate, &contentdto.ArticleNewPageResp{
		Form:                &contentdto.ArticleFormResp{ProjectID: projectID},
		CategoryOptions:     cats,
		VisualBodyAvailable: h.blocks != nil,
	}), nil
}

func (h *Handle) ArticleEditPage(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[contentdto.ArticleIDQuery](c)
	if err != nil {
		return nil, err
	}
	q.Normalize()
	ctx := c.Request().Context()
	projectID, projects, err := contentservice.ArticleProjects(ctx, h.projects, q.ProjectID)
	if err != nil {
		return nil, err
	}
	var item *contentdto.ContentResp
	if q.ID != "" {
		item, err = contentservice.ArticleByID(ctx, h.svc, projectID, q.ID)
		if err != nil {
			return nil, err
		}
	}
	data, err := h.articleEditData(ctx, item, projectID, projects, q.Lang, response.RequestLanguage(c))
	if err != nil {
		return nil, err
	}
	return c.View(ArticleEditPageTemplate, data), nil
}

func (h *Handle) articleEditData(ctx context.Context, item *contentdto.ContentResp, projectID string, projects []contentdto.OptionResp, lang, scoreLang string) (*contentdto.ArticleEditPageResp, error) {
	cats, err := contentservice.ArticleCategoryOptions(ctx, h.svc, projectID)
	if err != nil {
		return nil, err
	}
	form := contentservice.ArticleForm(item, projectID, cats)
	data := &contentdto.ArticleEditPageResp{
		IsNew: item == nil, Form: form, CategoryOptions: cats, VisualBodyAvailable: h.blocks != nil && item != nil,
	}
	if h.l10n != nil && item != nil {
		data.L10n, err = h.l10n.EditFacts(ctx, projectID, l10n.EntityArticle, item.ID, lang)
		if err != nil {
			return nil, err
		}
	}
	data.Score = contentservice.ArticleEditScore(item, form, scoreLang)
	data.Sites, data.TargetSiteIDs, data.TargetSites, err = contentservice.ArticleSitesAndTargets(ctx, h.sites, h.targets, projectID, form.ID)
	if err != nil {
		return nil, err
	}
	data.ArticleImportBlockResp = contentservice.ArticleImportBlock(h.pages, item, form.ID, data.Sites)
	data.ArticleCopyListBlockResp = contentservice.ArticleCopies(ctx, h.pages, form.ID, projectID, projects)
	return data, nil
}

func (h *Handle) ArticleDetailPage(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[contentdto.ArticleIDQuery](c)
	if err != nil {
		return nil, err
	}
	q.Normalize()
	if q.ID == "" {
		return nil, contentenums.Err(contentenums.ErrInvalidParam)
	}
	ctx := c.Request().Context()
	projectID, projects, err := contentservice.ArticleProjects(ctx, h.projects, q.ProjectID)
	if err != nil {
		return nil, err
	}
	siteID, err := contentservice.ArticleSiteID(ctx, h.sites, projectID, q.SiteID)
	if err != nil {
		return nil, err
	}
	item, err := contentservice.ArticleByID(ctx, h.svc, projectID, q.ID)
	if err != nil {
		return nil, err
	}
	data := &contentdto.ArticleDetailPageResp{Form: contentservice.ArticleForm(item, projectID, nil), SelectedSiteID: siteID, SiteID: siteID}
	if h.publishInstances == nil {
		data.ArticlePublishBlockResp = articlePublishUnavailable(facing.Msg{Key: contentenums.PublishErrDepsMissing, Fallback: "发布能力未装配（装配缺陷），本页只显示文章内容。"})
	} else {
		data.ArticlePublishBlockResp, err = contentservice.ArticlePublication(ctx, h.publishInstances, h.projects, h.tpl, item, projectID, siteID, projects)
		if err != nil {
			return nil, err
		}
	}
	if h.tpl != nil && data.ProjectID != "" {
		resolved, err := h.tpl.ResolveTemplateScoped(ctx, data.ProjectID, articleEntityType)
		if err != nil {
			if status, _ := facing.StatusOf(err); status != http.StatusNotFound {
				return nil, err
			}
		}
		if resolved != nil {
			data.TemplateID = resolved.TemplateID
		}
	}
	return c.View(ArticleDetailPageTemplate, data), nil
}

func (h *Handle) ArticleCreate(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[contentdto.ArticleFormReq](c)
	if err != nil {
		return nil, err
	}
	form.Normalize()
	if form.OpenVisual == "1" {
		if status, key := mw.CasbinDecide(c, "/api/block/create", http.MethodPost); status != 0 {
			return nil, facing.WithStatus(enums.AuthError(key), status)
		}
	}
	created, err := contentservice.CreateArticle(c.Request().Context(), h.svc, h.projects, h.blocks, form)
	if err != nil {
		return nil, err
	}
	return c.Fragment(ArticleCreatedTemplate, created), nil
}

func (h *Handle) ArticleUpdate(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.ParseForm[contentdto.ArticleFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	if err := contentservice.UpdateArticle(c.Request().Context(), h.svc, h.projects, form); err != nil {
		pageview.FailScene(c, articleErrScene, err)
		return
	}
	// 编辑是普通表单写：成功交共享成功出口（单根状态节点），失败进入发起宿主的错误区。
	// 不再回 JSON —— 同一页面里的新建已是 HTML 结论，更新没有理由是另一种协议。
	pageview.SuccessMessage(c, contentenums.OkSaved, "已保存。")
}

func (h *Handle) ArticleDelete(c *web.Ctx) {
	req, err := binding.ParseForm[contentdto.ArticleDeleteReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrMissingID))
		return
	}
	if req.ID == "" {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrMissingID))
		return
	}
	if err := h.svc.Delete(c.Request().Context(), &contentdto.DeleteReq{ProjectID: req.ProjectID, ID: req.ID}); err != nil {
		pageview.FailScene(c, articleErrScene, err)
		return
	}
	pageview.SuccessMessage(c, contentenums.OkDeleted, "文章已删除。")
}

func (h *Handle) ArticlesBulkDelete(c *web.Ctx) {
	req, err := binding.ParseForm[contentdto.ArticleBulkDeleteReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	// 原始 ids 原样交给 service：去重、上限与整批拒绝都归它。
	if err := h.svc.BulkDeleteArticles(c.Request().Context(), req.ProjectID, req.IDs); err != nil {
		pageview.FailScene(c, articleErrScene, err)
		return
	}
	pageview.Success(c)
}

func (h *Handle) ArticlesBulkCategory(c *web.Ctx) {
	req, err := binding.ParseForm[contentdto.ArticleBulkCategoryReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	if err := h.svc.BulkUpdateArticleCategory(c.Request().Context(), req.ProjectID, req.IDs, req.CategoryID); err != nil {
		pageview.FailScene(c, articleErrScene, err)
		return
	}
	pageview.SuccessMessage(c, contentenums.OkSaved, "已保存。")
}

const staleImpactPageLimit = 8

func articleStaleImpact(ctx context.Context, h *Handle) *contentdto.StaleImpactResp {
	if h.pages == nil {
		return &contentdto.StaleImpactResp{Hint: facing.Msg{Key: blockenums.ImpactUnavailableNoPageCapability, Fallback: "页面能力未装配，本次无法统计待重建影响面。"}}
	}
	res, err := h.pages.ListStalePages(ctx, &pagecontract.StalePageListReq{Limit: staleImpactPageLimit, Descending: true})
	if err != nil || res == nil {
		if err == nil {
			err = errors.New("全站待重建清单返回空结果")
		}
		logger.Scene("content").Error(err, "读取全站待重建清单失败，待重建影响面本次不可用")
		return &contentdto.StaleImpactResp{Hint: facing.Msg{Key: blockenums.ImpactUnavailableProjectReadFailed, Fallback: "读取站点工程失败，本次无法统计待重建影响面。"}}
	}
	return &contentdto.StaleImpactResp{Available: true, Total: res.Total}
}

func (h *Handle) ArticleStaleDrawer(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	if h.pages == nil {
		return nil, facing.WithStatus(contentenums.Err(contentenums.ErrNotFound), http.StatusNotFound)
	}
	result, err := h.pages.ListStalePages(c.Request().Context(), &pagecontract.StalePageListReq{Limit: staleImpactPageLimit, Descending: true})
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("全站待重建清单返回空结果")
	}
	return c.Fragment(ArticleStaleDrawerTemplate, contentservice.ArticleStalePages(result, staleImpactPageLimit)), nil
}

const articleErrScene = "content"
