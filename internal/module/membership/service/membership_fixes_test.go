package membershipservice_test

import (
	"context"
	"sync"
	"testing"

	"github.com/google/uuid"

	membershipdto "go_wp/internal/module/membership/dto"
	membershipenums "go_wp/internal/module/membership/enums"
	membershipservice "go_wp/internal/module/membership/service"
)

func TestListTiersDefaultIsFallbackOnEqualPriority(t *testing.T) {
	svc, projectID := newTierTestService(t)
	ctx := context.Background()

	// 默认等级先创建（id 较小，sort_order=0, threshold=0）。
	def, err := svc.CreateTier(ctx, &membershipdto.CreateTierReq{
		ProjectID: projectID, Name: "普通", SortOrder: 0, ThresholdAmount: 0, AutoUpgrade: false, IsDefault: true,
	})
	if err != nil {
		t.Fatalf("建默认等级失败: %v", err)
	}
	// 白银等级后创建（id 较大，同 sort_order=0, threshold=10000）。
	silver, err := svc.CreateTier(ctx, &membershipdto.CreateTierReq{
		ProjectID: projectID, Name: "白银", SortOrder: 0, ThresholdAmount: 10000, AutoUpgrade: true,
	})
	if err != nil {
		t.Fatalf("建白银等级失败: %v", err)
	}
	tiers, err := svc.ListTiers(ctx, &membershipdto.ListTiersReq{ProjectID: projectID})
	if err != nil {
		t.Fatalf("ListTiers 失败: %v", err)
	}
	if len(tiers) != 2 || tiers[0].ID != silver.ID || tiers[1].ID != def.ID {
		t.Fatalf("同 sort_order 时非默认等级必须排在默认等级之前，实际: %+v", tiers)
	}
}

func TestSwitchDefaultTierPreservesInvariantAndDemotesOldDefaultToManual(t *testing.T) {
	svc, projectID := newTierTestService(t)
	ctx := context.Background()

	oldDef, err := svc.CreateTier(ctx, &membershipdto.CreateTierReq{
		ProjectID: projectID, Name: "默认A", ThresholdAmount: 5000, AutoUpgrade: true, IsDefault: true,
	})
	if err != nil {
		t.Fatalf("建默认等级失败: %v", err)
	}
	if oldDef.ThresholdAmount != 0 {
		t.Fatalf("默认等级门槛必须恒为 0，实际 %d", oldDef.ThresholdAmount)
	}
	// 仅手工等级允许没有自动门槛，不应阻止默认档切换。
	if _, err := svc.CreateTier(ctx, &membershipdto.CreateTierReq{
		ProjectID: projectID, Name: "体验C", SortOrder: 1, ThresholdAmount: 0, AutoUpgrade: false,
	}); err != nil {
		t.Fatalf("建等级C失败: %v", err)
	}
	silver, err := svc.CreateTier(ctx, &membershipdto.CreateTierReq{
		ProjectID: projectID, Name: "白银B", SortOrder: 2, ThresholdAmount: 10000, AutoUpgrade: true,
	})
	if err != nil {
		t.Fatalf("建等级B失败: %v", err)
	}

	// 将 B 设为默认等级：B 门槛归零，旧默认档保留权益并转为仅手工。
	isDef := true
	updated, err := svc.UpdateTier(ctx, &membershipdto.UpdateTierReq{
		ProjectID: projectID, TierID: silver.ID, IsDefault: &isDef,
	})
	if err != nil {
		t.Fatalf("切换默认等级失败: %v", err)
	}
	if !updated.IsDefault || updated.ThresholdAmount != 0 {
		t.Fatalf("新默认等级必须 is_default=true 且 threshold=0，实际 %+v", updated)
	}
	afterOld, err := svc.GetTier(ctx, &membershipdto.GetTierReq{ProjectID: projectID, TierID: oldDef.ID})
	if err != nil {
		t.Fatalf("读回原默认等级失败: %v", err)
	}
	if afterOld.IsDefault || afterOld.AutoUpgrade || afterOld.ThresholdAmount != 0 {
		t.Fatalf("原默认等级应转为仅手工，保留原门槛0，实际 %+v", afterOld)
	}
}

func TestUpdateTierEntitlementsOnlySucceeds(t *testing.T) {
	svc, projectID := newTierTestService(t)
	ctx := context.Background()

	tier, err := svc.CreateTier(ctx, &membershipdto.CreateTierReq{
		ProjectID: projectID, Name: "黄金", ThresholdAmount: 20000, AutoUpgrade: true,
	})
	if err != nil {
		t.Fatalf("建等级失败: %v", err)
	}
	// 仅传入 Entitlements（基本字段全部 nil），不得误报 404。
	updated, err := svc.UpdateTier(ctx, &membershipdto.UpdateTierReq{
		ProjectID: projectID,
		TierID:    tier.ID,
		Entitlements: []membershipdto.EntitlementReq{
			{Kind: membershipenums.KindFreeShipping, ValueInt: 1},
		},
	})
	if err != nil {
		t.Fatalf("仅更新权益不应报错: %v", err)
	}
	if v, ok := entitlementOf(updated, membershipenums.KindFreeShipping); !ok || v != 1 {
		t.Fatalf("权益未落库: %+v", updated.Entitlements)
	}
}

func TestSaveEntitlementsConcurrentNoConflict(t *testing.T) {
	svc, projectID := newTierTestService(t)
	ctx := context.Background()

	tier, err := svc.CreateTier(ctx, &membershipdto.CreateTierReq{
		ProjectID: projectID, Name: "铂金", ThresholdAmount: 50000, AutoUpgrade: true,
	})
	if err != nil {
		t.Fatalf("建等级失败: %v", err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 6)
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func(pct int64) {
			defer wg.Done()
			_, err := svc.SaveEntitlements(ctx, &membershipdto.SaveEntitlementsReq{
				ProjectID: projectID, TierID: tier.ID,
				Items: []membershipdto.EntitlementReq{
					{Kind: membershipenums.KindFreeShipping, ValueInt: pct % 2},
					{Kind: membershipenums.KindDiscount, ValueInt: pct},
				},
			})
			if err != nil {
				errs <- err
			}
		}(int64(5 + i))
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("并发保存权益失败: %v", err)
	}
	updated, err := svc.GetTier(ctx, &membershipdto.GetTierReq{ProjectID: projectID, TierID: tier.ID})
	if err != nil {
		t.Fatal(err)
	}
	shipping, ok := entitlementOf(updated, membershipenums.KindFreeShipping)
	if !ok || updated.DiscountPercent < 5 || updated.DiscountPercent > 10 || shipping != updated.DiscountPercent%2 {
		t.Fatalf("并发写入后的两项权益必须来自同一次保存 %+v", updated.Entitlements)
	}
}

func TestRequireProjectAndSortOrderBounds(t *testing.T) {
	svc := &membershipservice.Service{}
	ctx := context.Background()

	if _, err := svc.ListTiers(ctx, &membershipdto.ListTiersReq{ProjectID: "not-a-uuid"}); err == nil || err.Error() != membershipenums.ErrInvalidParam {
		t.Fatalf("非 UUID projectId 应返回 ErrInvalidParam，实际 %v", err)
	}
	if _, err := svc.CreateTier(ctx, &membershipdto.CreateTierReq{
		ProjectID: uuid.NewString(), Name: "越界", SortOrder: 2147483648,
	}); err == nil || err.Error() != membershipenums.ErrInvalidParam {
		t.Fatalf("超 int32 范围的 sortOrder 应返回 ErrInvalidParam，实际 %v", err)
	}
}
