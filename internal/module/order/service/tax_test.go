package orderservice

import (
	"github.com/google/uuid"
	orderdto "go_wp/internal/module/order/dto"
	ordermodel "go_wp/internal/module/order/model"
	projectdto "go_wp/internal/module/project/dto"
	"math"
	"testing"
)

func TestTaxExactDecimalAndHalfUp(t *testing.T) {
	for _, v := range []string{"1/2", "0x10", "1e1", "-1", "100.0001", "1.00001", "", "1234567890123"} {
		if _, err := taxRate(v); err == nil {
			t.Fatalf("非法税率被接受:%q", v)
		}
	}
	for _, tc := range []struct {
		text string
		rate int64
	}{{"10", 100000}, {"0.0001", 1}, {"100", 1000000}, {"0", 0}} {
		v, err := taxRate(tc.text)
		if err != nil || v != tc.rate || taxRateText(v) != tc.text {
			t.Fatalf("税率十进制不一致:%+v %d %v", tc, v, err)
		}
	}
	for _, tc := range []struct {
		gross, rate int64
		inc         bool
		want        int64
	}{{1, 500000, false, 1}, {1, 1000000, true, 1}, {11000, 100000, true, 1000}, {10000, 100000, false, 1000}, {math.MaxInt64, 1000000, true, 4611686018427387904}, {9007199254740993, 100000, false, 900719925474099}} {
		got, err := taxOf(tc.gross, tc.rate, tc.inc)
		if err != nil || got != tc.want {
			t.Fatalf("精确税额 %+v = %d %v", tc, got, err)
		}
	}
}

func TestTaxRegionPrecedenceAndProvinceNames(t *testing.T) {
	rows := []ordermodel.TaxRuleEntity{
		{ID: "project-country", Country: "AU", Province: "*", RatePPM: 50000, Enabled: true},
		{ID: "project-province", Country: "AU", Province: "NEW SOUTH WALES", RatePPM: 80000, Enabled: true},
		{ID: "site", SiteID: "a", Country: "AU", Province: "*", RatePPM: 100000, Enabled: true},
	}
	for _, tc := range []struct{ site, province, id string }{{"a", "New South Wales", "site"}, {"b", "New South Wales", "project-province"}, {"b", "QLD", "project-country"}} {
		r, err := selectTaxRule(rows, tc.site, "au", tc.province)
		if err != nil || r == nil || r.ID != tc.id {
			t.Fatalf("税区优先级错误:%+v %+v %v", tc, r, err)
		}
	}
	if _, err := selectTaxRule(rows, "a", "AU", ""); err == nil {
		t.Fatal("配置省份税区后不能靠空省份规避")
	}
}

func TestTaxRejectsUnknownProjectBeforeReadingRules(t *testing.T) {
	svc := &Service{orders: &ordermodel.OrderModel{}, projects: &mailProjectStub{resp: &projectdto.ProjectResp{ID: uuid.NewString()}}}
	scope := orderdto.TaxScopeReq{ProjectID: uuid.NewString()}
	if _, err := svc.TaxRules(t.Context(), &scope); err == nil {
		t.Fatal("列表读取了未授权工程")
	}
	if _, err := svc.TaxRule(t.Context(), &orderdto.TaxRuleQueryReq{TaxScopeReq: scope, ID: uuid.NewString()}); err == nil {
		t.Fatal("抽屉读取了未授权工程")
	}
	if err := svc.SaveTaxRule(t.Context(), &orderdto.TaxRuleSaveReq{TaxScopeReq: scope, Name: "税区", Rate: "5"}); err == nil {
		t.Fatal("写入了未授权工程")
	}
	if err := svc.DeleteTaxRule(t.Context(), &orderdto.TaxRuleDeleteReq{TaxScopeReq: scope, ID: uuid.NewString()}); err == nil {
		t.Fatal("删除了未授权工程的税区")
	}
}
