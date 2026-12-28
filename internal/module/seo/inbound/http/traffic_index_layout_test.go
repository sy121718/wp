package seohttp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readSeoTrafficTemplate(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "templates", "admin", "traffic", name))
	if err != nil {
		t.Fatalf("读模板 %s 失败：%v", name, err)
	}
	return string(raw)
}

// 收录页：概览与抓取记录分页签，两个写入口收进抽屉，页头在选中工程时常驻。
func TestTrafficIndexingUsesTabsAndDrawers(t *testing.T) {
	src := readSeoTrafficTemplate(t, "indexing.html")
	for _, want := range []string{
		`<div x-tabs id="index-tabs" active="ix-overview">`,
		`<div x-tab-list>`,
		`<button x-tab type="button" panel="ix-overview"`,
		`<button x-if="canCrawlRead" x-tab type="button" panel="ix-crawl"`,
		`<div x-tab-panel panel="ix-overview">`,
		`<div x-if="canCrawlRead" x-tab-panel panel="ix-crawl">`,
		"x-drawer-trigger",
		`:src='route("admin.seo.trafficIndexSnapshotForm"`,
		`:src='route("admin.seo.trafficIndexCrawlForm"`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("收录页缺 %q", want)
		}
	}
	// 两张常驻表单已搬进抽屉：页面里不该再有它们。
	for _, gone := range []string{`id="index-snapshot-form"`, `id="crawl-start-form"`} {
		if strings.Contains(src, gone) {
			t.Errorf("收录页仍残留常驻表单 %s（应移入抽屉）", gone)
		}
	}
}

// 抽屉自身要能独立渲染成片段：根表单由 drawer_shell 提供，字段 id 与后端 DTO 对齐。
func TestTrafficIndexDrawersCarryFormContract(t *testing.T) {
	cases := []struct {
		file  string
		form  string
		feild []string
	}{
		{"drawers/index_snapshot.html", "/admin/traffic/index/snapshots",
			[]string{`name="project"`, `name="report_date"`, `name="source"`, `name="indexed"`, `name="not_indexed"`, `name="reasons"`, `name="urls"`}},
		{"drawers/index_crawl.html", "/admin/traffic/index/crawl",
			[]string{`name="project"`, `name="url"`, `name="max_pages"`, `name="max_depth"`}},
	}
	for _, tc := range cases {
		src := readSeoTrafficTemplate(t, tc.file)
		if !strings.Contains(src, `action="`+tc.form+`"`) {
			t.Errorf("%s 的 drawerOpen action 应指向 %s", tc.file, tc.form)
		}
		for _, f := range tc.feild {
			if !strings.Contains(src, f) {
				t.Errorf("%s 缺字段 %s", tc.file, f)
			}
		}
	}
}

// 搜索表现：四个维度合并成网格，第一列表头按维度给（不再统一写「查询/页面」）。
func TestTrafficSearchGridAndDimensionHeaders(t *testing.T) {
	search := readSeoTrafficTemplate(t, "search.html")
	if !strings.Contains(search, "data-search-grid") {
		t.Error("搜索表现的四张表应合并成网格容器")
	}
	top := readSeoTrafficTemplate(t, "components/top.html")
	for _, want := range []string{`t("trfHdrQuery"`, `t("trfHdrPage"`, `t("trfHdrCountry"`, `t("trfHdrDevice"`} {
		if !strings.Contains(top, want) {
			t.Errorf("表头未按维度分支：缺 %s", want)
		}
	}
}

// 报告 / 关键词：参数框按目录事实显隐（多值匹配），并给未配置数据源的直达入口。
func TestTrafficReportAndKeywordFormsDeclareConditions(t *testing.T) {
	reports := readSeoTrafficTemplate(t, "reports.html")
	if !strings.Contains(reports, `data-show-if-field="report"`) ||
		!strings.Contains(reports, `:data-show-if-value="urlIDs"`) {
		t.Error("报告表单的参数框应按所选报告显隐")
	}
	if strings.Contains(reports, `t("rptCatalog"`) {
		t.Error("报告目录说明表与上方下拉重复，应删除")
	}
	if !strings.Contains(reports, "/admin/system/google") {
		t.Error("未绑 Google 时应给直达配置入口")
	}

	keywords := readSeoTrafficTemplate(t, "keywords.html")
	for _, want := range []string{`data-show-if-field="action"`, `:data-show-if-value="kwIDs"`, "/admin/system/dataforseo"} {
		if !strings.Contains(keywords, want) {
			t.Errorf("关键词页缺 %q", want)
		}
	}
	if strings.Contains(keywords, `t("kwCatalog"`) {
		t.Error("研究动作说明表与下拉重复，应删除")
	}
}
