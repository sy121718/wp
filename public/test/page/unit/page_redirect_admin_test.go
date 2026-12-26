package unit

import (
	"context"
	"errors"
	pageservice "go_wp/internal/module/page/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"testing"

	pagedto "go_wp/internal/module/page/dto"
	pageenums "go_wp/internal/module/page/enums"
	publish "go_wp/pkg/publish"
)

func TestRedirectAdminCreateListDelete(t *testing.T) {
	db, svc, _, projectID := newPageService(t)
	ctx := context.Background()
	page := createPage(t, svc, projectID, "/landing", headingDocument)
	buildAndPublish(t, svc, page.ID)

	created, err := svc.CreateRedirect(ctx, &pagedto.RedirectCreateReq{
		ProjectID: projectID, SourcePath: "/promo/spring", TargetPath: "/landing",
	})
	if err != nil {
		t.Fatalf("新增重定向失败: %v", err)
	}
	if !created.Effective || created.TargetPath != "/landing" || created.StatusCode != 301 {
		t.Fatalf("新增结果错误: %+v", created)
	}
	if created.OwnerKind != "page" {
		t.Fatalf("归属者应为目标页面: %+v", created)
	}

	if got := activeRedirectTarget(t, "spaces/"+defaultSiteIDOf(t, projectID)+"/promo/spring"); got != "/landing" {
		t.Fatalf("访问面 301 应指向 /landing: %q", got)
	}
	if kind := routeKind(t, db, projectID, "/promo/spring"); kind != "redirect" {
		t.Fatalf("路由行应为 redirect: %s", kind)
	}

	res, err := svc.ListRedirects(ctx, &pagedto.RedirectListReq{ProjectID: projectID})
	if err != nil {
		t.Fatalf("列出重定向失败: %v", err)
	}
	if res.Total != 1 || res.EffectiveCount != 1 || len(res.Items) != 1 {
		t.Fatalf("列表统计错误: %+v", res)
	}
	if res.Items[0].SourcePath != "/promo/spring" || res.Items[0].TargetPath != "/landing" ||
		res.Items[0].MultiHop || res.Items[0].Loop || res.Items[0].UpdatedAt == "" {
		t.Fatalf("列表条目错误: %+v", res.Items[0])
	}
	if res.ProjectID != projectID {
		t.Fatalf("工程上下文错误: %+v", res)
	}
	foundProj := false
	for _, p := range res.Projects {
		if p.ID == projectID {
			foundProj = true
			break
		}
	}
	if !foundProj {
		t.Fatalf("工程列表中缺少当前工程 %s: %+v", projectID, res.Projects)
	}

	if err = svc.DeleteRedirect(ctx, &pagedto.RedirectDeleteReq{ProjectID: projectID, Path: "/promo/spring"}); err != nil {
		t.Fatalf("删除重定向失败: %v", err)
	}
	if kind := routeKind(t, db, projectID, "/promo/spring"); kind != "" {
		t.Fatalf("删除后路由行应消失: %s", kind)
	}
	if kind := activeKind(t, "spaces/"+defaultSiteIDOf(t, projectID)+"/promo/spring"); kind != "none" {
		t.Fatalf("删除后访问面激活应解除: %s", kind)
	}
	after, err := svc.ListRedirects(ctx, &pagedto.RedirectListReq{ProjectID: projectID})
	if err != nil || after.Total != 0 {
		t.Fatalf("删除后列表应为空: %+v err=%v", after, err)
	}

	if _, err = svc.CreateRedirect(ctx, &pagedto.RedirectCreateReq{
		ProjectID: projectID, SourcePath: "/promo/spring", TargetPath: "/landing",
	}); err != nil {
		t.Fatalf("删除后应可重新占用该源路径: %v", err)
	}

	if err = svc.DeleteRedirect(ctx, &pagedto.RedirectDeleteReq{ProjectID: projectID, Path: "/nope"}); err == nil ||
		err.Error() != pageenums.ErrRedirectNotFound {
		t.Fatalf("删除不存在的重定向应报 %q: %v", pageenums.ErrRedirectNotFound, err)
	}
}

