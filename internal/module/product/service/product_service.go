package productservice

import (
	"context"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
	"gorm.io/gorm"

	analyticscontract "go_wp/internal/module/analytics/contract"
	blockcontract "go_wp/internal/module/block/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	fxcontract "go_wp/internal/module/fx/contract"
	inventorycontract "go_wp/internal/module/inventory/contract"
	l10ncontract "go_wp/internal/module/l10n/contract"
	masterdatacontract "go_wp/internal/module/masterdata/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productmodel "go_wp/internal/module/product/model"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/cache"
	"go_wp/pkg/l10n"
)

const productSettingsCacheTTL = 15 * time.Second

// productRuntimeCache 持有商品服务的并发原语与短 TTL 缓存；
// 以指针挂在 Service 上，避免事务内 `scoped := *s` 值拷贝触发锁拷贝。
type productRuntimeCache struct {
	settingsOnce  sync.Once
	settingsCache *cache.LocalCache[string, productdto.ProductSettingsResp]
	catalogSF     singleflight.Group
}

func (r *productRuntimeCache) settings() *cache.LocalCache[string, productdto.ProductSettingsResp] {
	r.settingsOnce.Do(func() {
		if r.settingsCache == nil {
			r.settingsCache = cache.NewLocalCache(cache.LocalOptions[string, productdto.ProductSettingsResp]{
				Capacity: 256,
				TTL:      productSettingsCacheTTL,
			})
		}
	})
	return r.settingsCache
}

// I18nStaleMarker 标记本模块的发布产物受词条变更影响（页面端口实现）。
type I18nStaleMarker interface {
	MarkStaleForI18n(ctx context.Context) error
}

type Service struct {
	features projectcontract.FeatureReader
	m        *productmodel.Model
	project  projectcontract.ProjectReader
	blocks   blockcontract.BlockService

	i18nStaleMarker I18nStaleMarker

	translator l10n.SourceTranslator

	enqueuer l10ncontract.PreTranslateEnqueuer

	invSvc inventorycontract.ProductStockPort

	availability productcontract.VariantAvailabilityPort

	changes masterdatacontract.MasterDataService

	invalidator productcontract.DependencyInvalidator

	purchases productcontract.PurchaseChecker

	presentations presentationcontract.PresentationService
	targets       presentationcontract.PublishTargetWriter
	fx            fxcontract.Service

	// settingsTemplates 是设置页「前端模板绑定」读写的模板服务端口（晚接）。
	settingsTemplates contenttemplatecontract.ContentTemplateService

	// pathViews 是按访问路径查 PV/UV 的分析读口（晚接）；未接线时列表浏览量保持 0。
	pathViews analyticscontract.PathViewReader

	runtime *productRuntimeCache
}

// ProductLinkDeps 汇集商品模块晚接的描述区块、库存、订单、模板、实例与翻译端口。
type ProductLinkDeps struct {
	Features projectcontract.FeatureReader
	Blocks   blockcontract.BlockService

	Inventory             inventorycontract.ProductStockPort
	Availability          productcontract.VariantAvailabilityPort
	PurchaseChecker       productcontract.PurchaseChecker
	DependencyInvalidator productcontract.DependencyInvalidator
	I18nStaleMarker       I18nStaleMarker
	Presentations         presentationcontract.PresentationService
	Targets               presentationcontract.PublishTargetWriter
	Templates             contenttemplatecontract.ContentTemplateService
	FX                    fxcontract.Service
	Translator            l10n.SourceTranslator
	Enqueuer              l10ncontract.PreTranslateEnqueuer
	PathViews             analyticscontract.PathViewReader
}

// Link 接齐商品的晚接端口；组合根可以分批调用，nil 字段不会覆盖已接好的端口。
func (s *Service) Link(d ProductLinkDeps) {
	if s == nil {
		return
	}
	if d.Features != nil {
		s.features = d.Features
	}
	if d.Blocks != nil {
		s.blocks = d.Blocks
	}
	if d.Inventory != nil {
		s.invSvc = d.Inventory
	}
	if d.Availability != nil {
		s.availability = d.Availability
	}
	if d.PurchaseChecker != nil {
		s.purchases = d.PurchaseChecker
	}
	if d.DependencyInvalidator != nil {
		s.invalidator = d.DependencyInvalidator
	}
	if d.I18nStaleMarker != nil {
		s.i18nStaleMarker = d.I18nStaleMarker
	}
	if d.Presentations != nil {
		s.presentations = d.Presentations
	}
	if d.Targets != nil {
		s.targets = d.Targets
	}
	if d.FX != nil {
		s.fx = d.FX
	}
	if d.Templates != nil {
		s.settingsTemplates = d.Templates
	}
	if d.Translator != nil {
		s.translator = d.Translator
	}
	if d.Enqueuer != nil {
		s.enqueuer = d.Enqueuer
	}
	if d.PathViews != nil {
		s.pathViews = d.PathViews
	}
}

// NewService 交出商品服务：m、project 与审计变更记录三件必需依赖都在这里给齐。
//
// changes 是必需依赖而不是可晚接的 setter：商品的每次写都要在同一个事务里记审计变更，
// 缺它只能在运行到写路径时才炸，那是装配错误被发现得最晚的一种。nil 直接 panic，
// 让装配期就报出「没接 masterdata」。
// translator 是集合/详情构建期的内容译文读口（sys_localization 已审译文）。
// nil 表示本实例不做内容翻译（测试可直接传 nil）。
func NewService(db *gorm.DB, project projectcontract.ProjectReader,
	changes masterdatacontract.MasterDataService, translator l10n.SourceTranslator) *Service {
	if changes == nil {
		panic("productservice.NewService：缺少 masterdata 审计变更依赖")
	}
	return &Service{
		m:          productmodel.NewModel(db),
		project:    project,
		changes:    changes,
		translator: translator,
		runtime:    &productRuntimeCache{},
	}
}

// enqueueAutoL10n 交异步预译派发，工程开关与限额在 l10n 服务内判定。
func (s *Service) enqueueAutoL10n(ctx context.Context, projectID, entityID string) {
	if s == nil || s.enqueuer == nil || projectID == "" || entityID == "" {
		return
	}
	s.enqueuer.EnqueueAuto(ctx, projectID, l10n.EntityProduct, entityID)
}

// enqueueAutoCategory 商品分类的主语言变更同样进异步预译。
func (s *Service) enqueueAutoCategory(ctx context.Context, projectID, entityID string) {
	if s == nil || s.enqueuer == nil || projectID == "" || entityID == "" {
		return
	}
	s.enqueuer.EnqueueAuto(ctx, projectID, l10n.EntityCategory, entityID)
}

var (
	_ productcontract.ProductService = (*Service)(nil)

	_ productcontract.ProductDataSource = (*Service)(nil)
)
