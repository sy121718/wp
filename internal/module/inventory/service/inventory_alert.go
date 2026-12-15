package inventoryservice

import (
	"context"
	"math"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventorymodel "go_wp/internal/module/inventory/model"
	projectcontract "go_wp/internal/module/project/contract"
)

// AlertLevel 是三级预警等级。
const (
	AlertOutOfStock = "out"
	AlertLowStock   = "low"
	AlertOverstock  = "over"
)

// alertWindowDays 是计算日均出库的回看窗口。
const alertWindowDays = 30

type alertSettings struct {
	LeadDays          int
	SafetyDays        int
	ReplenishDays     int
	OverstockDays     int
	StatWindowDays    int
	MinHistoryDays    int
	InTransitIncluded bool
	FallbackThreshold int
	Enabled           bool
}

func (s *Service) alertSettingsOf(ctx context.Context, projectID string) alertSettings {
	def := alertSettings{LeadDays: 7, SafetyDays: 7, ReplenishDays: 30, OverstockDays: 60,
		StatWindowDays: 30, MinHistoryDays: 7, InTransitIncluded: true, FallbackThreshold: 0, Enabled: true}
	row, err := s.m.GetInventorySettings(ctx, projectID)
	if err != nil || row == nil {
		return def
	}
	statWindow := row.StatWindowDays
	if statWindow <= 0 {
		statWindow = alertWindowDays
	}
	return alertSettings{
		LeadDays: row.DefaultLeadDays, SafetyDays: row.DefaultSafetyDays,
		ReplenishDays: row.ReplenishCycleDays, OverstockDays: row.OverstockDays,
		StatWindowDays: statWindow, MinHistoryDays: row.MinHistoryDays,
		InTransitIncluded: row.InTransitIncluded, FallbackThreshold: row.FallbackThreshold,
		Enabled: row.AlertEnabled,
	}
}

// StockAlerts 实时计算三级库存预警。
func (s *Service) StockAlerts(ctx context.Context, projectID string) ([]*inventorydto.StockAlertRow, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	settings := s.alertSettingsOf(ctx, pid)
	if !settings.Enabled {
		return []*inventorydto.StockAlertRow{}, nil
	}
	skus, err := s.m.ListSKUSimple(ctx, pid)
	if err != nil {
		return nil, err
	}
	sums, err := s.m.SKUStockSums(ctx, pid)
	if err != nil {
		return nil, err
	}
	window := settings.StatWindowDays
	if window <= 0 {
		window = alertWindowDays
	}
	avgOut, firstOut, lastOut, err := s.m.SKUAvgDailyOut(ctx, pid, time.Now().UTC().AddDate(0, 0, -window), window)
	if err != nil {
		return nil, err
	}
	codes := make([]string, 0, len(skus))
	for _, k := range skus {
		codes = append(codes, k.SKUCode)
	}
	inTransit := s.inTransitBySKU(ctx, pid, codes)
	out := make([]*inventorydto.StockAlertRow, 0, len(skus))
	for _, k := range skus {
		if k.AlertDisabled {
			continue
		}
		daily := avgOut[k.SKUCode]
		if settings.MinHistoryDays > 0 && !firstOut[k.SKUCode].IsZero() &&
			time.Since(firstOut[k.SKUCode]) < time.Duration(settings.MinHistoryDays)*24*time.Hour {
			daily = 0
		}
		row, ok := s.evaluateAlert(k, sums[strings.ToUpper(k.SKUCode)], daily,
			lastOut[k.SKUCode], inTransit[strings.ToUpper(k.SKUCode)], settings)
		if ok {
			out = append(out, row)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Level != out[j].Level {
			return alertRank(out[i].Level) < alertRank(out[j].Level)
		}
		return out[i].Available < out[j].Available
	})
	return out, nil
}

func alertRank(level string) int {
	switch level {
	case AlertOutOfStock:
		return 0
	case AlertLowStock:
		return 1
	default:
		return 2
	}
}

