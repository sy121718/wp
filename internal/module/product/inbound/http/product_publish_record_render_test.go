package producthttp

import (
	"context"
	"errors"
	productcontract "go_wp/internal/module/product/contract"
	pageview "go_wp/pkg/view"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	productdto "go_wp/internal/module/product/dto"
	projectdto "go_wp/internal/module/project/dto"
	"go_wp/internal/templates"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

func publishRecordRequest(t *testing.T, h *ProductHandle, target string) *httptest.ResponseRecorder {
	t.Helper()
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	pageview.InstallOnRouter(engine)
	pageview.SetAdminPort(pageview.AdminPort{
		Resource: func(_ *web.Ctx, path, method string) *pageview.Resource {
			if method == http.MethodPost && path == "/api/product/detail-template/apply" {
				return &pageview.Resource{URL: path, Title: path}
			}
			return nil
		},
		CanAccess: func(_ *web.Ctx, path, method string) bool {
			return method == http.MethodPost && path == "/api/product/detail-template/apply"
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	engine.Use(func(c *web.Ctx) {
		text.AttachScope(c)
		c.Next()
	})
	engine.Group("").Scene("product").GET("/admin/products/publish-records", h.ProductPublishRecordPage)
	if err := engine.Group("/admin/products/publish-records").BindViews(); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func TestProductPublishRecordPageRendersStates(t *testing.T) {
	published := time.Date(2026, 10, 20, 9, 30, 0, 0, time.UTC)
	view := publishRecordListStub(func(v *productcontract.PublishRecordList) {
		v.Total = 3
		v.Records = []productdto.PublishRecordRowResp{
			{
				ProductID: "prod-1", ProductName: "已上线商品", ProductSlug: "live",
				HasInstance: true, Online: true, Stale: true,
				PublishedAt: published, ArtifactVersion: 7, ArtifactHash: "abc123",
				Langs: []productdto.PublishRecordLangResp{{
					SiteID: "s1", InstanceRole: "detail", Lang: "zh-CN", Online: true, OnlinePath: "/products/live",
					PublishedAt: published, ArtifactVersion: 7, ArtifactHash: "abc123",
				}},
			},
			{
				ProductID: "prod-2", ProductName: "有实例没上线", ProductSlug: "draft",
				HasInstance: true,
				Langs: []productdto.PublishRecordLangResp{
					{SiteID: "s1", InstanceRole: "detail", Lang: "zh-CN"},
					{SiteID: "s2", InstanceRole: "detail", Lang: "zh-CN"},
					{SiteID: "s1", InstanceRole: "detail", Lang: "en-US"},
					{SiteID: "s3", InstanceRole: "archive"},
				},
			},
			{ProductID: "prod-3", ProductName: "没建实例", ProductSlug: "none"},
		}
	})
	reader := &publicationReaderStub{publishView: view}
	h := &ProductHandle{svc: reader, reader: reader, sites: &wave2dSiteReaderStub{sites: []projectdto.SiteResp{
		{ID: "s1", ProjectID: "p1", Name: "甲站", Code: "A"}, {ID: "s2", ProjectID: "p1", Name: "乙站", Code: "B"}, {ID: "s3", ProjectID: "p1", Name: "归档站", Code: "C"},
	}}}

	rec := publishRecordRequest(t, h, "/admin/products/publish-records?project=p1&status=active&keyword=%E5%95%86")
	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("成功档应为 200，实际 %d，body=%s", rec.Code, headOf(body))
	}
	for _, want := range []string{
		"已上线商品", "有实例没上线", "没建实例",
		"/products/live",
		"v7",
		"2026-10-20",
		"/api/product/detail-template/apply",
		"待重建",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("页面缺少 %q：%s", want, headOf(body))
		}
	}

	if n := strings.Count(body, "/api/product/detail-template/apply"); n != 2 {
		t.Fatalf("「重新发布」应只出现在两行有实例的记录上，实际 %d 处", n)
	}
	if !strings.Contains(body, `name="siteId" value="s1"`) || strings.Count(body, `value="s1"`) != 2 || strings.Count(body, `value="s2"`) != 1 || strings.Contains(body, "归档站") || !strings.Contains(body, "请选择站点") {
		t.Fatal("单站重发应提交隐藏站点，多站必须选择，排除归档实例并按站点去重")
	}
	if len(reader.publishReqs) != 1 {
		t.Fatalf("发布记录应只查一次，实际 %d 次", len(reader.publishReqs))
	}
	got := reader.publishReqs[0]
	if got.ProjectID != "p1" || got.Status != "active" || got.Keyword != "商" {
		t.Fatalf("入参转发不对：%+v", *got)
	}
}

// TestProductPublishRecordPageRendersEmptyState 守住「没有发布事实时是空态，不是提示页」：
// 发布记录页已改成模块内一次只读语句，不再有「端口没接」这一档，页面照常 200 渲染。
func TestProductPublishRecordPageRendersEmptyState(t *testing.T) {
	view := publishRecordListStub(func(*productcontract.PublishRecordList) {})
	reader := &publicationReaderStub{publishView: view}
	h := &ProductHandle{svc: reader, reader: reader}

	rec := publishRecordRequest(t, h, "/admin/products/publish-records?project=p1")
	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("空档也应是 200（空态而非错误），实际 %d，body=%s", rec.Code, headOf(body))
	}
	if !strings.Contains(body, "publish-records") && !strings.Contains(body, "发布") {
		t.Fatalf("空态页应渲染发布记录模板：%s", headOf(body))
	}
}

func TestProductPublishRecordPageLoadFailureIsJSON500(t *testing.T) {
	reader := &publicationReaderStub{publishErr: errors.New("驱动：读发布登记失败")}
	h := &ProductHandle{svc: reader, reader: reader}

	rec := publishRecordRequest(t, h, "/admin/products/publish-records?project=p1")
	assertProductHTMLFailure(t, "发布记录页主数据失败", rec, http.StatusInternalServerError)
}

type publicationReaderStub struct {
	productcontract.ProductService
	productcontract.ProductPageReader
	publishView *productcontract.PublishRecordList
	publishErr  error
	publishReqs []*productdto.ProductPublishRecordPageReq
}

func (s *publicationReaderStub) ResolveCatalogScope(context.Context, string) (*productcontract.CatalogScope, error) {
	return &productcontract.CatalogScope{ProjectID: "p1", Projects: []projectdto.ProjectResp{{ID: "p1", Name: "工程一"}}}, nil
}
func (s *publicationReaderStub) QueryPublishRecords(_ context.Context, req *productdto.ProductPublishRecordPageReq) (*productcontract.PublishRecordList, error) {
	s.publishReqs = append(s.publishReqs, req)
	return s.publishView, s.publishErr
}
func publishRecordListStub(change func(*productcontract.PublishRecordList)) *productcontract.PublishRecordList {
	r := &productcontract.PublishRecordList{Records: []productdto.PublishRecordRowResp{}, Page: 1, Limit: 20}
	change(r)
	return r
}

func TestProductPublishRecordsWithoutSiteReaderAreReadOnly(t *testing.T) {
	view := publishRecordListStub(func(v *productcontract.PublishRecordList) {
		v.Total = 1
		v.Records = []productdto.PublishRecordRowResp{{
			ProductID: "p1", ProductName: "已有实例", HasInstance: true,
			Langs:       []productdto.PublishRecordLangResp{{SiteID: "s1", InstanceRole: "detail"}},
			DetailSites: []productdto.PublishRecordSiteResp{{ID: "s1", Name: "旧站点"}},
		}}
	})
	reader := &publicationReaderStub{publishView: view}
	rec := publishRecordRequest(t, &ProductHandle{svc: reader, reader: reader}, "/admin/products/publish-records?project=p1")
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, "已有实例") || strings.Contains(body, "旧站点") || strings.Contains(body, "/api/product/detail-template/apply") {
		t.Fatal("缺少站点读取能力时应保留记录，不应用旧站点重发")
	}
}
