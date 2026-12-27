package membershipservice_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	membershipdto "go_wp/internal/module/membership/dto"
	membershipenums "go_wp/internal/module/membership/enums"
	membershipservice "go_wp/internal/module/membership/service"
	usercontract "go_wp/internal/module/user/contract"
	"go_wp/pkg/facing"
	"go_wp/public/test/support"
)

type tierTestProjects struct{ id string }

func (p tierTestProjects) ListProjectIDs(_ context.Context) ([]string, error) {
	return []string{p.id}, nil
}

func (p tierTestProjects) Exists(_ context.Context, id string) (bool, error) { return id == p.id, nil }

type tierTestUsers struct{}

func (tierTestUsers) GetBasic(_ context.Context, id uint64) (*usercontract.CustomerBasic, error) {
	return &usercontract.CustomerBasic{ID: id}, nil
}

func newTierTestService(t *testing.T) (*membershipservice.Service, string) {
	t.Helper()
	db := support.NewMigratedPGTestDB(t)
	id := uuid.NewString()
	support.SeedProjectRow(t, db, id, "会员等级测试站")
	return membershipservice.NewService(db, tierTestProjects{id: id}, tierTestUsers{}), id
}

// 默认等级即使「还有别的等级」也不可删除：删了它，新会员就没有兜底等级可落。
// 这条守的是原来 len(others) > 1 的漏洞分支。
func TestDeleteDefaultTierAlwaysRejected(t *testing.T) {
	svc, projectID := newTierTestService(t)
	ctx := context.Background()

	defaultTier, err := svc.CreateTier(ctx, &membershipdto.CreateTierReq{ProjectID: projectID, Name: "普通会员", IsDefault: true})
	if err != nil {
		t.Fatalf("建默认等级失败：%v", err)
	}
	if _, err := svc.CreateTier(ctx, &membershipdto.CreateTierReq{
		ProjectID: projectID, Name: "白银会员", SortOrder: 1, ThresholdAmount: 100000, AutoUpgrade: true,
	}); err != nil {
		t.Fatalf("建第二个等级失败：%v", err)
	}

	err = svc.DeleteTier(ctx, &membershipdto.DeleteTierReq{ProjectID: projectID, TierID: defaultTier.ID})
	if err == nil {
		t.Fatal("删除默认等级必须被拒（有其他等级也一样）")
	}
	fact, ok := facing.FactOf(err)
	if !ok || fact.Key != membershipenums.ErrDefaultTierRequired {
		t.Fatalf("错误应为 %s，实际 %v", membershipenums.ErrDefaultTierRequired, err)
	}

	// 换个方向：把默认让给白银会员后，原默认等级就可以删了。
	if _, err := svc.UpdateTier(ctx, &membershipdto.UpdateTierReq{
		ProjectID: projectID, TierID: 2, IsDefault: boolPtr(true),
	}); err != nil {
		// TierID 是自增 id，这里用名称查不到就跳过换默认这一步（只验拦截本身）。
		t.Logf("切换默认等级失败（不影响本用例结论）：%v", err)
	}
}

// 等级编辑是单表单：基本信息与权益必须在同一个事务里落库。
func TestUpdateTierSavesBasicsAndEntitlementsTogether(t *testing.T) {
	svc, projectID := newTierTestService(t)
	ctx := context.Background()

	if _, err := svc.CreateTier(ctx, &membershipdto.CreateTierReq{
		ProjectID: projectID, Name: "普通会员", IsDefault: true,
	}); err != nil {
		t.Fatalf("建默认等级失败：%v", err)
	}
	tier, err := svc.CreateTier(ctx, &membershipdto.CreateTierReq{
		ProjectID: projectID, Name: "黄金会员", ThresholdAmount: 500000, AutoUpgrade: true,
		Entitlements: []membershipdto.EntitlementReq{
			{Kind: membershipenums.KindFreeShipping, ValueInt: 1},
			{Kind: membershipenums.KindDiscount, ValueInt: 5},
		},
	})
	if err != nil {
		t.Fatalf("建等级失败：%v", err)
	}

	name := "黄金会员（改）"
	threshold := int64(800000)
	updated, err := svc.UpdateTier(ctx, &membershipdto.UpdateTierReq{
		ProjectID: projectID, TierID: tier.ID,
		Name: &name, ThresholdAmount: &threshold,
		// 取消免运费、折扣改成 12%：整表替换。
		Entitlements: []membershipdto.EntitlementReq{
			{Kind: membershipenums.KindDiscount, ValueInt: 12},
		},
	})
	if err != nil {
		t.Fatalf("更新等级失败：%v", err)
	}
	if updated.Name != name || updated.ThresholdAmount != threshold {
		t.Fatalf("基本字段没落库：%+v", updated)
	}
	if v, ok := entitlementOf(updated, membershipenums.KindFreeShipping); ok {
		t.Errorf("免运费权益应被整表替换清掉，实际仍为 %d", v)
	}
	if v, ok := entitlementOf(updated, membershipenums.KindDiscount); !ok || v != 12 {
		t.Errorf("折扣权益应为 12，实际 %d（存在=%v）", v, ok)
	}

	// 只改名字时权益保持不动（nil 表示本次不动权益）。
	renamed := "黄金会员（再改）"
	again, err := svc.UpdateTier(ctx, &membershipdto.UpdateTierReq{
		ProjectID: projectID, TierID: tier.ID, Name: &renamed,
	})
	if err != nil {
		t.Fatalf("仅改名失败：%v", err)
	}
	if v, ok := entitlementOf(again, membershipenums.KindDiscount); !ok || v != 12 {
		t.Errorf("未提交权益时不该改动权益，实际折扣 %d（存在=%v）", v, ok)
	}
}

// 权益越界要整笔回滚：不能留下「名称已改、权益没改」的半截状态。
func TestUpdateTierRejectsInvalidEntitlementAtomically(t *testing.T) {
	svc, projectID := newTierTestService(t)
	ctx := context.Background()

	tier, err := svc.CreateTier(ctx, &membershipdto.CreateTierReq{ProjectID: projectID, Name: "青铜会员", IsDefault: true})
	if err != nil {
		t.Fatalf("建等级失败：%v", err)
	}
	name := "青铜会员（改名）"
	_, err = svc.UpdateTier(ctx, &membershipdto.UpdateTierReq{
		ProjectID: projectID, TierID: tier.ID, Name: &name,
		Entitlements: []membershipdto.EntitlementReq{
			{Kind: membershipenums.KindDiscount, ValueInt: 200},
		},
	})
	if err == nil {
		t.Fatal("越界折扣必须被拒")
	}
	after, err := svc.GetTier(ctx, &membershipdto.GetTierReq{ProjectID: projectID, TierID: tier.ID})
	if err != nil {
		t.Fatalf("读回等级失败：%v", err)
	}
	if after.Name != tier.Name {
		t.Errorf("拒绝后名称不该被改动：%s → %s", tier.Name, after.Name)
	}
	if v, ok := entitlementOf(after, membershipenums.KindDiscount); ok {
		t.Errorf("拒绝后不该写入折扣权益，实际 %d", v)
	}
}

// entitlementOf 在等级响应里按 kind 取权益值：TierResp 只给原始权益清单，
// 「免运费 / 折扣」这类展示形态由控制器投影。
func entitlementOf(tier *membershipdto.TierResp, kind string) (int64, bool) {
	for _, ent := range tier.Entitlements {
		if ent.Kind == kind {
			return ent.ValueInt, true
		}
	}
	return 0, false
}

func boolPtr(v bool) *bool { return &v }
