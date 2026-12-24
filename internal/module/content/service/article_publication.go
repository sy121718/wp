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

func ArticlePublication(ctx context.Context, port articleInstanceReader, projects projectcontract.ProjectReader, tpl contenttemplatecontract.ContentTemplateService, item *contentdto.ContentResp, projectID, siteID string, options []contentdto.OptionResp) (contentdto.ArticlePublishBlockResp, error) {
	out := contentdto.ArticlePublishBlockResp{PublishConfigured: true, Projects: options, ProjectID: projectID}
	if projectID == "" {
		return out, nil
	}
	inst, err := port.GetByEntity(ctx, &presentationdto.GetByEntityReq{EntityType: "article", EntityID: item.ID, ProjectID: projectID, SiteID: siteID})
	if err != nil {
		if status, _ := facing.StatusOf(err); status != http.StatusNotFound {
			return out, err
		}
	}
	if inst != nil {
		out.InstanceExists = true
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
	} else {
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
