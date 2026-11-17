package productservice

import (
	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	masterdatacontract "go_wp/internal/module/masterdata/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	productcontract "go_wp/internal/module/product/contract"
	productmodel "go_wp/internal/module/product/model"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/i18n"
)

type Service struct {
	m       *productmodel.Model
	project projectcontract.ProjectService

	inv inventorycontract.ProductStockReader

	translationStore ProductTranslationStorePort

	translationInstances ProductTranslationInstancePort

	i18nStaleMarker I18nStaleMarker

	contentStore i18n.ContentStore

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
}

func (s *Service) SetDetailTemplatePort(port productcontract.DetailTemplatePort) {
	s.pageDetailTemplates = port
}

func (s *Service) SetPublishAttemptPort(port productcontract.PublishAttemptReader) {
	s.pagePublishAttempts = port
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
	TranslationStore       ProductTranslationStorePort
	TranslationInstances   ProductTranslationInstancePort
	I18nStaleMarker        I18nStaleMarker
	ArchiveInstanceEnsurer presentationcontract.ArchiveInstanceEnsurer
	PublishedEntityLocator presentationcontract.PublishedEntityLocator
}

// Link 接齐商品的晚接端口；组合根可以分批调用，nil 字段不会覆盖已接好的端口。
func (s *Service) Link(d ProductLinkDeps) {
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
	if d.TranslationStore != nil {
		s.translationStore = d.TranslationStore
	}
	if d.TranslationInstances != nil {
		s.translationInstances = d.TranslationInstances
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
}

func (s *Service) SetInventory(reader inventorycontract.ProductStockReader) { s.inv = reader }

// NewService 交出商品服务：m、project 与审计变更记录三件必需依赖都在这里给齐。
//
// changes 是必需依赖而不是可晚接的 setter：商品的每次写都要在同一个事务里记审计变更，
// 缺它只能在运行到写路径时才炸，那是装配错误被发现得最晚的一种。nil 直接 panic，
// 让装配期就报出「没接 masterdata」。
// contentStore 是集合翻译的取词存储：nil 表示用库内实现，测试可传入计数实现观测查询次数。
func NewService(db *gorm.DB, project projectcontract.ProjectService,
	changes masterdatacontract.MasterDataService, contentStore i18n.ContentStore) *Service {
	if changes == nil {
		panic("productservice.NewService：缺少 masterdata 审计变更依赖")
	}
	if contentStore == nil {
		contentStore = i18n.NewDBContentStore(db)
	}
	return &Service{
		m:            productmodel.NewModel(db),
		project:      project,
		changes:      changes,
		contentStore: contentStore,
	}
}

func (s *Service) SetInventoryService(port inventorycontract.ProductStockPort) {
	s.invSvc = port
}

func (s *Service) SetAvailabilityPort(port productcontract.VariantAvailabilityPort) {
	s.availability = port
}

func (s *Service) SetArchiveInstanceEnsurer(port presentationcontract.ArchiveInstanceEnsurer) {
	s.archiveEnsurer = port
}

func (s *Service) SetPublishedEntityLocator(port presentationcontract.PublishedEntityLocator) {
	s.publishedLocator = port
}

var (
	_ productcontract.ProductService = (*Service)(nil)

	_ productcontract.ProductDataSource = (*Service)(nil)

	_ productcontract.VariantCostPort = (*Service)(nil)
)

func (s *Service) SetDependencyInvalidator(inv productcontract.DependencyInvalidator) {
	if s == nil {
		return
	}
	s.invalidator = inv
}
