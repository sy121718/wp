package pageservice

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	json "go_wp/pkg/jsonx"
	publish "go_wp/pkg/publish"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"go_wp/internal/builder/publish"
	l10ncontract "go_wp/internal/module/l10n/contract"
	mediacontract "go_wp/internal/module/media/contract"
	pagedto "go_wp/internal/module/page/dto"
	pageenums "go_wp/internal/module/page/enums"
	pagemodel "go_wp/internal/module/page/model"
	projectcontract "go_wp/internal/module/project/contract"
	pubcontract "go_wp/internal/module/publication/contract"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/designreset"
	"go_wp/pkg/database"
	"go_wp/pkg/i18n"
	"go_wp/pkg/l10n"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
)

// 页面文档：创建、详情、草稿保存、修订、列表与删除。

// prepareCreate 供预演与实际创建共同使用。预演不锁定站点、蓝图版本或路径。
func (s *Service) prepareCreate(ctx context.Context, req *pagedto.CreateReq) (*pagemodel.PageEntity, json.RawMessage, error) {
	if s == nil || req == nil {
		return nil, nil, ErrInvalidParam
	}
	if err := s.requireProject(ctx, req.ProjectID); err != nil {
		return nil, nil, err
	}
	contentTargetType := strings.TrimSpace(req.ContentTargetType)
	if contentTargetType == "" {
		hasTargetID := req.ContentTargetID != nil && strings.TrimSpace(*req.ContentTargetID) != ""
		switch req.Kind {
		case pageenums.PageKindHome, pageenums.PageKindArchive, pageenums.PageKindSearch, pageenums.PageKindNotFound:
			if !hasTargetID {
				contentTargetType = "none"
			}
		case pageenums.PageKindPage, pageenums.PageKindArticle, pageenums.PageKindTag:
			if hasTargetID {
				contentTargetType = req.Kind
			}
		}
	}
	if err := validateKind(req.Kind, contentTargetType, req.ContentTargetID); err != nil {
		return nil, nil, err
	}

	for _, id := range []*string{req.ContentTargetID, normalizeSourceArticleID(req.SourceArticleID)} {
		if id != nil && uuid.Validate(*id) != nil {
			return nil, nil, ErrInvalidParam
		}
	}

	initial := req.DraftDocument
	if blueprintID := strings.TrimSpace(req.BlueprintID); blueprintID != "" {
		built, berr := s.initFromBlueprint(ctx, req.ProjectID, blueprintID)
		if berr != nil {
			return nil, nil, berr
		}
		initial = built
	} else if len(bytes.TrimSpace(initial)) == 0 {
		initial = json.RawMessage(`{"settings":{"layout":{"mode":"full"}},"root":[]}`)
	}
	path, doc, err := validateDraft(req.DraftPath, initial)
	if err != nil {
		return nil, nil, err
	}
	// 普通创建请求不能把客户端提供的来源提升为可信导入。
	doc, err = designreset.Reconcile(nil, doc)
	if err != nil {
		return nil, nil, ErrInvalidDocument
	}
	site, err := s.draftSite(ctx, req.ProjectID, req.SiteID)
	if err != nil {
		return nil, nil, err
	}
	checkDoc, err := pipeline.MergeAppearanceIntoDocument(doc, site.Appearance)
	if err != nil {
		return nil, nil, err
	}
	return &pagemodel.PageEntity{
		ProjectID: req.ProjectID, SiteID: site.ID, Kind: req.Kind,
		ContentTargetType: contentTargetType, ContentTargetID: req.ContentTargetID,
		SourceArticleID: normalizeSourceArticleID(req.SourceArticleID),
		DraftPath:       path, DraftDocument: doc, DraftVersion: 1, Stale: true,
	}, checkDoc, nil
}

func (s *Service) Create(ctx context.Context, req *pagedto.CreateReq) (res *pagedto.PageResp, err error) {
	page, checkDoc, err := s.prepareCreate(ctx, req)
	if err != nil {
		return nil, err
	}
	page.ID = uuid.NewString()
	if err = s.model.TransactionScoped(ctx, page.ProjectID, func(tx *gorm.DB) error {
		return s.createPageTx(ctx, tx, page, checkDoc)
	}); err != nil {
		return nil, mapPersistenceError(err)
	}
	return pageResp(page), nil
}

func (s *Service) createPageTx(ctx context.Context, tx *gorm.DB, page *pagemodel.PageEntity, checkDoc json.RawMessage) error {
	now := time.Now().UTC()
	page.CreatedAt, page.UpdatedAt = now, now
	revision := &pagemodel.RevisionEntity{
		ID: uuid.NewString(), PageID: page.ID, Version: page.DraftVersion,
		DraftPath: page.DraftPath, DraftDocument: page.DraftDocument, SourceHash: hash(page.DraftDocument), CreatedAt: now,
	}
	// 工程内容写锁先于实体和路径占用；删除与创建在锁内检查同一批模板。
	if err := s.lockAndCheckPageTemplateRefsTx(ctx, tx, page.ProjectID, checkDoc); err != nil {
		return err
	}
	if err := s.model.CreateWithRevisionTx(ctx, tx, page, revision); err != nil {
		return err
	}
	return s.reservePathTx(ctx, tx, page.ProjectID, page.SiteID, page.DraftPath, page.ID)
}

