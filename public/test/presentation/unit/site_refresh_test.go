package unit

import (
	"context"
	"errors"
	"testing"

	artifactservice "go_wp/internal/module/artifact/service"
	builddto "go_wp/internal/module/build/dto"
	pagedto "go_wp/internal/module/page/dto"
	pageservice "go_wp/internal/module/page/service"
	presentationservice "go_wp/internal/module/presentation/service"
	projectdto "go_wp/internal/module/project/dto"
	projecthttp "go_wp/internal/module/project/http"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/public/test/support"
)

type failedInstanceQueue struct{ err error }

func (q failedInstanceQueue) EnqueuePresentationBuilds(context.Context, [][2]string) (int, error) {
	return 0, q.err
}

func (q failedInstanceQueue) EnqueuePresentationBuild(context.Context, string, string) error {
	return q.err
}

func TestAppearanceRefreshScopeAndRollback(t *testing.T) {
	f := newPresFixture(t)
	f.createTemplate(t)
	ctx := t.Context()
	projects := projectservice.NewService(f.db)
	sites := projectservice.NewSiteService(f.db, nil)
	queue := f.buildService()
	pages := pageservice.NewService(f.db, artifactservice.NewService(f.db), f.routes, projects, nil, nil, nil, nil, pageservice.WithPerformanceAudit(support.MobileAudit))
	pages.Link(pageservice.PageLinkDeps{Sites: sites, BuildQueue: queue})
	m := projecthttp.ProjectModule{Service: projects, Sites: sites}
	m.Link(projecthttp.ProjectDeps{Pages: pages, Presentations: f.pres})
	create := func(siteID, slug string) (string, string) {
		t.Helper()
		local := *f
		local.siteID = siteID
		_, instanceID := mkArticle(t, &local, slug, slug, "/article/"+slug)
		page, err := pages.Create(ctx, &pagedto.CreateReq{ProjectID: f.projectID, SiteID: siteID, Kind: "home", ContentTargetType: "none", DraftPath: "/" + slug, DraftDocument: []byte(`{"settings":{"layout":{"mode":"full"}},"root":[]}`)})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = pages.Build(ctx, &pagedto.BuildReq{ID: page.ID}); err != nil {
			t.Fatal(err)
		}
		if _, err = pages.Publish(ctx, &pagedto.PublishReq{ID: page.ID}); err != nil {
			t.Fatal(err)
		}
		return page.ID, instanceID
	}
	pageID, instanceID := create(f.siteID, "first")
	sibling := support.ActivateBrowserSite(t, f.db, f.projectID, "sibling.example.test")
	create(sibling, "second")
	site, err := sites.GetSite(ctx, f.projectID, f.siteID)
	if err != nil {
		t.Fatal(err)
	}
	req := &projectdto.SiteAppearanceApplyReq{ProjectID: f.projectID, SiteID: f.siteID, ExpectedVersion: site.ConfigVersion, Appearance: []byte(`{"colors":{"primary":"#112233"}}`)}
	jobs := func() []*builddto.Job {
		t.Helper()
		rows, err := queue.List(ctx, &builddto.ListReq{ProjectID: f.projectID})
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	failure := errors.New("展示实例入队失败")
	f.pres.Link(presentationservice.PresentationLinkDeps{BuildQueue: failedInstanceQueue{failure}})
	if _, err = sites.ApplyAppearance(ctx, req); !errors.Is(err, failure) {
		t.Fatalf("未回传入队故障 %v", err)
	}
	if got := jobs(); len(got) != 0 {
		t.Fatalf("失败后残留任务 %+v", got)
	}
	after, err := sites.GetSite(ctx, f.projectID, f.siteID)
	if err != nil || after.ConfigVersion != site.ConfigVersion || string(after.Appearance) != string(site.Appearance) {
		t.Fatalf("站点外观未回滚 %+v %v", after, err)
	}
	f.pres.Link(presentationservice.PresentationLinkDeps{BuildQueue: queue})
	if _, err = sites.ApplyAppearance(ctx, req); err != nil {
		t.Fatal(err)
	}
	rows := jobs()
	want := map[string]bool{pageID: true, instanceID: true}
	for _, job := range rows {
		if !want[job.SourceID] || job.ProjectID != f.projectID {
			t.Fatalf("重建范围错误或重复入队 %+v", job)
		}
		delete(want, job.SourceID)
	}
	if len(want) != 0 {
		t.Fatalf("缺少重建任务 %v", want)
	}
}
