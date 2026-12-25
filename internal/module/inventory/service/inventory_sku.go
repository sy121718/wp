package inventoryservice

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	inventorymodel "go_wp/internal/module/inventory/model"
	"go_wp/pkg/facing"
	"go_wp/pkg/rls"
	"go_wp/pkg/web/bulkids"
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
		if serr := rls.ScopeTx(tx, projectID); serr != nil {
			return serr
		}
		if _, gerr := s.m.GetSKUTx(ctx, tx, projectID, code); gerr == nil {
			return inventoryenums.Err(inventoryenums.ErrWarehouseSKUCodeTaken)
		} else if !errors.Is(gerr, gorm.ErrRecordNotFound) {
			return gerr
		}
		return s.m.CreateSKUTx(ctx, tx, e)
	}); uerr != nil {
		return nil, uerr
	}
	return toSKUResp(e), nil
}

// UpdateSKU 改 SKU 主档；编码被引用后禁改（这里编码本身不在可改字段里）。
// skuPatchOf 把 SKU 主档更新入参收成语义化补丁（列名只出现在 model）。
func skuPatchOf(req *inventorydto.UpdateSKUReq) inventorymodel.SKUPatch {
	name := strings.TrimSpace(req.Name)
	imageURL := strings.TrimSpace(req.ImageURL)
	barcode := strings.TrimSpace(req.Barcode)
	specValue := strings.TrimSpace(req.SpecValue)
	unit := strings.TrimSpace(req.Unit)
	remark := strings.TrimSpace(req.Remark)
	patch := inventorymodel.SKUPatch{
		Name: &name, ImageURL: &imageURL, Barcode: &barcode,
		SpecValue: &specValue, Unit: &unit, Remark: &remark,
		AlertFixedThreshold: &req.AlertFixedThreshold,
		AlertLeadDays:       &req.AlertLeadDays,
		AlertSafetyDays:     &req.AlertSafetyDays,
		AlertDisabled:       &req.AlertDisabled,
	}
	if st := strings.TrimSpace(req.Status); st != "" {
		patch.Status = &st
	}
	return patch
}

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
	patch := skuPatchOf(req)
	if uerr := s.m.UpdateSKU(ctx, projectID, code, patch); uerr != nil {
		return nil, uerr
	}
	got, gerr := s.m.GetSKU(ctx, projectID, code)
	if gerr != nil {
		return nil, gerr
	}
	return toSKUResp(got), nil
}

