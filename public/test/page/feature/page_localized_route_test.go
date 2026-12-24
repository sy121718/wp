package feature

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gorm.io/gorm"

	l10nservice "go_wp/internal/module/l10n/service"
	pagedto "go_wp/internal/module/page/dto"
	pageservice "go_wp/internal/module/page/service"
	"go_wp/pkg/builder"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/l10n"
	"go_wp/pkg/publish"
	"go_wp/pkg/seo/compliance"
)

// localizedRouteEnv 在标准页面服务上装配本地化 slug 链路：
// 页面装配 l10n 读口，l10n 装配页面 Provider 与站点语言 slug 策略。
func localizedRouteEnv(t *testing.T) (db *gorm.DB, svc *pageservice.Service, l10nSvc *l10nservice.Service, projectID string) {
	t.Helper()
	db, pageSvc, projectID := newPageService(t)
	registry := l10n.NewRegistry()
	if err := registry.RegisterProvider(pageservice.NewService(db, nil, nil, nil, nil, nil, nil, nil).L10nProvider()); err != nil {
		t.Fatalf("注册页面 Provider 失败：%v", err)
	}
	rule := publish.NewLangURLRule(true, false, "zh-CN", map[string]string{"zh-CN": "zh", "en-US": "en"})
	l10nSvc = l10nservice.New(l10nservice.Deps{
		DB: db, Registry: registry,
		SlugPolicy: func(context.Context, string) (publish.SlugPolicy, error) {
			return publish.SlugPolicy{Rule: rule, Langs: []string{"zh-CN", "en-US"}}, nil
		},
	})
	var concrete *pageservice.Service
	if s, ok := pageSvc.(*pageservice.Service); ok {
		concrete = s
	} else {
		t.Fatalf("页面服务类型异常：%T", pageSvc)
	}
	concrete.Link(pageservice.PageLinkDeps{L10n: l10nSvc})
	return db, concrete, l10nSvc, projectID
}

type routeRow struct {
	Path      string
	RouteKind string
}

func routeKindOf(rows []routeRow) map[string]string {
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		out[r.Path] = r.RouteKind
	}
	return out
}

func pageRoutesOf(t *testing.T, db *gorm.DB, projectID, pageID string) []routeRow {
	t.Helper()
	var rows []routeRow
	err := db.Raw(
		"SELECT path, route_kind FROM page_routes WHERE project_id = ? AND page_id = ? ORDER BY path",
		projectID, pageID,
	).Scan(&rows).Error
	if err != nil {
		t.Fatalf("读取 page_routes 失败：%v", err)
	}
	return rows
}

// 第 4 步链路一：保存本地化 slug 只改编辑态，不提前改线上路由、不提前写 301。
func TestLocalizedSlugSaveDoesNotTouchPublishedRoutes(t *testing.T) {
	db, svc, l10nSvc, projectID := localizedRouteEnv(t)
	ctx := context.Background()
	withDefaultPlainFeature(t)

	if err := db.Exec(
		"INSERT INTO project_locales (project_id, lang, sort_order, is_default, enabled, create_time, update_time) VALUES (?, ?, 0, true, true, now(), now()), (?, ?, 1, false, true, now(), now())",
		projectID, "zh-CN", projectID, "en-US").Error; err != nil {
		t.Fatalf("写入语言清单失败: %v", err)
	}

	page, err := svc.Create(ctx, &pagedto.CreateReq{
		ProjectID: projectID, SiteID: defaultSiteIDForProject(t, db, projectID), Kind: "home", ContentTargetType: "none",
		DraftPath: "/about", DraftDocument: json.RawMessage(docV2),
	})
	if err != nil {
		t.Fatalf("创建页面失败: %v", err)
	}
	if _, err := svc.Build(ctx, &pagedto.BuildReq{ID: page.ID}); err != nil {
		t.Fatalf("构建失败: %v", err)
	}
	if _, err := svc.Publish(ctx, &pagedto.PublishReq{ID: page.ID}); err != nil {
		t.Fatalf("发布失败: %v", err)
	}
	before := pageRoutesOf(t, db, projectID, page.ID)
	if kind := routeKindOf(before); kind["/about"] != "active" || kind["/en/about"] == "active" {
		t.Fatalf("初始线上只应有 zh 的 active /about：%+v", before)
	}

	if _, err := l10nSvc.SaveDraft(ctx, l10nservice.DraftInput{
		ProjectID: projectID, EntityType: l10n.EntityPage, EntityID: page.ID,
		SlotPath: builder.PageSlugSlot, Lang: "en-US", Text: "about-us",
	}); err != nil {
		t.Fatalf("保存 slug 草稿失败: %v", err)
	}

	after := pageRoutesOf(t, db, projectID, page.ID)
	if len(after) != len(before) || routeKindOf(after)["/about"] != "active" {
		t.Fatalf("保存草稿 slug 不得改动线上路由：before=%+v after=%+v", before, after)
	}
	if kind := routeKindOf(after); kind["/en/about-us"] != "" {
		t.Fatalf("草稿 slug 不得提前出现在路由表：%+v", after)
	}
}

