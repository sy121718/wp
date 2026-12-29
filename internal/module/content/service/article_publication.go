package contentservice

import (
	"context"
	"net/http"
	"strings"

	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationenums "go_wp/internal/module/presentation/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/facing"
)

// ArticlePublishTargets 批量发布只面向工程默认站点，投放资格仍由发布服务逐项核验。
func ArticlePublishTargets(ctx context.Context, projects projectcontract.ProjectReader, sites projectcontract.SiteReader, projectID string, articles []*contentdto.ContentResp) ([]presentationcontract.DetailTarget, error) {
	siteID, err := ArticleSiteID(ctx, sites, projectID, "")
	if err != nil {
		return nil, err
	}
	if siteID == "" {
		return nil, contentenums.Err(contentenums.PublishErrUnavailable)
	}
	patterns, err := articlePatterns(ctx, projects, projectID)
	if err != nil {
		return nil, err
	}
	targets := make([]presentationcontract.DetailTarget, 0, len(articles))
	for _, item := range articles {
		targets = append(targets, presentationcontract.DetailTarget{SiteID: siteID, EntityID: item.ID, DefaultPath: articleDetailPath(patterns, item)})
	}
	return targets, nil
}

func articlePatterns(ctx context.Context, projects projectcontract.ProjectReader, projectID string) (map[string]string, error) {
	if projects == nil {
		return nil, nil
	}
	p, err := projects.Detail(ctx, &projectcontract.DetailReq{ID: projectID})
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, contentenums.Err(contentenums.ErrNotFound)
	}
	return projectcontract.ParseSiteSettings(p.Settings).URLPatterns, nil
}

const articleImportPathPrefix = "/article-"

func articleDetailPath(patterns map[string]string, item *contentdto.ContentResp) string {
	slug, id, category := item.Slug, item.ID, articleStr(item.Data, "categorySlug")
	if catSlug := strings.Trim(category, "/"); catSlug != "" && slug != "" {
		return articleImportPathPrefix + catSlug + "/" + strings.Trim(slug, "/")
	}
	if p := projectcontract.DetailPath(projectcontract.KindArticle, slug, id, patterns); p != "" {
		return p
	}
	if slug == "" {
		return articleImportPathPrefix + "new"
	}
	return articleImportPathPrefix + slug
}

type articleInstanceReader interface {
	ActiveInstancePaths(siteID string, publications []presentationdto.InstancePublicationResp) ([]presentationdto.ActiveInstancePath, error)
	GetByEntity(context.Context, *presentationdto.GetByEntityReq) (*presentationdto.InstanceResp, error)
}

// articleInstance 预览与编辑入口使用同一站点、同一篇文章的实例。
func articleInstance(ctx context.Context, port articleInstanceReader, projectID, siteID, articleID string) (*presentationdto.InstanceResp, error) {
	inst, err := port.GetByEntity(ctx, &presentationdto.GetByEntityReq{EntityType: "article", EntityID: articleID, ProjectID: projectID, SiteID: siteID})
	if err != nil {
		if status, _ := facing.StatusOf(err); status == http.StatusNotFound {
			return nil, nil
		}
		return nil, err
	}
	if inst == nil || inst.ID == "" || inst.SiteID != siteID || inst.ProjectID != projectID || inst.EntityType != "article" || inst.EntityID != articleID {
		return nil, contentenums.Err(contentenums.ErrNotFound)
	}
	return inst, nil
}

// ArticleLayout 只读取当前布局和可访问路径，编辑页不加载发布选项。
func ArticleLayout(ctx context.Context, port articleInstanceReader, tpl contenttemplatecontract.ContentTemplateService, projectID, siteID, articleID string) (contentdto.ArticlePublishBlockResp, error) {
	out := contentdto.ArticlePublishBlockResp{ProjectID: projectID}
	if projectID == "" || siteID == "" || port == nil {
		return out, nil
	}
	out.PublishConfigured = true
	inst, err := articleInstance(ctx, port, projectID, siteID, articleID)
	if err != nil {
		return out, err
	}
	if inst != nil {
		out.InstanceExists = true
		out.InstanceID = inst.ID
		out.URLPath, out.Stale, out.Status = inst.URLPath, inst.Stale, inst.Status
		out.RenderMode = inst.RenderMode
		out.CurrentTemplateID = inst.TemplateID
		if len(inst.Publications) != 0 {
			out.Publications, err = port.ActiveInstancePaths(siteID, inst.Publications)
			if err != nil {
				return out, err
			}
		}
		out.Published = len(out.Publications) != 0
	}
	out.TemplateID = out.CurrentTemplateID
	if out.TemplateID == "" && tpl != nil {
		resolved, err := tpl.ResolveTemplateScoped(ctx, projectID, "article")
		if err != nil {
			if status, _ := facing.StatusOf(err); status != http.StatusNotFound {
				return out, err
			}
		} else if resolved != nil {
			out.TemplateID = resolved.TemplateID
		}
	}
	return out, nil
}

