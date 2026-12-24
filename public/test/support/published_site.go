package support

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"gorm.io/gorm"
)

// ActivateBrowserSite 只替代 DNS TXT 查询，使用真实站点服务完成绑定、验证与激活。
func ActivateBrowserSite(t *testing.T, db *gorm.DB, projectID, domain string) string {
	t.Helper()
	svc := projectservice.NewSiteService(db, nil)
	ctx := t.Context()
	site, err := svc.CreateSite(ctx, &projectdto.SiteCreateReq{ProjectID: projectID, Code: "browser", Name: "浏览器验收", PrimaryDomain: domain, DefaultLang: "zh-CN", EnabledLangs: []string{"zh-CN"}})
	if err != nil {
		t.Fatal(err)
	}
	ds, err := svc.ListSiteDomains(ctx, projectID, site.ID)
	if err != nil || len(ds) != 1 || ds[0].Domain != domain {
		t.Fatalf("站点域名绑定失败：%s %v", domain, err)
	}
	if err := svc.VerifyDomainDNS(ctx, projectID, site.ID, domain, func(context.Context, string) ([]string, error) { return []string{ds[0].VerifyToken}, nil }); err != nil {
		t.Fatal(err)
	}
	if err := svc.ActivateSite(ctx, projectID, site.ID); err != nil {
		t.Fatal(err)
	}
	return site.ID
}

// NewBrowserSiteServer 每个回环监听地址只转发到一个测试域名，由真实 Host 快照选择发布空间。
func NewBrowserSiteServer(t *testing.T, handler http.Handler, domain string) *httptest.Server {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { r.Host = domain; handler.ServeHTTP(w, r) }))
	t.Cleanup(srv.Close)
	return srv
}