// CreateThemePagesTx 使用调用方已锁定的站点快照。整包只接收独立页面，拒绝未迁移的内容引用。
func (s *Service) CreateThemePagesTx(ctx context.Context, tx *gorm.DB, projectID, siteID string, appearance json.RawMessage, drafts []projectcontract.ThemePageDraft) error {
	for _, draft := range drafts {
		if uuid.Validate(draft.Key) != nil {
			return ErrInvalidParam
		}
		if err := validateKind(draft.Kind, "none", nil); err != nil {
			return err
		}
		path, doc, err := validateDraft(draft.DraftPath, draft.DraftDocument)
		if err != nil {
			return err
		}
		checkDoc, err := pipeline.MergeAppearanceIntoDocument(doc, appearance)
		if err != nil {
			return err
		}
		page := &pagemodel.PageEntity{ID: draft.Key, ProjectID: projectID, SiteID: siteID, Kind: draft.Kind,
			ContentTargetType: "none", DraftPath: path, DraftDocument: doc, DraftVersion: 1, Stale: true}
		if err = s.createPageTx(ctx, tx, page, checkDoc); err != nil {
			return mapPersistenceError(err)
		}
	}
	return nil
}

func (s *Service) initFromBlueprint(ctx context.Context, projectID, blueprintID string) (json.RawMessage, error) {
	if s.blueprints == nil {
		return nil, pageenums.Err(pageenums.ErrBlueprintUnavailable)
	}
	doc, err := s.blueprints.InitLatestPageDocumentForProject(ctx, projectID, blueprintID)
	if err != nil {
		// 对内层错因只记日志：%s: %w 会让 errors.As 先命中内层 *facing.Error，
		// 把 key 和状态一起顶掉；而把 err.Error() 塞 Tail 又会命中
		// pkg/response/errdetail.go 的「非编码明细原样返回」分支，等于泄露内部原文。
		logger.Scene("page").With("blueprintId", blueprintID).
			Error(err, "蓝图初始化页面文档失败")
		return nil, pageenums.Err(pageenums.ErrBlueprintInvalid)
	}
	if len(doc) == 0 {
		return nil, pageenums.Err(pageenums.ErrBlueprintInvalid)
	}
	return doc, nil
}

func (s *Service) reservePathTx(ctx context.Context, tx *gorm.DB, projectID, siteID, path, pageID string) error {
	if s.routes == nil {
		return nil
	}
	routePaths, err := s.siteRoutePaths(ctx, projectID, path)
	if err != nil {
		return ErrInvalidPath
	}
	if len(routePaths) == 0 {
		return nil
	}
	if rerr := s.routes.ReservePathsTx(ctx, tx, projectID, siteID, pageID, routePaths); rerr != nil {
		if database.IsUniqueViolation(rerr) || isRouteOccupiedErr(rerr) {
			return ErrPathOccupied
		}
		return rerr
	}
	return nil
}

func (s *Service) Detail(ctx context.Context, req *pagedto.DetailReq) (res *pagedto.PageResp, err error) {
	if req == nil || strings.TrimSpace(req.ID) == "" || strings.TrimSpace(req.ProjectID) == "" {
		return nil, ErrInvalidParam
	}
	if err = s.requireProject(ctx, req.ProjectID); err != nil {
		return nil, err
	}
	page, err := s.model.GetByID(ctx, req.ID, req.ProjectID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrPageNotFound
	}
	if err != nil {
		return nil, err
	}
	res = pageResp(page)

	if res.Publications, err = s.publicationsOf(ctx, page.ID); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *Service) ProjectOfPage(ctx context.Context, pageID string) (projectID string, err error) {
	id := strings.TrimSpace(pageID)
	if id == "" {
		return "", ErrInvalidParam
	}
	// 非法 UUID 一律按参数错误拒绝：直接下发会打到 pages.id 的 uuid 列，
	// PG 报类型解析失败 → 500，而调用方看到的是「系统内部错误」。
	if _, perr := uuid.Parse(id); perr != nil {
		return "", ErrInvalidParam
	}

	page, err := s.locatePageInProjects(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", ErrPageNotFound
	}
	if err != nil {
		return "", err
	}
	return page.ProjectID, nil
}