// 第 4 步链路二：审核后的 slug 参与构建，发布激活后写出新路径，
// 旧路径在同批内转为重定向；跨实体占用在构建预检阶段被拦下。
func TestLocalizedSlugPublishActivatesNewPathAndBlocksConflict(t *testing.T) {
	db, svc, l10nSvc, projectID := localizedRouteEnv(t)
	siteID := defaultSiteIDForProject(t, db, projectID)
	ctx := context.Background()
	withDefaultPlainFeature(t)

	if err := db.Exec(
		"INSERT INTO project_locales (project_id, lang, sort_order, is_default, enabled, create_time, update_time) VALUES (?, ?, 0, true, true, now(), now()), (?, ?, 1, false, true, now(), now())",
		projectID, "zh-CN", projectID, "en-US").Error; err != nil {
		t.Fatalf("写入语言清单失败: %v", err)
	}

	page, err := svc.Create(ctx, &pagedto.CreateReq{
		ProjectID: projectID, SiteID: siteID, Kind: "home", ContentTargetType: "none",
		DraftPath: "/about", DraftDocument: json.RawMessage(docV2),
	})
	if err != nil {
		t.Fatalf("创建页面失败: %v", err)
	}
	ref := l10n.EntityRef{Type: l10n.EntityPage, ID: page.ID}
	row, err := l10nSvc.SaveDraft(ctx, l10nservice.DraftInput{
		ProjectID: projectID, EntityType: l10n.EntityPage, EntityID: page.ID,
		SlotPath: builder.PageSlugSlot, Lang: "en-US", Text: "about-us",
	})
	if err != nil {
		t.Fatalf("保存 slug 失败: %v", err)
	}
	if _, err := l10nSvc.ApproveDraft(ctx, l10nservice.ApproveInput{
		ProjectID: projectID, EntityType: l10n.EntityPage, EntityID: page.ID,
		SlotPath: builder.PageSlugSlot, Lang: "en-US",
		ExpectedVersion: row.Version, ExpectedSourceHash: *row.DraftSourceHash,
	}); err != nil {
		t.Fatalf("审核 slug 失败: %v", err)
	}

	if _, err := svc.Build(ctx, &pagedto.BuildReq{ID: page.ID, Lang: "en-US"}); err != nil {
		t.Fatalf("构建 en 失败: %v", err)
	}
	if _, err := svc.Publish(ctx, &pagedto.PublishReq{ID: page.ID, Lang: "en-US"}); err != nil {
		t.Fatalf("发布 en 失败: %v", err)
	}
	rows := pageRoutesOf(t, db, projectID, page.ID)
	got := map[string]string{}
	for _, r := range rows {
		got[r.Path] = r.RouteKind
	}
	if got["/en/about-us"] != "active" {
		t.Fatalf("本地化 slug 应激活 /en/about-us：%+v", rows)
	}

	routes, err := l10nSvc.RoutesFor(ctx, projectID, ref, "/about", []string{"zh-CN", "en-US"})
	if err != nil || len(routes) != 2 || routes[1].Path != "/en/about-us" {
		t.Fatalf("已审 slug 应解析为 /en/about-us: %+v err=%v", routes, err)
	}

	// 第二个页面占用同一本地化 slug：构建期预检必须拦下，且不改动既有路由。
	other, err := svc.Create(ctx, &pagedto.CreateReq{
		ProjectID: projectID, SiteID: siteID, Kind: "home", ContentTargetType: "none",
		DraftPath: "/contact", DraftDocument: json.RawMessage(docV2),
	})
	if err != nil {
		t.Fatalf("创建第二个页面失败: %v", err)
	}
	otherRow, err := l10nSvc.SaveDraft(ctx, l10nservice.DraftInput{
		ProjectID: projectID, EntityType: l10n.EntityPage, EntityID: other.ID,
		SlotPath: builder.PageSlugSlot, Lang: "en-US", Text: "about-us",
	})
	if err != nil {
		t.Fatalf("保存冲突 slug 失败: %v", err)
	}
	if _, err := l10nSvc.ApproveDraft(ctx, l10nservice.ApproveInput{
		ProjectID: projectID, EntityType: l10n.EntityPage, EntityID: other.ID,
		SlotPath: builder.PageSlugSlot, Lang: "en-US",
		ExpectedVersion: otherRow.Version, ExpectedSourceHash: *otherRow.DraftSourceHash,
	}); err != nil {
		t.Fatalf("审核冲突 slug 失败: %v", err)
	}
	if _, err := svc.Build(ctx, &pagedto.BuildReq{ID: other.ID, Lang: "en-US"}); err != nil {
		t.Fatalf("构建冲突页面失败: %v", err)
	}
	if _, err := svc.Publish(ctx, &pagedto.PublishReq{ID: other.ID, Lang: "en-US"}); !errors.Is(err, pageservice.ErrPathOccupied) {
		t.Fatalf("跨实体占用应在发布预检被拒，实际 err=%v", err)
	}
	// 建页时预留的是 reserved 行；被拒发布不得把任何一条推进成 active。
	for _, r := range pageRoutesOf(t, db, projectID, other.ID) {
		if r.RouteKind == "active" {
			t.Fatalf("被拒发布不得激活路由：%+v", r)
		}
	}
}

