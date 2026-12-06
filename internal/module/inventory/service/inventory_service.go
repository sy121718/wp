package inventoryservice

import (
	"context"

	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	inventorymodel "go_wp/internal/module/inventory/model"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/pagination"
)

const (
	defaultPageSize = 20
	maxPageSize     = 200

	maxWarehouseCodeLen = 8
)

type Service struct {
	m       *inventorymodel.Model
	project projectcontract.ProjectResolver

	cipherSecret string

	refs productcontract.VariantWarehouseStockPort

	attachments inventorycontract.AttachmentResolver

	// sheetReader 读取媒体库里已入库的表格附件（Excel 导入用）。
	sheetReader inventorycontract.SheetReader

	// inTransit 是采购在途只读端口（阶段 B 默认空；阶段 C 由组合根登记真实实现）。
	inTransit inventorycontract.InTransitReader

	// shippedListener 是订单域的发包回执端口（阶段 E 由组合根注入）；未注入时静默跳过。
	shippedListener inventorycontract.OutboundShippedListener
}

// NewService 交出库存服务：数据库与跨模块契约在构造时给齐，model 由本构造函数组合。
func NewService(db *gorm.DB, project projectcontract.ProjectResolver, cipherSecret string,
	attachments inventorycontract.AttachmentResolver) *Service {
	return &Service{
		m:            inventorymodel.NewModel(db),
		project:      project,
		cipherSecret: cipherSecret,
		attachments:  attachments,
		inTransit:    inventorycontract.NoopInTransit(),
	}
}

// InventoryLinkDeps 是库存模块的晚接依赖。
type InventoryLinkDeps struct {
	VariantWarehouseStocks productcontract.VariantWarehouseStockPort

	// SheetReader 读媒体库表格附件；缺省时 Excel 导入按「文件不可读」处理。
	SheetReader inventorycontract.SheetReader

	// InTransit 采购在途只读端口；ShippedListener 订单域发包回执端口。
	InTransit       inventorycontract.InTransitReader
	ShippedListener inventorycontract.OutboundShippedListener
}

// Link 接齐库存的晚接端口；由 inventory 模块入口在商品模块就位后调用。
func (s *Service) Link(d InventoryLinkDeps) {
	// nil 不覆盖：晚接是逐端口补齐，漏传某个端口不能把已接好的依赖清空。
	if d.VariantWarehouseStocks != nil {
		s.refs = d.VariantWarehouseStocks
	}
	if d.SheetReader != nil {
		s.sheetReader = d.SheetReader
	}
	if d.InTransit != nil {
		s.inTransit = d.InTransit
	}
	if d.ShippedListener != nil {
		s.shippedListener = d.ShippedListener
	}
}

var (
	_ inventorycontract.InventoryService = (*Service)(nil)

	_ productcontract.VariantAvailabilityPort = (*Service)(nil)

	// 商品的删除保护与库存事实直接取用本实例，不再另开一份 model 实例。
	_ inventorycontract.ProductStockReader = (*Service)(nil)
)

func (s *Service) resolveProjectID(ctx context.Context, projectID string) (id string, err error) {
	if s == nil || s.project == nil {
		return "", inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	return s.project.ResolveProjectID(ctx, projectID)
}

func pageArgs(req *inventorydto.ListStockReq) (page, size int) {
	inPage, inSize := 0, 0
	if req != nil {
		inPage, inSize = req.Page, req.Size
	}
	paging := pagination.NormalizePaging(inPage, inSize, defaultPageSize, maxPageSize)
	return paging.Page, paging.Size
}
