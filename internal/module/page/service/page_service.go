package pageservice

import (
	"context"
	"errors"
	commerceport "go_wp/internal/builder/commerceport"
	publish "go_wp/pkg/publish"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gorm.io/gorm"

	pipeline "go_wp/internal/builder/publish"
	artifactcontract "go_wp/internal/module/artifact/contract"
	blockcontract "go_wp/internal/module/block/contract"
	blueprintcontract "go_wp/internal/module/blueprint/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	l10ncontract "go_wp/internal/module/l10n/contract"
	mediacontract "go_wp/internal/module/media/contract"
	pagecontract "go_wp/internal/module/page/contract"
	pagedto "go_wp/internal/module/page/dto"
	pageenums "go_wp/internal/module/page/enums"
	pagemodel "go_wp/internal/module/page/model"
	presentationcontract "go_wp/internal/module/presentation/contract"
	projectcontract "go_wp/internal/module/project/contract"
	pubcontract "go_wp/internal/module/publication/contract"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/builder/source"
	"go_wp/pkg/database/retention"
	"go_wp/pkg/l10n"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
	"go_wp/pkg/utils"
)

type Service struct {
	performance             performanceGate
	actionTargetReferences  source.ActionTargetReferenceReader
	actionTargetInvalidator source.ActionTargetInvalidator
	model                   *pagemodel.Model
	project                 projectcontract.ProjectReader
	sites                   projectcontract.SiteReader
	artifacts               artifactcontract.ArtifactService

	buildQueue pagecontract.BuildQueueEnqueuer
	routes     pubcontract.PublicationService
	blocks     blockcontract.BlockService

	blueprints blueprintcontract.BlueprintService
	content    core.CollectionResolver

	productDS commerceport.ProductDataSource

	navigation pipeline.NavigationTreeReader

	entities core.EntitySourceRegistry

	media mediacontract.MediaService

	// translator 是构建期内容译文读口（sys_localization 已审译文），由组合根晚接。
	translator l10n.SourceTranslator

	structureTemplates pipeline.StructureTemplatePort

	// templateCheck 是写事务内的模板存在性复核端口；文档引用结构模板时必需。
	templateCheck contenttemplatecontract.TemplateExistenceTxReader
	designDrafts  contenttemplatecontract.DesignDrafts

	publisher *publish.Publisher
	store     *publish.LocalStore

	publication *publish.LocalPublicationStore

	externalArtifactOwners func(ctx context.Context) ([]string, error)

	i18nPeer I18nStalePeer

	publishWindowFault func() error

	postSwitchFault func() error

	convergeWake chan struct{}

	lastConvergeAt atomic.Int64

	pathLock publish.PublicationPathLocker

	checkoutCountries func(ctx context.Context, lang string) []commerceport.CheckoutCountry

	// blockStaleInstances 是块变更失效传播的实例侧契约；装配期注入，运行期只读。
	blockStaleInstances blockInstanceStale

	// l10n 是构建期译文快照读口；装配期注入，只读 approved 值。
	l10n l10ncontract.SnapshotReader

	// pageProjectCache 缓存 pageID → projectID（短 TTL + 容量上限），避免按 ID 定位时反复探测工程。
	pageProjectCache *pageProjectCache
}

type pageProjectCacheEntry struct {
	projectID string
	expiresAt time.Time
}

const (
	pageProjectCacheTTL     = 30 * time.Second
	pageProjectCacheMaxSize = 1024
)

// pageProjectCache 是带容量上限与过期淘汰的 pageID → projectID 短缓存。
type pageProjectCache struct {
	mu      sync.Mutex
	entries map[string]pageProjectCacheEntry
}

func newPageProjectCache() *pageProjectCache {
	return &pageProjectCache{entries: make(map[string]pageProjectCacheEntry)}
}

func (c *pageProjectCache) get(id string, now time.Time) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[id]
	if !ok {
		return ""
	}
	if entry.projectID == "" || !now.Before(entry.expiresAt) {
		delete(c.entries, id)
		return ""
	}
	return entry.projectID
}

func (c *pageProjectCache) set(id, projectID string, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.entries[id]; !exists && len(c.entries) >= pageProjectCacheMaxSize {
		c.evictLocked(now)
	}
	c.entries[id] = pageProjectCacheEntry{projectID: projectID, expiresAt: now.Add(pageProjectCacheTTL)}
}