func TestRedirectAdminCreateValidation(t *testing.T) {
	db, svc, _, projectID := newPageService(t)
	ctx := context.Background()
	for _, p := range []string{"/alpha", "/beta"} {
		page := createPage(t, svc, projectID, p, headingDocument)
		buildAndPublish(t, svc, page.ID)
	}

	if _, err := svc.CreateRedirect(ctx, &pagedto.RedirectCreateReq{
		ProjectID: projectID, SourcePath: "/loop", TargetPath: "/loop",
	}); err == nil || err.Error() != pageenums.ErrRedirectLoop {
		t.Fatalf("自环应报 %q: %v", pageenums.ErrRedirectLoop, err)
	}

	if _, err := svc.CreateRedirect(ctx, &pagedto.RedirectCreateReq{
		ProjectID: projectID, SourcePath: "/ghost", TargetPath: "javascript:alert(1)",
	}); err == nil || err.Error() != pageenums.ErrInvalidPath {
		t.Fatalf("非法目标应报 %q: %v", pageenums.ErrInvalidPath, err)
	}

	if _, err := svc.CreateRedirect(ctx, &pagedto.RedirectCreateReq{
		ProjectID: projectID, SourcePath: "/alpha", TargetPath: "/beta",
	}); err == nil || err.Error() != pageenums.ErrRedirectOccupied {
		t.Fatalf("源被占用应报 %q: %v", pageenums.ErrRedirectOccupied, err)
	}

	if _, err := svc.CreateRedirect(ctx, &pagedto.RedirectCreateReq{SourcePath: "/a", TargetPath: "/beta"}); err == nil ||
		err.Error() != pageenums.ErrInvalidParam {
		t.Fatalf("空工程应报 %q: %v", pageenums.ErrInvalidParam, err)
	}

	for _, p := range []string{"/loop", "/ghost"} {
		if kind := routeKind(t, db, projectID, p); kind != "" {
			t.Fatalf("失败的新增不应留下路由行 %s: %s", p, kind)
		}
		if kind := activeKind(t, "spaces/"+defaultSiteIDOf(t, projectID)+p); kind != "none" {
			t.Fatalf("失败的新增不应留下激活链接 %s: %s", p, kind)
		}
	}
}

func TestRedirectAdminDetectsLoop(t *testing.T) {
	_, svc, _, projectID := newPageService(t)
	ctx := context.Background()
	page := createPage(t, svc, projectID, "/alpha", headingDocument)
	buildAndPublish(t, svc, page.ID)

	if _, err := svc.CreateRedirect(ctx, &pagedto.RedirectCreateReq{
		ProjectID: projectID, SourcePath: "/ring", TargetPath: "/alpha",
	}); err != nil {
		t.Fatalf("新增重定向失败: %v", err)
	}

	forceRedirectTarget(t, defaultSiteIDOf(t, projectID), "/ring", "/ring")

	res, err := svc.ListRedirects(ctx, &pagedto.RedirectListReq{ProjectID: projectID})
	if err != nil {
		t.Fatalf("列出重定向失败: %v", err)
	}
	if len(res.Items) != 1 || !res.Items[0].Loop || res.LoopCount != 1 {
		t.Fatalf("自环条目应标记成环: %+v", res)
	}
	if res.Items[0].MultiHop {
		t.Fatalf("成环不该同时标成多跳: %+v", res.Items[0])
	}
	if _, err = svc.MergeRedirectChain(ctx, &pagedto.RedirectMergeReq{ProjectID: projectID, Path: "/ring"}); err == nil ||
		err.Error() != pageenums.ErrRedirectLoop {
		t.Fatalf("合并成环链应报 %q: %v", pageenums.ErrRedirectLoop, err)
	}
}

