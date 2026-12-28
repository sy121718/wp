package unit

import (
	"context"
	"strings"
	"testing"

	jet "go_wp/pkg/view/engine"
	"gorm.io/gorm"

	blueprintmodel "go_wp/internal/module/blueprint/model"
	blueprintservice "go_wp/internal/module/blueprint/service"
	"go_wp/internal/templates"
	"go_wp/pkg/builder"

	artifactservice "go_wp/internal/module/artifact/service"
	blockservice "go_wp/internal/module/block/service"
	pagecontract "go_wp/internal/module/page/contract"
	pageservice "go_wp/internal/module/page/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	pubservice "go_wp/internal/module/publication/service"

	"go_wp/public/schema"
	"go_wp/public/test/support"
)

var showcaseBlueprintIDs = []string{
	"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c301", "3f1b6a52-7c4d-4a01-9e10-11f0a6b2c302",
	"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c303", "3f1b6a52-7c4d-4a01-9e10-11f0a6b2c304",
	"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c305", "3f1b6a52-7c4d-4a01-9e10-11f0a6b2c306",
	"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c307", "3f1b6a52-7c4d-4a01-9e10-11f0a6b2c308",
	"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c309", "3f1b6a52-7c4d-4a01-9e10-11f0a6b2c310",
	"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c311", "3f1b6a52-7c4d-4a01-9e10-11f0a6b2c312",
	"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c313", "3f1b6a52-7c4d-4a01-9e10-11f0a6b2c314",
	"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c315", "3f1b6a52-7c4d-4a01-9e10-11f0a6b2c316",
	"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c317", "3f1b6a52-7c4d-4a01-9e10-11f0a6b2c318",
	"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c319", "3f1b6a52-7c4d-4a01-9e10-11f0a6b2c320",
	"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c321", "3f1b6a52-7c4d-4a01-9e10-11f0a6b2c322",
	"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c323", "3f1b6a52-7c4d-4a01-9e10-11f0a6b2c324",
	"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c325", "3f1b6a52-7c4d-4a01-9e10-11f0a6b2c326",
	"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c327", "3f1b6a52-7c4d-4a01-9e10-11f0a6b2c328",
	"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c329", "3f1b6a52-7c4d-4a01-9e10-11f0a6b2c330",
	"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c331", "3f1b6a52-7c4d-4a01-9e10-11f0a6b2c332",
	"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c333", "3f1b6a52-7c4d-4a01-9e10-11f0a6b2c334",
	"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c335", "3f1b6a52-7c4d-4a01-9e10-11f0a6b2c336",
	"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c337", "3f1b6a52-7c4d-4a01-9e10-11f0a6b2c338",
	"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c339", "3f1b6a52-7c4d-4a01-9e10-11f0a6b2c340",
	"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c341", "3f1b6a52-7c4d-4a01-9e10-11f0a6b2c342",
	"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c343", "3f1b6a52-7c4d-4a01-9e10-11f0a6b2c344",
	"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c345", "3f1b6a52-7c4d-4a01-9e10-11f0a6b2c346",
	"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c347", "3f1b6a52-7c4d-4a01-9e10-11f0a6b2c348",
	"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c349", "3f1b6a52-7c4d-4a01-9e10-11f0a6b2c350",
	"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c351", "3f1b6a52-7c4d-4a01-9e10-11f0a6b2c352",
	"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c353", "3f1b6a52-7c4d-4a01-9e10-11f0a6b2c354",
	"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c355", "3f1b6a52-7c4d-4a01-9e10-11f0a6b2c356",
	"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c357",
}

type showcaseExpectation struct {
	BlueprintID string
	Markers     []string
}