func ArticlePublication(ctx context.Context, port articleInstanceReader, projects projectcontract.ProjectReader, tpl contenttemplatecontract.ContentTemplateService, item *contentdto.ContentResp, projectID, siteID string, options []contentdto.OptionResp) (contentdto.ArticlePublishBlockResp, error) {
	out, err := ArticleLayout(ctx, port, tpl, projectID, siteID, item.ID)
	if err != nil || !out.PublishConfigured {
		return out, err
	}
	out.Projects = options
	for _, option := range options {
		if option.ID == projectID {
			out.ProjectName = option.Name
			break
		}
	}
	if !out.InstanceExists {
		patterns, err := articlePatterns(ctx, projects, projectID)
		if err != nil {
			return out, err
		}
		out.DefaultURLPath = articleDetailPath(patterns, item)
	}
	if tpl != nil {
		out.Templates, err = tpl.ListDetailVersions(ctx, projectID, "article")
		if err != nil {
			return out, err
		}
		out.HasTemplates = len(out.Templates) > 0
	}
	return out, nil
}

func ArticleIDs(articles []*contentdto.ContentResp) []string {
	ids := make([]string, len(articles))
	for i, article := range articles {
		ids[i] = article.ID
	}
	return ids
}

type articlePublisher interface {
	CreateInstance(context.Context, *presentationdto.CreateInstanceReq) (*presentationdto.InstanceResp, error)
	ActiveInstancePaths(string, []presentationdto.InstancePublicationResp) ([]presentationdto.ActiveInstancePath, error)
}

func PublishArticle(ctx context.Context, sites projectcontract.SiteReader, port articlePublisher, form *contentdto.ArticlePublishReq) error {
	if port == nil {
		return contentenums.Err(contentenums.PublishErrUnavailable)
	}
	siteID, err := ArticleWriteSiteID(ctx, sites, form.ProjectID, form.SiteID)
	if err != nil {
		return err
	}
	path := form.URLPath
	if path == "" {
		return contentenums.Err(contentenums.PublishErrNoURLPath)
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	inst, err := port.CreateInstance(ctx, &presentationdto.CreateInstanceReq{
		EntityType: "article", EntityID: form.ID,
		URLPath: path, ProjectID: form.ProjectID, SiteID: siteID, TemplateID: form.TemplateID,
	})
	if err != nil {
		return err
	}
	var paths []presentationdto.ActiveInstancePath
	if inst != nil && len(inst.Publications) != 0 {
		paths, err = port.ActiveInstancePaths(siteID, inst.Publications)
		if err != nil {
			return err
		}
	}
	if len(paths) == 0 {
		return presentationenums.Err(presentationenums.ErrBuildFailed)
	}
	return nil
}

type articleTemplateWriter interface {
	GetByEntity(context.Context, *presentationdto.GetByEntityReq) (*presentationdto.InstanceResp, error)
	ReapplyPreset(context.Context, *presentationdto.ReapplyPresetReq) (*presentationdto.InstanceResp, error)
}

func SwitchArticleTemplate(ctx context.Context, sites projectcontract.SiteReader, port articleTemplateWriter, form *contentdto.ArticleSwitchTemplateReq) error {
	siteID, err := ArticleWriteSiteID(ctx, sites, form.ProjectID, form.SiteID)
	if err != nil {
		return err
	}
	inst, err := port.GetByEntity(ctx, &presentationdto.GetByEntityReq{
		EntityType: "article", EntityID: form.ID, ProjectID: form.ProjectID, SiteID: siteID,
	})
	if err != nil {
		return err
	}
	if inst == nil || inst.ID == "" {
		return presentationenums.Err(presentationenums.ErrNotFound)
	}
	_, err = port.ReapplyPreset(ctx, &presentationdto.ReapplyPresetReq{
		InstanceID: inst.ID, ProjectID: form.ProjectID, TemplateID: strings.TrimSpace(form.TemplateID),
	})
	return err
}

// ArticlePreviewRequest 不接受客户端自报实例 ID。本站尚无实例时仍可预览文章的共享模板。
func ArticlePreviewRequest(ctx context.Context, sites projectcontract.SiteReader, port articleInstanceReader, q *contentdto.ArticleIDQuery) (*presentationdto.PreviewInstanceReq, error) {
	siteID, err := ArticleSiteID(ctx, sites, q.ProjectID, q.SiteID)
	if err != nil {
		return nil, err
	}
	req := &presentationdto.PreviewInstanceReq{ProjectID: q.ProjectID, EntityType: "article", EntityID: q.ID, Lang: q.Lang}
	if siteID != "" {
		inst, err := articleInstance(ctx, port, q.ProjectID, siteID, q.ID)
		if err != nil {
			return nil, err
		}
		if inst != nil {
			req.InstanceID = inst.ID
		}
	}
	return req, nil
}
