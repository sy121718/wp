package unit

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	contentdto "go_wp/internal/module/content/dto"
	contentservice "go_wp/internal/module/content/service"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationmodel "go_wp/internal/module/presentation/model"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/publish"
)

func TestSiteArticleCollectionActivePaths(t *testing.T) {
	f := newPresFixture(t)
	f.createTemplate(t)
	ctx := t.Context()
	svc := contentservice.NewService(f.db, nil, nil)
	svc.Link(contentservice.ContentLinkDeps{PublishedLocator: f.pres})
	create := func(slug string, published bool) string {
		t.Helper()
		entity, err := f.content.Create(ctx, &contentdto.CreateReq{ProjectID: f.projectID, EntityType: "article", Slug: slug, Data: map[string]any{"title": slug}})
		if err != nil {
			t.Fatal(err)
		}
		if !published {
			return entity.ID
		}
		_, err = f.pres.CreateInstance(ctx, &presentationdto.CreateInstanceReq{ProjectID: f.projectID, SiteID: f.siteID, EntityType: "article", EntityID: entity.ID, URLPath: "/real/" + slug})
		if err != nil {
			t.Fatal(err)
		}
		return entity.ID
	}
	first := create("first", true)
	removed := create("removed", true)
	second := create("second", true)
	for i := range 17 {
		create("draft-"+strings.Repeat("z", i+1), false)
	}
	rows, err := presentationmodel.NewModel(f.db).ListInstancesBySite(ctx, f.projectID, f.siteID, "article")
	if err != nil || len(rows) != 3 {
		t.Fatalf("实例 %v %v", len(rows), err)
	}
	pubs, err := presentationmodel.NewModel(f.db).ListPublications(ctx, rows[0].ID)
	if err != nil || len(pubs) == 0 {
		t.Fatalf("发布记录 %v %v", pubs, err)
	}
	lang := pubs[0].Lang
	pub, err := publish.PublicationStoreForSpace(publish.ActiveRoot(), f.siteID)
	if err != nil {
		t.Fatal(err)
	}
	active, err := f.pres.PublishedSiteEntityPaths(ctx, f.projectID, f.siteID, "article", lang, []string{first, second, removed, first, "invalid"})
	if err != nil || len(active) != 3 || !strings.HasSuffix(active[first], "/real/first") {
		t.Fatalf("有效路径 %v %v", active, err)
	}
	if err = pub.Deactivate(active[removed]); err != nil {
		t.Fatal(err)
	}
	other, err := projectservice.NewSiteService(f.db, nil).CreateSite(ctx, &projectdto.SiteCreateReq{ProjectID: f.projectID, Code: "other", Name: "站点乙", PrimaryDomain: "article-other.example"})
	if err != nil {
		t.Fatal(err)
	}
	for _, scope := range [][3]string{{uuid.NewString(), f.siteID, lang}, {f.projectID, other.ID, lang}, {f.projectID, f.siteID, "missing-language"}} {
		got, err := f.pres.PublishedSiteEntityPaths(ctx, scope[0], scope[1], "article", scope[2], []string{first, second})
		if err != nil || len(got) != 0 {
			t.Fatalf("越界路径 %v %v", got, err)
		}
	}
	query := func(siteID string, offset, scan int) core.CollectionPage {
		t.Helper()
		build := core.WithBuildSiteID(core.WithBuildProjectID(core.WithBuildLang(ctx, lang), f.projectID), siteID)
		page, err := svc.ResolveCollectionPage(build, "content:article", core.CollectionQuery{Limit: 1, Offset: offset, ScanOffset: scan})
		if err != nil {
			t.Fatal(err)
		}
		return page
	}
	page := query(f.siteID, 0, 0)
	if len(page.Items) != 1 || page.Items[0]["url"] != active[second] || page.ScanOffset <= 16 {
		t.Fatalf("首批未穿过未发布项 %+v", page)
	}
	for _, scan := range []int{page.ScanOffset, 0} {
		next := query(f.siteID, 1, scan)
		if len(next.Items) != 1 || next.Items[0]["url"] != active[first] || next.Total != 2 {
			t.Fatalf("分页错误 %+v", next)
		}
	}
	if empty := query(other.ID, 0, 0); len(empty.Items) != 0 || empty.Total != 0 {
		t.Fatalf("他站文章泄露 %+v", empty)
	}
}
