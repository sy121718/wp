package productservice

import (
	"context"
	"gorm.io/gorm"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	inventorycontract "go_wp/internal/module/inventory/contract"
	l10ncontract "go_wp/internal/module/l10n/contract"
	masterdatacontract "go_wp/internal/module/masterdata/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	productcontract "go_wp/internal/module/product/contract"
	productmodel "go_wp/internal/module/product/model"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/l10n"
)

// I18nStaleMarker 标记本模块的发布产物受词条变更影响（页面端口实现）。
type I18nStaleMarker interface {
	MarkStaleForI18n(ctx context.Context) error
}

type Service struct {
	m       *productmodel.Model
	project projectcontract.ProjectReader

	inv inventorycontract.ProductStockReader

	i18nStaleMarker I18nStaleMarker

	translator l10n.SourceTranslator

	enqueuer l10ncontract.PreTranslateEnqueuer

	invSvc inventorycontract.ProductStockPort

	availability productcontract.VariantAvailabilityPort

	changes masterdatacontract.MasterDataService

	publishedLocator presentationcontract.PublishedEntityLocator

	archiveEnsurer presentationcontract.ArchiveInstanceEnsurer

	invalidator productcontract.DependencyInvalidator

	purchases productcontract.PurchaseChecker

	pageWarehouses productcontract.WarehouseOptionsPort
	pageTemplates  productcontract.EntityTemplatePort

	pageDetailTemplates productcontract.DetailTemplatePort

	pagePublishAttempts productcontract.PublishAttemptReader

	// settingsTemplates 是设置页「前端模板绑定」读写的模板服务端口（晚接）。
	settingsTemplates contenttemplatecontract.ContentTemplateService
}

// ProductLinkDeps 是商品模块的晚接依赖：库存、订单、模板、实例与翻译端口。
type ProductLinkDeps struct {
	Inventory              inventorycontract.ProductStockReader
	InventoryService       inventorycontract.ProductStockPort
	Availability           productcontract.VariantAvailabilityPort
	PurchaseChecker        productcontract.PurchaseChecker
	DependencyInvalidator  productcontract.DependencyInvalidator
	WarehouseOptions       productcontract.WarehouseOptionsPort
	EntityTemplate         productcontract.EntityTemplatePort
	DetailTemplate         productcontract.DetailTemplatePort
	PublishAttempt         productcontract.PublishAttemptReader
	I18nStaleMarker        I18nStaleMarker
	ArchiveInstanceEnsurer presentationcontract.ArchiveInstanceEnsurer
	PublishedEntityLocator presentationcontract.PublishedEntityLocator
	Templates              contenttemplatecontract.ContentTemplateService
}

// Link 接齐商品的晚接端口；组合根可以分批调用，nil 字段不会覆盖已接好的端口。
func (s *Service) Link(d ProductLinkDeps) {
	if s == nil {
		return
	}
	if d.Inventory != nil {
		s.inv = d.Inventory
	}
	if d.InventoryService != nil {
		s.invSvc = d.InventoryService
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
	if d.WarehouseOptions != nil {
		s.pageWarehouses = d.WarehouseOptions
	}
	if d.EntityTemplate != nil {
		s.pageTemplates = d.EntityTemplate
	}
	if d.DetailTemplate != nil {
		s.pageDetailTemplates = d.DetailTemplate
	}
	if d.PublishAttempt != nil {
		s.pagePublishAttempts = d.PublishAttempt
	}
	if d.I18nStaleMarker != nil {
		s.i18nStaleMarker = d.I18nStaleMarker
	}
	if d.ArchiveInstanceEnsurer != nil {
		s.archiveEnsurer = d.ArchiveInstanceEnsurer
	}
	if d.PublishedEntityLocator != nil {
		s.publishedLocator = d.PublishedEntityLocator
	}
	if d.Templates != nil {
		s.settingsTemplates = d.Templates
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
	}
}

// SetSourceTranslator 晚接构建期内容译文读口：模块先构造，本地化服务就绪后由组合根注入。
// SetL10nEnqueuer 接主语言内容变更的异步预译端口。
func (s *Service) SetL10nEnqueuer(e l10ncontract.PreTranslateEnqueuer) {
	if s == nil {
		return
	}
	s.enqueuer = e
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

func (s *Service) SetSourceTranslator(t l10n.SourceTranslator) {
	if s == nil {
		return
	}
	s.translator = t
}

// SetInventoryService 仅测试使用：允许显式清空库存端口；生产走 Link。
func (s *Service) SetInventoryService(port inventorycontract.ProductStockPort) {
	s.invSvc = port
}

var (
	_ productcontract.ProductService = (*Service)(nil)

	_ productcontract.ProductDataSource = (*Service)(nil)
)
