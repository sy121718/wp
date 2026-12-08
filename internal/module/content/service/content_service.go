package contentservice

import (
	"context"
	"errors"
	"fmt"
	json "go_wp/pkg/jsonx"
	publish "go_wp/pkg/publish"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	contentmodel "go_wp/internal/module/content/model"
	l10ncontract "go_wp/internal/module/l10n/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/l10n"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/richtext"
	"go_wp/pkg/storage/upload"
	"go_wp/pkg/web/bulkids"
)

type Service struct {
	m *contentmodel.Model

	invalidator contentcontract.DependencyInvalidator

	translator l10n.SourceTranslator

	enqueuer l10ncontract.PreTranslateEnqueuer

	// publishedLocator 取实体真实已发布路径（发布索引）；projects 提供站点 URL 模式的回退。
	// 两者都由组合根晚接，缺任一只影响链接精度，不影响内容读写。
	publishedLocator presentationcontract.PublishedEntityLocator
	projects         projectcontract.ProjectReader
}

func (s *Service) notifyContentChanged(ctx context.Context, e *contentmodel.Entity) {
	if s == nil || s.invalidator == nil || e == nil {
		return
	}
	s.invalidator.InvalidateBatch(ctx, []publish.DepKey{
		publish.DirectContentKey(e.EntityType, e.ID),
		publish.ContentCollectionKey(e.EntityType),
	})
}

// NewService 构造内容服务：依赖失效端口与内容译文读口都是构造型依赖。
//
// invalidator 由发布扇出实现（*publish.Fanout），translator 读 sys_localization
// 已审译文；两者都可以为 nil —— 分别为「内容变更不标记待重建」与「不翻译」，业务写入照常。
func NewService(db *gorm.DB, invalidator contentcontract.DependencyInvalidator,
	translator l10n.SourceTranslator) *Service {
	return &Service{m: contentmodel.NewModel(db), invalidator: invalidator, translator: translator}
}

// ContentLinkDeps 是内容域的晚接依赖；nil 字段不覆盖已接好的端口。
type ContentLinkDeps struct {
	// L10nEnqueuer 接主语言内容变更的异步预译端口。
	L10nEnqueuer l10ncontract.PreTranslateEnqueuer
	// PublishedLocator 是发布索引读口：集合与相邻文章的对外链接按真实发布路径生成。
	PublishedLocator presentationcontract.PublishedEntityLocator
	// Projects 是工程读口：实体未发布时按站点 URL 模式回退生成详情路径。
	Projects projectcontract.ProjectReader
	// SourceTranslator 是内容译文读口（sys_localization 已审译文）。
	SourceTranslator l10n.SourceTranslator
}

// Link 接齐内容域的晚接端口。
func (s *Service) Link(d ContentLinkDeps) {
	if s == nil {
		return
	}
	if d.L10nEnqueuer != nil {
		s.enqueuer = d.L10nEnqueuer
	}
	if d.PublishedLocator != nil {
		s.publishedLocator = d.PublishedLocator
	}
	if d.Projects != nil {
		s.projects = d.Projects
	}
	if d.SourceTranslator != nil {
		s.translator = d.SourceTranslator
	}
}

// enqueueAutoL10n 交异步预译派发，工程开关与限额在 l10n 服务内判定。
func (s *Service) enqueueAutoL10n(ctx context.Context, projectID, entityID string) {
	if s == nil || s.enqueuer == nil || projectID == "" || entityID == "" {
		return
	}
	s.enqueuer.EnqueueAuto(ctx, projectID, l10n.EntityArticle, entityID)
}

var _ contentcontract.ContentService = (*Service)(nil)

var _ contentcontract.ContentDataSource = (*Service)(nil)

