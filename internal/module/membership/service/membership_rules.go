package membershipservice

import (
	"context"
	membershipcontract "go_wp/internal/module/membership/contract"
	membershipenums "go_wp/internal/module/membership/enums"
	membershipmodel "go_wp/internal/module/membership/model"
	"gorm.io/gorm"
	"sort"
	"time"
)

const maxRuleDays = 36500

func normalizeRules(t *membershipmodel.TierEntity) error {
	if t.RuleMode == "" {
		t.RuleMode = "all"
	}
	if t.DowngradePolicy == "" {
		t.DowngradePolicy = "immediate"
	}
	if t.ThresholdAmount < 0 || t.ThresholdOrders < 0 || t.WindowDays < 0 || t.WindowDays > maxRuleDays || t.ValidityDays < 0 || t.ValidityDays > maxRuleDays || (t.RuleMode != "all" && t.RuleMode != "any") || (t.DowngradePolicy != "immediate" && t.DowngradePolicy != "expiry") {
		return membershipenums.Err(membershipenums.ErrInvalidParam)
	}
	if t.IsDefault {
		t.ThresholdAmount = 0
		t.ThresholdOrders = 0
		t.WindowDays = 0
		t.AutoUpgrade = false
		t.ValidityDays = 0
		t.DowngradePolicy = "immediate"
		return nil
	}
	if t.AutoUpgrade && t.ThresholdAmount == 0 && t.ThresholdOrders == 0 {
		return membershipenums.Err(membershipenums.ErrInvalidParam)
	}
	if t.DowngradePolicy == "expiry" && t.ValidityDays == 0 {
		return membershipenums.Err(membershipenums.ErrInvalidParam)
	}
	return nil
}

func tierMatches(t *membershipmodel.TierEntity, stats membershipcontract.PurchaseStats) bool {
	if t == nil || t.IsDefault || !t.AutoUpgrade {
		return false
	}
	amountEnabled, ordersEnabled := t.ThresholdAmount > 0, t.ThresholdOrders > 0
	amountOK, ordersOK := amountEnabled && stats.Amount >= t.ThresholdAmount, ordersEnabled && stats.Orders >= t.ThresholdOrders
	if t.RuleMode == "any" {
		return amountOK || ordersOK
	}
	return (amountEnabled || ordersEnabled) && (!amountEnabled || amountOK) && (!ordersEnabled || ordersOK)
}

func tierByID(tiers []*membershipmodel.TierEntity, id int64) *membershipmodel.TierEntity {
	for _, t := range tiers {
		if t != nil && t.ID == id {
			return t
		}
	}
	return nil
}
func expired(at *time.Time, now time.Time) bool { return at != nil && !at.After(now) }
func expiryFor(t *membershipmodel.TierEntity, now time.Time) *time.Time {
	if t.IsDefault || t.ValidityDays == 0 {
		return nil
	}
	at := now.Add(time.Duration(t.ValidityDays) * 24 * time.Hour)
	return &at
}

