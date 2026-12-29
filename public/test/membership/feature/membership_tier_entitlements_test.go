package feature

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	membershipdto "go_wp/internal/module/membership/dto"
	membershipenums "go_wp/internal/module/membership/enums"
	membershipmodel "go_wp/internal/module/membership/model"
	membershipservice "go_wp/internal/module/membership/service"
	"go_wp/pkg/rls"
	"go_wp/public/test/support"
)

func TestTierEntitlementsShareRowAndApplyToCheckout(t *testing.T) {
	db, svc, project, _, id := newMemberLifecycle(t)
	ctx := t.Context()
	read := func() *membershipdto.TierResp {
		t.Helper()
		got, err := svc.GetTier(ctx, &membershipdto.GetTierReq{ProjectID: project, TierID: id})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	save := func(want int, items ...membershipdto.EntitlementReq) {
		t.Helper()
		saved, err := svc.SaveEntitlements(ctx, &membershipdto.SaveEntitlementsReq{ProjectID: project, TierID: id, Items: items})
		if err != nil || saved.Saved != want || saved.TierID != id {
			t.Fatalf("保存权益 %+v %v", saved, err)
		}
	}
	if empty := read(); len(empty.Entitlements) != 0 || empty.HasEntitlement {
		t.Fatalf("未配置时不应有权益 %+v", empty)
	}
	save(2, membershipdto.EntitlementReq{Kind: membershipenums.KindFreeShipping, ValueInt: 0},
		membershipdto.EntitlementReq{Kind: membershipenums.KindDiscount, ValueInt: 10},
		membershipdto.EntitlementReq{Kind: membershipenums.KindDiscount, ValueInt: 20})
	if got := read(); got.FreeShipping || got.DiscountPercent != 20 || len(got.Entitlements) != 2 ||
		got.Entitlements[0].Kind != membershipenums.KindDiscount || got.Entitlements[1].Kind != membershipenums.KindFreeShipping || got.Entitlements[1].ValueInt != 0 {
		t.Fatalf("权益应保留显式关闭，重复提交同类时取末值 %+v", got)
	}
	quote, err := svc.PreviewMembership(ctx, project, 7)
	if err != nil || quote.FreeShipping || quote.DiscountPercent != 20 {
		t.Fatalf("预览未按当前等级读取权益 %+v %v", quote, err)
	}
	initial, err := svc.Resolve(ctx, project, 7)
	if err != nil || initial.FreeShipping || initial.DiscountPercent != 20 {
		t.Fatalf("结算权益与预览不一致 %+v %v", initial, err)
	}
	other := uuid.NewString()
	support.SeedProjectRow(t, db, other, "其他工程")
	if _, err := svc.SaveEntitlements(ctx, &membershipdto.SaveEntitlementsReq{ProjectID: other, TierID: id}); err == nil {
		t.Fatal("允许跨工程清空等级权益")
	}
	if _, err := svc.GetTier(ctx, &membershipdto.GetTierReq{ProjectID: other, TierID: id}); err == nil {
		t.Fatal("允许跨工程读取等级权益")
	}
	for _, value := range []int{0, 101} {
		err := rls.InProjectScope(ctx, db, project, func(tx *gorm.DB) error {
			return tx.Model(&membershipmodel.TierEntity{}).Where("project_id = ? AND id = ?", project, id).Update("discount_percent", value).Error
		})
		if err == nil || !strings.Contains(err.Error(), "ck_membership_tiers_discount_percent") {
			t.Fatalf("数据库未按约束拒绝折扣 %d，错误 %v", value, err)
		}
	}
	if got := read(); got.DiscountPercent != 20 || len(got.Entitlements) != 2 {
		t.Fatalf("拒绝后权益发生变化 %+v", got)
	}
	save(1, membershipdto.EntitlementReq{Kind: membershipenums.KindFreeShipping, ValueInt: 1})
	if got, err := svc.Resolve(ctx, project, 7); err != nil || !got.FreeShipping || got.DiscountPercent != 0 || initial.DiscountPercent != 20 {
		t.Fatalf("替换权益后应只影响下一次结算 %+v %v", got, err)
	}
	if _, err := svc.UpdateTier(ctx, &membershipdto.UpdateTierReq{ProjectID: project, TierID: id, Entitlements: []membershipdto.EntitlementReq{}}); err != nil {
		t.Fatal(err)
	}
	if got := read(); got.HasEntitlement || len(got.Entitlements) != 0 {
		t.Fatalf("提交空权益清单应同时清空两列 %+v", got)
	}
}

type tierQueryCounter struct {
	logger.Interface
	selects int
}

func (c *tierQueryCounter) Trace(_ context.Context, _ time.Time, sql func() (string, int64), _ error) {
	query, _ := sql()
	if strings.HasPrefix(query, "SELECT ") && strings.Contains(query, " FROM ") {
		c.selects++
	}
}

func TestTierEntitlementsListUsesOneRead(t *testing.T) {
	db, svc, project, _, _ := newMemberLifecycle(t)
	ctx := t.Context()
	var id int64
	for i, name := range []string{"银卡", "金卡", "白金卡"} {
		tier, err := svc.CreateTier(ctx, &membershipdto.CreateTierReq{ProjectID: project, Name: name, SortOrder: i + 1,
			Entitlements: []membershipdto.EntitlementReq{{Kind: membershipenums.KindDiscount, ValueInt: int64(i + 1)}}})
		if err != nil {
			t.Fatal(err)
		}
		id = tier.ID
	}
	counter := &tierQueryCounter{Interface: logger.Discard}
	reader := membershipservice.NewService(db.Session(&gorm.Session{Logger: counter}), memberProjects(project), memberUsers{})
	rows, err := reader.ListTiers(ctx, &membershipdto.ListTiersReq{ProjectID: project})
	if err != nil || len(rows) != 4 || counter.selects != 1 {
		t.Fatalf("等级和权益应一次查完，实际 %d 条查询、%d 个等级，错误 %v", counter.selects, len(rows), err)
	}
	for i, row := range rows {
		if row.DiscountPercent != int64(3-i) {
			t.Fatalf("等级权益错配 %+v", row)
		}
	}
	if err := svc.DeleteTier(ctx, &membershipdto.DeleteTierReq{ProjectID: project, TierID: id}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveEntitlements(ctx, &membershipdto.SaveEntitlementsReq{ProjectID: project, TierID: id}); err == nil {
		t.Fatal("已删除等级仍允许保存权益")
	}
}