func (s *Service) Create(ctx context.Context, req *contentdto.CreateReq) (res *contentdto.ContentResp, err error) {
	if req == nil || !contentcontract.IsValidType(req.EntityType) || uuid.Validate(req.ProjectID) != nil {
		return nil, contentenums.Err(contentenums.ErrInvalidParam)
	}
	slug := strings.TrimSpace(req.Slug)
	if slug == "" && (req.EntityType == contentcontract.EntityTypeArticle || req.EntityType == contentcontract.EntityTypeArticleCategory) && req.Data != nil {
		if title, ok := req.Data["title"].(string); ok {
			slug = contentdto.DefaultSlugFromTitle(title)
		}
	}
	if slug == "" {
		return nil, contentenums.Err(contentenums.ErrInvalidParam)
	}

	if _, gerr := s.m.GetBySlug(ctx, req.ProjectID, req.EntityType, slug); gerr == nil {
		return nil, contentenums.Err(contentenums.ErrSlugTaken)
	} else if !errors.Is(gerr, gorm.ErrRecordNotFound) {
		return nil, gerr
	}

	data, err := validateData(req.EntityType, req.Data)
	if err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(data)
	now := time.Now().UTC()
	e := &contentmodel.Entity{
		ID: uuid.NewString(), ProjectID: req.ProjectID, EntityType: req.EntityType, Slug: slug,
		Revision: 1, Data: raw, CreatedAt: now, UpdatedAt: now,
	}
	if err = s.m.Create(ctx, e); err != nil {
		return nil, err
	}

	s.notifyContentChanged(ctx, e)
	s.enqueueAutoL10n(ctx, e.ProjectID, e.ID)
	return toResp(e, data), nil
}

// ListArticleCategories 返回工程下已有文章用过的去重分类名，供新建/编辑页下拉选择。
func (s *Service) ListArticleCategories(ctx context.Context, projectID string) ([]string, error) {
	if uuid.Validate(projectID) != nil {
		return nil, nil
	}
	return s.m.ListDistinctCategories(ctx, projectID)
}

func (s *Service) Update(ctx context.Context, req *contentdto.UpdateReq) (res *contentdto.ContentResp, err error) {
	if req == nil || req.ID == "" || uuid.Validate(req.ProjectID) != nil {
		return nil, contentenums.Err(contentenums.ErrInvalidParam)
	}
	e, err := s.m.Get(ctx, req.ProjectID, req.ID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, contentenums.Err(contentenums.ErrNotFound)
		}
		return nil, err
	}
	data, err := validateData(e.EntityType, req.Data)
	if err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(data)
	now := time.Now().UTC()
	// 锁内读改写在 model 里一次完成：并发的两次更新各自拿到递增后的 revision，
	// 不会出现「读到同一个 revision、后提交者静默覆盖」。
	revision, rows, uerr := s.m.UpdateDataTx(ctx, req.ProjectID, e.ID, raw, now)
	if uerr != nil {
		if errors.Is(uerr, gorm.ErrRecordNotFound) {
			return nil, contentenums.Err(contentenums.ErrNotFound)
		}
		return nil, uerr
	}
	if rows != 1 {
		return nil, contentenums.Err(contentenums.ErrNotFound)
	}
	e.Data = raw
	e.Revision = revision
	e.UpdatedAt = now
	s.notifyContentChanged(ctx, e)
	s.enqueueAutoL10n(ctx, e.ProjectID, e.ID)
	return toResp(e, data), nil
}

func (s *Service) Get(ctx context.Context, req *contentdto.GetReq) (res *contentdto.ContentResp, err error) {
	if req == nil || req.ID == "" || uuid.Validate(req.ProjectID) != nil {
		return nil, contentenums.Err(contentenums.ErrInvalidParam)
	}
	e, err := s.m.Get(ctx, req.ProjectID, req.ID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, contentenums.Err(contentenums.ErrNotFound)
		}
		return nil, err
	}
	data := map[string]any{}
	if err = json.Unmarshal(e.Data, &data); err != nil {
		return nil, contentenums.ErrDetail(contentenums.ErrDataInvalid, err.Error())
	}
	return toResp(e, data), nil
}

