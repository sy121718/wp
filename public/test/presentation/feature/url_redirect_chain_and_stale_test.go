package feature

import (
	"context"
	"strings"
	"testing"

	artifactservice "go_wp/internal/module/artifact/service"
	contentdto "go_wp/internal/module/content/dto"
	contentservice "go_wp/internal/module/content/service"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	pagedto "go_wp/internal/module/page/dto"
	pageservice "go_wp/internal/module/page/service"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationservice "go_wp/internal/module/presentation/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	pubcontract "go_wp/internal/module/publication/contract"
	pubservice "go_wp/internal/module/publication/service"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/publish"
	"go_wp/public/test/support"
)

func TestURLRedirectChainFlattensBreaksLoopsAndStalesCollection(t *testing.T) {
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()

	projects := projectservice.NewService(db)
	project, err := projects.Create(ctx, &projectdto.CreateReq{Name: "301 链与列表联动工程"})
	if err != nil {
		t.Fatalf("创建测试工程失败: %v", err)
	}
	fanout := publish.NewFanout()
	contentSvc := contentservice.NewService(db, fanout, nil)
	registry := core.NewEntitySourceRegistry()
	if err := contentSvc.RegisterEntityTypes(registry); err != nil {
		t.Fatalf("注册实体类型失败: %v", err)
	}
	tplSvc := contenttemplateservice.NewService(db, projects, registry)
	pubSvc := pubservice.NewService(db)
	var routes pubcontract.PublicationService = pubSvc

	presSvc := presentationservice.NewService(db, tplSvc, registry, projects, nil, routes, presentationservice.WithPerformanceAudit(support.MobileAudit))
	contentSvc.Link(contentservice.ContentLinkDeps{PublishedLocator: presSvc})
	pageSvc := pageservice.NewService(db, artifactservice.NewService(db), routes, projects, nil, contentSvc, nil, nil, pageservice.WithPerformanceAudit(support.MobileAudit))
	presSvc.Link(presentationservice.PresentationLinkDeps{
		Sites:             projectservice.NewSiteService(db, nil),
		Collections:       contentSvc,
		ActionInvalidator: fanout,
	})
	pageSvc.Link(pageservice.PageLinkDeps{
		Sites:             projectservice.NewSiteService(db, nil),
		ActionInvalidator: fanout,
	})
	fanout.Register(publish.SourceTypePresentation, presSvc)
	fanout.Register(publish.SourceTypePage, pageSvc)

	tplDoc := `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"h1","type":"core.heading","props":{"text":"标题","tag":"h1"},"bindings":{"text":{"field":"article.title"}}}]}`
	if _, err := tplSvc.Create(ctx, &contenttemplatedto.CreateReq{
		ProjectID: project.ID, EntityType: "article", Name: "文章详情", DraftDocument: []byte(tplDoc),
	}); err != nil {
		t.Fatalf("创建模板失败: %v", err)
	}
	article, err := contentSvc.Create(ctx, &contentdto.CreateReq{
		ProjectID: project.ID, EntityType: "article", Slug: "old-slug",
		Data: map[string]any{"title": "文章 A"},
	})
	if err != nil {
		t.Fatalf("创建文章失败: %v", err)
	}
	siteID := defaultSiteIDForProject(t, db, project.ID)
	inst, err := presSvc.CreateInstance(ctx, &presentationdto.CreateInstanceReq{
		ProjectID: project.ID, SiteID: siteID, EntityType: "article", EntityID: article.ID, URLPath: "/p-a",
	})
	if err != nil {
		t.Fatalf("创建详情实例失败: %v", err)
	}

	// 创建一个含 article collectionLoop 的页面并构建发布，用于验证改 URL 会触发列表页 stale。
	listDoc := `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"articles","type":"core.articleList","props":{"collectionSource":"content:article"}},{"id":"loop1","type":"core.collectionLoop","props":{"source":"content:article","columns":2,"limit":4},"children":[{"id":"card-h","type":"core.heading","props":{"text":"篇","tag":"h3"},"bindings":{"text":{"field":"article.title"}}}]}]}`
	listPage, err := pageSvc.Create(ctx, &pagedto.CreateReq{
		ProjectID: project.ID, SiteID: siteID, Kind: "archive", ContentTargetType: "none", DraftPath: "/articles-hub", DraftDocument: []byte(listDoc),
	})
	if err != nil {
		t.Fatalf("创建列表页失败: %v", err)
	}
	pubStore := sitePublicationStore(t, siteID)
	publishList := func(want string) {
		t.Helper()
		if _, err := pageSvc.Build(ctx, &pagedto.BuildReq{ID: listPage.ID, ExpectedVersion: listPage.DraftVersion}); err != nil {
			t.Fatalf("构建列表页失败: %v", err)
		}
		if _, err := pageSvc.Publish(ctx, &pagedto.PublishReq{ID: listPage.ID}); err != nil {
			t.Fatalf("发布列表页失败: %v", err)
		}

		a, _, err := pubStore.ActiveArtifact(&publish.LocalStore{Root: publish.DefaultArtifactRoot()}, "/articles-hub")
		if err != nil || a == nil {
			t.Fatalf("读取已激活列表页失败 %v", err)
		}
		html := string(a.Entries["index.html"])
		if !strings.Contains(html, `href="`+want+`"`) || strings.Contains(html, `href="/old-slug"`) {
			t.Fatalf("列表产物没有使用当前详情路径 %q", want)
		}
	}
	publishList("/p-a")

	// 1. /p-a -> /p-b (保留 301)
	if _, err := presSvc.UpdateURL(ctx, &presentationdto.UpdateURLReq{
		ProjectID: project.ID, ID: inst.ID, NewPath: "/p-b", WithRedirect: true,
	}); err != nil {
		t.Fatalf("第一次改 URL (/p-a -> /p-b) 失败: %v", err)
	}

	assertRedirect := func(from, wantTarget string) {
		t.Helper()
		st, ierr := pubStore.Inspect(from)
		if ierr != nil || st == nil || st.Kind != publish.PublicationRedirect || st.Redirect == nil {
			t.Fatalf("路径 %s 应为 301 重定向，实际 %+v, err=%v", from, st, ierr)
		}
		if st.Redirect.TargetPath != wantTarget {
			t.Fatalf("路径 %s 301 目标 = %q，期望直达 %q（多跳链未压平）", from, st.Redirect.TargetPath, wantTarget)
		}
	}
	assertActivePage := func(p string) {
		t.Helper()
		st, ierr := pubStore.Inspect(p)
		if ierr != nil || st == nil || st.Kind != publish.PublicationPage {
			t.Fatalf("路径 %s 应为活跃 200 页面，实际 %+v, err=%v", p, st, ierr)
		}
	}

	assertRedirect("/p-a", "/p-b")
	assertActivePage("/p-b")

	// 验证 URL 变更把依赖 article 集合的列表页标记为 stale。
	var pageStale bool
	if err := db.Table("pages").Select("stale").Where("id = ?", listPage.ID).Scan(&pageStale).Error; err != nil {
		t.Fatal(err)
	}
	if !pageStale {
		t.Fatal("文章详情页 URL 修改后，引用 content:article 的列表页必须被标记为 stale")
	}

	publishList("/p-b")

	// 2. /p-b -> /p-c (保留 301)：/p-a 必须被压平直接跳向 /p-c，而不是 /p-a -> /p-b -> /p-c。
	if _, err := presSvc.UpdateURL(ctx, &presentationdto.UpdateURLReq{
		ProjectID: project.ID, ID: inst.ID, NewPath: "/p-c", WithRedirect: true,
	}); err != nil {
		t.Fatalf("第二次改 URL (/p-b -> /p-c) 失败: %v", err)
	}
	assertRedirect("/p-a", "/p-c")
	assertRedirect("/p-b", "/p-c")
	assertActivePage("/p-c")

	// 3. 切回历史路径 /p-a (仍带 WithRedirect=true)：/p-a 恢复 200 实体页，/p-b 与 /p-c 指向 /p-a，零环路。
	if _, err := presSvc.UpdateURL(ctx, &presentationdto.UpdateURLReq{
		ProjectID: project.ID, ID: inst.ID, NewPath: "/p-a", WithRedirect: true,
	}); err != nil {
		t.Fatalf("切回历史路径 (/p-c -> /p-a) 失败: %v", err)
	}
	assertActivePage("/p-a")
	assertRedirect("/p-b", "/p-a")
	assertRedirect("/p-c", "/p-a")
}