func TestRedirectAdminMultiHopChainMerged(t *testing.T) {
	db, svc, _, projectID := newPageService(t)
	ctx := context.Background()
	page := createPage(t, svc, projectID, "/chain-a", headingDocument)
	buildAndPublish(t, svc, page.ID)

	if _, err := svc.UpdateURL(ctx, &pagedto.UpdateURLReq{ID: page.ID, NewPath: "/chain-b", WithRedirect: true}); err != nil {
		t.Fatalf("第一次改 URL 失败: %v", err)
	}
	if _, err := svc.UpdateURL(ctx, &pagedto.UpdateURLReq{ID: page.ID, NewPath: "/chain-c", WithRedirect: true}); err != nil {
		t.Fatalf("第二次改 URL 失败: %v", err)
	}
	// UpdateURL 默认会自动直达新终点；手工把 /chain-a 改回指向 /chain-b 以模拟多跳链供合并检查。
	forceRedirectTarget(t, defaultSiteIDOf(t, projectID), "/chain-a", "/chain-b")
	if got := activeRedirectTarget(t, "spaces/"+defaultSiteIDOf(t, projectID)+"/chain-a"); got != "/chain-b" {
		t.Fatalf("第一条应指向中间路径: %q", got)
	}

	res, err := svc.ListRedirects(ctx, &pagedto.RedirectListReq{ProjectID: projectID})
	if err != nil {
		t.Fatalf("列出重定向失败: %v", err)
	}
	if res.Total != 2 || res.MultiHopCount != 1 {
		t.Fatalf("应检出 1 条多跳链: %+v", res)
	}
	var head *pagedto.RedirectItemResp
	for i := range res.Items {
		if res.Items[i].SourcePath == "/chain-a" {
			head = &res.Items[i]
		}
	}
	if head == nil || !head.MultiHop || head.FinalPath != "/chain-c" || head.TargetPath != "/chain-b" {
		t.Fatalf("链首条目错误: %+v", head)
	}

	merged, err := svc.MergeRedirectChain(ctx, &pagedto.RedirectMergeReq{ProjectID: projectID, Path: "/chain-a"})
	if err != nil {
		t.Fatalf("合并链失败: %v", err)
	}
	if merged.TargetPath != "/chain-c" || merged.MultiHop {
		t.Fatalf("合并结果错误: %+v", merged)
	}
	if got := activeRedirectTarget(t, "spaces/"+defaultSiteIDOf(t, projectID)+"/chain-a"); got != "/chain-c" {
		t.Fatalf("合并后应直达链尾: %q", got)
	}

	if kind := routeKind(t, db, projectID, "/chain-b"); kind != "redirect" {
		t.Fatalf("中间路径仍是重定向行: %s", kind)
	}
	after, err := svc.ListRedirects(ctx, &pagedto.RedirectListReq{ProjectID: projectID})
	if err != nil || after.MultiHopCount != 0 {
		t.Fatalf("合并后不应再有多跳: %+v err=%v", after, err)
	}

	if _, err = svc.MergeRedirectChain(ctx, &pagedto.RedirectMergeReq{ProjectID: projectID, Path: "/chain-a"}); err != nil {
		t.Fatalf("重复合并应幂等: %v", err)
	}
}

func forceRedirectTarget(t *testing.T, siteID, path, target string) {
	t.Helper()
	store := &publish.LocalStore{Root: publish.DefaultArtifactRoot()}
	pub, err := publish.PublicationStoreForSpace(publish.ActiveRoot(), siteID)
	if err != nil {
		t.Fatal(err)
	}
	ra, err := publish.NewRedirectArtifact(target, 301)
	if err != nil {
		t.Fatalf("构造重定向产物失败: %v", err)
	}
	loc, err := store.PutRedirect(ra)
	if err != nil {
		t.Fatalf("写入重定向产物失败: %v", err)
	}
	if err := pub.Activate(path, loc); err != nil {
		t.Fatalf("激活重定向失败: %v", err)
	}
}

func TestRedirectAdminRootExternal302UpdateAndToggle(t *testing.T) {
	_, svc, _, projectID := newPageService(t)
	ctx := context.Background()

	rootItem, err := svc.CreateRedirect(ctx, &pagedto.RedirectCreateReq{
		ProjectID: projectID, SiteID: defaultSiteIDOf(t, projectID), SourcePath: "/go-home", TargetPath: "/", StatusCode: 302,
	})
	if err != nil {
		t.Fatalf("创建指向根路径的重定向失败: %v", err)
	}
	if rootItem.TargetPath != "/" || rootItem.StatusCode != 302 || !rootItem.Effective || !rootItem.Enabled {
		t.Fatalf("根路径 302 返回异常: %+v", rootItem)
	}

	extItem, err := svc.CreateRedirect(ctx, &pagedto.RedirectCreateReq{
		ProjectID: projectID, SiteID: defaultSiteIDOf(t, projectID), SourcePath: "/go-ext", TargetPath: "https://example.com/docs", StatusCode: 301,
	})
	if err != nil {
		t.Fatalf("创建外链重定向失败: %v", err)
	}
	if !extItem.External || extItem.TargetPath != "https://example.com/docs" {
		t.Fatalf("外链重定向返回异常: %+v", extItem)
	}

	updated, err := svc.UpdateRedirect(ctx, &pagedto.RedirectUpdateReq{
		ProjectID: projectID, SiteID: defaultSiteIDOf(t, projectID), OldSourcePath: "/go-ext", SourcePath: "/go-ext-v2",
		TargetPath: "https://example.org/", StatusCode: 302, Enabled: "1",
	})
	if err != nil {
		t.Fatalf("更新重定向失败: %v", err)
	}
	if updated.SourcePath != "/go-ext-v2" || updated.StatusCode != 302 || updated.TargetPath != "https://example.org/" {
		t.Fatalf("更新重定向字段异常: %+v", updated)
	}

	toggled, err := svc.ToggleRedirect(ctx, &pagedto.RedirectToggleReq{
		ProjectID: projectID, SiteID: defaultSiteIDOf(t, projectID), Path: "/go-ext-v2", Enabled: "0",
	})
	if err != nil {
		t.Fatalf("停用重定向失败: %v", err)
	}
	if toggled.Enabled || toggled.Effective || toggled.NextEnabled != "1" {
		t.Fatalf("停用后不应仍生效: %+v", toggled)
	}
	if kind := activeKind(t, "spaces/"+defaultSiteIDOf(t, projectID)+"/go-ext-v2"); kind != "none" {
		t.Fatalf("停用后访问面链接应下线，实际: %s", kind)
	}

	reEnabled, err := svc.ToggleRedirect(ctx, &pagedto.RedirectToggleReq{
		ProjectID: projectID, SiteID: defaultSiteIDOf(t, projectID), Path: "/go-ext-v2", Enabled: "1",
	})
	if err != nil {
		t.Fatalf("重新启用重定向失败: %v", err)
	}
	if !reEnabled.Enabled || !reEnabled.Effective || reEnabled.NextEnabled != "0" {
		t.Fatalf("重新启用后应恢复生效: %+v", reEnabled)
	}
	if got := activeRedirectTarget(t, "spaces/"+defaultSiteIDOf(t, projectID)+"/go-ext-v2"); got != "https://example.org/" {
		t.Fatalf("重新启用后目标不符: %q", got)
	}
}

