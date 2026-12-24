package contentservice

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplateenums "go_wp/internal/module/contenttemplate/enums"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationenums "go_wp/internal/module/presentation/enums"
	"go_wp/pkg/facing"
)

// ArticleCategoryData 统一分类新建与编辑的排序值和 SEO 回退规则。
func ArticleCategoryData(form *contentdto.ArticleCategoryFormReq) map[string]any {
	order, err := strconv.Atoi(form.SortOrder)
	if err != nil {
		order = 0
	}
	return map[string]any{
		"title": form.Title, "description": form.Description,
		"featuredImage": form.FeaturedImage, "featuredImageAlt": form.FeaturedImageAlt,
		"sortOrder": order, "parentId": form.ParentID,
		"seoTitle":       cmp.Or(form.SEOTitle, form.Title),
		"seoDescription": cmp.Or(form.SEODescription, form.Description),
	}
}

// ArticleCategoryRows 分类树不分页，先过滤再一次性读取本站归档。
func ArticleCategoryRows(ctx context.Context, svc contentcontract.ContentService, archives presentationcontract.ArchiveStateReader, projectID, siteID, keyword string) ([]contentdto.ArticleCategoryRowResp, error) {
	if projectID == "" {
		return nil, nil
	}
	tree, err := svc.ArticleCategoryTreeOrder(ctx, projectID, keyword)
	if err != nil || len(tree) == 0 {
		return nil, err
	}
	counts, err := svc.ArticleCategoryCounts(ctx, projectID)
	if err != nil {
		return nil, err
	}
	var states map[string]presentationdto.ArchiveState
	if archives != nil && siteID != "" {
		ids := make([]string, len(tree))
		for i, n := range tree {
			ids[i] = n.ID
		}
		states, err = archives.ArchiveStates(ctx, projectID, siteID, contentcontract.EntityTypeArticleCategory, ids)
		if err != nil {
			return nil, err
		}
	}
	rows := make([]contentdto.ArticleCategoryRowResp, len(tree))
	for i, n := range tree {
		state := states[n.ID]
		rows[i] = contentdto.ArticleCategoryRowResp{
			ArticleCategoryNode: n, ProjectID: projectID, ArticleCount: counts[n.ID],
			ArchivePath: state.URLPath, Published: state.Published, HasCustomLanding: state.HasCustomLanding,
		}
	}
	return rows, nil
}

func ArticleCategory(ctx context.Context, svc contentcontract.ContentService, projectID, id string) (*contentdto.ContentResp, error) {
	if strings.TrimSpace(id) == "" || projectID == "" {
		return nil, facing.WithStatus(contentenums.Err(contentenums.ErrMissingID), http.StatusBadRequest)
	}
	cat, err := svc.Get(ctx, &contentdto.GetReq{ProjectID: projectID, ID: id})
	if err != nil {
		return nil, err
	}
	if cat == nil || cat.EntityType != contentcontract.EntityTypeArticleCategory {
		return nil, facing.WithStatus(contentenums.Err(contentenums.ErrNotFound), http.StatusNotFound)
	}
	return cat, nil
}

func ArticleCategoryForm(ctx context.Context, svc contentcontract.ContentService, projectID, id string) (contentdto.ArticleCategoryDrawerForm, error) {
	got, err := ArticleCategory(ctx, svc, projectID, id)
	if err != nil {
		return contentdto.ArticleCategoryDrawerForm{}, err
	}
	return contentdto.ArticleCategoryDrawerForm{
		ProjectID: projectID, ID: got.ID, Title: articleStr(got.Data, "title"), Slug: got.Slug,
		Description:   articleStr(got.Data, "description"),
		FeaturedImage: articleStr(got.Data, "featuredImage"), FeaturedImageAlt: articleStr(got.Data, "featuredImageAlt"),
		SortOrder: articleInt(got.Data, "sortOrder"), ParentID: articleStr(got.Data, "parentId"),
		SEOTitle: articleStr(got.Data, "seoTitle"), SEODescription: articleStr(got.Data, "seoDescription"),
	}, nil
}

