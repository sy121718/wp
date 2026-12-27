package orderservice

import (
	"context"
	"testing"

	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/seo"
)

type mailProjectStub struct {
	projectcontract.ProjectReader
	resp *projectdto.ProjectResp
}

func (s *mailProjectStub) ListProjectIDs(context.Context) ([]string, error) {
	return []string{s.resp.ID}, nil
}

func (s *mailProjectStub) Detail(context.Context, *projectdto.DetailReq) (*projectdto.ProjectResp, error) {
	return s.resp, nil
}

func TestOrderMailSiteNameAndAbsoluteURL(t *testing.T) {
	svc := &Service{
		projects: &mailProjectStub{
			resp: &projectdto.ProjectResp{
				ID:       "p1",
				Name:     "FallbackProjectName",
				Settings: json.RawMessage(`{"siteName":"DemoShop"}`),
			},
		},
	}
	siteName := svc.orderMailSiteName(context.Background(), "p1")
	if siteName != "DemoShop" {
		t.Fatalf("siteName 预期 DemoShop，实际 %q", siteName)
	}

	t.Setenv(seo.SiteBaseURLEnv, "https://shop.example.com/")
	vars := buildOrderMailVars(siteName, "DM202612150001", "张三", "", nil)
	if vars["order_url"] != "https://shop.example.com/orders/DM202612150001" {
		t.Fatalf("order_url 预期绝对链接，实际 %v", vars["order_url"])
	}
	if vars["site_name"] != "DemoShop" {
		t.Fatalf("site_name 预期 DemoShop，实际 %v", vars["site_name"])
	}

	// 未配 WP_SITE_BASE_URL 时回退相对路径；SiteSettings.SiteName 为空时回退项目名。
	t.Setenv(seo.SiteBaseURLEnv, "")
	svcFallback := &Service{
		projects: &mailProjectStub{
			resp: &projectdto.ProjectResp{ID: "p1", Name: "FallbackProjectName"},
		},
	}
	if got := svcFallback.orderMailSiteName(context.Background(), "p1"); got != "FallbackProjectName" {
		t.Fatalf("未设置 siteName 时应回退工程名，实际 %q", got)
	}
	varsRel := buildOrderMailVars("FallbackProjectName", "ORD01", "李四", "", nil)
	if varsRel["order_url"] != "/orders/ORD01" {
		t.Fatalf("未设 WP_SITE_BASE_URL 时应保持相对路径，实际 %v", varsRel["order_url"])
	}
}

func (s *mailProjectStub) ShippingPolicyOf(context.Context, string) (projectcontract.ShippingPolicy, error) {
	return projectcontract.ShippingPolicy{}, nil
}