// seedLocalizedLocales 写入 zh-CN(默认) + en-US 双语清单。
func seedLocalizedLocales(t *testing.T, db *gorm.DB, projectID string) {
	t.Helper()
	if err := db.Exec(
		"INSERT INTO project_locales (project_id, lang, sort_order, is_default, enabled, create_time, update_time) VALUES (?, ?, 0, true, true, now(), now()), (?, ?, 1, false, true, now(), now())",
		projectID, "zh-CN", projectID, "en-US").Error; err != nil {
		t.Fatalf("写入语言清单失败: %v", err)
	}
}

// approveSlug 以草稿 + 审核两步把某个语种的 slug 推进到已审生效值。
func approveSlug(t *testing.T, db *gorm.DB, svc *l10nservice.Service, projectID, pageID, lang, slug string) {
	t.Helper()
	ctx := context.Background()
	var version int64
	if err := db.Raw(
		"SELECT COALESCE(MAX(version), 0) FROM sys_localization WHERE project_id = ? AND entity_type = ? AND entity_id = ? AND slot_path = ? AND lang = ?",
		projectID, l10n.EntityPage, pageID, builder.PageSlugSlot, lang,
	).Scan(&version).Error; err != nil {
		t.Fatalf("读取槽位版本失败: %v", err)
	}
	row, err := svc.SaveDraft(ctx, l10nservice.DraftInput{
		ProjectID: projectID, EntityType: l10n.EntityPage, EntityID: pageID,
		SlotPath: builder.PageSlugSlot, Lang: lang, Text: slug, ExpectedVersion: version,
	})
	if err != nil {
		t.Fatalf("保存 slug 草稿失败(%s=%s): %v", lang, slug, err)
	}
	if _, err := svc.ApproveDraft(ctx, l10nservice.ApproveInput{
		ProjectID: projectID, EntityType: l10n.EntityPage, EntityID: pageID,
		SlotPath: builder.PageSlugSlot, Lang: lang,
		ExpectedVersion: row.Version, ExpectedSourceHash: *row.DraftSourceHash,
	}); err != nil {
		t.Fatalf("审核 slug 失败(%s=%s): %v", lang, slug, err)
	}
}

