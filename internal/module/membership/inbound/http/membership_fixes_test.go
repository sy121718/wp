package membershiphttp

import (
	"net/url"
	"testing"

	membershipdto "go_wp/internal/module/membership/dto"
	membershipenums "go_wp/internal/module/membership/enums"
)

func TestTierFormReqClearsRemarkWhenSubmittedEmpty(t *testing.T) {
	// 显式提交 remark="" 必须生成非 nil 空字符串指针以清空备注。
	f1 := &membershipdto.TierFormReq{TierID: "1", Remark: ""}
	if err := f1.BindForm(url.Values{"tierId": {"1"}, "remark": {""}}); err != nil {
		t.Fatalf("BindForm: %v", err)
	}
	req1, err := f1.UpdateReq()
	if err != nil {
		t.Fatalf("UpdateReq: %v", err)
	}
	if req1.Remark == nil || *req1.Remark != "" {
		t.Fatalf("显式提交空 remark 应清空备注，实际 %#v", req1.Remark)
	}

	// 未提交 remark 键时应保持 nil（不修改原备注）。
	f2 := &membershipdto.TierFormReq{TierID: "1"}
	if err := f2.BindForm(url.Values{"tierId": {"1"}}); err != nil {
		t.Fatalf("BindForm: %v", err)
	}
	req2, err := f2.UpdateReq()
	if err != nil {
		t.Fatalf("UpdateReq: %v", err)
	}
	if req2.Remark != nil {
		t.Fatalf("未提交 remark 键时应保持 nil，实际 %#v", req2.Remark)
	}

	// 超 int32 范围的 sortOrder 应前置拒绝。
	f3 := &membershipdto.TierFormReq{TierID: "1", SortOrder: "2147483648"}
	if _, err := f3.UpdateReq(); err == nil {
		t.Fatal("超 int32 范围的 sortOrder 应被 UpdateReq 拒绝")
	}
	f4 := &membershipdto.TierFormReq{Name: "X", SortOrder: "-2147483649"}
	if _, err := f4.CreateReq(); err == nil {
		t.Fatal("超 int32 范围的 sortOrder 应被 CreateReq 拒绝")
	}
}

func TestParseAssignmentPageQueryRejectsNegativeUserID(t *testing.T) {
	_, _, _, userID, _, _ := parseAssignmentPageQuery(&membershipdto.AssignmentsPageQuery{UserID: "-5"})
	if userID != 0 {
		t.Fatalf("负数 userId 不得下溢为无符号大数，应归一为 0，实际 %d", userID)
	}
	_, _, _, userID2, _, _ := parseAssignmentPageQuery(&membershipdto.AssignmentsPageQuery{UserID: "42"})
	if userID2 != 42 {
		t.Fatalf("正数 userId 应原样解析为 42，实际 %d", userID2)
	}
}

func TestMembershipTierRowOfFreeShippingZero(t *testing.T) {
	row := membershipTierRowOf(&membershipdto.TierResp{
		ID:   1,
		Name: "普通",
		Entitlements: []membershipdto.EntitlementResp{
			{Kind: membershipenums.KindFreeShipping, ValueInt: 0},
		},
	})
	if row.FreeShipping || row.HasEntitlement {
		t.Fatalf("free_shipping=0 时 FreeShipping 与 HasEntitlement 都应为 false，实际 %+v", row)
	}

	rowOn := membershipTierRowOf(&membershipdto.TierResp{
		ID:   2,
		Name: "黄金",
		Entitlements: []membershipdto.EntitlementResp{
			{Kind: membershipenums.KindFreeShipping, ValueInt: 1},
		},
	})
	if !rowOn.FreeShipping || !rowOn.HasEntitlement {
		t.Fatalf("free_shipping=1 时 FreeShipping 与 HasEntitlement 都应为 true，实际 %+v", rowOn)
	}
}