// evaluateAlert 按「SKU 固定阈值 > 动态补货点 > 无历史兜底阈值」判定等级。
func (s *Service) evaluateAlert(k *inventorymodel.SKUSimpleRow, sum inventorymodel.SKUStockSum,
	daily float64, lastOut time.Time, inTransit int, settings alertSettings) (*inventorydto.StockAlertRow, bool) {
	lead, safety := settings.LeadDays, settings.SafetyDays
	if k.AlertLeadDays > 0 {
		lead = k.AlertLeadDays
	}
	if k.AlertSafetyDays > 0 {
		safety = k.AlertSafetyDays
	}
	available := sum.Available
	availableWithTransit := available
	if settings.InTransitIncluded {
		availableWithTransit += inTransit
	}
	dos := 0.0
	if daily > 0 {
		dos = float64(available) / daily
	}
	var level, basis string
	switch {
	case available <= 0:
		level = AlertOutOfStock
		basis = "out"
	case k.AlertFixedThreshold > 0 && available <= k.AlertFixedThreshold:
		level = AlertLowStock
		basis = "fixed"
	case daily > 0 && float64(available) <= daily*float64(lead+safety):
		level = AlertLowStock
		basis = "dynamic"
	case daily == 0 && settings.FallbackThreshold > 0 && available <= settings.FallbackThreshold:
		// 历史不足（无日均出库）时走兜底阈值：避免新 SKU 永久不预警。
		level = AlertLowStock
		basis = "fixed"
	case sum.OnHand > 0 && daily == 0 && !lastOut.IsZero() &&
		lastOut.Before(time.Now().UTC().AddDate(0, 0, -settings.OverstockDays)):
		level = AlertOverstock
	}
	if level == "" {
		return nil, false
	}
	reorderPoint := math.Ceil(daily * float64(lead+safety))
	suggest := 0.0
	if daily > 0 && level != AlertOverstock {
		suggest = math.Max(0, math.Ceil(daily*float64(lead+safety+settings.ReplenishDays)-float64(availableWithTransit)))
	}
	return &inventorydto.StockAlertRow{
		SKUCode: k.SKUCode, Name: k.Name, Level: level,
		Available: available, OnHand: sum.OnHand, Reserved: sum.Reserved,
		InTransit: inTransit, DailyAvg: daily, DOS: dos,
		ReorderPoint: reorderPoint, SuggestQty: suggest, TriggerBasis: basis,
	}, true
}

func (s *Service) inTransitBySKU(ctx context.Context, projectID string, codes []string) map[string]int {
	out := map[string]int{}
	if s.inTransit == nil || len(codes) == 0 {
		return out
	}
	lines, err := s.inTransit.InTransitBySKU(ctx, projectID, codes)
	if err != nil {
		return out
	}
	for _, l := range lines {
		out[strings.ToUpper(l.SKUCode)] += l.Quantity
	}
	return out
}

// RebuildDailyOut 重建某工程某日的 SKU 出库汇总（幂等：先删当日再按流水重算）。
func (s *Service) RebuildDailyOut(ctx context.Context, projectID string, day time.Time) error {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return err
	}
	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		return s.m.RebuildDailyOutTx(ctx, tx, pid, day)
	})
}

// RebuildAllDailyOut 对所有工程重建某日汇总（夜间任务入口）。
// inventory_stocks 开启了 RLS，优先从 project 模块枚举工程再切域；若注入桩未实现 ProjectIDs 再回退。
func (s *Service) RebuildAllDailyOut(ctx context.Context, day time.Time) error {
	var projects []string
	if lister, ok := s.project.(projectcontract.ProjectIDs); ok {
		pids, err := lister.ListProjectIDs(ctx)
		if err != nil {
			return err
		}
		projects = pids
	} else {
		pids, err := s.m.ListDistinctProjectIDs(ctx)
		if err != nil {
			return err
		}
		projects = pids
	}
	var first error
	for _, pid := range projects {
		if rerr := s.RebuildDailyOut(ctx, pid, day); rerr != nil && first == nil {
			first = rerr
		}
	}
	return first
}

// AlertsByLevel 按等级分组返回预警（供页面直接渲染，控制器不聚合）。
func (s *Service) AlertsByLevel(ctx context.Context, projectID string) (
	out, low, over []*inventorydto.StockAlertRow, err error) {
	alerts, aerr := s.StockAlerts(ctx, projectID)
	if aerr != nil {
		return nil, nil, nil, aerr
	}
	out = make([]*inventorydto.StockAlertRow, 0)
	low = make([]*inventorydto.StockAlertRow, 0)
	over = make([]*inventorydto.StockAlertRow, 0)
	for _, a := range alerts {
		switch a.Level {
		case AlertOutOfStock:
			out = append(out, a)
		case AlertLowStock:
			low = append(low, a)
		case AlertOverstock:
			over = append(over, a)
		}
	}
	return out, low, over, nil
}