// evictLocked 先清过期项；仍超上限时淘汰最早到期的一项，保证容量有界。
func (c *pageProjectCache) evictLocked(now time.Time) {
	for key, entry := range c.entries {
		if !now.Before(entry.expiresAt) {
			delete(c.entries, key)
		}
	}
	if len(c.entries) < pageProjectCacheMaxSize {
		return
	}
	var oldestKey string
	var oldest time.Time
	for key, entry := range c.entries {
		if oldestKey == "" || entry.expiresAt.Before(oldest) {
			oldestKey, oldest = key, entry.expiresAt
		}
	}
	if oldestKey != "" {
		delete(c.entries, oldestKey)
	}
}

func (c *pageProjectCache) delete(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.entries, id)
}

// publicationForSite 返回限定在不可变 SiteID 空间内的发布存储。
// 发布写入侧与访客 HostContextMiddleware 读取侧共享 publish.SpaceRoot 口径。
func (s *Service) publicationForSite(siteID string) (publish.PublicationStore, error) {
	return publish.PublicationStoreForSpace(publish.ActiveRoot(), siteID)
}

// NewService 接数据库句柄与本模块需要的跨模块契约：Model 在构造函数内部组合，
// 装配层不需要认识本模块的表访问单元。
func NewService(db *gorm.DB, artifacts artifactcontract.ArtifactService,
	routes pubcontract.PublicationService, project projectcontract.ProjectReader,
	blocks blockcontract.BlockService,
	content core.CollectionResolver, navigation pipeline.NavigationTreeReader,
	media mediacontract.MediaService, options ...Option) *Service {
	store := &publish.LocalStore{Root: publish.DefaultArtifactRoot()}
	publication := &publish.LocalPublicationStore{ActiveRoot: publish.ActiveRoot()}
	s := &Service{

		pathLock:    publish.DefaultPathLocker(),
		model:       pagemodel.NewPageModel(db),
		artifacts:   artifacts,
		routes:      routes,
		project:     project,
		blocks:      blocks,
		content:     content,
		navigation:  navigation,
		media:       media,
		store:       store,
		publication: publication,

		convergeWake:     make(chan struct{}, 1),
		pageProjectCache: newPageProjectCache(),
	}

	s.performance.audit = pipeline.MeasureMobile
	for _, opt := range options {
		opt(s)
	}
	s.publisher = pipeline.NewPublisher(store, publication, publish.WithDependencies(s.buildDependencies))
	s.publisher.SetCompile(s.assembleCompile)
	return s
}

// PageLinkDeps 是 page 模块的晚接依赖：前向端口与 presentation 回边。
type PageLinkDeps struct {
	Sites             projectcontract.SiteReader
	Blueprints        blueprintcontract.BlueprintService
	BuildQueue        pagecontract.BuildQueueEnqueuer
	Products          commerceport.ProductDataSource
	Entities          core.EntitySourceRegistry
	StructureTemplate pipeline.StructureTemplatePort
	CheckoutCountries func(ctx context.Context, lang string) []commerceport.CheckoutCountry
	Presentation      presentationcontract.PageLinkPeer

	// ArtifactOwners/I18nPeer 供只实现单个端口的调用方与测试使用。
	ArtifactOwners func(ctx context.Context) ([]string, error)
	I18nPeer       I18nStalePeer

	// L10n 是构建期译文快照与预译读口。
	L10n l10ncontract.SnapshotReader

	// 以下端口由组合根在依赖就位后经同一个 Link 接入。
	SourceTranslator l10n.SourceTranslator
	PathLocker       publish.PublicationPathLocker
	// ClearPathLocker 显式清空路径锁（只给 fail-closed 用例）；nil 字段仍不覆盖已接端口。
	ClearPathLocker   bool
	ActionReferences  source.ActionTargetReferenceReader
	ActionInvalidator source.ActionTargetInvalidator
	TemplateExistence contenttemplatecontract.TemplateExistenceTxReader
	DesignDrafts      contenttemplatecontract.DesignDrafts
}

