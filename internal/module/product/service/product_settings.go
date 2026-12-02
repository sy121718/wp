package productservice

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productmodel "go_wp/internal/module/product/model"
)

// GetProductSettings 读商品设置；无行时给默认值。
func (s *Service) GetProductSettings(ctx context.Context, projectID string) (*productdto.ProductSettingsResp, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	row, gerr := s.m.GetProductSettings(ctx, pid)
	if gerr != nil {
		if errors.Is(gerr, gorm.ErrRecordNotFound) {
			return &productdto.ProductSettingsResp{WarnBelowCost: true, DefaultBundleLayout: "list"}, nil
		}
		return nil, gerr
	}
	return &productdto.ProductSettingsResp{WarnBelowCost: row.WarnBelowCost, DefaultBundleLayout: row.DefaultBundleLayout}, nil
}

// SaveProductSettings 保存商品设置并写设置审计。
func (s *Service) SaveProductSettings(ctx context.Context, projectID string, in *productdto.ProductSettingsResp,
	operatorID, operatorName string) error {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return err
	}
	if in == nil {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	layout := strings.TrimSpace(in.DefaultBundleLayout)
	switch layout {
	case "list", "table", "grid":
	default:
		layout = "list"
	}
	now := time.Now().UTC()
	row := &productmodel.SettingsEntity{
		ID: uuid.NewString(), ProjectID: pid,
		WarnBelowCost: in.WarnBelowCost, DefaultBundleLayout: layout,
		CreatedAt: now, UpdatedAt: now,
	}
	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if uerr := s.m.UpsertProductSettingsTx(ctx, tx, row); uerr != nil {
			return uerr
		}
		pidCopy := pid
		return s.m.InsertProductSettingAuditTx(ctx, tx, &productmodel.SettingAuditEntity{
			ID: uuid.NewString(), ProjectID: &pidCopy, Module: "product", SettingKey: "product",
			NewValue: "saved", OperatorID: operatorID, OperatorName: operatorName, CreateTime: now,
		})
	})
}

// BelowCostWarning 在开启提醒时，返回售价低于其 SKU 构成当前成本合计的变体 SKU 列表（仅提示不拦截）。
func (s *Service) BelowCostWarning(ctx context.Context, projectID string, variants []*productdto.VariantResp) []string {
	settings, err := s.GetProductSettings(ctx, projectID)
	if err != nil || settings == nil || !settings.WarnBelowCost || s.invSvc == nil {
		return nil
	}
	codes := make([]string, 0)
	for _, v := range variants {
		if v == nil || !v.Enabled {
			continue
		}
		for _, l := range v.SKULines {
			codes = append(codes, l.SKUCode)
		}
	}
	if len(codes) == 0 {
		return nil
	}
	costs, cerr := s.invSvc.CostBySKU(ctx, projectID, codes)
	if cerr != nil {
		return nil
	}
	out := make([]string, 0)
	for _, v := range variants {
		if v == nil || !v.Enabled {
			continue
		}
		var sumCost float64
		var sumQty int
		for _, l := range v.SKULines {
			if c, ok := costs[strings.ToUpper(l.SKUCode)]; ok {
				sumCost += c * float64(l.Qty)
				sumQty += l.Qty
			}
		}
		if sumQty == 0 {
			continue
		}
		if v.Price < sumCost/float64(sumQty) {
			out = append(out, v.SKUCode)
		}
	}
	return out
}

// RecordSettingAudit 写一条商品设置变更审计（供前端模板绑定等设置动作复用）。
func (s *Service) RecordSettingAudit(ctx context.Context, projectID, settingKey, operatorID, operatorName string) error {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	pidCopy := pid
	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		return s.m.InsertProductSettingAuditTx(ctx, tx, &productmodel.SettingAuditEntity{
			ID: uuid.NewString(), ProjectID: &pidCopy, Module: "product", SettingKey: settingKey,
			NewValue: "saved", OperatorID: operatorID, OperatorName: operatorName, CreateTime: now,
		})
	})
}