// SiteOfPage 返回页面记录真实所属的不可变 SiteID（跨工程安全定位，供表单收件箱等按页面读取发布空间，绝不靠路径猜站点）。
func (s *Service) SiteOfPage(ctx context.Context, pageID string) (siteID string, err error) {
	id := strings.TrimSpace(pageID)
	if id == "" {
		return "", ErrInvalidParam
	}
	if _, perr := uuid.Parse(id); perr != nil {
		return "", ErrInvalidParam
	}
	page, err := s.locatePageInProjects(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", ErrPageNotFound
	}
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(page.SiteID) == "" {
		return "", ErrInvalidParam
	}
	return page.SiteID, nil
}

func (s *Service) publicationsOf(ctx context.Context, pageID string) (out []pagedto.PagePublicationResp, err error) {
	rows, err := s.model.ListPublications(ctx, pageID)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	out = make([]pagedto.PagePublicationResp, 0, len(rows))
	for _, r := range rows {
		at := r.PublishedAt
		out = append(out, pagedto.PagePublicationResp{
			Lang: r.Lang, ActivePath: r.ActivePath, ArtifactID: r.ArtifactID,
			ArtifactHash: r.ArtifactHash, PublishedAt: utils.NewJSONTimePtr(&at),
		})
	}
	return out, nil
}

func (s *Service) SaveDraft(ctx context.Context, req *pagedto.SaveDraftReq) (res *pagedto.PageResp, err error) {
	if req == nil || strings.TrimSpace(req.ID) == "" {
		return nil, ErrInvalidParam
	}
	path, doc, err := validateDraft(req.DraftPath, req.DraftDocument)
	if err != nil {
		return nil, err
	}

	page, err := s.locatePageInProjects(ctx, req.ID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrPageNotFound
	}
	if err != nil {
		return nil, err
	}
	if req.ExpectedVersion != page.DraftVersion {
		return nil, ErrDraftVersionConflict
	}

	doc, err = designreset.Reconcile(page.DraftDocument, doc)
	if err != nil {
		return nil, ErrInvalidDocument
	}
	nextVersion := page.DraftVersion + 1
	now := time.Now().UTC()
	revision := &pagemodel.RevisionEntity{
		ID: uuid.NewString(), PageID: page.ID, Version: nextVersion,
		DraftPath: path, DraftDocument: doc, SourceHash: hash(doc), CreatedAt: now,
	}
	changedPath := page.DraftPath != path
	checkDoc, err := s.pageDocWithActiveThemeForCheck(ctx, page.ProjectID, page.SiteID, doc)
	if err != nil {
		return nil, err
	}

	routeLangs := s.enabledLangsOf(ctx, page.ProjectID)

	if err = s.model.TransactionScoped(ctx, page.ProjectID, func(tx *gorm.DB) error {
		// 与模板删除共用工程内容写锁，锁内确认新引用的结构模板仍存在。
		if lerr := s.lockAndCheckPageTemplateRefsTx(ctx, tx, page.ProjectID, checkDoc); lerr != nil {
			return lerr
		}
		if changedPath {
			if rerr := s.renameReservedAllLangsTx(ctx, tx, renameReservedInput{
				ProjectID: page.ProjectID, SiteID: page.SiteID, PageID: page.ID,
				OldLogical: page.DraftPath, NewLogical: path, Langs: routeLangs,
			}); rerr != nil {
				return rerr
			}
		}
		return s.model.SaveDraftWithRevisionTx(ctx, tx, page.ProjectID, page.ID, page.DraftVersion,
			path, doc, nextVersion, now, revision)
	}); err != nil {
		return nil, mapPersistenceError(err)
	}
	page.DraftPath = path
	page.DraftDocument = doc
	page.DraftVersion = nextVersion
	page.Stale = true
	page.UpdatedAt = now

	s.pruneRevisions(ctx, page.ProjectID, page.ID)
	s.enqueueAutoL10n(ctx, page.ProjectID, page.ID)
	resp := pageResp(page)
	if digest, derr := builder.DocumentDigest(doc); derr == nil {
		resp.DocumentDigest = digest
	}
	return resp, nil
}

// enqueueAutoL10n 把主语言内容变更告知本地化预译（异步、受工程开关约束）。
func (s *Service) enqueueAutoL10n(ctx context.Context, projectID, pageID string) {
	if s == nil {
		return
	}
	enq, ok := s.l10n.(l10ncontract.PreTranslateEnqueuer)
	if !ok || enq == nil {
		return
	}
	enq.EnqueueAuto(ctx, projectID, l10n.EntityPage, pageID)
}