// publishLang 构建并发布指定语种，返回本次构建的暂存哈希（供回滚用）。
func publishLang(t *testing.T, svc *pageservice.Service, pageID, lang string) string {
	t.Helper()
	ctx := context.Background()
	built, err := svc.Build(ctx, &pagedto.BuildReq{ID: pageID, Lang: lang})
	if err != nil {
		t.Fatalf("构建 %s 失败: %v", lang, err)
	}
	if _, err := svc.Publish(ctx, &pagedto.PublishReq{ID: pageID, Lang: lang}); err != nil {
		t.Fatalf("发布 %s 失败: %v", lang, err)
	}
	return built.StagedHash
}

// 第 4 步链路三：发布激活把旧路径切成 301 重定向并写出重定向产物；
// 回滚恢复同一组路径事实（旧路径重新激活，新路径退出）。
func TestLocalizedSlugRedirectAndRollback(t *testing.T) {
	db, svc, l10nSvc, projectID := localizedRouteEnv(t)
	siteID := defaultSiteIDForProject(t, db, projectID)
	ctx := context.Background()
	withDefaultPlainFeature(t)
	seedLocalizedLocales(t, db, projectID)

	page, err := svc.Create(ctx, &pagedto.CreateReq{
		ProjectID: projectID, SiteID: siteID, Kind: "home", ContentTargetType: "none",
		DraftPath: "/about", DraftDocument: json.RawMessage(docV2),
	})
	if err != nil {
		t.Fatalf("创建页面失败: %v", err)
	}
	publishLang(t, svc, page.ID, "")
	approveSlug(t, db, l10nSvc, projectID, page.ID, "en-US", "about-us")
	firstHash := publishLang(t, svc, page.ID, "en-US")
	if kind := routeKindOf(pageRoutesOf(t, db, projectID, page.ID)); kind["/en/about-us"] != "active" {
		t.Fatalf("首次发布应激活 /en/about-us：%+v", kind)
	}

	// 改 slug 后重新发布：新路径 active，旧路径转 redirect 并落到访问面。
	approveSlug(t, db, l10nSvc, projectID, page.ID, "en-US", "about2")
	publishLang(t, svc, page.ID, "en-US")
	kind := routeKindOf(pageRoutesOf(t, db, projectID, page.ID))
	if kind["/en/about2"] != "active" {
		t.Fatalf("新 slug 未激活：%+v", kind)
	}
	if kind["/en/about-us"] != "redirect" {
		t.Fatalf("旧路径应转成 redirect：%+v", kind)
	}
	if loc, ok := svc.InspectPublicationPathForSite(siteID, "/en/about-us"); !ok || loc == "" {
		t.Fatalf("旧路径应写出重定向产物，实际 loc=%q ok=%v", loc, ok)
	}

	// 回滚到上一版产物：路径事实回到发布前那一组。
	if _, err := svc.Rollback(ctx, &pagedto.RollbackReq{ID: page.ID, Lang: "en-US", TargetHash: firstHash}); err != nil {
		t.Fatalf("回滚失败: %v", err)
	}
	kind = routeKindOf(pageRoutesOf(t, db, projectID, page.ID))
	if kind["/en/about-us"] != "active" {
		t.Fatalf("回滚应重新激活 /en/about-us：%+v", kind)
	}
	if kind["/en/about2"] == "active" {
		t.Fatalf("回滚后新路径不得仍是 active：%+v", kind)
	}
}