func decodeContentRows(rows []*contentmodel.Entity) []*contentdto.ContentResp {
	out := make([]*contentdto.ContentResp, 0, len(rows))
	for _, r := range rows {
		data := map[string]any{}
		if uerr := json.Unmarshal(r.Data, &data); uerr != nil {
			logger.Scene("content").With("id", r.ID).With("err", uerr).Warn("内容数据解析失败，跳过该行")
			continue
		}
		out = append(out, toResp(r, data))
	}
	return out
}

func (s *Service) List(ctx context.Context, req *contentdto.ListReq) (list []*contentdto.ContentResp, err error) {
	if req == nil {
		req = &contentdto.ListReq{}
	}
	entityType, keyword, err := normalizeListFilter(req)
	if err != nil {
		return nil, err
	}
	if req.Limit <= 0 || req.Limit > 100 {
		req.Limit = 20
	}
	rows, err := s.m.List(ctx, req.ProjectID, entityType, keyword, req.Limit, req.Offset)
	if err != nil {
		return nil, err
	}
	return decodeContentRows(rows), nil
}

// ListPage 按页码查询内容列表，并在服务层完成页码边界与总页数收敛。
func (s *Service) ListPage(ctx context.Context, req *contentdto.ListPageReq) (*contentdto.ListPageResp, error) {
	if req == nil {
		req = &contentdto.ListPageReq{}
	}
	entityType, keyword, err := normalizeListFilter(&contentdto.ListReq{
		EntityType: req.EntityType,
		Keyword:    req.Keyword,
	})
	if err != nil {
		return nil, err
	}
	limit := req.Limit
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	total, err := s.m.Count(ctx, req.ProjectID, entityType, keyword)
	if err != nil {
		return nil, err
	}
	page := pagination.ClampPage(req.Page, limit, total)
	if total == 0 {
		return &contentdto.ListPageResp{
			Items: []*contentdto.ContentResp{},
			Total: 0,
			Page:  1,
			Limit: limit,
		}, nil
	}
	rows, err := s.m.List(ctx, req.ProjectID, entityType, keyword, limit, pagination.PageOffset(page, limit))
	if err != nil {
		return nil, err
	}
	return &contentdto.ListPageResp{
		Items: decodeContentRows(rows),
		Total: total,
		Page:  page,
		Limit: limit,
	}, nil
}

func (s *Service) Count(ctx context.Context, req *contentdto.ListReq) (n int64, err error) {
	entityType, keyword, err := normalizeListFilter(req)
	if err != nil {
		return 0, err
	}
	if req == nil || uuid.Validate(req.ProjectID) != nil {
		return 0, contentenums.Err(contentenums.ErrInvalidParam)
	}
	return s.m.Count(ctx, req.ProjectID, entityType, keyword)
}

func normalizeListFilter(req *contentdto.ListReq) (entityType, keyword string, err error) {
	if req == nil {
		return "", "", nil
	}
	if req.EntityType != "" && !contentcontract.IsValidType(req.EntityType) {
		return "", "", contentenums.Err(contentenums.ErrInvalidType)
	}
	return req.EntityType, strings.TrimSpace(req.Keyword), nil
}

func (s *Service) Delete(ctx context.Context, req *contentdto.DeleteReq) (err error) {
	if req == nil || req.ID == "" || uuid.Validate(req.ProjectID) != nil {
		return contentenums.Err(contentenums.ErrInvalidParam)
	}
	e, err := s.m.Get(ctx, req.ProjectID, req.ID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return contentenums.Err(contentenums.ErrNotFound)
		}
		return err
	}
	if err = s.m.Delete(ctx, req.ProjectID, req.ID); err != nil {
		return err
	}

	s.notifyContentChanged(ctx, e)
	return nil
}

var normalizableMediaFields = map[string]map[string]bool{
	"article":          {"featuredImage": true},
	"article_category": {"featuredImage": true},
}

