package analyticsservice

import (
	"strings"
	"testing"
	"time"

	analyticsdto "go_wp/internal/module/analytics/dto"
	analyticsmodel "go_wp/internal/module/analytics/model"
)

func TestVitalValidation(t *testing.T) {
	s := &Service{now: time.Now}
	valid := analyticsdto.CollectReq{
		ProjectID: "11111111-1111-4111-8111-111111111111", SiteID: "22222222-2222-4222-8222-222222222222",
		Kind: "vitals", ViewID: strings.Repeat("1a", 16), Seq: "2147483647",
		Path: "/%E9%A1%B5?a=1#fragment", UserAgent: "Mozilla/5.0 (iPad) AppleWebKit/605.1.15",
		LCP: "600000", INP: "0", CLS: "100.000000",
	}
	v := s.buildVital(&valid)
	if v == nil || v.Path != "/%E9%A1%B5" || v.Device != "tablet" || *v.LCP != 600000 || *v.INP != 0 || *v.CLS != 100 {
		t.Fatalf("边界值或去敏路径错误 %+v", v)
	}
	for _, tc := range []struct {
		name  string
		field func(*analyticsdto.CollectReq) *string
		bad   []string
	}{
		{"project", func(r *analyticsdto.CollectReq) *string { return &r.ProjectID }, []string{"", "bad"}},
		{"site", func(r *analyticsdto.CollectReq) *string { return &r.SiteID }, []string{"", "bad"}},
		{"viewId", func(r *analyticsdto.CollectReq) *string { return &r.ViewID }, []string{"", strings.Repeat("ff", 15), strings.Repeat("A", 32), strings.Repeat("g", 32)}},
		{"seq", func(r *analyticsdto.CollectReq) *string { return &r.Seq }, []string{"", "0", "+1", "-1", "1.0", "2147483648"}},
		{"path", func(r *analyticsdto.CollectReq) *string { return &r.Path }, []string{"", "https://x", "//x", "/%2Fx", "/a%00", "/a%3Fprivate", "/a%40x", "/a%", "/a\\x", "/" + strings.Repeat("a", 512)}},
		{"ua", func(r *analyticsdto.CollectReq) *string { return &r.UserAgent }, []string{"", "curl/7.0", "Mozilla/5.0", "random", valid.UserAgent + " Googlebot", valid.UserAgent + " HeadlessChrome/113"}},
		{"lcp", func(r *analyticsdto.CollectReq) *string { return &r.LCP }, []string{"1.2", " 1", "-1", "1e3", "600001"}},
		{"inp", func(r *analyticsdto.CollectReq) *string { return &r.INP }, []string{"-1", "600001"}},
		{"cls", func(r *analyticsdto.CollectReq) *string { return &r.CLS }, []string{"-1", "0.0000001", "100.1", "1e-2", "NaN", "Inf"}},
	} {
		for _, val := range tc.bad {
			req := valid
			*tc.field(&req) = val
			if s.buildVital(&req) != nil {
				t.Errorf("不应接受 %s=%q", tc.name, val)
			}
		}
	}
	valid.LCP, valid.INP, valid.CLS = "", "", ""
	if s.buildVital(&valid) != nil {
		t.Fatal("空快照不应计入")
	}
}

func TestVitalRatings(t *testing.T) {
	for _, tc := range []struct {
		lcp, inp, cls float64
		n             int64
		rating        string
	}{
		{0, 0, 0, 0, ""}, {0, 0, 0, 1, "good"}, {2500, 200, 0.1, 1, "good"},
		{2501, 201, 0.100001, 1, "needs-improvement"}, {4000, 500, 0.25, 1, "needs-improvement"},
		{4001, 501, 0.250001, 1, "poor"},
	} {
		row := vitalRows([]analyticsmodel.VitalStats{{LCPCount: tc.n, INPCount: tc.n, CLSCount: tc.n, LCPP75: tc.lcp, INPP75: tc.inp, CLSP75: tc.cls}})[0]
		if row.LCP.Rating != tc.rating || row.INP.Rating != tc.rating || row.CLS.Rating != tc.rating {
			t.Errorf("期望 %q，实际 %+v", tc.rating, row)
		}
	}
}

func TestVitalsRejectMixedBatch(t *testing.T) {
	model := analyticsmodel.NewModel(nil)
	if err := model.UpsertVitals(t.Context(), []analyticsmodel.PageVitalEntity{{ProjectID: "one"}, {ProjectID: "two"}}); err == nil {
		t.Fatal("应在进入数据库前拒收混合工程批次")
	}
}
