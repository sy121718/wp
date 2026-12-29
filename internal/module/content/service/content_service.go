package contentservice

import (
	"context"
	"errors"
	"fmt"
	json "go_wp/pkg/jsonx"
	publish "go_wp/pkg/publish"
	"go_wp/pkg/utils/sitetz"
	"maps"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	blockcontract "go_wp/internal/module/block/contract"
	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	contentmodel "go_wp/internal/module/content/model"
	l10ncontract "go_wp/internal/module/l10n/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/editlog"
	"go_wp/pkg/facing"
	"go_wp/pkg/l10n"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/richtext"
	"go_wp/pkg/storage/upload"
	"go_wp/pkg/utils/tree"
	"go_wp/pkg/web/bulkids"
)

type Service struct {
	m      *contentmodel.Model
	blocks blockcontract.BlockService

	invalidator contentcontract.DependencyInvalidator

	translator l10n.SourceTranslator

	enqueuer l10ncontract.PreTranslateEnqueuer

	// publishedLocator 取实体真实已发布路径（发布索引）；projects 提供站点 URL 模式的回退。
	// 两者都由组合根晚接，缺任一只影响链接精度，不影响内容读写。
	publishedLocator presentationcontract.PublishedEntityLocator
	targets          presentationcontract.PublishTargetService
	projects         projectcontract.ProjectReader
	moduleSettings   projectcontract.ModuleSettingsPort
}

func (s *Service) notifyContentChanged(ctx context.Context, e *contentmodel.Entity) {
	if e == nil {
		return
	}
	s.notifyContentsChanged(ctx, []*contentmodel.Entity{e})
}

func (s *Service) notifyContentsChanged(ctx context.Context, items []*contentmodel.Entity) {
	if s == nil || s.invalidator == nil || len(items) == 0 {
		return
	}
	keys := make([]publish.DepKey, 0, len(items)+1)
	seenTypes := make(map[string]struct{}, 2)
	for _, e := range items {
		if e == nil {
			continue
		}
		keys = append(keys, publish.DirectContentKey(e.EntityType, e.ID))
		if _, ok := seenTypes[e.EntityType]; !ok {
			seenTypes[e.EntityType] = struct{}{}
			keys = append(keys, publish.ContentCollectionKey(e.EntityType))
		}
	}
	if len(keys) > 0 {
		s.invalidator.InvalidateBatch(ctx, keys)
	}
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
	Blocks blockcontract.BlockService
	// L10nEnqueuer 接主语言内容变更的异步预译端口。
	L10nEnqueuer l10ncontract.PreTranslateEnqueuer
	// PublishedLocator 是发布索引读口：集合与相邻文章的对外链接按真实发布路径生成。
	PublishedLocator presentationcontract.PublishedEntityLocator
	// Targets 同步投放并在文章事务中读取实际启用的站点。
	Targets presentationcontract.PublishTargetService
	// Projects 是工程读口：实体未发布时按站点 URL 模式回退生成详情路径。
	Projects projectcontract.ProjectReader
	// ModuleSettings 是工程级模块设置读写口（文章分页条数等存于 projects.settings.modules.content）。
	ModuleSettings projectcontract.ModuleSettingsPort
	// SourceTranslator 是内容译文读口（sys_localization 已审译文）。
	SourceTranslator l10n.SourceTranslator
}

// Link 接齐内容域的晚接端口。
func (s *Service) Link(d ContentLinkDeps) {
	if s == nil {
		return
	}
	if d.Blocks != nil {
		s.blocks = d.Blocks
	}
	if d.L10nEnqueuer != nil {
		s.enqueuer = d.L10nEnqueuer
	}
	if d.PublishedLocator != nil {
		s.publishedLocator = d.PublishedLocator
	}
	if d.Targets != nil {
		s.targets = d.Targets
	}
	if d.Projects != nil {
		s.projects = d.Projects
		if s.moduleSettings == nil {
			if ms, ok := d.Projects.(projectcontract.ModuleSettingsPort); ok {
				s.moduleSettings = ms
			}
		}
	}
	if d.ModuleSettings != nil {
		s.moduleSettings = d.ModuleSettings
	}
	if d.SourceTranslator != nil {
		s.translator = d.SourceTranslator
	}
}