func (s *Service) ListRevisions(ctx context.Context, req *pagedto.RevisionReq) (res []pagedto.RevisionResp, err error) {
	if req == nil || strings.TrimSpace(req.PageID) == "" {
		return nil, ErrInvalidParam
	}

	page, err := s.locatePageInProjects(ctx, req.PageID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrPageNotFound
	} else if err != nil {
		return nil, err
	}
	list, err := s.model.ListRevisions(ctx, page.ProjectID, req.PageID)
	if err != nil {
		return nil, err
	}
	res = make([]pagedto.RevisionResp, 0, len(list))
	for _, r := range list {
		res = append(res, pagedto.RevisionResp{
			ID: r.ID, PageID: r.PageID, Version: r.Version, DraftPath: r.DraftPath,
			DraftDocument: r.DraftDocument, SourceHash: r.SourceHash, CreatedAt: utils.NewJSONTime(r.CreatedAt),
		})
	}
	return res, nil
}

func (s *Service) requireProject(ctx context.Context, projectID string) error {

	if strings.TrimSpace(projectID) == "" {
		return ErrInvalidParam
	}

	if s.project == nil {
		return ErrProjectNotFound
	}
	exists, err := s.project.Exists(ctx, projectID)
	if err != nil {
		return err
	}
	if !exists {
		return ErrProjectNotFound
	}
	return nil
}

func validateKind(kind, targetType string, targetID *string) error {
	if pageenums.ValidatePageContentContract(kind, targetType, targetID) {
		return nil
	}
	return ErrInvalidKind
}

func validateDraft(rawPath string, rawDoc json.RawMessage) (path string, doc json.RawMessage, err error) {
	path, err = normalizePagePath(rawPath)
	if err != nil {
		return "", nil, err
	}
	page, err := builder.ParsePage(rawDoc)
	if err != nil {
		return "", nil, ErrInvalidDocument
	}

	if _, err = builder.ValidatePageTolerant(page); err != nil {

		return "", nil, fmt.Errorf("%w: %s", ErrInvalidDocument, pageDocumentDetail(err))
	}

	// 译文槽位按元素 ID 定位：保存时补齐一次，之后随文档持久化。
	builder.EnsureRepeaterIDs(page)

	doc, err = json.Marshal(page)
	if err != nil {
		return "", nil, ErrInvalidDocument
	}
	return path, doc, nil
}

func normalizePagePath(raw string) (string, error) {
	path, err := publish.NormalizeURL(raw)
	if err != nil {
		return "", ErrInvalidPath
	}
	return path, nil
}

func mapPersistenceError(err error) error {
	if errors.Is(err, pagemodel.ErrDraftVersionConflict) {
		return ErrDraftVersionConflict
	}
	if database.IsUniqueViolation(err) || isRouteOccupiedErr(err) {
		return ErrPathOccupied
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrPageNotFound
	}
	return err
}

func pageResp(page *pagemodel.PageEntity) *pagedto.PageResp {
	themeID := ""
	if page.ThemeID != nil {
		themeID = *page.ThemeID
	}
	return &pagedto.PageResp{
		ID: page.ID, ProjectID: page.ProjectID, SiteID: page.SiteID, ThemeID: themeID, Kind: page.Kind, ContentTargetType: page.ContentTargetType,
		ContentTargetID: page.ContentTargetID, SourceArticleID: page.SourceArticleID,
		DraftPath: page.DraftPath, ActivePath: page.ActivePath,
		StagedArtifactID: page.StagedArtifactID, ActiveArtifactID: page.ActiveArtifactID,
		DraftDocument: page.DraftDocument, DraftVersion: page.DraftVersion, Stale: page.Stale,
		CreatedAt: utils.NewJSONTime(page.CreatedAt), UpdatedAt: utils.NewJSONTime(page.UpdatedAt),
	}
}

func hash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// normalizeSourceArticleID 只保留合法的文章 id：出处是「记录事实」而不是业务键，
// 非法值不落库，避免空串噪声与后续查询的 uuid 解析失败。
func normalizeSourceArticleID(raw *string) *string {
	if raw == nil {
		return nil
	}
	id := strings.TrimSpace(*raw)
	if id == "" {
		return nil
	}
	return &id
}

