package feature

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	contenthttp "go_wp/internal/module/content/http"
	contentservice "go_wp/internal/module/content/service"
	masterdataservice "go_wp/internal/module/masterdata/service"
	presentationmodel "go_wp/internal/module/presentation/model"
	presentationservice "go_wp/internal/module/presentation/service"
	productservice "go_wp/internal/module/product/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/internal/routers"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
	"gorm.io/gorm"
)

type searchSiteHosts map[string]projectdto.HostBinding

func (h searchSiteHosts) ResolveHost(host string) (projectdto.HostBinding, bool) {
	b, ok := h[strings.Split(host, ":")[0]]
	return b, ok
}

// TestPublicSearchHostSiteIsolation 使用真实内容/商品查询与发布记录，Host中间件决定范围。
func TestPublicSearchHostSiteIsolation(t *testing.T) {
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	db := support.NewMigratedPGTestDB(t)
	projects := projectservice.NewService(db)
	project, err := projects.Create(t.Context(), &projectdto.CreateReq{Name: "公开搜索同工程两站"})
	if err != nil {
		t.Fatal(err)
	}
	siteA := uuid.NewString()
	siteB := uuid.NewString()
	for _, x := range []struct{ id, code string }{{siteA, "search-a"}, {siteB, "search-b"}} {
		if err := db.Exec(`INSERT INTO sites(id,project_id,code,name,status) VALUES(?,?,?,?,'draft')`, x.id, project.ID, x.code, x.code).Error; err != nil {
			t.Fatal(err)
		}
	}
	contents := contentservice.NewService(db, nil, nil)
	contents.Link(contentservice.ContentLinkDeps{Projects: projects})
	products := productservice.NewService(db, projects, masterdataservice.NewService(db, projects), nil)
	pres := presentationservice.NewService(db, nil, nil, projects, nil, nil)
	svc := contentservice.NewPublicSearchService(contents, products, pres)
	m := presentationmodel.NewModel(db)
	templateID, versionID := uuid.NewString(), uuid.NewString()
	if err := db.Exec(`INSERT INTO content_templates(id,project_id,name,entity_type,draft_document,create_time,update_time) VALUES(?,?,'搜索夹具','article','{}',now(),now())`, templateID, project.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO content_template_versions(id,template_id,version,document,source_hash,created_by,create_time) VALUES(?,?,1,'{}','search',?,now())`, versionID, templateID, project.ID).Error; err != nil {
		t.Fatal(err)
	}
	publish := func(site, kind, id, path string) {
		t.Helper()
		now := time.Now().UTC()
		instance, snapshot, artifact := uuid.NewString(), uuid.NewString(), uuid.NewString()
		if err := m.CreateInstance(t.Context(), &presentationmodel.InstanceEntity{ID: instance, ProjectID: project.ID, SiteID: site, EntityType: kind, EntityID: id, InstanceRole: presentationmodel.InstanceRoleDetail, URLPath: path, TemplateID: templateID, CreatedAt: now, UpdatedAt: now}); err != nil {
			t.Fatal(err)
		}
		if err := rls.InProjectScope(t.Context(), db, project.ID, func(tx *gorm.DB) error {
			if err := m.CreateSnapshotTx(tx, &presentationmodel.SnapshotEntity{ID: snapshot, PresentationInstanceID: instance, SourceTemplateVersionID: versionID, SourceEntityRevisionID: id, Document: json.RawMessage(`{}`), CreatedAt: now}); err != nil {
				return err
			}
			return m.CreateArtifactTx(tx, &presentationmodel.ArtifactEntity{ID: artifact, PresentationInstanceID: instance, SnapshotID: snapshot, Version: 1, Lang: "zh-CN", ArtifactHash: artifact, Manifest: json.RawMessage(`{}`), PayloadState: "available", CreatedBy: project.ID, CreatedAt: now})
		}); err != nil {
			t.Fatal(err)
		}
		if err := m.MarkPublishedLang(t.Context(), presentationmodel.PublicationRecord{PresentationID: instance, Lang: "zh-CN", ActivePath: path, ArtifactID: artifact, ArtifactHash: artifact, PublishedAt: now}); err != nil {
			t.Fatal(err)
		}
	}
	shared, err := contents.Create(t.Context(), &contentdto.CreateReq{ProjectID: project.ID, EntityType: "article", Slug: "shared-search", Data: map[string]any{"title": "共用文章"}})
	if err != nil {
		t.Fatal(err)
	}
	publish(siteA, "article", shared.ID, "/a/shared")
	publish(siteB, "article", shared.ID, "/b/shared")
	for _, x := range []struct{ site, path string }{{siteA, "/a/shared"}, {siteB, "/b/shared"}} {
		paths, err := pres.PublishedEntityIndex(t.Context(), project.ID, x.site, "article", "zh-CN")
		if err != nil || paths[shared.ID] != x.path {
			t.Fatalf("同一实体应使用本站路径: %v %v", paths, err)
		}
	}

	want := map[string]contentcontract.PublicSearchData{}
	for _, x := range []struct{ host, site, tag string }{{"a.search.test", siteA, "a"}, {"b.search.test", siteB, "b"}} {
		article, err := contents.Create(t.Context(), &contentdto.CreateReq{ProjectID: project.ID, EntityType: "article", Slug: "search-" + x.tag, Data: map[string]any{"title": "同词文章" + x.tag, "excerpt": "摘要"}})
		if err != nil {
			t.Fatal(err)
		}
		product := uuid.NewString()
		if err := db.Exec(`INSERT INTO products(id,project_id,name,slug,status) VALUES(?,?,?,?,'published')`, product, project.ID, "同词商品"+x.tag, "search-"+x.tag).Error; err != nil {
			t.Fatal(err)
		}
		publish(x.site, "article", article.ID, "/"+x.tag+"/article")
		publish(x.site, "product", product, "/"+x.tag+"/product")
		want[x.host] = contentcontract.PublicSearchData{Articles: []contentcontract.PublicArticleHit{{ID: article.ID}}, Products: []contentcontract.PublicProductHit{{ID: product}}}
	}
	// 存在但没有发布记录的实体不能混入任意站点。
	if _, err := contents.Create(t.Context(), &contentdto.CreateReq{ProjectID: project.ID, EntityType: "article", Slug: "search-unpublished", Data: map[string]any{"title": "同词未发布"}}); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO products(project_id,name,slug,status) VALUES(?,'同词无详情','search-unpublished','published')`, project.ID).Error; err != nil {
		t.Fatal(err)
	}
	// 别站/无详情候选超过单次上限，本站已发布商品仍须被找到。
	for i := 0; i < 21; i++ {
		if err := db.Exec(`INSERT INTO products(project_id,name,slug,status,update_time) VALUES(?,'同词异站候选',?,'published',now()+interval '1 minute')`, project.ID, uuid.NewString()).Error; err != nil {
			t.Fatal(err)
		}
	}

	// 后台工程汇总仍保留两站；不会因访客修复而改成默认站点。
	for _, kind := range []string{"article", "product"} {
		paths, err := pres.PublishedEntityIndex(t.Context(), project.ID, "", kind, "zh-CN")
		expected := 2
		if kind == "article" {
			expected = 3
		}
		if err != nil || len(paths) != expected {
			t.Fatalf("后台工程汇总语义改变: kind=%s paths=%v err=%v", kind, paths, err)
		}
	}

	r := web.New(nil)
	view.InstallOnRouter(r)
	r.Use(routers.HostContextMiddleware(searchSiteHosts{"a.search.test": {ProjectID: project.ID, SiteID: siteA, PublicationSpace: siteA}, "b.search.test": {ProjectID: project.ID, SiteID: siteB, PublicationSpace: siteB}}))
	r.Scene("content").JSON().GET("/api/site/search", contenthttp.NewContentPublicHandle(svc.PublicSearch).Search)
	for host, expected := range want {
		t.Run(host, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "http://"+host+"/api/site/search?q=同词&lang=zh-CN&siteId="+siteB, nil)
			r.ServeHTTP(rec, req)
			var body struct {
				Code int                              `json:"code"`
				Data contentcontract.PublicSearchData `json:"data"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if rec.Code != 200 || body.Code != 200 || len(body.Data.Articles) != 1 || len(body.Data.Products) != 1 || body.Data.Articles[0].ID != expected.Articles[0].ID || body.Data.Products[0].ID != expected.Products[0].ID {
				t.Fatalf("Host必须限定本站文章及商品，不能接受访客siteId: status=%d body=%s", rec.Code, rec.Body.String())
			}
			t.Logf("Host=%s 本站文章=%s 商品=%s", host, body.Data.Articles[0].URL, body.Data.Products[0].URL)
		})
	}
	for _, x := range []struct {
		host, query string
		status      int
	}{{"a.search.test", "&projectId=" + uuid.NewString(), 403}, {"unknown.search.test", "", 404}} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest("GET", "http://"+x.host+"/api/site/search?q=同词"+x.query, nil))
		if rec.Code != x.status {
			t.Fatalf("越权/未知Host状态: %d %s", rec.Code, rec.Body.String())
		}
	}
	noScope := web.New(nil)
	view.InstallOnRouter(noScope)
	noScope.Scene("content").JSON().GET("/api/site/search", contenthttp.NewContentPublicHandle(svc.PublicSearch).Search)
	rec := httptest.NewRecorder()
	noScope.ServeHTTP(rec, httptest.NewRequest("GET", "/api/site/search?q=同词&projectId="+project.ID, nil))
	if rec.Code != 403 {
		t.Fatalf("无可信Host不得退回访客project: %d %s", rec.Code, rec.Body.String())
	}

	runPublicSearchSiteBrowser(t, r, project.ID, siteB)

}