// higherTier 按显式等级高低排序，同高低时较早创建的非默认等级优先。默认永远作为兜底。
func higherTier(a, b *membershipmodel.TierEntity) bool {
	if a.IsDefault {
		return false
	}
	if b.IsDefault {
		return true
	}
	if a.SortOrder != b.SortOrder {
		return a.SortOrder > b.SortOrder
	}
	return a.ID < b.ID
}
func selectRuleTier(tiers []*membershipmodel.TierEntity, def *membershipmodel.TierEntity, stats map[int]map[uint64]membershipcontract.PurchaseStats, userID uint64) *membershipmodel.TierEntity {
	best := def
	for _, t := range tiers {
		if tierMatches(t, stats[t.WindowDays][userID]) && higherTier(t, best) {
			best = t
		}
	}
	return best
}
func evaluateAssignment(projectID string, userID uint64, tiers []*membershipmodel.TierEntity, def *membershipmodel.TierEntity, stats map[int]map[uint64]membershipcontract.PurchaseStats, old *membershipmodel.AssignmentEntity, now time.Time) *membershipmodel.AssignmentEntity {
	if old != nil && old.Source == membershipmodel.SourceManual && !expired(old.ExpiresAt, now) {
		return old
	}
	candidate := selectRuleTier(tiers, def, stats, userID)
	if old != nil && old.Source == membershipmodel.SourceAuto {
		current := tierByID(tiers, old.TierID)
		if current != nil && !expired(old.ExpiresAt, now) {
			if current.ID == candidate.ID {
				if old.ExpiresAt == nil && current.ValidityDays > 0 {
					copy := *old
					copy.ExpiresAt = expiryFor(current, now)
					return &copy
				}
				return old
			}
			if higherTier(current, candidate) && current.DowngradePolicy == "expiry" && old.ExpiresAt != nil {
				return old
			}
		}
	}
	return &membershipmodel.AssignmentEntity{ProjectID: projectID, UserID: userID, TierID: candidate.ID, Source: membershipmodel.SourceAuto, AssignedAt: now, ExpiresAt: expiryFor(candidate, now), CreateTime: now, UpdateTime: now}
}
func assignmentChanged(old, row *membershipmodel.AssignmentEntity) bool {
	if old == nil {
		return true
	}
	if old.TierID != row.TierID || old.Source != row.Source || !old.AssignedAt.Equal(row.AssignedAt) {
		return true
	}
	if old.ExpiresAt == nil || row.ExpiresAt == nil {
		return old.ExpiresAt != row.ExpiresAt
	}
	return !old.ExpiresAt.Equal(*row.ExpiresAt)
}
func ruleWindows(tiers []*membershipmodel.TierEntity) []int {
	set := map[int]bool{}
	for _, t := range tiers {
		if !t.IsDefault && t.AutoUpgrade {
			set[t.WindowDays] = true
		}
	}
	windows := make([]int, 0, len(set))
	for n := range set {
		windows = append(windows, n)
	}
	sort.Ints(windows)
	return windows
}
func (s *Service) purchaseStats(ctx context.Context, tx *gorm.DB, projectID string, tiers []*membershipmodel.TierEntity, userIDs []uint64, now time.Time) (map[int]map[uint64]membershipcontract.PurchaseStats, error) {
	windows := ruleWindows(tiers)
	if len(windows) == 0 {
		return map[int]map[uint64]membershipcontract.PurchaseStats{}, nil
	}
	if s.purchases == nil {
		return nil, membershipenums.Err(membershipenums.ErrRecalcUnavailable)
	}
	stats, err := s.purchases.PurchaseStatsByUserTx(ctx, tx, projectID, membershipcontract.PurchaseStatsQuery{WindowDays: windows, AsOf: now, UserIDs: userIDs})
	if err != nil {
		return nil, err
	}
	for _, w := range windows {
		users, ok := stats[w]
		if !ok || users == nil {
			return nil, membershipenums.Err(membershipenums.ErrRecalcUnavailable)
		}
		for _, fact := range users {
			if fact.Amount < 0 || fact.Orders < 0 {
				return nil, membershipenums.Err(membershipenums.ErrRecalcUnavailable)
			}
		}
	}
	return stats, nil
}

// FilterUserIDs 以生效等级筛选客户：默认档包含没有归属记录的客户，采用排除集合避免枚举所有账号。
func (s *Service) FilterUserIDs(ctx context.Context, projectID string, tierIDs []int64) (membershipcontract.TierUserFilter, error) {
	result := membershipcontract.TierUserFilter{IncludeUserIDs: []int64{}}
	if err := requireProject(projectID); err != nil {
		return result, err
	}
	if _, err := s.recalcProject(ctx, projectID); err != nil {
		return result, err
	}
	err := s.model.TransactionScoped(ctx, projectID, func(tx *gorm.DB) error {
		tiers, err := s.model.ListTiersTx(ctx, tx, projectID)
		if err != nil {
			return err
		}
		def := pickDefaultTier(tiers)
		if def == nil {
			return membershipenums.Err(membershipenums.ErrDefaultTierMissing)
		}
		chosen := map[int64]bool{}
		for _, id := range tierIDs {
			if tierByID(tiers, id) == nil {
				return membershipenums.Err(membershipenums.ErrNotFound)
			}
			chosen[id] = true
		}
		rows, err := s.model.ListAssignmentsTx(ctx, tx, projectID, nil, "", 0, 0, 0)
		if err != nil {
			return err
		}
		if chosen[def.ID] {
			result.IncludeUserIDs = nil
			result.ExcludeUserIDs = []int64{}
		}
		for _, r := range rows {
			if chosen[def.ID] {
				if !chosen[r.TierID] {
					result.ExcludeUserIDs = append(result.ExcludeUserIDs, int64(r.UserID))
				}
			} else if chosen[r.TierID] {
				result.IncludeUserIDs = append(result.IncludeUserIDs, int64(r.UserID))
			}
		}
		return nil
	})
	return result, err
}