// enqueueAutoL10n 交异步预译派发，仅对文章派发；工程开关与限额在 l10n 服务内判定。
func (s *Service) enqueueAutoL10n(ctx context.Context, projectID, entityType, entityID string) {
	if s == nil || s.enqueuer == nil || projectID == "" || entityID == "" {
		return
	}
	if entityType != contentcontract.EntityTypeArticle {
		return
	}
	s.enqueuer.EnqueueAuto(ctx, projectID, l10n.EntityArticle, entityID)
}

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
	raw, merr := json.Marshal(data)
	if merr != nil {
		return nil, contentenums.Err(contentenums.ErrInvalidParam)
	}
	now := time.Now().UTC()
	e := &contentmodel.Entity{
		ID: uuid.NewString(), ProjectID: req.ProjectID, EntityType: req.EntityType, Slug: slug,
		Revision: 1, Data: raw, CreatedAt: now, UpdatedAt: now,
	}
	var withdrawReceipts []presentationcontract.TargetWithdrawReceipt
	replaceTargets := strings.TrimSpace(req.TargetSitesPresent) == "1" && s.targets != nil
	if err = s.m.Transaction(ctx, req.ProjectID, func(tx *gorm.DB) error {
		if req.EntityType == contentcontract.EntityTypeArticleCategory {
			rows, lerr := s.m.LockArticleCategoriesTx(ctx, tx, req.ProjectID, contentcontract.EntityTypeArticleCategory)
			if lerr != nil {
				return lerr
			}
			if cerr := validateCategoryParentFromRows(rows, "", categoryParentOfData(data)); cerr != nil {
				return cerr
			}
		}
		if req.VisualBody {
			if req.EntityType != contentcontract.EntityTypeArticle {
				return contentenums.Err(contentenums.ErrInvalidParam)
			}
			if err := s.attachArticleBody(tx.Statement.Context, req.ProjectID, e.ID, e.Slug, data); err != nil {
				return err
			}
			e.Data, err = json.Marshal(data)
			if err != nil {
				return err
			}
		}
		if cerr := s.m.CreateTx(ctx, tx, e); cerr != nil {
			return cerr
		}
		var after map[string]any
		if e.EntityType == contentcontract.EntityTypeArticle {
			after = articleChangeSnapshot(data, e.Slug)
		}
		if replaceTargets {
			var rerr error
			withdrawReceipts, rerr = s.replaceContentTargetsTx(tx.Statement.Context, tx, e, req.TargetSiteIDs, nil, after)
			if rerr != nil {
				return rerr
			}
		}
		if e.EntityType == contentcontract.EntityTypeArticle {
			return s.recordArticleChangeTx(tx.Statement.Context, tx, e.ProjectID, e.ID, "create", nil, after)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if replaceTargets {
		if werr := s.targets.FinalizeWithdrawReceipts(ctx, req.ProjectID, withdrawReceipts); werr != nil {
			logger.Scene("content").With("projectId", req.ProjectID).With("entityId", e.ID).
				Error(werr, "创建内容已提交，但撤回物理清理失败（回执保持 pending 待重试）")
		}
	}

	s.notifyContentChanged(ctx, e)
	s.enqueueAutoL10n(ctx, e.ProjectID, e.EntityType, e.ID)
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
	// 路径可改：只有传入非空且与旧值不同才动 slug 列，且必须在同工程同类型下唯一。
	slug := strings.Trim(strings.TrimSpace(req.Slug), "/")
	if slug != "" && slug != e.Slug {
		existing, gerr := s.m.GetBySlug(ctx, req.ProjectID, e.EntityType, slug)
		switch {
		case gerr == nil && existing.ID != e.ID:
			return nil, contentenums.Err(contentenums.ErrSlugTaken)
		case gerr != nil && !errors.Is(gerr, gorm.ErrRecordNotFound):
			return nil, gerr
		}
	}
	var raw json.RawMessage
	now := time.Now().UTC()
	var revision int64
	var withdrawReceipts []presentationcontract.TargetWithdrawReceipt
	replaceTargets := strings.TrimSpace(req.TargetSitesPresent) == "1" && s.targets != nil
	if req.ArticleBodyMode != "" && (!req.PatchArticle || len(req.Data) != 0 || replaceTargets || slug != "") {
		return nil, contentenums.Err(contentenums.ErrInvalidParam)
	}
	unchanged := false
	uerr := s.m.Transaction(ctx, req.ProjectID, func(tx *gorm.DB) error {
		var current *contentmodel.Entity
		if e.EntityType == contentcontract.EntityTypeArticleCategory {
			rows, lerr := s.m.LockArticleCategoriesTx(ctx, tx, req.ProjectID, contentcontract.EntityTypeArticleCategory)
			if lerr != nil {
				return lerr
			}
			for _, r := range rows {
				if r.ID == req.ID {
					current = r
					break
				}
			}
			if current == nil {
				return gorm.ErrRecordNotFound
			}
			if cerr := validateCategoryParentFromRows(rows, current.ID, categoryParentOfData(data)); cerr != nil {
				return cerr
			}
		} else {
			var terr error
			current, terr = s.m.LockTx(ctx, tx, req.ProjectID, req.ID)
			if terr != nil {
				return terr
			}
		}
		e = current
		var before, after map[string]any
		if req.PatchArticle || e.EntityType == contentcontract.EntityTypeArticle {
			if e.EntityType != contentcontract.EntityTypeArticle {
				return contentenums.Err(contentenums.ErrNotFound)
			}
			var merged map[string]any
			if err := json.Unmarshal(e.Data, &merged); err != nil {
				return err
			}
			before = articleChangeSnapshot(merged, e.Slug)
			if req.PatchArticle && merged != nil {
				maps.Copy(merged, data)
				data = merged
			} else {
				// 整体替换内容也不能清除服务端维护的画布关联。
				for _, key := range []string{"bodyMode", "bodyBlockId"} {
					if value, ok := merged[key]; ok {
						data[key] = value
					}
				}
			}
			if mode := req.ArticleBodyMode; mode != "" {
				previous, blockID := articleBodyModeOf(data), articleStr(data, "bodyBlockId")
				switch mode {
				case "visual":
					if err := s.attachArticleBody(tx.Statement.Context, req.ProjectID, e.ID, e.Slug, data); err != nil {
						return err
					}
				case "rich":
					data["bodyMode"] = "rich"
				default:
					return contentenums.Err(contentenums.ErrInvalidParam)
				}
				if mode == previous && blockID == articleStr(data, "bodyBlockId") {
					unchanged = true
					return nil
				}
			}
			// 只提交一端日期时，另一端必须取锁内最新值。其余局部更新不改旧日期。
			_, changedPublished := req.Data["publishedAt"]
			_, changedModified := req.Data["updatedAt"]
			if changedPublished != changedModified {
				if err := validateArticleDates(data); err != nil {
					return err
				}
			}
		}
		var terr error
		raw, terr = json.Marshal(data)
		if terr != nil {
			return terr
		}
		var rows int64
		revision, rows, terr = s.m.UpdateDataInTx(ctx, tx, req.ProjectID, e.ID, raw, slug, now)
		if terr != nil {
			return terr
		}
		if rows != 1 {
			return contentenums.Err(contentenums.ErrNotFound)
		}
		if e.EntityType == contentcontract.EntityTypeArticle {
			nextSlug := e.Slug
			if slug != "" {
				nextSlug = slug
			}
			after = articleChangeSnapshot(data, nextSlug)
		}
		if replaceTargets {
			withdrawReceipts, terr = s.replaceContentTargetsTx(tx.Statement.Context, tx, e, req.TargetSiteIDs, before, after)
			if terr != nil {
				return terr
			}
		}
		if e.EntityType == contentcontract.EntityTypeArticle {
			return s.recordArticleChangeTx(tx.Statement.Context, tx, e.ProjectID, e.ID, "update", before, after)
		}
		return nil
	})
	if errors.Is(uerr, gorm.ErrRecordNotFound) {
		return nil, contentenums.Err(contentenums.ErrNotFound)
	}
	if uerr != nil {
		return nil, uerr
	}
	if unchanged {
		return toResp(e, data), nil
	}
	if replaceTargets {
		if werr := s.targets.FinalizeWithdrawReceipts(ctx, req.ProjectID, withdrawReceipts); werr != nil {
			logger.Scene("content").With("projectId", req.ProjectID).With("entityId", e.ID).
				Error(werr, "更新内容已提交，但撤回物理清理失败（回执保持 pending 待重试）")
		}
	}
	e.Data = raw
	e.Revision = revision
	e.UpdatedAt = now
	if slug != "" {
		e.Slug = slug
	}
	s.notifyContentChanged(ctx, e)
	s.enqueueAutoL10n(ctx, e.ProjectID, e.EntityType, e.ID)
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
	rows, err := s.m.List(ctx, req.ProjectID, entityType,
		contentmodel.ArticleListFilter{Keyword: keyword}, req.Limit, req.Offset)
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
	filter, ferr := articleListFilterOf(req, keyword)
	if ferr != nil {
		return nil, ferr
	}
	limit := req.Limit
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	total, err := s.m.Count(ctx, req.ProjectID, entityType, filter)
	if err != nil {
		return nil, err
	}
	paging := pagination.NewPage(total, req.Page, limit)
	page := paging.Page
	if total == 0 {
		return &contentdto.ListPageResp{Pagination: paging,
			Items: []*contentdto.ContentResp{},
			Total: 0,
			Page:  1,
			Limit: limit,
		}, nil
	}
	rows, err := s.m.List(ctx, req.ProjectID, entityType, filter, limit, pagination.PageOffset(page, limit))
	if err != nil {
		return nil, err
	}
	return &contentdto.ListPageResp{Pagination: paging,
		Items: decodeContentRows(rows),
		Total: total,
		Page:  page,
		Limit: limit,
	}, nil
}

// CountPage 按列表页的同一套筛选条件统计条数：发布态 Tab 的角标与列表 total 必须
// 出自同一份筛选事实，否则「已发布 3 篇」和点进去看到的两行会对不上。
func (s *Service) CountPage(ctx context.Context, req *contentdto.ListPageReq) (int64, error) {
	if req == nil || uuid.Validate(req.ProjectID) != nil {
		return 0, contentenums.Err(contentenums.ErrInvalidParam)
	}
	entityType, keyword, err := normalizeListFilter(&contentdto.ListReq{
		ProjectID: req.ProjectID, EntityType: req.EntityType, Keyword: req.Keyword,
	})
	if err != nil {
		return 0, err
	}
	filter, ferr := articleListFilterOf(req, keyword)
	if ferr != nil {
		return 0, ferr
	}
	return s.m.Count(ctx, req.ProjectID, entityType, filter)
}

// articleListFilterOf 把列表页请求投影成 model 筛选事实。
//
// 日期区间在服务层解析并按自然日展开：To 含当日，所以右端取次日零点做开区间，
// 免得「选到 10-31」漏掉 10-31 下午写入的文章。
func articleListFilterOf(req *contentdto.ListPageReq, keyword string) (contentmodel.ArticleListFilter, error) {
	catID := strings.TrimSpace(req.CategoryID)
	catIDs := make([]string, 0, len(req.CategoryIDs)+1)
	seen := make(map[string]struct{}, len(req.CategoryIDs)+1)
	for _, cid := range req.CategoryIDs {
		cid = strings.TrimSpace(cid)
		if cid == "" {
			continue
		}
		if _, ok := seen[cid]; ok {
			continue
		}
		seen[cid] = struct{}{}
		catIDs = append(catIDs, cid)
	}
	if catID != "" {
		if _, ok := seen[catID]; !ok {
			catIDs = append(catIDs, catID)
		}
	}
	filter := contentmodel.ArticleListFilter{SelectedIDs: req.SelectedIDs,
		Keyword:      keyword,
		CategoryID:   catID,
		CategoryIDs:  catIDs,
		Status:       normalizeArticleStatus(req.Status),
		PublishedIDs: req.PublishedIDs,
	}
	from, ferr := parseFilterDay(req.DateFrom)
	if ferr != nil {
		return filter, ferr
	}
	to, terr := parseFilterDay(req.DateTo)
	if terr != nil {
		return filter, terr
	}
	filter.UpdatedFrom = from
	if !to.IsZero() {
		filter.UpdatedTo = to.AddDate(0, 0, 1)
	}
	return filter, nil
}

// parseFilterDay 解析 YYYY-MM-DD；空串返回零值（该端不限），非法值按参数错处理。
func parseFilterDay(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, nil
	}
	day, err := sitetz.ParseDay(raw)
	if err != nil {
		return time.Time{}, contentenums.Err(contentenums.ErrInvalidParam)
	}
	return day, nil
}

func (s *Service) Count(ctx context.Context, req *contentdto.ListReq) (n int64, err error) {
	entityType, keyword, err := normalizeListFilter(req)
	if err != nil {
		return 0, err
	}
	if req == nil || uuid.Validate(req.ProjectID) != nil {
		return 0, contentenums.Err(contentenums.ErrInvalidParam)
	}
	return s.m.Count(ctx, req.ProjectID, entityType, contentmodel.ArticleListFilter{Keyword: keyword})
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
	var withdrawReceipts []presentationcontract.TargetWithdrawReceipt
	if e.EntityType == contentcontract.EntityTypeArticleCategory {
		if err = s.deleteArticleCategory(ctx, req.ProjectID, req.ID); err != nil {
			return err
		}
	} else if s.targets != nil {
		if err = s.m.Transaction(ctx, req.ProjectID, func(tx *gorm.DB) error {
			if derr := s.m.DeleteTx(ctx, tx, req.ProjectID, req.ID); derr != nil {
				return derr
			}
			var rerr error
			withdrawReceipts, rerr = s.targets.ReplaceTargetsTx(ctx, tx, req.ProjectID, e.EntityType, e.ID, nil)
			return rerr
		}); err != nil {
			return err
		}
		if werr := s.targets.FinalizeWithdrawReceipts(ctx, req.ProjectID, withdrawReceipts); werr != nil {
			logger.Scene("content").With("projectId", req.ProjectID).With("entityId", e.ID).
				Error(werr, "删除内容已提交，但撤回物理清理失败（回执保持 pending 待重试）")
		}
	} else {
		if err = s.m.Delete(ctx, req.ProjectID, req.ID); err != nil {
			return err
		}
	}

	s.notifyContentChanged(ctx, e)
	return nil
}

// ArticleCategoryTreeOrder 返回当前工程分类的树序；keyword 非空时只保留标题命中的分类。
//
// 树序是「谁在谁下面」的事实，不该由页面自己按字符串排；深度由父链推出，
// 存量数据若有断链（父已被删），断链节点按顶级输出而不是消失。
type articleCategoryTreeItem struct {
	id, parent, title, description string
	order                          int
	children                       []tree.Node[string]
}

func (n *articleCategoryTreeItem) TreeID() string                        { return n.id }
func (n *articleCategoryTreeItem) TreeParentID() string                  { return n.parent }
func (n *articleCategoryTreeItem) SetTreeChildren(c []tree.Node[string]) { n.children = c }

func (s *Service) ArticleCategoryTreeOrder(ctx context.Context, projectID, keyword string) ([]contentdto.ArticleCategoryNode, error) {
	rows, err := s.m.ListAllByType(ctx, projectID, contentcontract.EntityTypeArticleCategory)
	if err != nil {
		return nil, err
	}
	items := make([]*articleCategoryTreeItem, 0, len(rows))
	titles := map[string]string{}
	for _, r := range rows {
		data := map[string]any{}
		if err := json.Unmarshal(r.Data, &data); err != nil {
			return nil, err
		}
		title, _ := data["title"].(string)
		order, _ := data["sortOrder"].(float64)
		items = append(items, &articleCategoryTreeItem{
			id: r.ID, parent: categoryParentOfData(data), title: title,
			description: articleStr(data, "description"), order: int(order),
		})
		titles[r.ID] = title
	}
	sort.SliceStable(items, func(a, b int) bool {
		if items[a].order != items[b].order {
			return items[a].order < items[b].order
		}
		return items[a].title < items[b].title
	})
	keyword = strings.TrimSpace(keyword)
	matches := func(n *articleCategoryTreeItem) bool {
		return keyword == "" || strings.Contains(strings.ToLower(n.title), strings.ToLower(keyword))
	}
	roots := tree.Build(items)
	out := make([]contentdto.ArticleCategoryNode, 0, len(items))
	var walk func(n *articleCategoryTreeItem, depth int)
	walk = func(n *articleCategoryTreeItem, depth int) {
		if matches(n) {
			out = append(out, contentdto.ArticleCategoryNode{
				ID: n.id, ParentID: n.parent, Depth: depth,
				Title: n.title, ParentTitle: titles[n.parent], Description: n.description,
			})
		}
		for _, child := range n.children {
			walk(child.(*articleCategoryTreeItem), depth+1)
		}
	}
	for _, root := range roots {
		walk(root, 0)
	}
	return out, nil
}

// ArticleCategoryCounts 统计每个分类下的文章数（以 categoryIds ID 列表为唯一真源）。
func (s *Service) ArticleCategoryCounts(ctx context.Context, projectID string) (map[string]int, error) {
	if uuid.Validate(projectID) != nil {
		return nil, contentenums.Err(contentenums.ErrInvalidParam)
	}
	return s.m.CountArticlesByCategoryID(ctx, projectID)
}

// ArticleCategoryParentOptions 交「上级分类」下拉的候选：按树序输出并排除自身与全部后代。
//
// 排除后代是防环的前置条件：下拉里根本不该出现会成环的选项，
// 但 service 侧仍然保留一次校验（validateCategoryParent），因为表单可以被直接构造。
func (s *Service) ArticleCategoryParentOptions(ctx context.Context, projectID, excludeID string) ([]contentdto.ArticleCategoryParentOption, error) {
	tree, err := s.ArticleCategoryTreeOrder(ctx, projectID, "")
	if err != nil {
		return nil, err
	}
	banned := map[string]bool{}
	if excludeID != "" {
		children := make(map[string][]string, len(tree))
		for _, node := range tree {
			children[node.ParentID] = append(children[node.ParentID], node.ID)
		}
		queue := []string{excludeID}
		for len(queue) > 0 {
			id := queue[0]
			queue = queue[1:]
			if !banned[id] {
				banned[id] = true
				queue = append(queue, children[id]...)
			}
		}
	}
	out := make([]contentdto.ArticleCategoryParentOption, 0, len(tree))
	for _, n := range tree {
		if banned[n.ID] {
			continue
		}
		out = append(out, contentdto.ArticleCategoryParentOption{
			ID: n.ID, Title: n.Title, Depth: n.Depth,
		})
	}
	return out, nil
}

// ListAllArticleCategories 返回工程内全部分类：分类数量不该被列表页每页 20 条截断。
func (s *Service) ListAllArticleCategories(ctx context.Context, projectID string) ([]*contentdto.ContentResp, error) {
	if uuid.Validate(projectID) != nil {
		return nil, contentenums.Err(contentenums.ErrInvalidParam)
	}
	rows, err := s.m.ListAllByType(ctx, projectID, contentcontract.EntityTypeArticleCategory)
	if err != nil {
		return nil, err
	}
	out := make([]*contentdto.ContentResp, 0, len(rows))
	for _, r := range rows {
		data := map[string]any{}
		if len(r.Data) > 0 {
			_ = json.Unmarshal(r.Data, &data)
		}
		out = append(out, toResp(r, data))
	}
	return out, nil
}

// categoryParentOfData 取分类数据里的上级 id；空串表示顶级分类。
func categoryParentOfData(data map[string]any) string {
	if data == nil {
		return ""
	}
	s, _ := data["parentId"].(string)
	return strings.TrimSpace(s)
}

// categoryParentOfEntity 从存储行里读上级 id（data 是 JSON 列）。
func categoryParentOfEntity(e *contentmodel.Entity) string {
	if e == nil || len(e.Data) == 0 {
		return ""
	}
	var data map[string]any
	if err := json.Unmarshal(e.Data, &data); err != nil {
		return ""
	}
	return categoryParentOfData(data)
}

// validateCategoryParentFromRows 在已锁定（FOR UPDATE）的分类行快照上校验父分类存在性与防环。
//
// 环检查沿上级链上溯，步数以分类总数封顶：存量数据若已经有环，这里也不会无限循环。
func validateCategoryParentFromRows(rows []*contentmodel.Entity, selfID, parentID string) error {
	parentID = strings.TrimSpace(parentID)
	if parentID == "" {
		return nil
	}
	if selfID != "" && parentID == selfID {
		return contentenums.Err(contentenums.ErrCatCycle)
	}
	parentOf := make(map[string]string, len(rows))
	for _, r := range rows {
		parentOf[r.ID] = categoryParentOfEntity(r)
	}
	if _, ok := parentOf[parentID]; !ok {
		return contentenums.Err(contentenums.ErrCatParent)
	}
	for cur, steps := parentID, 0; cur != "" && steps <= len(parentOf); steps++ {
		if selfID != "" && cur == selfID {
			return contentenums.Err(contentenums.ErrCatCycle)
		}
		cur = parentOf[cur]
	}
	return nil
}

// deleteArticleCategory 在同一工程作用域事务里锁表检验无子分类且无文章引用后删除分类。
func (s *Service) deleteArticleCategory(ctx context.Context, projectID, id string) error {
	return s.m.Transaction(ctx, projectID, func(tx *gorm.DB) error {
		rows, err := s.m.LockArticleCategoriesTx(ctx, tx, projectID, contentcontract.EntityTypeArticleCategory)
		if err != nil {
			return err
		}
		found := false
		for _, r := range rows {
			if r.ID == id {
				found = true
				continue
			}
			if categoryParentOfEntity(r) == id {
				return contentenums.Err(contentenums.ErrCatChild)
			}
		}
		if !found {
			return contentenums.Err(contentenums.ErrNotFound)
		}
		refs, err := s.m.CountArticleCategoryRefsTx(ctx, tx, projectID, []string{id})
		if err != nil {
			return err
		}
		if refs[id] > 0 {
			return contentenums.Err(contentenums.ErrCatInUse)
		}
		return s.m.DeleteTx(ctx, tx, projectID, id)
	})
}

var normalizableMediaFields = map[string]map[string]bool{"article": {"featuredImage": true},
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
		if !contentcontract.IsValidField(entityType, key) || key == "bodyMode" || key == "bodyBlockId" {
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

// ArticlePublishInputs 对照同工程文章，避免逐篇重复读取和把分类当成文章发布。
func (s *Service) ArticlePublishInputs(ctx context.Context, req *contentdto.ArticleBulkDeleteReq) ([]*contentdto.ContentResp, error) {
	if req == nil || uuid.Validate(req.ProjectID) != nil {
		return nil, contentenums.Err(contentenums.ErrInvalidParam)
	}
	ids, err := req.NormalizeIDs()
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, contentenums.Err(contentenums.ErrInvalidParam)
	}
	for i, raw := range ids {
		id, err := uuid.Parse(raw)
		if err != nil {
			return nil, facing.WithBlockedItems(contentenums.Err(contentenums.ErrInvalidParam), []facing.BlockedItem{{ID: raw, ReasonKey: contentenums.ErrInvalidParam}})
		}
		ids[i] = id.String()
	}
	var rows []*contentmodel.Entity
	if err := s.m.Transaction(ctx, req.ProjectID, func(tx *gorm.DB) error {
		var readErr error
		rows, readErr = s.m.ListByIDsTx(ctx, tx, req.ProjectID, ids)
		return readErr
	}); err != nil {
		return nil, err
	}
	articles := make(map[string]bool, len(rows))
	for _, row := range rows {
		articles[row.ID] = row.EntityType == contentcontract.EntityTypeArticle
	}
	var blocked []facing.BlockedItem
	for _, id := range ids {
		if !articles[id] {
			blocked = append(blocked, facing.BlockedItem{ID: id, ReasonKey: contentenums.ErrNotFound})
		}
	}
	if len(blocked) > 0 {
		return nil, facing.WithBlockedItems(contentenums.Err(contentenums.ErrNotFound), blocked)
	}
	out := decodeContentRows(rows)
	if len(out) != len(rows) {
		return nil, contentenums.Err(contentenums.ErrDataInvalid)
	}
	return out, nil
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
	var withdrawReceipts []presentationcontract.TargetWithdrawReceipt
	if err := s.m.Transaction(ctx, projectID, func(tx *gorm.DB) error {
		for _, id := range ids {
			e, gerr := s.m.GetTx(ctx, tx, projectID, id)
			if gerr != nil {
				if errors.Is(gerr, gorm.ErrRecordNotFound) {
					return contentenums.Err(contentenums.ErrNotFound)
				}
				return gerr
			}
			if e.EntityType != contentcontract.EntityTypeArticle {
				return contentenums.Err(contentenums.ErrInvalidType)
			}
			if derr := s.m.DeleteTx(ctx, tx, projectID, id); derr != nil {
				return derr
			}
			if s.targets != nil {
				recs, rerr := s.targets.ReplaceTargetsTx(ctx, tx, projectID, e.EntityType, e.ID, nil)
				if rerr != nil {
					return rerr
				}
				withdrawReceipts = append(withdrawReceipts, recs...)
			}
			deleted = append(deleted, e)
		}
		return nil
	}); err != nil {
		return err
	}
	if s.targets != nil && len(withdrawReceipts) > 0 {
		if werr := s.targets.FinalizeWithdrawReceipts(ctx, projectID, withdrawReceipts); werr != nil {
			logger.Scene("content").With("projectId", projectID).
				Error(werr, "批量删除文章已提交，但撤回物理清理失败（回执保持 pending 待重试）")
		}
	}
	s.notifyContentsChanged(ctx, deleted)
	return nil
}

// BulkUpdateArticleCategory 在一个事务里批量修改多篇文章的分类（categoryID 为空表示清空分类）。
func (s *Service) BulkUpdateArticleCategory(ctx context.Context, projectID string, rawIDs []string, categoryID string) error {
	if uuid.Validate(projectID) != nil {
		return contentenums.Err(contentenums.ErrInvalidParam)
	}
	ids, err := bulkids.Normalize(rawIDs)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return contentenums.Err(contentenums.ErrInvalidParam)
	}
	sort.Strings(ids)
	categoryID = strings.TrimSpace(categoryID)
	for _, id := range ids {
		if uuid.Validate(id) != nil {
			return facing.WithBlockedItems(contentenums.Err(contentenums.ErrInvalidParam), []facing.BlockedItem{{ID: id, ReasonKey: contentenums.ErrInvalidParam}})
		}
	}
	now := time.Now().UTC()
	updated := make([]*contentmodel.Entity, 0, len(ids))
	if err := s.m.Transaction(ctx, projectID, func(tx *gorm.DB) error {
		var catTitle, catSlug, catID string
		if categoryID != "" {
			if uuid.Validate(categoryID) != nil {
				return contentenums.Err(contentenums.ErrInvalidParam)
			}
			cat, cerr := s.m.GetTx(ctx, tx, projectID, categoryID)
			if cerr != nil {
				if errors.Is(cerr, gorm.ErrRecordNotFound) {
					return contentenums.Err(contentenums.ErrNotFound)
				}
				return cerr
			}
			if cat.EntityType != contentcontract.EntityTypeArticleCategory {
				return contentenums.Err(contentenums.ErrNotFound)
			}
			catData := map[string]any{}
			if uerr := json.Unmarshal(cat.Data, &catData); uerr != nil {
				return uerr
			}
			catTitle, _ = catData["title"].(string)
			catSlug = cat.Slug
			catID = cat.ID
		}
		history := make(map[string]editlog.Entry, len(ids))
		for _, id := range ids {
			e, gerr := s.m.LockTx(ctx, tx, projectID, id)
			if gerr != nil {
				if errors.Is(gerr, gorm.ErrRecordNotFound) {
					return facing.WithBlockedItems(contentenums.Err(contentenums.ErrNotFound), []facing.BlockedItem{{ID: id, ReasonKey: contentenums.ErrNotFound}})
				}
				return gerr
			}
			if e.EntityType != contentcontract.EntityTypeArticle {
				return facing.WithBlockedItems(contentenums.Err(contentenums.ErrNotFound), []facing.BlockedItem{{ID: id, ReasonKey: contentenums.ErrNotFound}})
			}
			data := map[string]any{}
			if len(e.Data) > 0 {
				if uerr := json.Unmarshal(e.Data, &data); uerr != nil {
					return uerr
				}
			}
			before := articleChangeSnapshot(data, e.Slug)
			if catID == "" {
				data["category"] = ""
				data["categoryId"] = ""
				data["categorySlug"] = ""
				data["categories"] = []string(nil)
				data["categoryIds"] = []string(nil)
				data["categorySlugs"] = []string(nil)
			} else {
				data["category"] = catTitle
				data["categoryId"] = catID
				data["categorySlug"] = catSlug
				data["categories"] = []string{catTitle}
				data["categoryIds"] = []string{catID}
				data["categorySlugs"] = []string{catSlug}
			}
			raw, merr := json.Marshal(data)
			if merr != nil {
				return merr
			}
			_, rows, uerr := s.m.UpdateDataInTx(ctx, tx, projectID, e.ID, raw, "", now)
			if uerr != nil {
				return uerr
			}
			if rows != 1 {
				return contentenums.Err(contentenums.ErrNotFound)
			}
			if err := collectArticleChange(tx.Statement.Context, history, e.ID, "category", before, articleChangeSnapshot(data, e.Slug)); err != nil {
				return err
			}
			e.Data = raw
			updated = append(updated, e)
		}
		return s.m.AppendArticleChangesTx(tx.Statement.Context, tx, projectID, history)
	}); err != nil {
		return err
	}
	s.notifyContentsChanged(ctx, updated)
	return nil
}

// BulkDeleteArticleCategories 批量删除文章分类：同选父子时按深度自底向上删干净，含未选中子分类则整批拒绝。
func (s *Service) BulkDeleteArticleCategories(ctx context.Context, projectID string, rawIDs []string) error {
	if uuid.Validate(projectID) != nil {
		return contentenums.Err(contentenums.ErrInvalidParam)
	}
	ids, err := bulkids.Normalize(rawIDs)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return contentenums.Err(contentenums.ErrInvalidParam)
	}
	var deleted []*contentmodel.Entity
	if err := s.m.Transaction(ctx, projectID, func(tx *gorm.DB) error {
		rows, err := s.m.LockArticleCategoriesTx(ctx, tx, projectID, contentcontract.EntityTypeArticleCategory)
		if err != nil {
			return err
		}
		byID := make(map[string]*contentmodel.Entity, len(rows))
		parentOf := make(map[string]string, len(rows))
		for _, r := range rows {
			byID[r.ID] = r
			parentOf[r.ID] = categoryParentOfEntity(r)
		}
		selected := make(map[string]bool, len(ids))
		for _, id := range ids {
			if byID[id] == nil {
				return facing.WithBlockedItems(contentenums.Err(contentenums.ErrNotFound), []facing.BlockedItem{{ID: id, ReasonKey: contentenums.ErrNotFound}})
			}
			selected[id] = true
		}
		blocked := make(map[string]bool)
		for _, r := range rows {
			if selected[r.ID] {
				continue
			}
			for cur, steps := parentOf[r.ID], 0; cur != "" && steps <= len(rows); steps++ {
				blocked[cur] = true
				cur = parentOf[cur]
			}
		}
		refs, err := s.m.CountArticleCategoryRefsTx(ctx, tx, projectID, ids)
		if err != nil {
			return err
		}
		type itemDepth struct {
			entity *contentmodel.Entity
			depth  int
		}
		toDelete := make([]itemDepth, 0, len(ids))
		var refused []facing.BlockedItem
		hasChildErr := false
		for _, id := range ids {
			if blocked[id] {
				hasChildErr = true
				refused = append(refused, facing.BlockedItem{ID: id, Name: byID[id].Slug, ReasonKey: contentenums.ErrCatChild})
				continue
			}
			if refs[id] > 0 {
				refused = append(refused, facing.BlockedItem{ID: id, Name: byID[id].Slug, ReasonKey: contentenums.ErrCatInUse})
				continue
			}
			depth := 0
			for cur, steps := parentOf[id], 0; cur != "" && steps <= len(rows); steps++ {
				depth++
				cur = parentOf[cur]
			}
			toDelete = append(toDelete, itemDepth{entity: byID[id], depth: depth})
		}
		if len(refused) != 0 {
			errKey := contentenums.ErrCatInUse
			if hasChildErr {
				errKey = contentenums.ErrCatChild
			}
			return facing.WithBlockedItems(contentenums.Err(errKey), refused)
		}
		sort.SliceStable(toDelete, func(i, j int) bool {
			return toDelete[i].depth > toDelete[j].depth
		})
		for _, item := range toDelete {
			if derr := s.m.DeleteTx(ctx, tx, projectID, item.entity.ID); derr != nil {
				return derr
			}
			deleted = append(deleted, item.entity)
		}
		return nil
	}); err != nil {
		return err
	}
	s.notifyContentsChanged(ctx, deleted)
	return nil
}
