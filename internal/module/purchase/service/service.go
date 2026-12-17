package purchaseservice

import (
	"context"
	"net/http"
	"strings"

	"gorm.io/gorm"

	correctioncontract "go_wp/internal/module/correction/contract"
	fxcontract "go_wp/internal/module/fx/contract"
	inventorycontract "go_wp/internal/module/inventory/contract"
	masterdatacontract "go_wp/internal/module/masterdata/contract"
	masterdataenums "go_wp/internal/module/masterdata/enums"
	mediacontract "go_wp/internal/module/media/contract"
	projectcontract "go_wp/internal/module/project/contract"
	purchasecontract "go_wp/internal/module/purchase/contract"
	purchaseenums "go_wp/internal/module/purchase/enums"
	purchasemodel "go_wp/internal/module/purchase/model"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
)

type Service struct {
	m       *purchasemodel.Model
	project projectcontract.ProjectResolver

	inventory inventorycontract.InventoryService

	changes masterdatacontract.MasterDataService

	// media 校验收货凭证的存在性；由启动层注入（媒体库归属媒体模块）。
	media mediacontract.MediaService

	// fx 是汇率只读契约（基础层）：账单/付款冻结汇率时经它取价。
	fx fxcontract.Service

	// corrections 是更正框架契约：冻结单据的字段白名单与版本历史从这里读。
	corrections correctioncontract.Service
}

// PurchaseLinkDeps 是采购域的晚接依赖：汇率只读契约、更正框架与媒体库。
type PurchaseLinkDeps struct {
	FX          fxcontract.Service
	Corrections correctioncontract.Service
	Media       mediacontract.MediaService
}

// Link 接齐采购域的晚接端口；组合根一次传入，缺依赖时业务调用 fail-closed 报错。
func (s *Service) Link(d PurchaseLinkDeps) {
	if s == nil {
		return
	}
	if d.FX != nil {
		s.fx = d.FX
	}
	if d.Corrections != nil {
		s.corrections = d.Corrections
	}
	if d.Media != nil {
		s.media = d.Media
	}
}

// NewService 交出采购服务：库表、工程、库存服务、主数据变更都在这里给齐。
func NewService(db *gorm.DB, project projectcontract.ProjectResolver,
	inventory inventorycontract.InventoryService,
	changes masterdatacontract.MasterDataService) *Service {
	return &Service{
		m:         purchasemodel.NewModel(db),
		project:   project,
		inventory: inventory,
		changes:   changes,
	}
}

var _ purchasecontract.PurchaseService = (*Service)(nil)

// missingDependencyError 是装配缺陷的 fail-closed 错误：缺必需端口时不放行校验或汇率冻结。
func missingDependencyError() error {
	return facing.WithStatus(facing.New(enums.ErrSystemError), http.StatusInternalServerError)
}

func (s *Service) resolveProjectID(ctx context.Context, projectID string) (id string, err error) {
	missingErr := purchaseenums.Err(purchaseenums.ErrInvalidParam)
	if s == nil {
		return "", missingErr
	}
	return projectcontract.Resolve(ctx, s.project, projectID, missingErr)
}

func sourceChangeSnapshot(e *purchasemodel.SourceEntity) masterdatacontract.FieldSnapshot {
	if e == nil {
		return nil
	}
	return masterdatacontract.NewSnapshot(
		"code", e.Code,
		"name", e.Name,
		"type", e.Type,
		"related_party", masterdatacontract.FormatBool(e.RelatedParty),
		"settle_price", masterdatacontract.FormatPricePtr(e.SettlePrice),
		"status", e.Status,
		"config", masterdatacontract.FormatJSON(e.Config),
		"sort", masterdatacontract.FormatInt(e.Sort),
	)
}

func sourceChangeInput(e *purchasemodel.SourceEntity, action, operator string,
	before, after masterdatacontract.FieldSnapshot) *masterdatacontract.ChangeInput {
	if e == nil {
		return nil
	}
	return &masterdatacontract.ChangeInput{
		ProjectID: e.ProjectID, EntityType: masterdataenums.EntityInventorySource,
		EntityID: e.ID, EntityLabel: e.Name,
		Action: action, Origin: masterdataenums.OriginSource, OperatorID: operator,
		Before: before, After: after,
	}
}

func (s *Service) recordChangesTx(ctx context.Context, tx *gorm.DB, inputs ...*masterdatacontract.ChangeInput) (err error) {
	if s.changes == nil || len(inputs) == 0 {
		return nil
	}
	return s.changes.RecordChangesTx(ctx, tx, inputs)
}

const skuSeparator = "_"

func stripWarehousePrefix(code, warehouseCode string) string {
	trimmed := strings.TrimSpace(code)
	prefix := strings.ToUpper(strings.TrimSpace(warehouseCode))
	if prefix == "" {
		return trimmed
	}
	if strings.HasPrefix(strings.ToUpper(trimmed), prefix+skuSeparator) {
		return trimmed[len(prefix)+len(skuSeparator):]
	}
	return trimmed
}

func normalizeStockSKU(code, warehouseCode string) (bare string, err error) {
	bare = stripWarehousePrefix(code, warehouseCode)
	if bare == "" {
		return "", purchaseenums.Err(purchaseenums.ErrStockSKURequired)
	}
	return bare, nil
}
