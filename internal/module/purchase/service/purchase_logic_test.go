package purchaseservice

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	purchasedto "go_wp/internal/module/purchase/dto"
	purchaseenums "go_wp/internal/module/purchase/enums"
	purchasemodel "go_wp/internal/module/purchase/model"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	"gorm.io/gorm"
)

func errKey(err error) string {
	fact, ok := facing.FactOf(err)
	if !ok {
		return ""
	}
	return fact.Key
}

func TestNormalizeSourceCode(t *testing.T) {
	cases := []struct {
		name    string
		in      string
		want    string
		wantErr string
	}{
		{"规范化大写并去空白", "  abc_123 ", "ABC_123", ""},
		{"空编码报错", "   ", "", purchaseenums.ErrSourceCodeRequired},
		{"超长报错", strings.Repeat("A", maxSourceCodeLen+1), "", purchaseenums.ErrSourceCodeInvalid},
		{"含非法字符报错", "AB-CD", "", purchaseenums.ErrSourceCodeInvalid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := normalizeSourceCode(tc.in)
			if tc.wantErr != "" {
				if errKey(err) != tc.wantErr {
					t.Fatalf("期望错误 %s，实际 %v", tc.wantErr, err)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("期望 (%q, nil)，实际 (%q, %v)", tc.want, got, err)
			}
		})
	}
}

func TestNormalizeSourceTypeAndStatus(t *testing.T) {
	if got, err := normalizeSourceType(""); err != nil || got != purchaseenums.SourceTypeExternal {
		t.Fatalf("空来源类型应默认 external，实际 (%q, %v)", got, err)
	}
	if got, err := normalizeSourceType(" INTERNAL "); err != nil || got != purchaseenums.SourceTypeInternal {
		t.Fatalf("internal 解析失败: (%q, %v)", got, err)
	}
	if _, err := normalizeSourceType("partner"); errKey(err) != purchaseenums.ErrSourceTypeInvalid {
		t.Fatalf("非法来源类型期望 %s，实际 %v", purchaseenums.ErrSourceTypeInvalid, err)
	}

	if got, err := normalizeSourceStatus(""); err != nil || got != purchaseenums.SourceStatusActive {
		t.Fatalf("空状态应默认 active，实际 (%q, %v)", got, err)
	}
	if got, err := normalizeSourceStatus(" Disabled "); err != nil || got != purchaseenums.SourceStatusDisabled {
		t.Fatalf("disabled 解析失败: (%q, %v)", got, err)
	}
	if _, err := normalizeSourceStatus("archived"); errKey(err) != purchaseenums.ErrSourceStatusInvalid {
		t.Fatalf("非法状态期望 %s，实际 %v", purchaseenums.ErrSourceStatusInvalid, err)
	}
}

func TestSourceRelatedPartyAndSettlePrice(t *testing.T) {
	yes, no := true, false
	if got, err := resolveSourceRelatedParty(purchaseenums.SourceTypeInternal, false, nil); err != nil || !got {
		t.Fatalf("内部来源未显式传参时应强制为关联方，实际 (%v, %v)", got, err)
	}
	if _, err := resolveSourceRelatedParty(purchaseenums.SourceTypeInternal, true, &no); errKey(err) != purchaseenums.ErrSourceInternalNotRelated {
		t.Fatalf("内部来源关闭关联方期望 %s，实际 %v", purchaseenums.ErrSourceInternalNotRelated, err)
	}
	if got, err := resolveSourceRelatedParty(purchaseenums.SourceTypeExternal, true, nil); err != nil || !got {
		t.Fatalf("外部来源未传参应保留 current=true，实际 (%v, %v)", got, err)
	}
	if got, err := resolveSourceRelatedParty(purchaseenums.SourceTypeExternal, false, &yes); err != nil || !got {
		t.Fatalf("外部来源显式 true 失败: (%v, %v)", got, err)
	}

	neg := -1.5
	pos := 12.5
	if got, err := normalizeSettlePrice(purchaseenums.SourceTypeExternal, nil); err != nil || got != nil {
		t.Fatalf("nil 结算价应直接返回 nil，实际 (%v, %v)", got, err)
	}
	if _, err := normalizeSettlePrice(purchaseenums.SourceTypeExternal, &pos); errKey(err) != purchaseenums.ErrSourceSettleNotInternal {
		t.Fatalf("外部来源设结算价期望 %s，实际 %v", purchaseenums.ErrSourceSettleNotInternal, err)
	}
	if _, err := normalizeSettlePrice(purchaseenums.SourceTypeInternal, &neg); errKey(err) != purchaseenums.ErrSourceSettleInvalid {
		t.Fatalf("负结算价期望 %s，实际 %v", purchaseenums.ErrSourceSettleInvalid, err)
	}
	if got, err := normalizeSettlePrice(purchaseenums.SourceTypeInternal, &pos); err != nil || got == nil || *got != pos {
		t.Fatalf("合法内部结算价返回异常: (%v, %v)", got, err)
	}
}