// ListArticleCopies 按「工程 + 来源文章」列出由文章复制出来的独立页面副本。
//
// 只读出处，不跨模块读内容表：文章 id 由调用方传入，工程作用域走 RLS；
// 每个副本给出草稿路径与各语言已激活的公开路径（未发布 = 空）。
func (s *Service) ListArticleCopies(ctx context.Context, req *pagedto.ArticleCopyListReq) (res []pagedto.ArticleCopyResp, err error) {
	if req == nil || strings.TrimSpace(req.ArticleID) == "" {
		return nil, ErrInvalidParam
	}
	projectID := strings.TrimSpace(req.ProjectID)
	if err = s.requireProject(ctx, projectID); err != nil {
		return nil, err
	}
	pages, err := s.model.ListBySourceArticle(ctx, projectID, strings.TrimSpace(req.ArticleID))
	if err != nil {
		return nil, err
	}
	if len(pages) == 0 {
		return nil, nil
	}
	ids := make([]string, 0, len(pages))
	for i := range pages {
		ids = append(ids, pages[i].ID)
	}
	pubs, err := s.model.ListPublicationsByPages(ctx, ids, "")
	if err != nil {
		return nil, err
	}
	byPage := make(map[string][]pagedto.PagePublicationResp, len(pages))
	for i := range pubs {
		pub := pubs[i]
		byPage[pub.PageID] = append(byPage[pub.PageID], pagedto.PagePublicationResp{
			Lang: pub.Lang, ActivePath: pub.ActivePath, ArtifactID: pub.ArtifactID,
			ArtifactHash: pub.ArtifactHash, PublishedAt: utils.NewJSONTimePtr(&pub.PublishedAt),
		})
	}
	res = make([]pagedto.ArticleCopyResp, 0, len(pages))
	for i := range pages {
		row := pages[i]
		copy := pagedto.ArticleCopyResp{
			PageID: row.ID, ProjectID: row.ProjectID, DraftPath: row.DraftPath,
			Publications: byPage[row.ID],
		}
		if row.ActivePath != nil {
			copy.ActivePath = *row.ActivePath
		}
		// 已发布口径与列表页一致：只认仍在使用中的产物（artifact id 非空），
		// 不把「有过 active_path 但产物已被回收」当成上线。
		for _, pub := range copy.Publications {
			if pub.ArtifactID != nil && *pub.ArtifactID != "" && strings.TrimSpace(pub.ActivePath) != "" {
				copy.Published = true
				break
			}
		}
		res = append(res, copy)
	}
	return res, nil
}

func (s *Service) List(ctx context.Context, req *pagedto.ListReq) (res []pagedto.PageResp, err error) {
	if req == nil || strings.TrimSpace(req.ProjectID) == "" {
		return nil, ErrInvalidParam
	}
	if err = s.requireProject(ctx, req.ProjectID); err != nil {
		return nil, err
	}
	entities, err := s.model.ListAllForSite(ctx, req.ProjectID, req.SiteID, req.ThemeID)
	if err != nil {
		return nil, err
	}
	lang := strings.TrimSpace(req.Lang)
	if req.ActionTargetsOnly && lang == "" {
		return nil, ErrInvalidParam
	}
	if lang == "" {
		res = make([]pagedto.PageResp, 0, len(entities))
		for i := range entities {
			res = append(res, *pageResp(&entities[i]))
		}
		return filterAndSlicePages(res, req.Keyword, req.Page, req.Limit), nil
	}

	ids := make([]string, 0, len(entities))
	for i := range entities {
		ids = append(ids, entities[i].ID)
	}
	pubs, err := s.model.ListPublicationsByPages(ctx, ids, lang)
	if err != nil {
		return nil, err
	}
	pageSites := make(map[string]string, len(entities))
	for i := range entities {
		pageSites[entities[i].ID] = entities[i].SiteID
	}
	published := make(map[string]bool, len(pubs))
	publications := make(map[string][]pagedto.PagePublicationResp, len(pubs))
	for i := range pubs {
		pub := pubs[i]
		if req.ActionTargetsOnly {
			if pub.ArtifactID == nil || *pub.ArtifactID == "" {
				continue
			}
			scopedPub, perr := s.publicationForSite(pageSites[pub.PageID])
			if perr != nil {
				continue
			}
			path, pathErr := publish.ActivePublishedPath(scopedPub, s.store, pub.ActivePath, pub.ArtifactHash)
			if pathErr != nil || path == "" {
				continue
			}
		}
		published[pub.PageID] = strings.TrimSpace(pub.ActivePath) != ""
		publications[pub.PageID] = append(publications[pub.PageID], pagedto.PagePublicationResp{
			Lang: pub.Lang, ActivePath: pub.ActivePath, ArtifactID: pub.ArtifactID,
			ArtifactHash: pub.ArtifactHash, PublishedAt: utils.NewJSONTimePtr(&pub.PublishedAt),
		})
	}
	want := pageenums.LangStatusParse(req.LangState, pageenums.LangStatusPublished)
	res = make([]pagedto.PageResp, 0, len(entities))
	for i := range entities {
		if req.ActionTargetsOnly && !published[entities[i].ID] {
			continue
		}
		state := pageenums.LangStatusOf(pageExcludesLang(&entities[i], lang), published[entities[i].ID])
		if state != want {
			continue
		}
		row := pageResp(&entities[i])
		row.LangStatus = state
		row.Publications = publications[entities[i].ID]
		res = append(res, *row)
	}
	return filterAndSlicePages(res, req.Keyword, req.Page, req.Limit), nil
}

