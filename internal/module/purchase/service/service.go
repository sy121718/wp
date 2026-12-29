package purchaseservice

import (
	"context"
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

// ServiceDeps 在采购服务构造时一次提供业务依赖。
type ServiceDeps struct {
	DB          *gorm.DB
	Projects    projectcontract.ProjectResolver
	Inventory   inventorycontract.InventoryService
	MasterData  masterdatacontract.MasterDataService
	Media       mediacontract.MediaService
	FX          fxcontract.Service
	Corrections correctioncontract.Service
}

func NewService(d ServiceDeps) *Service {
	return &Service{
		m:       purchasemodel.NewModel(d.DB),
		project: d.Projects, inventory: d.Inventory, changes: d.MasterData,
		media: d.Media, fx: d.FX, corrections: d.Corrections,
	}
}

var _ purchasecontract.PurchaseService = (*Service)(nil)

// missingDependencyError 是装配缺陷的 fail-closed 错误：缺必需端口时不放行校验或汇率冻结。
func missingDependencyError() error {
	return enums.Err(enums.ErrSystemError)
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
