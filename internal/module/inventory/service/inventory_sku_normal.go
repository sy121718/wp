package inventoryservice

import (
	"context"
	"strings"

	inventorycontract "go_wp/internal/module/inventory/contract"
	inventoryenums "go_wp/internal/module/inventory/enums"
	inventorymodel "go_wp/internal/module/inventory/model"
)

var _ inventorycontract.WarehouseSKUNormalChecker = (*Service)(nil)

type skuNormalLoader func(ctx context.Context, projectID string, codes []string) (
	[]*inventorymodel.StockCandidatesRow, map[string]*inventorymodel.SKUEntity, error)

// AllSKUsNormal 核验给定 SKU 编码集合在当前工程下是否全部状态正常：
// 每个 SKU 均至少存在一条启用中（status='active'）的仓库 SKU，其所属仓库启用（status='active'）、可售且未删除，
// 且若存在对应 SKU 主档，其主档状态也为启用。
func (s *Service) AllSKUsNormal(ctx context.Context, projectID string, skuCodes []string) (bool, error) {
	if s == nil {
		return false, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return false, err
	}
	if s.m == nil {
		return false, nil
	}
	return s.allSKUsNormalWithLoader(ctx, pid, skuCodes, func(ctx context.Context, pid string, codes []string) (
		[]*inventorymodel.StockCandidatesRow, map[string]*inventorymodel.SKUEntity, error) {
		rows, rerr := s.m.ListDeductCandidates(ctx, pid, nil, codes)
		if rerr != nil {
			return nil, nil, rerr
		}
		masters, merr := s.m.ListSKUsByCodes(ctx, pid, codes)
		if merr != nil {
			return nil, nil, merr
		}
		return rows, masters, nil
	})
}

func (s *Service) allSKUsNormalWithLoader(ctx context.Context, projectID string, skuCodes []string, load skuNormalLoader) (bool, error) {
	clean, ok := normalizeNormalCheckSKUs(skuCodes)
	if !ok {
		return false, nil
	}
	rows, masters, err := load(ctx, projectID, clean)
	if err != nil {
		return false, err
	}
	return evaluateSKUsNormal(clean, rows, masters), nil
}

// normalizeNormalCheckSKUs 校验并去重待检查 SKU；空列表或任一项空白直接判异常（false）。
func normalizeNormalCheckSKUs(skuCodes []string) ([]string, bool) {
	if len(skuCodes) == 0 {
		return nil, false
	}
	seen := make(map[string]struct{}, len(skuCodes))
	clean := make([]string, 0, len(skuCodes))
	for _, raw := range skuCodes {
		code := strings.ToUpper(strings.TrimSpace(raw))
		if code == "" {
			return nil, false
		}
		if _, dup := seen[code]; dup {
			continue
		}
		seen[code] = struct{}{}
		clean = append(clean, code)
	}
	return clean, len(clean) > 0
}

// evaluateSKUsNormal 根据启用可售仓的启用库存行与 SKU 主档判断全部 SKU 是否正常。
func evaluateSKUsNormal(cleanCodes []string, activeRows []*inventorymodel.StockCandidatesRow, masters map[string]*inventorymodel.SKUEntity) bool {
	if len(cleanCodes) == 0 {
		return false
	}
	// 主档存在且已停用则视为异常（不区分大小写对齐）。
	disabledMaster := make(map[string]bool, len(masters))
	for code, entity := range masters {
		if entity == nil {
			continue
		}
		key := strings.ToUpper(strings.TrimSpace(code))
		if key == "" {
			key = strings.ToUpper(strings.TrimSpace(entity.SKUCode))
		}
		if key != "" && entity.Status != "" && entity.Status != inventoryenums.StatusActive {
			disabledMaster[key] = true
		}
	}

	hasActiveStock := make(map[string]bool, len(activeRows))
	for _, row := range activeRows {
		if row == nil {
			continue
		}
		code := strings.ToUpper(strings.TrimSpace(row.SKUCode))
		if code != "" && strings.TrimSpace(row.WarehouseID) != "" {
			hasActiveStock[code] = true
		}
	}

	for _, code := range cleanCodes {
		if disabledMaster[code] || !hasActiveStock[code] {
			return false
		}
	}
	return true
}