func TestRedirectAdminTwoSitesRequireScope(t *testing.T) {
	db, svc, _, projectID := newPageService(t)
	ctx := context.Background()
	siteA := defaultSiteIDOf(t, projectID)
	b, err := projectservice.NewSiteService(db, nil).CreateSite(ctx, &projectdto.SiteCreateReq{
		ProjectID: projectID, Code: "redirect-b", Name: "站点B", PrimaryDomain: "redirect-b.example", DefaultLang: "zh-CN", EnabledLangs: []string{"zh-CN"},
	})
	if err != nil {
		t.Fatal(err)
	}
	const source = "/old"
	for id, target := range map[string]string{siteA: "https://example.org/a", b.ID: "https://example.org/b"} {
		if _, err := svc.CreateRedirect(ctx, &pagedto.RedirectCreateReq{ProjectID: projectID, SiteID: id, SourcePath: source, TargetPath: target, Enabled: "1"}); err != nil {
			t.Fatal(err)
		}
	}
	check := func(name string, err error) {
		t.Helper()
		if !errors.Is(err, pageservice.ErrInvalidParam) {
			t.Fatalf("%s 未拒绝缺少站点的请求，得到 %v", name, err)
		}
	}
	_, err = svc.ToggleRedirect(ctx, &pagedto.RedirectToggleReq{ProjectID: projectID, Path: source, Enabled: "0"})
	check("启停", err)
	_, err = svc.UpdateRedirect(ctx, &pagedto.RedirectUpdateReq{ProjectID: projectID, OldSourcePath: source, SourcePath: source, TargetPath: "https://example.org/other"})
	check("编辑", err)
	_, err = svc.MergeRedirectChain(ctx, &pagedto.RedirectMergeReq{ProjectID: projectID, Path: source})
	check("合并", err)
	check("删除", svc.DeleteRedirect(ctx, &pagedto.RedirectDeleteReq{ProjectID: projectID, Path: source}))
	bulk := &pagedto.RedirectBulkDeleteReq{ProjectID: projectID, Paths: []string{source}}
	check("批量删除", svc.BulkDeleteRedirect(ctx, bulk))
	if got := activeRedirectTarget(t, "spaces/"+siteA+source); got != "https://example.org/a" {
		t.Fatalf("缺站点写入改动了 A 站，得到 %s", got)
	}
	bulk.SiteID = siteA
	if err := svc.BulkDeleteRedirect(ctx, bulk); err != nil {
		t.Fatal(err)
	}
	if got := activeKind(t, "spaces/"+siteA+source); got != "none" {
		t.Fatalf("A 站未删除，得到 %s", got)
	}
	if got := activeRedirectTarget(t, "spaces/"+b.ID+source); got != "https://example.org/b" {
		t.Fatalf("B 站误改，得到 %s", got)
	}
	res, err := svc.ListRedirects(ctx, &pagedto.RedirectListReq{ProjectID: projectID})
	if err != nil || len(res.Items) != 1 || res.Items[0].SiteID != b.ID || res.Items[0].NextEnabled != "0" {
		t.Fatalf("删除后剩余站点或启停目标错误，得到 %+v, %v", res, err)
	}
}