// Link 接齐 page 的晚接端口；nil 字段不会覆盖已接好的端口。
func (s *Service) Link(d PageLinkDeps) {
	if d.Sites != nil {
		s.sites = d.Sites
	}
	if d.Blueprints != nil {
		s.blueprints = d.Blueprints
	}
	if d.BuildQueue != nil {
		s.buildQueue = d.BuildQueue
	}
	if d.Products != nil {
		s.productDS = d.Products
	}
	if d.Entities != nil {
		s.entities = d.Entities
	}
	if d.StructureTemplate != nil {
		s.structureTemplates = d.StructureTemplate
	}
	if d.CheckoutCountries != nil {
		s.checkoutCountries = d.CheckoutCountries
	}
	if d.ArtifactOwners != nil {
		s.externalArtifactOwners = d.ArtifactOwners
	}
	if d.I18nPeer != nil {
		s.i18nPeer = d.I18nPeer
	}
	if d.L10n != nil {
		s.l10n = d.L10n
	}
	if d.SourceTranslator != nil {
		s.translator = d.SourceTranslator
	}
	if d.ClearPathLocker {
		s.pathLock = nil
	} else if d.PathLocker != nil {
		s.pathLock = d.PathLocker
	}
	if d.ActionReferences != nil {
		s.actionTargetReferences = d.ActionReferences
	}
	if d.ActionInvalidator != nil {
		s.actionTargetInvalidator = d.ActionInvalidator
	}
	if d.DesignDrafts != nil {
		s.designDrafts = d.DesignDrafts
	}
	if d.TemplateExistence != nil {
		s.templateCheck = d.TemplateExistence
	}
	if d.Presentation != nil {
		s.externalArtifactOwners = d.Presentation.ListArtifactHashes
		s.blockStaleInstances = d.Presentation
		s.i18nPeer = d.Presentation
	}
}

func (s *Service) withPaths(paths []string, fn func() error) error {
	if fn == nil {
		return nil
	}

	return publish.WithPathLock(s.pathLock, paths, fn)
}

func (s *Service) withPath(path string, fn func() error) error {
	return s.withPaths([]string{path}, fn)
}

func (s *Service) getExistingPage(ctx context.Context, id string) (page *pagemodel.PageEntity, err error) {
	page, err = s.locatePageInProjects(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrPageNotFound
	}
	if err != nil {
		return nil, err
	}
	return page, nil
}

func (s *Service) SetPublishWindowFault(fn func() error) {
	if s == nil {
		return
	}
	s.publishWindowFault = fn
}

func (s *Service) SetPostSwitchFault(fn func() error) {
	if s == nil {
		return
	}
	s.postSwitchFault = fn
}

func (s *Service) fanoutProjectIDs(ctx context.Context) ([]string, error) {
	if s == nil || s.model == nil {
		return nil, ErrProjectRequired
	}

	if s.project == nil {
		return nil, ErrProjectRequired
	}
	list, err := s.project.List(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(list))
	for i := range list {
		if id := strings.TrimSpace(list[i].ID); id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {

		return nil, ErrProjectRequired
	}
	return ids, nil
}

func (s *Service) locatePageInProjects(ctx context.Context, id string) (*pagemodel.PageEntity, error) {
	now := time.Now()
	if cached := s.pageProjectCache.get(id, now); cached != "" {
		page, gerr := s.model.GetByID(ctx, id, cached)
		if gerr == nil {
			return page, nil
		}
		if !errors.Is(gerr, gorm.ErrRecordNotFound) {
			return nil, gerr
		}
		s.pageProjectCache.delete(id)
	}
	ids, err := s.fanoutProjectIDs(ctx)
	if err != nil {
		return nil, err
	}
	// 先用轻量 project_id 投影定位所属工程，再按工程读取完整页面。
	projectID, err := s.model.ProjectIDByID(ctx, id, ids)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, gorm.ErrRecordNotFound
	}
	if err != nil {
		return nil, err
	}
	page, gerr := s.model.GetByID(ctx, id, projectID)
	if gerr != nil {
		return nil, gerr
	}
	s.pageProjectCache.set(id, projectID, now)
	return page, nil
}

