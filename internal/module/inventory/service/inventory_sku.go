package inventoryservice

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	inventorymodel "go_wp/internal/module/inventory/model"
)

// CreateSKU 建 SKU 主档（编码工程内唯一）。
func (s *Service) CreateSKU(ctx context.Context, req *inventorydto.CreateSKUReq) (*inventorydto.SKUResp, error) {
	if req == nil {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	code := strings.ToUpper(strings.TrimSpace(req.SKUCode))
	if code == "" {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	if req.AlertFixedThreshold < 0 || req.AlertLeadDays < 0 || req.AlertSafetyDays < 0 {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	now := time.Now().UTC()
	e := &inventorymodel.SKUEntity{
		ID: uuid.NewString(), ProjectID: projectID, SKUCode: code,
		Name: strings.TrimSpace(req.Name), ImageURL: strings.TrimSpace(req.ImageURL),
		Barcode: strings.TrimSpace(req.Barcode), SpecValue: strings.TrimSpace(req.SpecValue),
		Unit:                strings.TrimSpace(req.Unit),
		AlertFixedThreshold: req.AlertFixedThreshold, AlertLeadDays: req.AlertLeadDays,
		AlertSafetyDays: req.AlertSafetyDays, AlertDisabled: req.AlertDisabled,
		Status: statusOrDefault(req.Status), Remark: strings.TrimSpace(req.Remark),
		CreateTime: now, UpdateTime: now,
	}
	if uerr := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if _, gerr := s.m.GetSKUTx(ctx, tx, projectID, code); gerr == nil {
			return inventoryenums.Err(inventoryenums.ErrWarehouseSKUCodeTaken)
		} else if !errors.Is(gerr, gorm.ErrRecordNotFound) {
			return gerr
		}
		return s.m.CreateSKU(ctx, e)
	}); uerr != nil {
		return nil, uerr
	}
	return toSKUResp(e), nil
}

// UpdateSKU 改 SKU 主档；编码被引用后禁改（这里编码本身不在可改字段里）。
func (s *Service) UpdateSKU(ctx context.Context, req *inventorydto.UpdateSKUReq) (*inventorydto.SKUResp, error) {
	if req == nil {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	code := strings.ToUpper(strings.TrimSpace(req.SKUCode))
	if code == "" {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	if req.AlertFixedThreshold < 0 || req.AlertLeadDays < 0 || req.AlertSafetyDays < 0 {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	updates := map[string]any{
		"name":                  strings.TrimSpace(req.Name),
		"image_url":             strings.TrimSpace(req.ImageURL),
		"barcode":               strings.TrimSpace(req.Barcode),
		"spec_value":            strings.TrimSpace(req.SpecValue),
		"unit":                  strings.TrimSpace(req.Unit),
		"alert_fixed_threshold": req.AlertFixedThreshold,
		"alert_lead_days":       req.AlertLeadDays,
		"alert_safety_days":     req.AlertSafetyDays,
		"alert_disabled":        req.AlertDisabled,
		"remark":                strings.TrimSpace(req.Remark),
	}
	if st := strings.TrimSpace(req.Status); st != "" {
		updates["status"] = st
	}
	if uerr := s.m.UpdateSKU(ctx, projectID, code, updates); uerr != nil {
		return nil, uerr
	}
	got, gerr := s.m.GetSKU(ctx, projectID, code)
	if gerr != nil {
		return nil, gerr
	}
	return toSKUResp(got), nil
}

// ListSKUs 分页列出 SKU 主档。
func (s *Service) ListSKUs(ctx context.Context, req *inventorydto.ListSKUReq) (*inventorydto.SKUPageResp, error) {
	if req == nil {
		req = &inventorydto.ListSKUReq{}
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	page, size := 1, 50
	if req.Page > 0 {
		page = req.Page
	}
	if req.Size > 0 && req.Size <= 200 {
		size = req.Size
	}
	f := inventorymodel.SKUFilter{ProjectID: projectID, Keyword: req.Keyword, Status: req.Status}
	total, cerr := s.m.CountSKUs(ctx, f)
	if cerr != nil {
		return nil, cerr
	}
	list, lerr := s.m.ListSKUs(ctx, f, size, (page-1)*size)
	if lerr != nil {
		return nil, lerr
	}
	out := make([]*inventorydto.SKUResp, 0, len(list))
	for _, e := range list {
		out = append(out, toSKUResp(e))
	}
	return &inventorydto.SKUPageResp{List: out, Total: total, Page: page, Size: size}, nil
}

// DeleteSKU 只允许删从未产生库存行的 SKU；有历史只允许停用。
func (s *Service) DeleteSKU(ctx context.Context, projectID, skuCode string) error {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return err
	}
	code := strings.ToUpper(strings.TrimSpace(skuCode))
	n, cerr := s.m.StockRowsBySKU(ctx, pid, code)
	if cerr != nil {
		return cerr
	}
	if n > 0 {
		return inventoryenums.Err(inventoryenums.ErrSKUInUse)
	}
	return s.m.DeleteSKURow(ctx, pid, code)
}

func statusOrDefault(status string) string {
	st := strings.TrimSpace(status)
	if st == "" {
		return inventoryenums.StatusActive
	}
	return st
}

func toSKUResp(e *inventorymodel.SKUEntity) *inventorydto.SKUResp {
	if e == nil {
		return nil
	}
	return &inventorydto.SKUResp{
		SKUCode: e.SKUCode, Name: e.Name, ImageURL: e.ImageURL, Barcode: e.Barcode,
		SpecValue: e.SpecValue, Unit: e.Unit,
		AlertFixedThreshold: e.AlertFixedThreshold, AlertLeadDays: e.AlertLeadDays,
		AlertSafetyDays: e.AlertSafetyDays, AlertDisabled: e.AlertDisabled,
		Status: e.Status, Remark: e.Remark,
		CreateTime: e.CreateTime.Format(time.RFC3339), UpdateTime: e.UpdateTime.Format(time.RFC3339),
	}
}

// InventorySettings 是仓库设置的事实。
type InventorySettings struct {
	AlertEnabled           bool
	DefaultLeadDays        int
	DefaultSafetyDays      int
	ReplenishCycleDays     int
	OverstockDays          int
	RequireShipVoucher     bool
	RequireTransferVoucher bool
	RequireReturnVoucher   bool
	RequireRevalVoucher    bool
}

// GetInventorySettings 读仓库设置（无则返回默认值）。
func (s *Service) GetInventorySettings(ctx context.Context, projectID string) (*InventorySettings, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	row, gerr := s.m.GetInventorySettings(ctx, pid)
	if gerr != nil || row == nil {
		return &InventorySettings{
			AlertEnabled: true, DefaultLeadDays: 7, DefaultSafetyDays: 7,
			ReplenishCycleDays: 30, OverstockDays: 60,
			RequireShipVoucher: true, RequireTransferVoucher: true,
			RequireReturnVoucher: true, RequireRevalVoucher: true,
		}, nil
	}
	return &InventorySettings{
		AlertEnabled: row.AlertEnabled, DefaultLeadDays: row.DefaultLeadDays,
		DefaultSafetyDays: row.DefaultSafetyDays, ReplenishCycleDays: row.ReplenishCycleDays,
		OverstockDays: row.OverstockDays, RequireShipVoucher: row.RequireShipVoucher,
		RequireTransferVoucher: row.RequireTransferVoucher, RequireReturnVoucher: row.RequireReturnVoucher,
		RequireRevalVoucher: row.RequireRevalVoucher,
	}, nil
}

// SaveInventorySettings 保存仓库设置并写设置审计。
func (s *Service) SaveInventorySettings(ctx context.Context, projectID string, in *InventorySettings,
	operatorID, operatorName string) error {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return err
	}
	if in.DefaultLeadDays < 0 || in.DefaultSafetyDays < 0 || in.ReplenishCycleDays <= 0 || in.OverstockDays <= 0 {
		return inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	now := time.Now().UTC()
	row := &inventorymodel.InventorySettingsEntity{
		ID: uuid.NewString(), ProjectID: pid,
		AlertEnabled: in.AlertEnabled, DefaultLeadDays: in.DefaultLeadDays,
		DefaultSafetyDays: in.DefaultSafetyDays, ReplenishCycleDays: in.ReplenishCycleDays,
		OverstockDays: in.OverstockDays, RequireShipVoucher: in.RequireShipVoucher,
		RequireTransferVoucher: in.RequireTransferVoucher, RequireReturnVoucher: in.RequireReturnVoucher,
		RequireRevalVoucher: in.RequireRevalVoucher, CreateTime: now, UpdateTime: now,
	}
	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if uerr := s.m.UpsertInventorySettingsTx(ctx, tx, row); uerr != nil {
			return uerr
		}
		return s.m.InsertSettingAuditTx(ctx, tx, []*inventorymodel.SettingAuditEntity{{
			ID: uuid.NewString(), ProjectID: &pid, Module: "inventory", SettingKey: "warehouse",
			NewValue: "saved", OperatorID: operatorID, OperatorName: operatorName, CreateTime: now,
		}})
	})
}

// upsertSKUMasterTx 在建仓 SKU 时同步 SKU 主档：不存在则建，存在则只补空字段（不覆盖已有主档值）。
func (s *Service) upsertSKUMasterTx(ctx context.Context, tx *gorm.DB, projectID, skuCode,
	name, imageURL, barcode string) error {
	existing, err := s.m.GetSKUTx(ctx, tx, projectID, skuCode)
	if err == nil && existing != nil {
		updates := map[string]any{}
		if existing.Name == "" && name != "" {
			updates["name"] = name
		}
		if existing.ImageURL == "" && imageURL != "" {
			updates["image_url"] = imageURL
		}
		if existing.Barcode == "" && barcode != "" {
			updates["barcode"] = barcode
		}
		if len(updates) == 0 {
			return nil
		}
		updates["update_time"] = time.Now().UTC()
		return tx.WithContext(ctx).Model(&inventorymodel.SKUEntity{}).
			Where("project_id = ? AND sku_code = ?", projectID, skuCode).Updates(updates).Error
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	now := time.Now().UTC()
	return tx.WithContext(ctx).Create(&inventorymodel.SKUEntity{
		ID: uuid.NewString(), ProjectID: projectID, SKUCode: skuCode,
		Name: name, ImageURL: imageURL, Barcode: barcode,
		Status: inventoryenums.StatusActive, CreateTime: now, UpdateTime: now,
	}).Error
}