// GetSKU 按编码读 SKU 主档（含合计库存）。
func (s *Service) GetSKU(ctx context.Context, projectID, skuCode string) (*inventorydto.SKUResp, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	code := strings.ToUpper(strings.TrimSpace(skuCode))
	if code == "" {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	e, gerr := s.m.GetSKU(ctx, pid, code)
	if gerr != nil {
		return nil, gerr
	}
	r := toSKUResp(e)
	agg, aerr := s.aggregateSKUStock(ctx, pid, []string{code})
	if aerr != nil {
		return nil, aerr
	}
	if a := agg[code]; a != nil {
		r.OnHand, r.Available, r.Reserved = a.OnHand, a.Available, a.Reserved
	}
	return r, nil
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
	codes := make([]string, 0, len(list))
	for _, e := range list {
		codes = append(codes, e.SKUCode)
	}
	agg, aerr := s.aggregateSKUStock(ctx, projectID, codes)
	if aerr != nil {
		return nil, aerr
	}
	out := make([]*inventorydto.SKUResp, 0, len(list))
	for _, e := range list {
		r := toSKUResp(e)
		if a := agg[strings.ToUpper(e.SKUCode)]; a != nil {
			r.OnHand, r.Available, r.Reserved = a.OnHand, a.Available, a.Reserved
		}
		out = append(out, r)
	}
	return &inventorydto.SKUPageResp{List: out, Total: total, Page: page, Size: size}, nil
}

// aggregateSKUStock 按 SKU 聚合可售/预占/在库合计（仅计启用且参与销售的仓）。
func (s *Service) aggregateSKUStock(ctx context.Context, projectID string, codes []string) (
	map[string]*inventorycontract.SKUAvailability, error) {
	list, err := s.AvailableBySKU(ctx, projectID, codes)
	if err != nil {
		return nil, err
	}
	out := make(map[string]*inventorycontract.SKUAvailability, len(list))
	for _, a := range list {
		out[strings.ToUpper(a.SKUCode)] = a
	}
	return out, nil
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

// BulkDeleteSKUs 批量删除未被引用的 SKU 主档，存在缺失或引用时整批拒绝。
func (s *Service) BulkDeleteSKUs(ctx context.Context, req *inventorydto.BulkDeleteSKUReq) error {
	if req == nil {
		return inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	rawCodes, nerr := bulkids.Normalize(req.IDs)
	if nerr != nil {
		return nerr
	}
	if len(rawCodes) == 0 {
		return inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	pid, perr := s.resolveProjectID(ctx, req.ProjectID)
	if perr != nil {
		return perr
	}
	seen := make(map[string]bool, len(rawCodes))
	codes := make([]string, 0, len(rawCodes))
	for _, raw := range rawCodes {
		c := strings.ToUpper(strings.TrimSpace(raw))
		if c != "" && !seen[c] {
			seen[c] = true
			codes = append(codes, c)
		}
	}
	if len(codes) == 0 {
		return inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, pid); err != nil {
			return err
		}
		existing, lerr := s.m.ListSKUsByCodesTx(ctx, tx, pid, codes)
		if lerr != nil {
			return lerr
		}

		used, rerr := s.m.ReferencedSKUCodesTx(ctx, tx, pid, codes)
		if rerr != nil {
			return rerr
		}
		present := make(map[string]*inventorymodel.SKUEntity, len(existing))
		for _, item := range existing {
			present[strings.ToUpper(item.SKUCode)] = item
		}
		var blocked []facing.BlockedItem
		var reject error
		for _, code := range codes {
			item := present[code]
			if item == nil {
				key := inventoryenums.ErrInvalidParam
				if reject == nil {
					reject = inventoryenums.Err(key)
				}
				blocked = append(blocked, facing.BlockedItem{ID: code, ReasonKey: key})
			} else if used[code] {
				key := inventoryenums.ErrSKUInUse
				reject = inventoryenums.Err(key)
				blocked = append(blocked, facing.BlockedItem{ID: code, Name: item.Name, ReasonKey: key})
			}
		}
		if reject != nil {
			return facing.WithBlockedItems(reject, blocked)
		}
		affected, err := s.m.DeleteSKUsByCodesTx(ctx, tx, pid, codes)
		if err != nil {
			return err
		}
		if affected != int64(len(codes)) {
			return fmt.Errorf("SKU 批量删除行数异常：预期 %d，实际 %d", len(codes), affected)
		}
		return nil
	})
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

// GetInventorySettings 读仓库设置（无则返回默认值）。
func (s *Service) GetInventorySettings(ctx context.Context, projectID string) (*inventorycontract.InventorySettings, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	row, gerr := s.m.GetInventorySettings(ctx, pid)
	if gerr != nil && !errors.Is(gerr, gorm.ErrRecordNotFound) {
		return nil, gerr
	}
	if gerr != nil || row == nil {
		return &inventorycontract.InventorySettings{
			AlertEnabled: true, DefaultLeadDays: 7, DefaultSafetyDays: 7,
			ReplenishCycleDays: 30, OverstockDays: 60,
			StatWindowDays: 30, MinHistoryDays: 7, InTransitIncluded: true, FallbackThreshold: 0,
			RequireShipVoucher: true, RequireTransferVoucher: true,
			RequireReturnVoucher: true, RequireRevalVoucher: true,
		}, nil
	}
	return &inventorycontract.InventorySettings{
		AlertEnabled: row.AlertEnabled, DefaultLeadDays: row.DefaultLeadDays,
		DefaultSafetyDays: row.DefaultSafetyDays, ReplenishCycleDays: row.ReplenishCycleDays,
		OverstockDays:  row.OverstockDays,
		StatWindowDays: row.StatWindowDays, MinHistoryDays: row.MinHistoryDays,
		InTransitIncluded: row.InTransitIncluded, FallbackThreshold: row.FallbackThreshold,
		RequireShipVoucher:     row.RequireShipVoucher,
		RequireTransferVoucher: row.RequireTransferVoucher, RequireReturnVoucher: row.RequireReturnVoucher,
		RequireRevalVoucher: row.RequireRevalVoucher,
	}, nil
}

// SaveInventorySettings 保存仓库设置并写设置审计。
func (s *Service) SaveInventorySettings(ctx context.Context, projectID string, in *inventorycontract.InventorySettings,
	operatorID, operatorName string) error {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return err
	}
	// 统计窗口未给（0）视为按默认 30 天；负数与其余非法值仍拒绝。
	if in.StatWindowDays <= 0 {
		in.StatWindowDays = alertWindowDays
	}
	if in.DefaultLeadDays < 0 || in.DefaultSafetyDays < 0 || in.ReplenishCycleDays <= 0 ||
		in.OverstockDays <= 0 || in.MinHistoryDays < 0 || in.FallbackThreshold < 0 {
		return inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	now := time.Now().UTC()
	row := &inventorymodel.InventorySettingsEntity{
		ID: uuid.NewString(), ProjectID: pid,
		AlertEnabled: in.AlertEnabled, DefaultLeadDays: in.DefaultLeadDays,
		DefaultSafetyDays: in.DefaultSafetyDays, ReplenishCycleDays: in.ReplenishCycleDays,
		OverstockDays:  in.OverstockDays,
		StatWindowDays: in.StatWindowDays, MinHistoryDays: in.MinHistoryDays,
		InTransitIncluded: in.InTransitIncluded, FallbackThreshold: in.FallbackThreshold,
		RequireShipVoucher:     in.RequireShipVoucher,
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

// upsertSKUMasterTx 同步 SKU 主档：不存在则建；存在时 overwrite=true 覆盖非空提交值，
// overwrite=false 仅补空字段（不覆盖已有主档值）。
// skuMasterWrite 是「库存行带出 SKU 主档」的一组字段：展示字段 + 低库存预警阈值。
type skuMasterWrite struct {
	Name     string
	ImageURL string
	Barcode  string
	// AlertThreshold 为 nil 表示本次不提交阈值；非 nil 时落 alert_fixed_threshold。
	AlertThreshold *int
}

func (s *Service) upsertSKUMasterTx(ctx context.Context, tx *gorm.DB, projectID, skuCode string,
	w skuMasterWrite, overwrite bool) error {
	existing, err := s.m.GetSKUTx(ctx, tx, projectID, skuCode)
	if err == nil && existing != nil {
		var patch inventorymodel.SKUPatch
		if w.Name != "" && ((overwrite && w.Name != existing.Name) || (!overwrite && existing.Name == "")) {
			patch.Name = &w.Name
		}
		if w.ImageURL != "" && ((overwrite && w.ImageURL != existing.ImageURL) || (!overwrite && existing.ImageURL == "")) {
			patch.ImageURL = &w.ImageURL
		}
		if w.Barcode != "" && ((overwrite && w.Barcode != existing.Barcode) || (!overwrite && existing.Barcode == "")) {
			patch.Barcode = &w.Barcode
		}
		if w.AlertThreshold != nil && *w.AlertThreshold != existing.AlertFixedThreshold {
			patch.AlertFixedThreshold = w.AlertThreshold
		}
		return s.m.UpdateSKUPatchTx(ctx, tx, projectID, skuCode, patch)
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	threshold := 0
	if w.AlertThreshold != nil {
		threshold = *w.AlertThreshold
	}
	now := time.Now().UTC()
	return s.m.CreateSKUTx(ctx, tx, &inventorymodel.SKUEntity{
		ID: uuid.NewString(), ProjectID: projectID, SKUCode: skuCode,
		Name: w.Name, ImageURL: w.ImageURL, Barcode: w.Barcode,
		AlertFixedThreshold: threshold,
		Status:              inventoryenums.StatusActive, CreateTime: now, UpdateTime: now,
	})
}

// ActiveSKUCodes 返回给定 SKU 编码中存在于主档且为启用的那些，供商品上架校验。
func (s *Service) ActiveSKUCodes(ctx context.Context, projectID string, skuCodes []string) (map[string]bool, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	// 主档按大写编码入库，商品构成允许保留原始大小写。
	codes := make([]string, len(skuCodes))
	for i, code := range skuCodes {
		codes[i] = strings.ToUpper(strings.TrimSpace(code))
	}
	rows, err := s.m.ListSKUsByCodes(ctx, pid, codes)
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(rows))
	for code, row := range rows {
		if row.Status == "active" {
			out[code] = true
		}
	}
	return out, nil
}

// SKUCatalogEntries 取 SKU 主档目录项（编码/名称/规格值/合计可售），供商品合成变量选择。
func (s *Service) SKUCatalogEntries(ctx context.Context, projectID string) ([]*inventorycontract.SKUCatalogEntry, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	rows, lerr := s.m.ListSKUs(ctx, inventorymodel.SKUFilter{ProjectID: pid, Status: "active"}, 500, 0)
	if lerr != nil {
		return nil, lerr
	}
	codes := make([]string, 0, len(rows))
	for _, r := range rows {
		codes = append(codes, r.SKUCode)
	}
	avail := map[string]int{}
	if facts, aerr := s.AvailableBySKU(ctx, pid, codes); aerr == nil {
		for _, f := range facts {
			if f != nil {
				avail[strings.ToUpper(f.SKUCode)] = f.Available
			}
		}
	}
	out := make([]*inventorycontract.SKUCatalogEntry, 0, len(rows))
	for _, r := range rows {
		out = append(out, &inventorycontract.SKUCatalogEntry{
			SKUCode: r.SKUCode, Name: r.Name, SpecValue: r.SpecValue, Available: avail[strings.ToUpper(r.SKUCode)],
		})
	}
	return out, nil
}