func filterAndSlicePages(items []pagedto.PageResp, keyword string, page, limit int) []pagedto.PageResp {
	out := items
	if kw := strings.ToLower(strings.TrimSpace(keyword)); kw != "" {
		filtered := make([]pagedto.PageResp, 0, len(items))
		for _, item := range items {
			if strings.Contains(strings.ToLower(item.DraftPath), kw) ||
				(item.ActivePath != nil && strings.Contains(strings.ToLower(*item.ActivePath), kw)) {
				filtered = append(filtered, item)
			}
		}
		out = filtered
	}
	if limit > 0 {
		start := pagination.PageOffset(page, limit)
		if start >= len(out) {
			return []pagedto.PageResp{}
		}
		end := start + min(limit, len(out)-start)
		out = out[start:end]
	}
	return out
}

// ListPaged 在数据库层完成页面管理列表的分页查询；带语言/动作目标筛选时回退到
// 既有内存路径（需要把每页发布状态一起计算），普通列表避免一次拉回全工程页面。
func (s *Service) ListPaged(ctx context.Context, req *pagedto.ListReq) (*pagination.Result[pagedto.PageResp], error) {
	if req == nil || strings.TrimSpace(req.ProjectID) == "" {
		return nil, ErrInvalidParam
	}
	page, limit := pagination.NormalizePageParams(req.Page, req.Limit, 20, 100)
	statuses := utils.MergeTrimmed(req.Status, req.Statuses, utils.Lower())
	if strings.TrimSpace(req.Lang) != "" || req.ActionTargetsOnly {
		// 语言与发布范围需要逐行核对。全部条件生效后再切页，不能预先按请求页截断。
		scope := *req
		scope.Page, scope.Limit, scope.Keyword = 0, 0, ""
		all, err := s.List(ctx, &scope)
		if err != nil {
			return nil, err
		}
		filtered := filterPageResps(all, req.Keyword, statuses)
		paging := pagination.NewPage(int64(len(filtered)), page, limit)
		return &pagination.Result[pagedto.PageResp]{Items: filtered[max(paging.Start-1, 0):paging.End], PageFacts: paging}, nil
	}
	if err := s.requireProject(ctx, req.ProjectID); err != nil {
		return nil, err
	}
	f := pagemodel.PageFilter{ProjectID: req.ProjectID, SiteID: req.SiteID, ThemeID: req.ThemeID, Keyword: req.Keyword, Statuses: statuses}
	var paging pagination.Page
	var rows []pagemodel.PageEntity
	err := s.model.TransactionScoped(ctx, req.ProjectID, func(tx *gorm.DB) error {
		total, err := s.model.CountPagesTx(tx, f)
		if err != nil {
			return err
		}
		paging = pagination.NewPage(total, page, limit)
		if total == 0 {
			return nil
		}
		rows, err = s.model.ListPagesTx(tx, f, paging.Start-1, paging.Limit)
		return err
	})
	if err != nil {
		return nil, err
	}
	items := make([]pagedto.PageResp, 0, len(rows))
	for i := range rows {
		items = append(items, *pageResp(&rows[i]))
	}
	return &pagination.Result[pagedto.PageResp]{
		Items: items, PageFacts: paging,
	}, nil
}

func pageMatchesStatus(r pagedto.PageResp, st string) bool {
	switch st {
	case "published":
		return r.ActiveArtifactID != nil
	case "stale":
		return r.Stale
	case "staged":
		return r.ActiveArtifactID == nil && r.StagedArtifactID != nil
	case "draft":
		return r.ActiveArtifactID == nil && r.StagedArtifactID == nil
	default:
		return true
	}
}

