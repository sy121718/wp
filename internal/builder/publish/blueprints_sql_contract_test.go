package pipeline

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	_ "go_wp/internal/builder/extensions"
	"go_wp/internal/templates"
	"go_wp/pkg/builder"
)

var (
	blueprintRowRe        = regexp.MustCompile(`\t\('([^']+)', '([^']+)', '([^']+)', '(\{[^']+\})', 1,`)
	blueprintVersionRowRe = regexp.MustCompile(`\t\('([^']+)', '([^']+)', 1, '(\{[^']+\})',`)
)

func TestShowcaseBlueprintsSQLContract(t *testing.T) {
	bpRaw, err := os.ReadFile(filepath.Join("..", "..", "..", "public", "schema", "tables", "blueprints.sql"))
	if err != nil {
		t.Fatalf("读取 blueprints.sql 失败: %v", err)
	}
	bvRaw, err := os.ReadFile(filepath.Join("..", "..", "..", "public", "schema", "tables", "blueprint_versions.sql"))
	if err != nil {
		t.Fatalf("读取 blueprint_versions.sql 失败: %v", err)
	}

	bpMatches := blueprintRowRe.FindAllStringSubmatch(string(bpRaw), -1)
	bvMatches := blueprintVersionRowRe.FindAllStringSubmatch(string(bvRaw), -1)
	if len(bpMatches) != 56 || len(bvMatches) != 56 {
		t.Fatalf("期望 blueprints/blueprint_versions 各包含 56 套蓝图，实际 %d / %d", len(bpMatches), len(bvMatches))
	}

	versionDocs := map[string]string{}
	for _, m := range bvMatches {
		versionDocs[m[2]] = m[3]
	}

	expectMarkers := map[string][]string{
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c301": {"home-hero-title", "<h1", "home-features-grid", "home-cta-btn"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c302": {"shop-grid", "sky-card", "shop-item-6"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c303": {"about-story-grid", "about-values-grid", "about-cta-btn"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c304": {"contact-form-node", "<form", `type="email"`, "contact-channel-grid"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c305": {"policy-toc-list", "policy-s1", "policy-s6-p"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c306": {"faq-general-list", "<details", "<summary", "faq-billing-list"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c307": {"blog-hero-card", "blog-featured-grid", "blog-dynamic-loop"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c308": {"pblog-hero-title", "data-ditherbg", "data-scramble", "data-glassmetrics", "data-acrylicorbit", "data-reaction", "sky-dock"},
		// 12 行业首页
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c309": {"luyu-h1", "data-compare-image", "luyu-faq-list"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c310": {"aur-h1", "data-glassmetrics", "sky-table", "aur-countdown"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c311": {"koku-h1", "koku-marquee", "koku-gallery", "koku-acc"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c312": {"sy-h1", "data-timeline", "sy-p3"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c313": {"nx-h1", "nx-mq", "data-pricing-toggle", "nx-form"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c314": {"vg-h1", "sky-table", "data-timeline", "vg-s3"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c315": {"hy-h1", "hy-p4", "hy-b-3"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c316": {"dl-h1", "data-ditherbg", "dl-flow", "dl-mq"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c317": {"kf-h1", "kf-gal", "data-timeline"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c318": {"ss-h1", "ss-k1", "data-reaction", "ss-form"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c319": {"bd-h1", "bd-c2", "bd-tabs"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c320": {"ca-h1", "ca-countdown", "ca-acc", "data-pricing-toggle"},
		// 36 套行业配套子页
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c321": {"luyus-hd-h1", "luyus-i6", "luyus-table"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c322": {"luyui-hd-h1", "luyui-img", "data-timeline"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c323": {"luyuc-hd-h1", "luyuc-tabs", "luyuc-form"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c324": {"aurp-hd-h1", "aurp-i3", "sky-table"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c325": {"aurl-hd-h1", "aurl-img", "data-timeline"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c326": {"aurs-hd-h1", "aurs-faq-list", "aurs-form"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c327": {"kokuc-hd-h1", "kokuc-i6", "sky-card"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c328": {"kokua-hd-h1", "kokua-img", "kokua-table"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c329": {"kokus-hd-h1", "kokus-img", "kokus-form"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c330": {"syt-hd-h1", "syt-i6", "sky-card"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c331": {"syo-hd-h1", "syo-img", "syo-table"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c332": {"syg-hd-h1", "syg-img", "syg-form"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c333": {"nxf-hd-h1", "nxf-i1", "nxf-i3"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c334": {"nxp-hd-h1", "data-pricing-toggle", "sky-table"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c335": {"nxc-hd-h1", "nxc-i3", "nxc-form"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c336": {"vgc-hd-h1", "vgc-img", "vgc-pimg"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c337": {"vgq-hd-h1", "vgq-img", "vgq-f4"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c338": {"vgr-hd-h1", "vgr-img", "vgr-form"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c339": {"hyp-hd-h1", "hyp-tabs", "hyp-table"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c340": {"hyi-hd-h1", "hyi-i4", "sky-card"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c341": {"hyc-hd-h1", "hyc-img", "hyc-form"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c342": {"dlw-hd-h1", "dlw-i4", "sky-card"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c343": {"dls-hd-h1", "data-timeline", "dls-table"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c344": {"dlst-hd-h1", "dlst-img", "dlst-form"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c345": {"kfg-hd-h1", "kfg-tabs", "kfg-a1"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c346": {"kfp-hd-h1", "kfp-img", "kfp-table"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c347": {"kfb-hd-h1", "kfb-img", "kfb-form"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c348": {"ssa-hd-h1", "ssa-i4", "sky-card"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c349": {"sss-hd-h1", "data-pricing-toggle", "sss-faq-list"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c350": {"sse-hd-h1", "sse-img", "sse-form"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c351": {"bdm-hd-h1", "bdm-table", "<table"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c352": {"bds-hd-h1", "bds-img", "bds-t"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c353": {"bdr-hd-h1", "bdr-img", "bdr-form"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c354": {"cas-hd-h1", "cas-i1", "cas-table"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c355": {"cash-hd-h1", "cash-i4", "sky-card"},
		"3f1b6a52-7c4d-4a01-9e10-11f0a6b2c356": {"cae-hd-h1", "cae-img", "cae-form"},
	}

	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatalf("加载嵌入组件模板集失败: %v", err)
	}

	for _, m := range bpMatches {
		id, name, doc := m[1], m[2], m[4]
		t.Run(name, func(t *testing.T) {
			if strings.Contains(doc, "placehold.co") || strings.Contains(doc, "placeholder.png") {
				t.Fatalf("蓝图 %s 不得再引用旧占位图", name)
			}
			vdoc, ok := versionDocs[id]
			if !ok {
				t.Fatalf("blueprint_versions.sql 缺少蓝图 %s", id)
			}
			if doc != vdoc {
				t.Fatalf("blueprints.sql 与 blueprint_versions.sql 中蓝图 %s 的 JSONB 不一致", id)
			}
			page, perr := builder.ParsePage([]byte(doc))
			if perr != nil {
				t.Fatalf("ParsePage 失败: %v", perr)
			}
			if verr := builder.ValidatePage(page); verr != nil {
				t.Fatalf("ValidatePage 失败: %v", verr)
			}
			compiled, cerr := builder.Compile(page,
				builder.WithComponentSet(set),
				builder.WithContentResolver(defaultsStubContentResolver{}),
				builder.WithCollectionResolver(defaultsStubCollectionResolver{}),
			)
			if cerr != nil {
				t.Fatalf("Compile 失败: %v", cerr)
			}
			if _, rerr := builder.RenderDocument(compiled); rerr != nil {
				t.Fatalf("RenderDocument 失败: %v", rerr)
			}
			for _, marker := range expectMarkers[id] {
				if !strings.Contains(compiled.HTML, marker) {
					t.Fatalf("蓝图 %s 编译产物缺少预期标记 %q", name, marker)
				}
			}
		})
	}
}
