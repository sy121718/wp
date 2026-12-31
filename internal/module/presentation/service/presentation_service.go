package presentationservice

import (
	"context"
	"errors"
	commerceport "go_wp/internal/builder/commerceport"
	publish "go_wp/pkg/publish"
	"hash/fnv"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"go_wp/internal/builder/publish"
	blockcontract "go_wp/internal/module/block/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	l10ncontract "go_wp/internal/module/l10n/contract"
	mediacontract "go_wp/internal/module/media/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationmodel "go_wp/internal/module/presentation/model"
	projectcontract "go_wp/internal/module/project/contract"
	pubcontract "go_wp/internal/module/publication/contract"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/builder/source"
	"go_wp/pkg/l10n"
	"go_wp/pkg/logger"
)

const systemCreator = "00000000-0000-0000-0000-000000000000"

const maxAutoRebuildInstances = 20

const instanceLockStripes = 64

type Service struct {
	artifactAudit           pipeline.ArtifactAudit
	actionTargetReferences  source.ActionTargetReferenceReader
	actionTargetInvalidator source.ActionTargetInvalidator
	m                       *presentationmodel.Model
	templates               contenttemplatecontract.ContentTemplateService
	siteTemplateBindings    contenttemplatecontract.SiteTemplateBindingReader
	registry                core.EntitySourceRegistry
	project                 projectcontract.ProjectReader
	sites                   projectcontract.SiteReader

	blocks blockcontract.BlockService

	collection core.CollectionResolver

	productDS commerceport.ProductDataSource

	checkoutCountries func(ctx context.Context, lang string) []commerceport.CheckoutCountry

	navigation  pipeline.NavigationTreeReader
	actionPages presentationcontract.PublishedFormPages
	targets     *PublishTargetService

	// translator 是构建期内容译文读口（sys_localization 已审译文），由组合根晚接。
	translator l10n.SourceTranslator

	mediaProbe      func(ctx context.Context, url string) []mediacontract.VariantRef
	mediaBatchProbe mediacontract.ImageBatchProbe

	store       *publish.LocalStore
	publication *publish.LocalPublicationStore

	routes pubcontract.PublicationService

	instanceLocks [instanceLockStripes]sync.Mutex

	buildQueue presentationcontract.BuildQueueEnqueuer

	convergeWake chan struct{}

	lastConvergeAt atomic.Int64

	converging atomic.Int32

	lastOldPathPending atomic.Int64

	convergeRequeueAt sync.Map

	pathLock publish.PublicationPathLocker

	// l10n 是构建期译文快照与冻结路由读口；装配期注入，只读 approved 值。
	l10n l10ncontract.SnapshotReader

	formNoticeSender presentationcontract.FormNoticeSender
}

func (s *Service) withPaths(paths []string, fn func() error) error {
	if fn == nil {
		return nil
	}
	locker := s.pathLock
	if locker == nil {

		return publish.ErrPathLockerUnavailable
	}
	return locker.WithPaths(paths, fn)
}

func (s *Service) withPath(path string, fn func() error) error {
	return s.withPaths([]string{path}, fn)
}

func (s *Service) withPathRead(path string, fn func() error) error {
	if fn == nil {
		return nil
	}
	locker := s.pathLock
	if locker == nil {
		return publish.ErrPathLockerUnavailable
	}
	return publish.WithPathReadLock(locker, []string{path}, fn)
}

func (s *Service) lockInstance(entityType, entityID string) *sync.Mutex {
	h := fnv.New32a()
	_, _ = h.Write([]byte(entityType + ":" + entityID))
	return &s.instanceLocks[h.Sum32()%instanceLockStripes]
}

type Option func(*Service)

// WithPerformanceAudit 注入成品检查器，发布服务仍核验每个语种的结果。
func WithPerformanceAudit(audit pipeline.ArtifactAudit) Option {
	return func(s *Service) { s.artifactAudit = audit }
}