var (
	ErrInvalidParam    = pageenums.Err(pageenums.ErrInvalidParam)
	ErrPageNotFound    = pageenums.Err(pageenums.ErrPageNotFound)
	ErrProjectNotFound = pageenums.Err(pageenums.ErrProjectNotFound)

	ErrProjectRequired      = pageenums.Err(pageenums.ErrProjectRequired)
	ErrInvalidKind          = pageenums.Err(pageenums.ErrInvalidKind)
	ErrInvalidDocument      = pageenums.Err(pageenums.ErrInvalidDocument)
	ErrInvalidPath          = pageenums.Err(pageenums.ErrInvalidPath)
	ErrDraftVersionConflict = pageenums.Err(pageenums.ErrDraftVersionConflict)
	ErrPathOccupied         = pageenums.Err(pageenums.ErrPathOccupied)
	ErrRedirectCycle        = pageenums.Err(pageenums.ErrRedirectLoop)
	ErrNoStagedArtifact     = pageenums.Err(pageenums.ErrNoStagedArtifact)
	ErrRollbackTargetMiss   = pageenums.Err(pageenums.ErrRollbackTargetMiss)
	ErrRebuildRequired      = pageenums.Err(pageenums.ErrRebuildRequired)

	ErrInputMoved   = pageenums.Err(pageenums.ErrInputMoved)
	ErrMobileScore  = pageenums.Err(pageenums.ErrMobileScore)
	ErrMobileAudit  = pageenums.Err(pageenums.ErrMobileAudit)
	ErrMobileAssets = pageenums.Err(pageenums.ErrMobileAssets)
	ErrMobileBusy   = pageenums.Err(pageenums.ErrMobileBusy)

	ErrRebuildOverloaded = pageenums.Err(pageenums.ErrRebuildOverloaded)

	ErrRedirectUnavailable = pageenums.Err(pageenums.ErrRedirectUnavailable)
	ErrRedirectNotFound    = pageenums.Err(pageenums.ErrRedirectNotFound)
	ErrRedirectOccupied    = pageenums.Err(pageenums.ErrRedirectOccupied)
	ErrRedirectTargetMiss  = pageenums.Err(pageenums.ErrRedirectTargetMiss)
	ErrRedirectLoop        = pageenums.Err(pageenums.ErrRedirectLoop)
	ErrRedirectConflict    = pageenums.Err(pageenums.ErrRedirectConflict)
)

const (
	pageRevisionKeep = 20

	pageRevisionRetainDays = 90

	artifactRetentionDays = 30

	pageRetentionInterval = 24 * time.Hour

	pageRetentionBatch = 500
)

func (s *Service) pruneRevisions(ctx context.Context, projectID, pageID string) {
	if s == nil || s.model == nil {
		return
	}
	n, err := s.model.PruneRevisions(ctx, projectID, pageID, pageRevisionKeep)
	if err != nil {
		logger.Scene("page").With("pageId", pageID).Error(err, "收敛页面历史快照失败")
		return
	}
	if n > 0 {
		logger.Scene("page").With("pageId", pageID).With("deleted", n).Info("已收敛页面历史快照")
	}
}

func (s *Service) PurgeRetention(ctx context.Context) (deletedRevisions int64, err error) {
	if s == nil || s.model == nil {
		return 0, nil
	}
	now := time.Now().UTC()
	revisions := retention.Task{
		Name: "page_revisions", Table: "page_revisions", TimeColumn: "create_time",
		Retain: pageRevisionRetainDays * 24 * time.Hour, BatchSize: pageRetentionBatch,
		Note: "每页保留最近若干版本；只有既超出条数、又早于保留期的才删（回退需要近期版本）",
		Sweep: func(ctx context.Context, cutoff time.Time, limit int) (int64, error) {

			projects, perr := s.fanoutProjectIDs(ctx)
			if perr != nil {
				return 0, perr
			}
			var total int64
			for _, pid := range projects {
				if ctx.Err() != nil {
					break
				}
				n, derr := s.model.DeleteStaleRevisions(ctx, pid, pageRevisionKeep, cutoff, limit)
				if derr != nil {
					return total, derr
				}
				total += n
			}
			return total, nil
		},
	}
	outcomes := retention.RunAll(ctx, []retention.Task{revisions}, now)
	total, failed := retention.Summary(outcomes)
	if len(failed) > 0 {
		logger.Scene("page").With("failed", failed).Warn("保留期任务部分失败")
	}
	if total > 0 {
		logger.Scene("page").With("deleted", total).Info("已清理超期页面历史快照")
	}

	notDryRun := false
	res, err := s.GarbageCollectArtifacts(ctx, &pagedto.GCArtifactsReq{
		RetentionDays: artifactRetentionDays, DryRun: &notDryRun,
	})
	if err != nil {
		logger.Scene("page").Error(err, "定时回收产物失败")

		return total, err
	}
	if res != nil && (res.Deleted > 0 || res.Failed > 0) {
		logger.Scene("page").
			With("scanned", res.Scanned).With("deleted", res.Deleted).With("failed", res.Failed).
			Info("已回收超期产物")
	}
	return total, nil
}

func StartPageRetentionScheduler(ctx context.Context, svc *Service) func() {
	if utils.IsTestProcess() || svc == nil {
		return func() {}
	}
	return lifecycle.PeriodicTask{
		Round: func(roundCtx context.Context) {
			_, _ = svc.PurgeRetention(roundCtx)
		},
		Interval: pageRetentionInterval,
		Timeout:  10 * time.Minute,
	}.Start(ctx)
}
