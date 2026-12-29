package contentservice

import (
	"context"
	"strings"

	"github.com/google/uuid"

	blockcontract "go_wp/internal/module/block/contract"
	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/builder/richdoc"
	"go_wp/pkg/seo"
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

func CreateArticle(ctx context.Context, svc ArticleWriter, projects projectcontract.ProjectReader, form *contentdto.ArticleFormReq) (*contentdto.ArticleCreatedView, error) {
	if err := prepareArticleForm(ctx, svc, projects, form); err != nil {
		return nil, err
	}
	data := form.Data()
	if err := validateArticleDates(data); err != nil {
		return nil, err
	}
	item, err := svc.Create(ctx, &contentdto.CreateReq{VisualBody: form.OpenVisual == "1", ProjectID: form.ProjectID, EntityType: contentcontract.EntityTypeArticle, Slug: form.Slug, Data: data, TargetSitesPresent: form.TargetSitesPresent, TargetSiteIDs: form.TargetSiteIDs})
	if err != nil {
		return nil, err
	}
	return &contentdto.ArticleCreatedView{ID: item.ID, ProjectID: form.ProjectID, BlockID: articleStr(item.Data, "bodyBlockId")}, nil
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

// VisualBodyAvailable 是编辑入口的能力事实，写入时还要核验区块权限与归属。
func (s *Service) VisualBodyAvailable() bool {
	return s != nil && s.blocks != nil
}

// attachArticleBody 在文章事务中创建或核验原区块。只在首次打开时转换锁内的正文。
func (s *Service) attachArticleBody(ctx context.Context, projectID, articleID, slug string, data map[string]any) error {
	if !s.VisualBodyAvailable() {
		return contentenums.Err(contentenums.ErrInvalidParam)
	}
	blockID := articleStr(data, "bodyBlockId")
	var block *blockcontract.BlockResp
	var err error
	if blockID != "" {
		block, err = s.blocks.Detail(ctx, &blockcontract.DetailReq{ProjectID: projectID, ID: blockID})
	} else {
		document, buildErr := richdoc.BuildVisualBodyDocument(articleStr(data, "body"))
		if buildErr != nil {
			return buildErr
		}
		title := []rune(articleStr(data, "title"))
		if len(title) == 0 {
			title = []rune(slug)
		}
		// 同名文章也能独立创建画布。完整 ID 在标题被截短后仍能区分来源。
		name := string(title[:min(len(title), 55)]) + " · " + articleID
		block, err = s.blocks.Create(ctx, &blockcontract.CreateReq{ProjectID: projectID, Name: name, Document: document})
	}
	if err != nil {
		return err
	}
	if block == nil || block.ProjectID != projectID || (blockID != "" && block.ID != blockID) {
		return blockcontract.ErrNotFound
	}
	id, err := uuid.Parse(block.ID)
	if err != nil || id == uuid.Nil {
		return blockcontract.ErrNotFound
	}
	data["bodyMode"], data["bodyBlockId"] = "visual", id.String()
	return nil
}

func OpenArticleVisualBody(ctx context.Context, svc ArticleWriter, projectID, articleID string) (string, error) {
	item, err := svc.Update(ctx, &contentdto.UpdateReq{PatchArticle: true, ArticleBodyMode: "visual", ProjectID: projectID, ID: articleID})
	if err != nil {
		return "", err
	}
	return articleStr(item.Data, "bodyBlockId"), nil
}

// SwitchArticleBodyMode 切回富文本时仍保留已关联的区块。
func SwitchArticleBodyMode(ctx context.Context, svc ArticleWriter, req *contentdto.ArticleBodyModeReq) error {
	_, err := svc.Update(ctx, &contentdto.UpdateReq{
		PatchArticle: true, ProjectID: req.ProjectID, ID: req.ID, ArticleBodyMode: "rich",
	})
	return err
}

// ListBlockSourceRefs 按工程逐个建立 RLS 作用域，保留已切回富文本的正文区块。
func (s *Service) ListBlockSourceRefs(ctx context.Context, blockID string) ([]blockcontract.BlockUsage, error) {
	id, err := uuid.Parse(strings.TrimSpace(blockID))
	if err != nil || id == uuid.Nil {
		return nil, nil
	}
	if s.projects == nil {
		return nil, contentenums.Err(contentenums.PublishErrNoProject)
	}
	projects, err := s.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	var refs []blockcontract.BlockUsage
	for _, project := range projects {
		rows, err := s.m.ListArticleBodyRefs(ctx, project.ID, id.String())
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			refs = append(refs, blockcontract.BlockUsage{
				Kind: blockcontract.UsageKindArticleBody, ProjectID: project.ID, EntityID: row.ID, Label: row.Title,
			})
		}
	}
	return refs, nil
}