// NewService 接数据库句柄与跨模块契约，Model 在构造函数内部组合。
func NewService(db *gorm.DB,
	templates contenttemplatecontract.ContentTemplateService,
	registry core.EntitySourceRegistry,
	project projectcontract.ProjectReader,
	blocks blockcontract.BlockService,
	routes pubcontract.PublicationService, opts ...Option) *Service {
	s := &Service{
		artifactAudit: pipeline.CheckArtifact,
		m:             presentationmodel.NewModel(db),
		templates:     templates,
		registry:      registry,
		project:       project,
		blocks:        blocks,
		store:         &publish.LocalStore{Root: publish.DefaultArtifactRoot()},
		publication:   &publish.LocalPublicationStore{ActiveRoot: publish.ActiveRoot()},
		routes:        routes,
		pathLock:      publish.DefaultPathLocker(),

		convergeWake: make(chan struct{}, 1),
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// publicationForSite 返回限定在不可变 SiteID 空间内的发布存储。
// 发布写入侧与访客 HostContextMiddleware 读取侧共享 publish.SpaceRoot 口径。
func (s *Service) publicationForSite(siteID string) (publish.PublicationStore, error) {
	return publish.PublicationStoreForSpace(publish.ActiveRoot(), siteID)
}

// PresentationLinkDeps 是 presentation 模块的晚接依赖。
type PresentationLinkDeps struct {
	Sites                projectcontract.SiteReader
	SiteTemplateBindings contenttemplatecontract.SiteTemplateBindingReader
	BuildQueue           presentationcontract.BuildQueueEnqueuer
	MediaProbe           func(ctx context.Context, url string) []mediacontract.VariantRef
	MediaBatchProbe      mediacontract.ImageBatchProbe
	Targets              *PublishTargetService
	Page                 presentationcontract.PublishedFormPages
	CheckoutCountries    func(ctx context.Context, lang string) []commerceport.CheckoutCountry
	Collections          core.CollectionResolver
	Products             commerceport.ProductDataSource
	Navigation           pipeline.NavigationTreeReader
	L10n                 l10ncontract.SnapshotReader

	// 以下端口由组合根在依赖就位后经同一个 Link 接入。
	SourceTranslator l10n.SourceTranslator
	PathLocker       publish.PublicationPathLocker
	// ClearPathLocker 显式清空路径锁（只给 fail-closed 用例）。
	ClearPathLocker   bool
	ActionReferences  source.ActionTargetReferenceReader
	ActionInvalidator source.ActionTargetInvalidator

	FormNoticeSender presentationcontract.FormNoticeSender
}

// Link 接齐 presentation 的晚接端口；nil 字段不会覆盖已接好的端口。
func (s *Service) Link(d PresentationLinkDeps) {
	if s == nil {
		return
	}
	if d.Sites != nil {
		s.sites = d.Sites
	}
	if d.SiteTemplateBindings != nil {
		s.siteTemplateBindings = d.SiteTemplateBindings
	}
	if d.BuildQueue != nil {
		s.buildQueue = d.BuildQueue
	}
	if d.MediaProbe != nil {
		s.mediaProbe = d.MediaProbe
	}
	if d.MediaBatchProbe != nil {
		s.mediaBatchProbe = d.MediaBatchProbe
	}
	if d.Page != nil {
		s.actionPages = d.Page
	}
	if d.Targets != nil {
		s.targets = d.Targets
	}
	if d.CheckoutCountries != nil {
		s.checkoutCountries = d.CheckoutCountries
	}
	if d.Collections != nil {
		s.collection = d.Collections
	}
	if d.Products != nil {
		s.productDS = d.Products
	}
	if d.Navigation != nil {
		s.navigation = d.Navigation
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
	if d.FormNoticeSender != nil {
		s.formNoticeSender = d.FormNoticeSender
	}
	if d.ActionInvalidator != nil {
		s.actionTargetInvalidator = d.ActionInvalidator
	}
	if d.L10n != nil {
		s.l10n = d.L10n
	}
}

var _ presentationcontract.PresentationService = (*Service)(nil)

// PageLinkPeer 是 page 模块回接时的最小视图；实现不完整时编译期就失败。
var _ presentationcontract.PageLinkPeer = (*Service)(nil)

var _ presentationcontract.DetailTemplateModePort = (*Service)(nil)

var _ presentationcontract.PublishRecordPort = (*Service)(nil)

var _ publish.DependencyTarget = (*Service)(nil)
var _ publish.StaleRebuilder = (*Service)(nil)

func (s *Service) SourceType() string { return publish.SourceTypePresentation }

func (s *Service) MarkStaleForI18n(ctx context.Context) (err error) {
	if s.project == nil {
		return nil
	}
	projects, err := s.project.List(ctx)
	if err != nil {
		return err
	}
	at := time.Now().UTC()
	for _, p := range projects {
		if ctx.Err() != nil {
			break
		}
		if _, merr := s.m.MarkStaleForI18n(ctx, p.ID, at); merr != nil {
			return merr
		}
	}
	return nil
}

// MarkStaleForI18nKeys 按真实命中的词条 key 精准失效实例。
//
// 与 page 侧同口径：逐 key 依赖（i18n:key:<key>）优先；仍带旧粗粒度 'i18n:site'
// 行的产物照旧整站失效，一次重建后自然转精准。
func (s *Service) MarkStaleForI18nKeys(ctx context.Context, keys []string) (err error) {
	if len(keys) == 0 || s.project == nil {
		return nil
	}
	projects, err := s.project.List(ctx)
	if err != nil {
		return err
	}
	at := time.Now().UTC()
	for _, p := range projects {
		if ctx.Err() != nil {
			break
		}
		if _, lerr := s.m.MarkStaleByDependency(ctx, p.ID, publish.DependencyKindI18N, publish.I18NDependencyKey, at); lerr != nil {
			return lerr
		}
		for _, key := range keys {
			if _, kerr := s.m.MarkStaleByDependency(ctx, p.ID, publish.DependencyKindI18N, publish.I18nKeyDependencyKey(key), at); kerr != nil {
				return kerr
			}
		}
	}
	return nil
}

// MarkStaleForI18nKeysTx 是 MarkStaleForI18nKeys 的事务内版本（page 侧批量失效时调用）。
func (s *Service) MarkStaleForI18nKeysTx(ctx context.Context, tx *gorm.DB, projectID string, keys []string) (err error) {
	if s == nil || s.m == nil {
		return errors.New("presentation: 实例仓储未装配，无法标记实例失效")
	}
	if len(keys) == 0 {
		return nil
	}
	at := time.Now().UTC()
	if _, lerr := s.m.MarkStaleByDependencyTx(ctx, tx, projectID, publish.DependencyKindI18N, publish.I18NDependencyKey, at); lerr != nil {
		return lerr
	}
	for _, key := range keys {
		if _, kerr := s.m.MarkStaleByDependencyTx(ctx, tx, projectID, publish.DependencyKindI18N, publish.I18nKeyDependencyKey(key), at); kerr != nil {
			return kerr
		}
	}
	return nil
}

func (s *Service) MarkStaleForI18nTx(ctx context.Context, tx *gorm.DB, projectID string) (err error) {
	if s == nil || s.m == nil {
		return errors.New("presentation: 实例仓储未装配，无法标记实例失效")
	}
	if _, merr := s.m.MarkStaleForI18nTx(ctx, tx, projectID, time.Now().UTC()); merr != nil {
		return merr
	}
	return nil
}

var _ presentationcontract.PublishedEntityLocator = (*Service)(nil)

func (s *Service) PublishedEntityPaths(ctx context.Context, projectID, entityType, lang string, entityIDs []string) (map[string]string, error) {
	ids := normalizeLocatorIDs(entityIDs)
	if len(ids) == 0 {
		return map[string]string{}, nil
	}
	if strings.TrimSpace(lang) == "" {
		lang = projectcontract.DefaultLocale(ctx, s.project, projectID)
	}
	return s.m.ListActiveURLPaths(ctx, projectID, entityType, lang, ids)
}

func normalizeLocatorIDs(ids []string) []string {
	out := make([]string, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		if _, err := uuid.Parse(id); err != nil {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

// PurgePresentationGarbage 清理超期未引用的实例产物与文档快照（由页面 GC 周期调用）。
func (s *Service) PurgePresentationGarbage(ctx context.Context, before time.Time, protectedHashes []string, dryRun bool) (deletedArtifacts, deletedSnapshots int, err error) {
	if s == nil || s.m == nil || s.project == nil {
		return 0, 0, nil
	}
	projects, err := s.project.List(ctx)
	if err != nil {
		return 0, 0, err
	}
	var delErrs []error
	for _, p := range projects {
		if ctx.Err() != nil {
			return deletedArtifacts, deletedSnapshots, errors.Join(append(delErrs, ctx.Err())...)
		}
		var rows []presentationmodel.OrphanPresentationArtifact
		var snaps int64
		terr := s.m.Transaction(ctx, func(tx *gorm.DB) error {
			var uerr error
			rows, snaps, uerr = s.m.PurgePresentationGarbageTx(ctx, tx, p.ID, before, protectedHashes, dryRun)
			return uerr
		})
		if terr != nil {
			return deletedArtifacts, deletedSnapshots, errors.Join(append(delErrs, terr)...)
		}
		deletedSnapshots += int(snaps)
		if dryRun {
			deletedArtifacts += len(rows)
			continue
		}
		for _, row := range rows {
			if row.ArtifactHash != "" && s.store != nil {
				if derr := s.store.DeleteArtifact(publish.ArtifactLocator(row.ArtifactHash), row.ArtifactHash); derr != nil && !errors.Is(derr, os.ErrNotExist) {
					logger.Scene("presentation").With("project", p.ID).With("hash", row.ArtifactHash).Error(derr, "删除废弃实例产物文件失败")
					delErrs = append(delErrs, derr)
					continue
				}
			}
			deletedArtifacts++
		}
	}
	return deletedArtifacts, deletedSnapshots, errors.Join(delErrs...)
}