var showcaseExpectations = []showcaseExpectation{
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c301", []string{"home-hero-title", "<h1", "home-features-grid", "home-cta-btn"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c302", []string{"shop-grid", "sky-card", "shop-item-6"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c303", []string{"about-story-grid", "about-values-grid", "about-cta-btn"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c304", []string{"contact-form-node", "<form", "type=\"email\"", "contact-channel-grid"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c305", []string{"policy-toc-list", "policy-s1", "policy-s6-p"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c306", []string{"faq-general-list", "<details", "<summary", "faq-billing-list"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c307", []string{"blog-hero-card", "blog-featured-grid", "blog-dynamic-loop"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c308", []string{"pblog-hero-title", "data-ditherbg", "data-scramble", "data-glassmetrics", "data-acrylicorbit", "data-reaction", "sky-dock"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c309", []string{"luyu-h1", "data-compare-image", "luyu-faq-list"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c310", []string{"aur-h1", "data-glassmetrics", "sky-table", "aur-countdown"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c311", []string{"koku-h1", "koku-marquee", "koku-gallery", "koku-acc"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c312", []string{"sy-h1", "data-timeline", "sy-p3"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c313", []string{"nx-h1", "nx-mq", "data-pricing-toggle", "nx-form"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c314", []string{"vg-h1", "sky-table", "data-timeline", "vg-s3"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c315", []string{"hy-h1", "hy-p4", "hy-b-3"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c316", []string{"dl-h1", "data-ditherbg", "dl-flow", "dl-mq"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c317", []string{"kf-h1", "kf-gal", "data-timeline"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c318", []string{"ss-h1", "ss-k1", "data-reaction", "ss-form"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c319", []string{"bd-h1", "bd-c2", "bd-tabs"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c320", []string{"ca-h1", "ca-countdown", "ca-acc", "data-pricing-toggle"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c321", []string{"luyus-hd-h1", "luyus-i6", "luyus-table"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c322", []string{"luyui-hd-h1", "luyui-img", "data-timeline"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c323", []string{"luyuc-hd-h1", "luyuc-tabs", "luyuc-form"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c324", []string{"aurp-hd-h1", "aurp-i3", "sky-table"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c325", []string{"aurl-hd-h1", "aurl-img", "data-timeline"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c326", []string{"aurs-hd-h1", "aurs-faq-list", "aurs-form"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c327", []string{"kokuc-hd-h1", "kokuc-i6", "sky-card"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c328", []string{"kokua-hd-h1", "kokua-img", "kokua-table"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c329", []string{"kokus-hd-h1", "kokus-img", "kokus-form"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c330", []string{"syt-hd-h1", "syt-i6", "sky-card"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c331", []string{"syo-hd-h1", "syo-img", "syo-table"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c332", []string{"syg-hd-h1", "syg-img", "syg-form"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c333", []string{"nxf-hd-h1", "nxf-i1", "nxf-i3"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c334", []string{"nxp-hd-h1", "data-pricing-toggle", "sky-table"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c335", []string{"nxc-hd-h1", "nxc-i3", "nxc-form"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c336", []string{"vgc-hd-h1", "vgc-img", "vgc-pimg"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c337", []string{"vgq-hd-h1", "vgq-img", "vgq-f4"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c338", []string{"vgr-hd-h1", "vgr-img", "vgr-form"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c339", []string{"hyp-hd-h1", "hyp-tabs", "hyp-table"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c340", []string{"hyi-hd-h1", "hyi-i4", "sky-card"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c341", []string{"hyc-hd-h1", "hyc-img", "hyc-form"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c342", []string{"dlw-hd-h1", "dlw-i4", "sky-card"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c343", []string{"dls-hd-h1", "data-timeline", "dls-table"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c344", []string{"dlst-hd-h1", "dlst-img", "dlst-form"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c345", []string{"kfg-hd-h1", "kfg-tabs", "kfg-a1"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c346", []string{"kfp-hd-h1", "kfp-img", "kfp-table"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c347", []string{"kfb-hd-h1", "kfb-img", "kfb-form"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c348", []string{"ssa-hd-h1", "ssa-i4", "sky-card"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c349", []string{"sss-hd-h1", "data-pricing-toggle", "sss-faq-list"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c350", []string{"sse-hd-h1", "sse-img", "sse-form"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c351", []string{"bdm-hd-h1", "bdm-table", "<table"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c352", []string{"bds-hd-h1", "bds-img", "bds-t"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c353", []string{"bdr-hd-h1", "bdr-img", "bdr-form"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c354", []string{"cas-hd-h1", "cas-i1", "cas-table"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c355", []string{"cash-hd-h1", "cash-i4", "sky-card"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c356", []string{"cae-hd-h1", "cae-img", "cae-form"}},
	{"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c357", []string{"sky-scroll-progress", "data-nav-scrollspy", `data-scramble-mode="roll"`, "data-ditherbg", `data-md-source="clock"`, "data-audio-player", "data-gallery-filter", "data-wb-wf"}},
}

func showcaseComponentSet(t *testing.T) *jet.Set {
	t.Helper()
	set, err := templates.NewComponentSet("../../../../internal/templates/components")
	if err != nil {
		t.Fatalf("加载组件模板 Set 失败: %v", err)
	}
	return set
}

func seedShowcaseBlueprints(t *testing.T) *gorm.DB {
	t.Helper()
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		return nil
	}
	if err := schema.Apply(db); err != nil {
		t.Fatalf("执行种子数据失败: %v", err)
	}
	return db
}

func loadShowcaseBlueprints(t *testing.T, db *gorm.DB) []*blueprintmodel.BlueprintEntity {
	t.Helper()
	rows := make([]*blueprintmodel.BlueprintEntity, 0, len(showcaseBlueprintIDs))
	if err := db.Where("id IN ?", showcaseBlueprintIDs).Find(&rows).Error; err != nil {
		t.Fatalf("查询预置蓝图失败: %v", err)
	}
	if len(rows) != len(showcaseBlueprintIDs) {
		t.Fatalf("预置展示页蓝图数量应为 %d，实际 %d（迁移 287 未执行或 seed 被跳过）",
			len(showcaseBlueprintIDs), len(rows))
	}
	return rows
}

func TestShowcaseBlueprintsSeeded(t *testing.T) {
	db := seedShowcaseBlueprints(t)
	if db == nil {
		return
	}
	for _, row := range loadShowcaseBlueprints(t, db) {
		t.Run(row.Kind+"/"+row.Name, func(t *testing.T) {
			if !blueprintmodel.IsValidKind(row.Kind) {
				t.Fatalf("kind %q 不在 PageKinds 白名单内", row.Kind)
			}
			page, err := builder.ParsePage(row.DraftDocument)
			if err != nil {
				t.Fatalf("DraftDocument 解析失败: %v", err)
			}
			if err := builder.ValidatePage(page); err != nil {
				t.Fatalf("DraftDocument 未通过页面校验: %v", err)
			}
			if len(page.Root) == 0 {
				t.Fatalf("DraftDocument 的 root 为空（蓝图没有内容）")
			}
			var versions int64
			if err := db.Model(&blueprintmodel.VersionEntity{}).
				Where("blueprint_id = ? AND version = ?", row.ID, row.DraftVersion).
				Count(&versions).Error; err != nil {
				t.Fatalf("查询蓝图版本失败: %v", err)
			}
			if versions != 1 {
				t.Fatalf("蓝图 %s 缺少 version=%d 的版本行（InitPageDocument 会失败）", row.ID, row.DraftVersion)
			}
		})
	}
}

func TestShowcaseBlueprintsCompile(t *testing.T) {
	db := seedShowcaseBlueprints(t)
	if db == nil {
		return
	}
	set := showcaseComponentSet(t)
	rows := loadShowcaseBlueprints(t, db)

	expectByID := make(map[string][]string, len(showcaseExpectations))
	for _, exp := range showcaseExpectations {
		expectByID[exp.BlueprintID] = exp.Markers
	}

	for _, row := range rows {
		t.Run(row.Kind+"/"+row.Name, func(t *testing.T) {
			page, err := builder.ParsePage(row.DraftDocument)
			if err != nil {
				t.Fatalf("DraftDocument 解析失败: %v", err)
			}
			compileOpts := []builder.CompileOption{builder.WithComponentSet(set)}
			if page.Settings.Theme != nil {
				compileOpts = append(compileOpts, builder.WithThemeSettings(page.Settings.Theme))
			}
			compiled, err := builder.Compile(page, compileOpts...)
			if err != nil {
				t.Fatalf("编译失败: %v", err)
			}
			if strings.TrimSpace(compiled.HTML) == "" {
				t.Fatalf("编译产物 HTML 为空")
			}
			if strings.TrimSpace(compiled.CSS) == "" {
				t.Fatalf("编译产物 CSS 为空")
			}

			doc, err := builder.RenderDocument(compiled)
			if err != nil {
				t.Fatalf("组装文档失败: %v", err)
			}
			if strings.TrimSpace(doc) == "" {
				t.Fatalf("组装后的整页文档为空")
			}
			if !strings.Contains(compiled.HTML, "sky-c-") {
				t.Fatalf("产物没有任何组件作用域 class（组件未参与渲染）")
			}
			for _, marker := range expectByID[row.ID] {
				if !strings.Contains(compiled.HTML, marker) {
					t.Fatalf("产物缺少该页面语义所必需的标记 %q，产物开头：%s", marker, firstN(compiled.HTML, 400))
				}
			}
		})
	}
}

func TestShowcaseBlueprintsSeedIdempotent(t *testing.T) {
	db := seedShowcaseBlueprints(t)
	if db == nil {
		return
	}

	if err := schema.Apply(db); err != nil {
		t.Fatalf("重复执行种子数据失败（幂等性被破坏）: %v", err)
	}
	var blueprints, versions int64
	if err := db.Model(&blueprintmodel.BlueprintEntity{}).
		Where("id IN ?", showcaseBlueprintIDs).Count(&blueprints).Error; err != nil {
		t.Fatalf("统计蓝图失败: %v", err)
	}
	if err := db.Model(&blueprintmodel.VersionEntity{}).
		Where("blueprint_id IN ?", showcaseBlueprintIDs).Count(&versions).Error; err != nil {
		t.Fatalf("统计蓝图版本失败: %v", err)
	}
	if blueprints != int64(len(showcaseBlueprintIDs)) || versions != int64(len(showcaseBlueprintIDs)) {
		t.Fatalf("重复执行后行数应各为 %d，实际 蓝图=%d 版本=%d",
			len(showcaseBlueprintIDs), blueprints, versions)
	}
}

func newShowcasePageService(t *testing.T, db *gorm.DB) (pagecontract.PageService, string) {
	t.Helper()
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	projects := projectservice.NewService(db)
	project, err := projects.Create(context.Background(), &projectdto.CreateReq{Name: "展示页蓝图测试站点"})
	if err != nil {
		t.Fatalf("创建测试工程失败: %v", err)
	}
	artifacts := artifactservice.NewService(db)
	routes := pubservice.NewService(db)
	blocks := blockservice.NewService(db, projects, nil)
	svc := pageservice.NewService(db, artifacts, routes, projects, blocks, nil, nil, nil)
	return svc, project.ID
}

func TestShowcaseBlueprintsCloneAndPreview(t *testing.T) {
	db := seedShowcaseBlueprints(t)
	if db == nil {
		return
	}
	pageSvc, projectID := newShowcasePageService(t, db)
	bpSvc := blueprintservice.NewService(db)
	ctx := context.Background()

	originalIDs := []string{
		"home-hero-title", "home-features-grid", "shop-grid", "about-story-grid",
		"contact-form-node", "policy-toc-list", "faq-general-list",
	}
	for _, row := range loadShowcaseBlueprints(t, db) {
		t.Run(row.Name, func(t *testing.T) {
			cloned, err := bpSvc.InitPageDocument(ctx, row.ID)
			if err != nil {
				t.Fatalf("InitPageDocument 失败: %v", err)
			}
			for _, marker := range originalIDs {
				if strings.Contains(string(cloned), marker) {
					t.Fatalf("复制后仍保留蓝图原始节点 ID %q（应递归重写，否则两页共用 sky-c-<id> 类互相污染）", marker)
				}
			}
			page, err := builder.ParsePage(cloned)
			if err != nil {
				t.Fatalf("复制后的文档解析失败: %v", err)
			}
			if err := builder.ValidatePage(page); err != nil {
				t.Fatalf("复制后的文档未通过页面校验: %v", err)
			}
			html, err := pageSvc.CompilePreview(ctx, cloned, projectID, "/", "", false)
			if err != nil {
				t.Fatalf("预览编译失败: %v", err)
			}
			body := string(html)
			if len(strings.TrimSpace(body)) == 0 {
				t.Fatalf("预览编译产物为空")
			}

			if title := strings.TrimSpace(page.Settings.SEO.Title); title != "" && !strings.Contains(body, title) {
				t.Fatalf("预览产物缺少页面标题 %q", title)
			}
			if !strings.Contains(body, "sky-c-") {
				t.Fatalf("预览产物没有任何组件作用域 class")
			}
		})
	}
}

func firstN(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