func normalizeMediaFields(entityType string, data map[string]any) map[string]any {
	fields := normalizableMediaFields[entityType]
	if len(fields) == 0 || data == nil {
		return data
	}
	for key := range fields {
		v, ok := data[key].(string)
		if !ok || strings.TrimSpace(v) == "" {
			continue
		}
		data[key] = upload.StorageURL(v)
	}
	return data
}

func validateData(entityType string, data map[string]any) (map[string]any, error) {
	out := make(map[string]any, len(data))
	for key, val := range data {
		if !contentcontract.IsValidField(entityType, key) {
			return nil, contentenums.ErrDetail(contentenums.ErrInvalidField, fmt.Sprintf("%q", key))
		}
		out[key] = val
	}
	return normalizeMediaFields(entityType, out), nil
}

func toResp(e *contentmodel.Entity, data map[string]any) *contentdto.ContentResp {
	return &contentdto.ContentResp{
		ID: e.ID, EntityType: e.EntityType, Slug: e.Slug,
		Revision: e.Revision, Data: normalizeMediaFields(e.EntityType, data),
		UpdatedAt: e.UpdatedAt.Format("2006-01-02 15:04"),
	}
}

func (s *Service) translateData(ctx context.Context, lang, entityType string, data map[string]any) map[string]any {
	if len(data) == 0 || s.translator == nil || lang == "" {
		return data
	}
	fields := contentcontract.TranslatableFields(entityType)
	if len(fields) == 0 {
		return data
	}
	type job struct {
		field  string
		source string
	}
	jobs := make([]job, 0, len(fields))
	items := make([]l10n.SourceTranslation, 0, len(fields))
	for _, f := range fields {
		v, ok := data[f]
		if !ok {
			continue
		}
		src, ok := v.(string)
		if !ok || !l10n.ShouldTranslate(src) {
			continue
		}
		jobs = append(jobs, job{field: f, source: src})
		items = append(items, l10n.SourceTranslation{Field: f, Source: src})
	}
	if len(jobs) == 0 {
		return data
	}

	hits, err := s.translator.TranslateSources(ctx, core.BuildProjectID(ctx), lang, items)
	if err != nil {
		return data
	}
	out := make(map[string]any, len(data))
	for k, v := range data {
		out[k] = v
	}
	for _, j := range jobs {
		target, ok := hits[l10n.SourceTranslation{Field: j.field, Source: j.source}]
		if !ok || target == "" || target == j.source {
			continue
		}
		if contentcontract.IsRichTextField(entityType, j.field) {
			target = richtext.SanitizeRichHTML(target)
		}
		out[j.field] = target
	}
	return out
}

// BulkDeleteArticles 在一个事务里删除多篇文章：任一失败整批回滚。
//
// 失效通知在提交后统一发出：回滚不应留下「已通知失效、库里却没有变化」的偏差。
func (s *Service) BulkDeleteArticles(ctx context.Context, projectID string, rawIDs []string) error {
	if uuid.Validate(projectID) != nil {
		return contentenums.Err(contentenums.ErrInvalidParam)
	}
	// 归一（去重与上限）属于业务规则，归 service；控制器只交表单原始值。
	ids, err := bulkids.Normalize(rawIDs)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return contentenums.Err(contentenums.ErrInvalidParam)
	}
	deleted := make([]*contentmodel.Entity, 0, len(ids))
	if err := s.m.Transaction(ctx, projectID, func(tx *gorm.DB) error {
		for _, id := range ids {
			e, gerr := s.m.GetTx(ctx, tx, projectID, id)
			if gerr != nil {
				if errors.Is(gerr, gorm.ErrRecordNotFound) {
					return contentenums.Err(contentenums.ErrNotFound)
				}
				return gerr
			}
			if derr := s.m.DeleteTx(ctx, tx, projectID, id); derr != nil {
				return derr
			}
			deleted = append(deleted, e)
		}
		return nil
	}); err != nil {
		return err
	}
	for _, e := range deleted {
		s.notifyContentChanged(ctx, e)
	}
	return nil
}