func TestNormalizeSourceConfigAndFilters(t *testing.T) {
	if got, err := normalizeSourceConfig(nil); err != nil || string(got) != "{}" {
		t.Fatalf("空配置应归整为 {}，实际 (%q, %v)", string(got), err)
	}
	if got, err := normalizeSourceConfig([]byte(` { "k" : 1 } `)); err != nil || string(got) != `{"k":1}` {
		t.Fatalf("JSON 紧凑化失败: (%q, %v)", string(got), err)
	}
	if _, err := normalizeSourceConfig([]byte(`[]`)); errKey(err) != purchaseenums.ErrSourceConfigInvalid {
		t.Fatalf("非对象 JSON 期望 %s，实际 %v", purchaseenums.ErrSourceConfigInvalid, err)
	}
	if _, err := normalizeSourceConfig(make([]byte, maxSourceConfigBytes+1)); errKey(err) != purchaseenums.ErrSourceConfigInvalid {
		t.Fatalf("超长配置期望 %s，实际 %v", purchaseenums.ErrSourceConfigInvalid, err)
	}

	if got, err := parseRelatedPartyFilter(" "); err != nil || got != nil {
		t.Fatalf("空过滤应返回 nil: (%v, %v)", got, err)
	}
	if got, err := parseRelatedPartyFilter("1"); err != nil || got == nil || !*got {
		t.Fatalf("true/1 过滤失败: (%v, %v)", got, err)
	}
	if got, err := parseRelatedPartyFilter("false"); err != nil || got == nil || *got {
		t.Fatalf("false 过滤失败: (%v, %v)", got, err)
	}
	if _, err := parseRelatedPartyFilter("maybe"); errKey(err) != purchaseenums.ErrSourceFilterInvalid {
		t.Fatalf("非法过滤值期望 %s，实际 %v", purchaseenums.ErrSourceFilterInvalid, err)
	}
	if err := mapSourceNotFound(gorm.ErrRecordNotFound); errKey(err) != purchaseenums.ErrSourceNotFound {
		t.Fatalf("RecordNotFound 应映射为 %s，实际 %v", purchaseenums.ErrSourceNotFound, err)
	}
	plainErr := errors.New("boom")
	if !errors.Is(mapSourceNotFound(plainErr), plainErr) {
		t.Fatal("普通错误应原样透传")
	}
}

