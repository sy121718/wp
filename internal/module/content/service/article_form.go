package contentservice

import (
	"context"
	blockcontract "go_wp/internal/module/block/contract"
	blockdto "go_wp/internal/module/block/dto"
	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/builder/richdoc"
	"go_wp/pkg/seo"
	"strings"
)

func articleProject(ctx context.Context, projects projectcontract.ProjectReader, id string) (string, error) {
	if id != "" || projects == nil {
		return id, nil
	}
	list, err := projects.List(ctx)
	if err != nil {
		return "", err
	}
	return projectcontract.PickSelected("", list), nil
}

// ArticleWriter 处理文章及其分类关联的读写。
type ArticleWriter interface {
	Get(ctx context.Context, req *contentdto.GetReq) (res *contentdto.ContentResp, err error)
	Create(ctx context.Context, req *contentdto.CreateReq) (res *contentdto.ContentResp, err error)
	Update(ctx context.Context, req *contentdto.UpdateReq) (res *contentdto.ContentResp, err error)
	ListAllArticleCategories(ctx context.Context, projectID string) ([]*contentdto.ContentResp, error)
}

// prepareArticleForm 根据工程内有效分类重建名称与路径，不接受客户端回传的分类元数据。
func prepareArticleForm(ctx context.Context, reader articleCategories, projects projectcontract.ProjectReader, form *contentdto.ArticleFormReq) error {
	if form.Title == "" {
		return contentenums.Err(contentenums.ErrMissingTitle)
	}
	pid, err := articleProject(ctx, projects, form.ProjectID)
	if err != nil {
		return err
	}
	form.ProjectID = pid
	wantIDs := form.CategoryIDs
	if len(wantIDs) == 0 && form.CategoryID != "" {
		wantIDs = []string{form.CategoryID}
	}
	form.CategoryID, form.Category, form.CategorySlug = "", "", ""
	form.CategoryIDs, form.Categories, form.CategorySlugs = nil, nil, nil
	if len(wantIDs) == 0 {
		return nil
	}
	list, err := reader.ListAllArticleCategories(ctx, pid)
	if err != nil {
		return err
	}
	byID := make(map[string]*contentdto.ContentResp, len(list))
	for _, cat := range list {
		if cat != nil {
			byID[cat.ID] = cat
		}
	}
	for _, cid := range wantIDs {
		got, ok := byID[cid]
		if !ok || got == nil {
			return contentenums.Err(contentenums.ErrInvalidParam)
		}
		form.CategoryIDs = append(form.CategoryIDs, got.ID)
		form.Categories = append(form.Categories, scalarString(got.Data["title"]))
		form.CategorySlugs = append(form.CategorySlugs, got.Slug)
	}
	if len(form.CategoryIDs) > 0 {
		form.CategoryID = form.CategoryIDs[0]
		form.Category = form.Categories[0]
		form.CategorySlug = form.CategorySlugs[0]
	}
	return nil
}

func validateArticleDates(data map[string]any) error {
	published, modified := articleStr(data, "publishedAt"), articleStr(data, "updatedAt")
	if p, m := seo.ArticleDates(published, modified); p != published || m != modified {
		return contentenums.Err(contentenums.ErrArticleDates)
	}
	return nil
}

func CreateArticle(ctx context.Context, svc ArticleWriter, projects projectcontract.ProjectReader, blocks blockcontract.BlockService, form *contentdto.ArticleFormReq) (*contentdto.ArticleCreatedView, error) {
	if form.OpenVisual == "1" && blocks == nil {
		return nil, contentenums.Err(contentenums.ErrInvalidParam)
	}
	if err := prepareArticleForm(ctx, svc, projects, form); err != nil {
		return nil, err
	}
	data := form.Data()
	if err := validateArticleDates(data); err != nil {
		return nil, err
	}
	item, err := svc.Create(ctx, &contentdto.CreateReq{ProjectID: form.ProjectID, EntityType: contentcontract.EntityTypeArticle, Slug: form.Slug, Data: data, TargetSitesPresent: form.TargetSitesPresent, TargetSiteIDs: form.TargetSiteIDs})
	if err != nil {
		return nil, err
	}
	result := &contentdto.ArticleCreatedView{ID: item.ID, ProjectID: form.ProjectID}
	if form.OpenVisual == "1" {
		result.BlockID, err = OpenArticleVisualBody(ctx, svc, blocks, form.ProjectID, item.ID)
	}
	return result, err
}
func UpdateArticle(ctx context.Context, svc ArticleWriter, projects projectcontract.ProjectReader, form *contentdto.ArticleFormReq) error {
	form.Normalize()
	if form.ID == "" {
		return contentenums.Err(contentenums.ErrMissingID)
	}
	if err := prepareArticleForm(ctx, svc, projects, form); err != nil {
		return err
	}
	data := form.Data()
	if err := validateArticleDates(data); err != nil {
		return err
	}
	_, err := svc.Update(ctx, &contentdto.UpdateReq{
		PatchArticle: true, ProjectID: form.ProjectID, ID: form.ID, Slug: form.Slug, Data: data,
		TargetSitesPresent: form.TargetSitesPresent, TargetSiteIDs: form.TargetSiteIDs,
	})
	return err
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

func OpenArticleVisualBody(ctx context.Context, svc ArticleWriter, blocks blockcontract.BlockService, projectID, articleID string) (string, error) {
	if blocks == nil {
		return "", contentenums.Err(contentenums.ErrInvalidParam)
	}
	item, err := svc.Get(ctx, &contentdto.GetReq{ProjectID: projectID, ID: articleID})
	if err != nil {
		return "", err
	}
	if item.EntityType != contentcontract.EntityTypeArticle {
		return "", contentenums.Err(contentenums.ErrNotFound)
	}
	blockID := strings.TrimSpace(scalarString(item.Data["bodyBlockId"]))
	if blockID == "" {
		docRaw, derr := richdoc.BuildVisualBodyDocument(scalarString(item.Data["body"]))
		if derr != nil {
			return "", derr
		}
		created, cerr := blocks.Create(ctx, &blockdto.CreateReq{
			ProjectID: projectID,
			Name:      visualBodyBlockName(scalarString(item.Data["title"]), item.Slug),
			Document:  docRaw,
		})
		if cerr != nil {
			return "", cerr
		}
		blockID = created.ID
	}
	if _, err := svc.Update(ctx, &contentdto.UpdateReq{PatchArticle: true, ProjectID: projectID, ID: articleID, Data: map[string]any{"bodyMode": "visual", "bodyBlockId": blockID}}); err != nil {
		return "", err
	}
	return blockID, nil
}

// SwitchArticleBodyMode 只切换正文展示模式，保留富文本和已关联的区块。
func SwitchArticleBodyMode(ctx context.Context, svc ArticleWriter, req *contentdto.ArticleBodyModeReq) error {
	_, err := svc.Update(ctx, &contentdto.UpdateReq{
		PatchArticle: true, ProjectID: req.ProjectID, ID: req.ID,
		Data: map[string]any{"bodyMode": req.BodyMode},
	})
	return err
}
