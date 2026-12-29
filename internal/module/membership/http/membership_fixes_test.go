package membershiphttp

import (
	"go_wp/pkg/binding"
	"go_wp/pkg/web/webtest"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	membershipdto "go_wp/internal/module/membership/dto"
	membershipservice "go_wp/internal/module/membership/service"
)

func TestTierFormReqClearsRemarkWhenSubmittedEmpty(t *testing.T) {
	for _, vals := range []url.Values{{"tierId": {"1"}, "remark": {""}}, {"tierId": {"1"}}, {"tierId": {"1"}, "remark": {"ok"}}} {
		c := webtest.Context(nil, httptest.NewRecorder())
		c.SetRequest(httptest.NewRequest("POST", "/?remark=ignored", strings.NewReader(vals.Encode())))
		c.Request().Header.Set("Content-Type", "application/x-www-form-urlencoded")
		f, err := binding.Form[membershipdto.TierFormReq](c)
		if err != nil {
			t.Fatal(err)
		}
		req, err := membershipservice.UpdateReq(f)
		if err != nil {
			t.Fatal(err)
		}
		if (req.Remark != nil) != vals.Has("remark") || (req.Remark != nil && *req.Remark != vals.Get("remark")) {
			t.Fatalf("备注存在性或内容错误 %v", vals)
		}
	}
	// 超 int32 范围的 sortOrder 应前置拒绝。
	f3 := &membershipdto.TierFormReq{TierID: "1", SortOrder: "2147483648"}
	if _, err := membershipservice.UpdateReq(f3); err == nil {
		t.Fatal("超 int32 范围的 sortOrder 应被 UpdateReq 拒绝")
	}
	f4 := &membershipdto.TierFormReq{Name: "X", SortOrder: "-2147483649"}
	if _, err := membershipservice.CreateReq(f4); err == nil {
		t.Fatal("超 int32 范围的 sortOrder 应被 CreateReq 拒绝")
	}
}