func TestPurchaseHelpersAndInTransitGuards(t *testing.T) {
	if got := stripWarehousePrefix(" wh1_SKU-01 ", "WH1"); got != "SKU-01" {
		t.Fatalf("仓库前缀剥离失败: %q", got)
	}
	if got := stripWarehousePrefix("OTHER_SKU", "WH1"); got != "OTHER_SKU" {
		t.Fatalf("非匹配前缀不应剥离: %q", got)
	}
	if _, err := normalizeStockSKU("WH1_", "WH1"); errKey(err) != purchaseenums.ErrStockSKURequired {
		t.Fatalf("空裸 SKU 期望 %s，实际 %v", purchaseenums.ErrStockSKURequired, err)
	}

	if unpaidStatusOf(0) != "unpaid" || unpaidStatusOf(-1) != "unpaid" || unpaidStatusOf(0.01) != "partial" {
		t.Fatal("unpaidStatusOf 三态判断异常")
	}
	if firstIDOf(`["po-1","po-2"]`) != "po-1" || firstIDOf("invalid") != "" {
		t.Fatal("firstIDOf 解析异常")
	}
	fromAt, toAt := parsePurchaseRange("2026-01-01", "2026-01-10")
	if fromAt.Format("2006-01-02") != "2026-01-01" || !toAt.Equal(time.Date(2026, 1, 11, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("日期区间解析异常: from=%v to=%v", fromAt, toAt)
	}
	if abs64(-3.5) != 3.5 || abs64(2.5) != 2.5 {
		t.Fatal("abs64 计算异常")
	}

	var svc Service
	if res, err := svc.InTransitBySKU(context.Background(), "p1", nil); err != nil || res != nil {
		t.Fatalf("空 SKU 列表应快路径返回 nil: (%v, %v)", res, err)
	}
	if _, err := svc.InTransitBySKU(context.Background(), "p1", []string{"SKU1"}); errKey(err) != purchaseenums.ErrInvalidParam {
		t.Fatalf("缺少 ProjectResolver 期望 %s，实际 %v", purchaseenums.ErrInvalidParam, err)
	}
}

func TestMissingDependencyFailClosed(t *testing.T) {
	var svc Service
	if _, _, _, err := svc.freezeFX(context.Background(), "p1", "CNY", 10); err == nil || errKey(err) != enums.ErrSystemError {
		t.Fatalf("缺 FX 依赖应拒绝汇率冻结，实际 %v", err)
	}
	if _, err := svc.resolveReceiptAttachments(context.Background(), []int64{1}); err == nil || errKey(err) != enums.ErrSystemError {
		t.Fatalf("缺媒体依赖时带凭证收货应失败，实际 %v", err)
	}
	if got, err := svc.resolveReceiptAttachments(context.Background(), nil); err != nil || len(got) != 0 {
		t.Fatalf("无凭证收货无需媒体校验，实际 (%v, %v)", got, err)
	}
	if err := svc.fillCorrectionView(context.Background(), &purchasedto.PurchaseDetailPageResp{},
		&purchasedto.PurchaseOrderResp{Frozen: true}); err == nil || errKey(err) != enums.ErrSystemError {
		t.Fatalf("缺更正依赖时冻结单详情应失败，实际 %v", err)
	}
}

func TestPurchaseOrderReceiptEligibility(t *testing.T) {
	for status, want := range map[string]bool{"ordered": true, "partial": true, "draft": false, "received": false, "exception": false, "finished": false, "cancelled": false, "": false} {
		row := purchaseOrderRespFromRow(&purchasemodel.PurchaseOrderRow{Status: status})
		if row.CanReceipt != want {
			t.Errorf("状态 %q 收货资格为 %v，应为 %v", status, row.CanReceipt, want)
		}
	}
}

func TestPurchaseActionsRespectFrozenAndTransitionRules(t *testing.T) {
	for _, status := range purchaseenums.PurchaseStatuses {
		for _, frozen := range []bool{false, true} {
			order := &purchasemodel.PurchaseOrderEntity{Status: status}
			if frozen {
				now := time.Now()
				order.FrozenAt = &now
			}
			var d purchasedto.PurchaseDetailPageResp
			setPurchaseCapabilities(&d, order)
			for target, got := range map[string]bool{
				purchaseenums.PurchaseStatusOrdered: d.CanPlace, purchaseenums.PurchaseStatusFinished: d.CanFinish,
				purchaseenums.PurchaseStatusCancelled: d.CanCancel, purchaseenums.PurchaseStatusException: d.CanException, purchaseTargetResume: d.CanResume,
			} {
				if got != (assertPurchaseStatusAction(order, target) == nil) {
					t.Errorf("%s -> %s，冻结=%v，资格=%v", status, target, frozen, got)
				}
			}
			row := purchaseOrderRespFromRow(&purchasemodel.PurchaseOrderRow{Status: status, FrozenAt: order.FrozenAt})
			if row.CanReceipt != d.CanReceipt || row.Frozen != frozen {
				t.Errorf("列表与详情收货资格不同 %s, 冻结=%v", status, frozen)
			}
			if d.CanReceipt != (!frozen && purchaseenums.IsReceivableStatus(status)) {
				t.Errorf("收货资格错误 %s, 冻结=%v", status, frozen)
			}
		}
	}
}