func filterPageResps(rows []pagedto.PageResp, keyword string, statuses []string) []pagedto.PageResp {
	kw := strings.ToLower(strings.TrimSpace(keyword))
	if kw == "" && len(statuses) == 0 {
		return rows
	}
	out := make([]pagedto.PageResp, 0, len(rows))
	for i := range rows {
		r := rows[i]
		if kw != "" {
			activePath := ""
			if r.ActivePath != nil {
				activePath = *r.ActivePath
			}
			if !strings.Contains(strings.ToLower(r.DraftPath), kw) &&
				!strings.Contains(strings.ToLower(activePath), kw) &&
				!strings.Contains(strings.ToLower(r.Kind), kw) {
				continue
			}
		}
		if len(statuses) > 0 {
			matched := false
			for _, st := range statuses {
				if pageMatchesStatus(r, st) {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		out = append(out, r)
	}
	return out
}

func (s *Service) ListPageTitles(ctx context.Context, projectID, siteID string) (res []pagedto.PageTitleResp, err error) {
	projectID = strings.TrimSpace(projectID)
	if err = s.requireProject(ctx, projectID); err != nil {
		return nil, err
	}
	if uuid.Validate(siteID) != nil {
		return nil, ErrInvalidParam
	}
	rows, err := s.model.ListPageTitles(ctx, projectID, siteID)
	if err != nil {
		return nil, err
	}
	res = make([]pagedto.PageTitleResp, 0, len(rows))
	var pub publish.PublicationStore
	for i := range rows {
		if rows[i].ActivePath != nil {
			if pub == nil {
				pub, err = s.publicationForSite(siteID)
				if err != nil {
					return nil, err
				}
			}
			path, err := publish.ActivePublishedPath(pub, s.store, *rows[i].ActivePath, rows[i].ArtifactHash)
			if err != nil {
				return nil, err
			}
			rows[i].ActivePath = &path
		}

		res = append(res, pagedto.PageTitleResp{
			ID:         rows[i].ID,
			Kind:       rows[i].Kind,
			DraftPath:  rows[i].DraftPath,
			ActivePath: rows[i].ActivePath,
			SEOTitle:   rows[i].SEOTitle,
		})
	}
	return res, nil
}

func (s *Service) ListDraftsByProject(ctx context.Context, projectID string) (res []pagedto.PageDraftResp, err error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil, ErrInvalidParam
	}
	entities, err := s.model.ListDraftDocuments(ctx, projectID)
	if err != nil {
		return nil, err
	}
	res = make([]pagedto.PageDraftResp, 0, len(entities))
	for i := range entities {
		res = append(res, pagedto.PageDraftResp{
			ID: entities[i].ID, ProjectID: entities[i].ProjectID,
			DraftPath: entities[i].DraftPath, DraftDocument: entities[i].DraftDocument,
			UpdatedAt: utils.NewJSONTime(entities[i].UpdatedAt),
		})
	}
	return res, nil
}

func (s *Service) ListDrafts(ctx context.Context) (res []pagedto.PageDraftResp, err error) {
	projectIDs, err := s.fanoutProjectIDs(ctx)
	if err != nil {
		return nil, err
	}
	res = make([]pagedto.PageDraftResp, 0, 64)
	for _, projectID := range projectIDs {
		if ctx.Err() != nil {
			break
		}
		part, lerr := s.ListDraftsByProject(ctx, projectID)
		if lerr != nil {
			return nil, lerr
		}
		res = append(res, part...)
	}
	return res, nil
}

func (s *Service) Delete(ctx context.Context, req *pagedto.DeleteReq) (err error) {
	if req == nil || strings.TrimSpace(req.ID) == "" {
		return ErrInvalidParam
	}

	page, err := s.locatePageInProjects(ctx, req.ID)
	if err != nil {
		return mapPersistenceError(err)
	}
	defer func() {
		if err == nil {
			s.scheduleSiteFilesRefresh(ctx, page.ProjectID)
		}
	}()
	if err = s.ensureActionTargetUnused(ctx, page.ProjectID, page.ID); err != nil {
		return err
	}

	if s.routes != nil {
		paths, lerr := s.routes.ListActivePaths(ctx, &pubcontract.ListActivePathsReq{
			ProjectID: page.ProjectID, PageID: req.ID,
		})
		if lerr != nil {
			return lerr
		}
		paths = normalizeOldPaths(paths)
		if len(paths) > 0 {
			intent, rerr := s.registerDeactivationIntent(ctx, page.ProjectID, req.ID, page.DraftPath, paths)
			if rerr != nil {

				return rerr
			}
			if derr := s.deleteWithDeactivation(ctx, page, intent); derr != nil {
				return derr
			}
			return nil
		}
	}

	if err = s.model.TransactionScoped(ctx, page.ProjectID, func(tx *gorm.DB) error {
		if s.routes != nil {
			if rerr := s.routes.DeleteRoutesByPageTx(ctx, tx, &pubcontract.DeleteRoutesReq{
				ProjectID: page.ProjectID, PageID: req.ID,
			}); rerr != nil {
				return rerr
			}
		}
		return s.model.SoftDeleteTx(ctx, tx, page.ProjectID, req.ID, time.Now().UTC())
	}); err != nil {
		return mapPersistenceError(err)
	}
	if s.media != nil {
		if _, rerr := s.media.SyncReferences(ctx, &mediacontract.SyncRefsInput{
			RefKind:  "page",
			RefID:    req.ID,
			RefTitle: page.DraftPath,
		}); rerr != nil {
			logger.Scene("page").With("page_id", req.ID).Warn("删除页面后清理媒体引用失败：" + rerr.Error())
		}
	}
	return nil
}

func pageDocumentDetail(err error) string {
	if err == nil {
		return i18n.ErrorDetail(pageenums.DetailDocStructureInvalid)
	}
	var depthErr *builder.NodeDepthError
	if errors.As(err, &depthErr) {
		return i18n.ErrorDetail(pageenums.DetailDocNodeDepthExceed,
			"index", strconv.Itoa(depthErr.Index),
			"depth", strconv.Itoa(depthErr.Depth),
			"max", strconv.Itoa(depthErr.Max))
	}
	var nodeErr *builder.NodeInvalidError
	if errors.As(err, &nodeErr) {
		return i18n.ErrorDetail(pageenums.DetailDocNodeInvalid, "index", strconv.Itoa(nodeErr.Index))
	}
	var setErr *builder.PageSettingsError
	if errors.As(err, &setErr) {
		return i18n.ErrorDetail(pageenums.DetailDocSettingsInvalid)
	}
	if errors.Is(err, builder.ErrPageDocumentEmpty) {
		return i18n.ErrorDetail(pageenums.DetailDocEmpty)
	}
	return i18n.ErrorDetail(pageenums.DetailDocStructureInvalid)
}

func (s *Service) KindsOfPaths(ctx context.Context, projectID string, paths []string) (kinds map[string]string, err error) {
	projectID = strings.TrimSpace(projectID)
	if err = s.requireProject(ctx, projectID); err != nil {
		return nil, err
	}
	return s.model.KindsOfPaths(ctx, projectID, paths)
}

var errCompileFailed = errors.New("页面编译失败")

func previewValidationProblem(page *builder.Page) error {
	if page == nil {
		return nil
	}
	if _, err := builder.ValidatePageTolerant(page); err != nil {
		return err
	}
	return nil
}

// PageListFilter 工程和主题用于限定查询范围，不单独计作列表筛选。
func PageListFilter(q *pagedto.PageListQueryReq, projectID, siteID, themeID, selectedLang string) (*pagedto.ListReq, bool) {
	f := &pagedto.ListReq{
		ProjectID: projectID, SiteID: siteID, ThemeID: themeID, Lang: selectedLang, LangState: pageenums.LangStatusParse(q.State, pageenums.LangStatusPublished),
		Keyword: strings.TrimSpace(q.Keyword), Statuses: utils.MergeTrimmed(q.Status, q.Statuses, utils.Lower()),
		Page: q.Page, Limit: q.Limit,
	}
	if len(f.Statuses) == 1 {
		f.Status = f.Statuses[0]
	}
	return f, siteID != "" || selectedLang != "" || f.Keyword != "" || len(f.Statuses) > 0
}

// PageListLanguages 统一回显和实际查询的语言，未启用语言不参与过滤。
func PageListLanguages(langs []string, raw string) ([]string, string) {
	langs = utils.MergeTrimmed("", langs)
	if len(langs) <= 1 {
		return nil, ""
	}
	want := strings.TrimSpace(raw)
	for _, lang := range langs {
		if strings.EqualFold(lang, want) {
			return langs, lang
		}
	}
	return langs, ""
}

// PageListRows 选择当前语言已发布的路径。缺少对应产物时不可回退到其他语言。
func PageListRows(pages []pagedto.PageResp, lang string) []pagedto.PageRowResp {
	rows := make([]pagedto.PageRowResp, len(pages))
	for i, p := range pages {
		row := pagedto.PageRowResp{
			ID: p.ID, ProjectID: p.ProjectID, Kind: p.Kind, DraftPath: p.DraftPath, Active: p.ActiveArtifactID != nil,
			Staged: p.StagedArtifactID != nil, Stale: p.Stale, Version: p.DraftVersion, UpdatedAt: p.UpdatedAt, LangScope: p.LangStatus,
		}
		if lang == "" {
			if row.Active && p.ActivePath != nil {
				row.LivePath = *p.ActivePath
			}
		} else {
			for _, pub := range p.Publications {
				if pub.Lang == lang && pub.ActivePath != "" {
					row.LivePath = pub.ActivePath
					break
				}
			}
		}
		rows[i] = row
	}
	return rows
}

// SiteDrafts 读取单个已授权站点的完整草稿。密码保护的页面不把口令摘要发到导出界面。
func (s *Service) SiteDrafts(ctx context.Context, req *pagedto.SiteDraftsReq) ([]pagedto.PageResp, error) {
	if req == nil || req.SiteID == "" {
		return nil, ErrInvalidParam
	}
	if err := s.requireProject(ctx, req.ProjectID); err != nil {
		return nil, err
	}
	site, err := s.draftSite(ctx, req.ProjectID, req.SiteID)
	if err != nil {
		return nil, err
	}
	entities, err := s.model.SiteDrafts(ctx, req.ProjectID, site.ID)
	if err != nil {
		return nil, err
	}
	result := make([]pagedto.PageResp, 0, len(entities))
	for i := range entities {
		var draft struct {
			Settings struct {
				Access *builder.AccessGuardSettings `json:"access"`
			} `json:"settings"`
		}
		if json.Unmarshal(entities[i].DraftDocument, &draft) != nil {
			return nil, ErrInvalidDocument
		}
		if draft.Settings.Access != nil && draft.Settings.Access.PasswordHash != "" {
			return nil, pageenums.Err(pageenums.ErrThemeProtected)
		}
		result = append(result, *pageResp(&entities[i]))
	}
	return result, nil
}
