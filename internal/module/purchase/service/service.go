package purchaseservice

import (
	"context"
	"strings"

	"gorm.io/gorm"

	correctioncontract "go_wp/internal/module/correction/contract"
	fxcontract "go_wp/internal/module/fx/contract"
	masterdatacontract "go_wp/internal/module/masterdata/contract"
	masterdataenums "go_wp/internal/module/masterdata/enums"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	purchasecontract "go_wp/internal/module/purchase/contract"
	purchaseenums "go_wp/internal/module/purchase/enums"
	purchasemodel "go_wp/internal/module/purchase/model"
)

type Service struct {
	m       *purchasemodel.Model
	project projectcontract.ProjectResolver

	stock purchasecontract.StockPort

	variantCost productcontract.VariantCostPort

	changes masterdatacontract.MasterDataService

	// attachments 校验收货凭证的存在性；由启动层注入（媒体库归属媒体模块）。
	attachments purchasecontract.AttachmentResolver

	// fx 是汇率只读契约（基础层）：账单/付款冻结汇率时经它取价。
	fx fxcontract.Service

	// corrections 是更正框架契约：冻结单据的字段白名单与版本历史从这里读。
	corrections correctioncontract.Service
}

// SetCorrections 注入更正框架（组合根在更正模块构造后调用）。
func (s *Service) SetCorrections(c correctioncontract.Service) { s.corrections = c }

// NewService 交出采购服务：库表、工程、库存批次端口、成本价写回与主数据变更
// 四类依赖都在这里给齐，模块内不再有运行期 setter。
func NewService(db *gorm.DB, project projectcontract.ProjectResolver,
	stock purchasecontract.StockPort, variantCost productcontract.VariantCostPort,
	changes masterdatacontract.MasterDataService) *Service {
	return &Service{
		m:           purchasemodel.NewModel(db),
		project:     project,
		stock:       stock,
		variantCost: variantCost,
		changes:     changes,
	}
}

var _ purchasecontract.PurchaseService = (*Service)(nil)

// SetFX 接上汇率只读契约（阶段 C 起账单/付款需要冻结汇率）。
func (s *Service) SetFX(f fxcontract.Service) {
	if s != nil {
		s.fx = f
	}
}

// SetAttachmentResolver 接上媒体库凭证解析端口；缺省时收货按「凭证未校验」处理。
func (s *Service) SetAttachmentResolver(r purchasecontract.AttachmentResolver) {
	if s != nil {
		s.attachments = r
	}
}

func (s *Service) resolveProjectID(ctx context.Context, projectID string) (id string, err error) {
	if s == nil || s.project == nil {
		return "", purchaseenums.Err(purchaseenums.ErrInvalidParam)
	}
	return s.project.ResolveProjectID(ctx, projectID)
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