// 第 4 步链路四：激活期写库失败必须完整保留原发布状态，路径事实不前进。
func TestLocalizedSlugPublishFailureKeepsRoutes(t *testing.T) {
	db, svc, l10nSvc, projectID := localizedRouteEnv(t)
	ctx := context.Background()
	withDefaultPlainFeature(t)
	seedLocalizedLocales(t, db, projectID)

	page, err := svc.Create(ctx, &pagedto.CreateReq{
		ProjectID: projectID, SiteID: defaultSiteIDForProject(t, db, projectID), Kind: "home", ContentTargetType: "none",
		DraftPath: "/about", DraftDocument: json.RawMessage(docV2),
	})
	if err != nil {
		t.Fatalf("创建页面失败: %v", err)
	}
	publishLang(t, svc, page.ID, "")
	approveSlug(t, db, l10nSvc, projectID, page.ID, "en-US", "about-us")
	publishLang(t, svc, page.ID, "en-US")

	approveSlug(t, db, l10nSvc, projectID, page.ID, "en-US", "about2")
	if _, err := svc.Build(ctx, &pagedto.BuildReq{ID: page.ID, Lang: "en-US"}); err != nil {
		t.Fatalf("构建失败: %v", err)
	}
	svc.SetPostSwitchFault(func() error { return errors.New("注入：切换后写库失败") })
	_, perr := svc.Publish(ctx, &pagedto.PublishReq{ID: page.ID, Lang: "en-US"})
	svc.SetPostSwitchFault(nil)
	if perr == nil {
		t.Fatalf("注入激活期失败后发布必须报错")
	}
	kind := routeKindOf(pageRoutesOf(t, db, projectID, page.ID))
	if kind["/en/about-us"] != "active" {
		t.Fatalf("激活失败必须保留旧路径 active：%+v", kind)
	}
	if kind["/en/about2"] == "active" {
		t.Fatalf("激活失败不得把新路径写成 active：%+v", kind)
	}

	// 故障消除后同一批输入可正常推进。
	publishLang(t, svc, page.ID, "en-US")
	kind = routeKindOf(pageRoutesOf(t, db, projectID, page.ID))
	if kind["/en/about2"] != "active" || kind["/en/about-us"] != "redirect" {
		t.Fatalf("恢复后新路径应激活、旧路径转 redirect：%+v", kind)
	}
}

// switcherSeoDoc 带 SEO 标题与语言切换器，供合规检查使用。
const switcherSeoDoc = `{"settings":{"layout":{"mode":"full"},"seo":{"title":"关于我们","description":"关于页面"}},"root":[{"id":"lang1","type":"core.languages","props":{"gap":"16px"}}]}`

// 第 4 步链路五：本地化 slug 驱动语言切换器、hreflang 与 canonical，
// 全站只引用本批实际激活的路径（不做语言前缀替换）。
func TestLocalizedSlugDrivesSwitcherAndHreflang(t *testing.T) {
	db, svc, l10nSvc, projectID := localizedRouteEnv(t)
	siteID := defaultSiteIDForProject(t, db, projectID)
	ctx := context.Background()
	withDefaultPlainFeature(t)
	seedLocalizedLocales(t, db, projectID)

	page, err := svc.Create(ctx, &pagedto.CreateReq{
		ProjectID: projectID, SiteID: siteID, Kind: "home", ContentTargetType: "none",
		DraftPath: "/about", DraftDocument: json.RawMessage(switcherSeoDoc),
	})
	if err != nil {
		t.Fatalf("创建页面失败: %v", err)
	}
	approveSlug(t, db, l10nSvc, projectID, page.ID, "en-US", "about-us")

	if _, err := svc.Build(ctx, &pagedto.BuildReq{ID: page.ID}); err != nil {
		t.Fatalf("zh 构建失败: %v", err)
	}
	if _, err := svc.Build(ctx, &pagedto.BuildReq{ID: page.ID, Lang: "en-US"}); err != nil {
		t.Fatalf("en 构建失败: %v", err)
	}
	if _, err := svc.Publish(ctx, &pagedto.PublishReq{ID: page.ID}); err != nil {
		t.Fatalf("zh 发布失败: %v", err)
	}
	if _, err := svc.Publish(ctx, &pagedto.PublishReq{ID: page.ID, Lang: "en-US"}); err != nil {
		t.Fatalf("en 发布失败: %v", err)
	}
	zh, err := svc.Build(ctx, &pagedto.BuildReq{ID: page.ID})
	if err != nil {
		t.Fatalf("zh 重建失败: %v", err)
	}
	en, err := svc.Build(ctx, &pagedto.BuildReq{ID: page.ID, Lang: "en-US"})
	if err != nil {
		t.Fatalf("en 重建失败: %v", err)
	}

	root := artifactRootOf(t)
	read := func(hash string) string {
		t.Helper()
		body, rerr := os.ReadFile(filepath.Join(root, "artifacts", hash, "index.html"))
		if rerr != nil {
			t.Fatalf("读取产物失败(%s): %v", hash, rerr)
		}
		return string(body)
	}
	zhHTML, enHTML := read(zh.StagedHash), read(en.StagedHash)

	if !strings.Contains(zhHTML, "/en/about-us") {
		t.Fatalf("zh 产物必须指向本地化 slug /en/about-us（语言切换与 hreflang）")
	}
	if strings.Contains(zhHTML, "/en/about\"") {
		t.Fatalf("zh 产物不得出现前缀替换出来的 /en/about")
	}
	if !strings.Contains(zhHTML, "hreflang=\"en-US\"") {
		t.Fatalf("zh 产物缺少 en-US 的 hreflang")
	}
	if !strings.Contains(enHTML, "hreflang=\"zh-CN\"") {
		t.Fatalf("en 产物缺少 zh-CN 的 hreflang")
	}

	// canonical 必须落在本语种的本地化路径上。
	if loc, ok := svc.InspectPublicationPathForSite(siteID, "/en/about-us"); !ok || loc == "" {
		t.Fatalf("en 本地化路径未激活: loc=%q ok=%v", loc, ok)
	}

	// 两份产物都要通过 SEO 合规检查（canonical / hreflang / 语言路径）。
	langRules := []compliance.LangRule{{Code: "zh-CN"}, {Code: "en-US", Prefix: "/en"}}
	for _, c := range []struct{ url, lang, hash string }{
		{"/about", "zh-CN", zh.StagedHash},
		{"/en/about-us", "en-US", en.StagedHash},
	} {
		report := compliance.Inspect(compliance.Artifact{
			URL: c.url, Lang: c.lang, ArtifactHash: c.hash,
			HTML: []byte(read(c.hash)), Langs: langRules, SitemapListed: true,
		})
		if !report.OK() {
			t.Fatalf("%s 产物 SEO 合规未通过: %+v", c.lang, report.Findings)
		}
	}
}