func ArticleCategoryLanding(ctx context.Context, tpl contenttemplatecontract.ContentTemplateService, archives presentationcontract.ArchiveStateReader, projectID, siteID, id string) (contentdto.ArticleCategoryLandingView, error) {
	view := contentdto.ArticleCategoryLandingView{EntityID: id, SelectedSiteID: siteID}
	if archives == nil || siteID == "" || tpl == nil {
		return view, nil
	}
	states, err := archives.ArchiveStates(ctx, projectID, siteID, contentcontract.EntityTypeArticleCategory, []string{id})
	if err != nil {
		return view, err
	}
	state := states[id]
	view.Available = true
	view.InstanceID, view.TemplateID, view.ArchivePath = state.InstanceID, state.TemplateID, state.URLPath
	view.HasCustomLanding, view.Published, view.PublicURL = state.HasCustomLanding, state.Published, state.ActivePath
	list, err := tpl.List(ctx, &contenttemplatedto.ListReq{EntityType: contentcontract.EntityTypeArticleCategory, ProjectID: projectID})
	if err != nil {
		return view, err
	}
	for _, t := range list {
		if t != nil {
			view.Templates = append(view.Templates, contentdto.ArticleCategoryTemplateOption{ID: t.ID, Name: t.Name})
		}
	}
	def, err := tpl.ResolveTemplateByRoleScoped(ctx, projectID, contentcontract.EntityTypeArticleCategory, contenttemplatecontract.TemplateRoleArchive)
	if err != nil {
		if errors.Is(err, contenttemplateenums.Err(contenttemplateenums.ErrNotFound)) {
			return view, nil
		}
		return view, err
	}
	if def != nil {
		view.DefaultTemplateID = def.TemplateID
	}
	return view, nil
}

type ArticleArchiveReader interface {
	GetByEntity(context.Context, *presentationdto.GetByEntityReq) (*presentationdto.InstanceResp, error)
}

func ArticleCategoryArchive(ctx context.Context, instances ArticleArchiveReader, projectID, siteID, id string) (*presentationdto.InstanceResp, error) {
	if instances == nil {
		return nil, contentenums.Err(contentenums.PublishErrUnavailable)
	}
	if siteID == "" {
		return nil, facing.WithStatus(contentenums.Err(contentenums.ErrInvalidParam), http.StatusBadRequest)
	}
	inst, err := instances.GetByEntity(ctx, &presentationdto.GetByEntityReq{
		ProjectID: projectID, SiteID: siteID, EntityID: id,
		EntityType: contentcontract.EntityTypeArticleCategory, InstanceRole: contenttemplatecontract.TemplateRoleArchive,
	})
	if err == nil && inst == nil {
		return nil, presentationenums.Err(presentationenums.ErrNotFound)
	}
	return inst, err
}

type ArticleArchiveWriter interface {
	ArticleArchiveReader
	presentationcontract.ArchiveInstanceEnsurer
}

// EnsureArticleCategoryArchive 只供写操作使用，只有归档或默认模板不存在时才补建。
func EnsureArticleCategoryArchive(ctx context.Context, tpl contenttemplatecontract.ContentTemplateService, instances ArticleArchiveWriter, projectID, siteID, id, slug string) (string, error) {
	inst, err := ArticleCategoryArchive(ctx, instances, projectID, siteID, id)
	if err == nil {
		return inst.ID, nil
	}
	if !errors.Is(err, presentationenums.Err(presentationenums.ErrNotFound)) {
		return "", err
	}
	if tpl == nil {
		return "", contentenums.Err(contentenums.PublishErrDepsMissing)
	}
	if _, err := tpl.ResolveTemplateByRoleScoped(ctx, projectID, contentcontract.EntityTypeArticleCategory, contenttemplatecontract.TemplateRoleArchive); err != nil {
		if !errors.Is(err, contenttemplateenums.Err(contenttemplateenums.ErrNotFound)) {
			return "", err
		}
		created, err := tpl.Create(ctx, &contenttemplatedto.CreateReq{ProjectID: projectID, EntityType: contentcontract.EntityTypeArticleCategory, Name: "文章分类默认归档模板", TemplateRole: contenttemplatecontract.TemplateRoleArchive})
		if err != nil {
			return "", err
		}
		if _, err = tpl.Activate(ctx, &contenttemplatedto.ActivateReq{ID: created.ID}); err != nil {
			return "", err
		}
	}
	result, err := instances.EnsureArchiveInstance(ctx, &presentationdto.EnsureArchiveReq{ProjectID: projectID, SiteID: siteID, EntityType: contentcontract.EntityTypeArticleCategory, EntityID: id, Slug: slug})
	if err != nil {
		return "", err
	}
	if result != nil && result.Skipped != "" {
		return "", contentenums.ErrDetail(contentenums.ErrInvalidParam, result.Skipped)
	}
	if result == nil || result.InstanceID == "" {
		return "", contentenums.Err(contentenums.ErrInvalidParam)
	}
	return result.InstanceID, nil
}