// TestPagePublishAllReportsPartialFailure 普通页面按语言结案，失败语言由回执恢复，不能把部分成功报成整批成功。
func TestPagePublishAllReportsPartialFailure(t *testing.T) {
	db, svc, _, projectID := localizedRouteEnv(t)
	siteID := defaultSiteIDForProject(t, db, projectID)
	seedLocalizedLocales(t, db, projectID)
	ctx := t.Context()
	page, err := svc.Create(ctx, &pagedto.CreateReq{ProjectID: projectID, SiteID: siteID, Kind: "home", ContentTargetType: "none", DraftPath: "/shop", DraftDocument: json.RawMessage(docV2)})
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	svc.SetPostSwitchFault(func() error {
		calls++
		if calls == 2 {
			return errors.New("注入第二语言写库失败")
		}
		return nil
	})
	out, err := svc.PublishAllLanguages(ctx, &pagedto.PublishReq{ID: page.ID})
	svc.SetPostSwitchFault(nil)
	if err != nil || calls != 2 || out.Published != 1 || len(out.Results) != 2 || out.Results[0].Status != "ok" || out.Results[1].Status != "failed" {
		t.Fatalf("分语言结果错误：%+v %v", out, err)
	}
	kind := routeKindOf(pageRoutesOf(t, db, projectID, page.ID))
	if kind["/shop"] != "active" || kind["/en/shop"] != "reserved" {
		t.Fatalf("事务失败时的路由：%v", kind)
	}
	if n, err := svc.ConvergePendingReceipts(ctx); err != nil || n != 1 {
		t.Fatalf("恢复数量 %d: %v", n, err)
	}
	kind = routeKindOf(pageRoutesOf(t, db, projectID, page.ID))
	if len(kind) != 2 || kind["/shop"] != "active" || kind["/en/shop"] != "active" {
		t.Fatalf("恢复后未补齐激活路由：%v", kind)
	}
	store := &publish.LocalPublicationStore{ActiveRoot: activeSpace(t, siteID)}
	for _, path := range []string{"/shop", "/en/shop"} {
		st, err := store.Inspect(path)
		if err != nil || (st.Kind == publish.PublicationPage) != (kind[path] == "active") {
			t.Fatalf("%s 与路由账本不符：%+v %v", path, st, err)
		}
	}
}
