package skillservice

import (
	"strings"
	"testing"

	skilldto "go_wp/internal/module/skill/dto"
	"go_wp/pkg/facing"
)

func nativeReport(t *testing.T, key, raw string) *skilldto.SkillReport {
	t.Helper()
	in, err := parseAnalysis(raw)
	if err != nil {
		t.Fatal(err)
	}
	return lookupAnalysis(key).run(in)
}

func TestAnalysisEvidenceValidation(t *testing.T) {
	for _, bad := range []string{
		`{"query":"x","extra":"hidden"}`, `{"query":"x","query":"y"}`, `{"query":"   "}`, `{"query":1}`, "",
		`{"query":"x","pages":[{"title":"a","url":"https://example.com/a"},{"title":"b","url":"https://others.example.org/b"}]}`,
		`{"query":"x","serp":[{"title":"a","url":"/page"}]}`,
		`{"query":"x","serp":[{"title":"a","url":"https://example.org","position":0}]}`,
		`{"query":"x","sources":[{"title":"a","excerpt":"材料","url":"https://user:pass@example.com/a"}]}`,
		`{"query":"x","sources":[{"title":"a","excerpt":"材料","url":"javascript:alert(1)"}]}`,
		`{"query":"x","metrics":[{"keyword":"排名","volume":300}]}`,
		`{"query":"x","metrics":[{"keyword":"排名","source":"实测","clicks":9,"impressions":1}]}`,
		strings.Repeat("文", 12001),
	} {
		if _, err := parseAnalysis(bad); err == nil {
			t.Fatalf("接受错误输入 %.120s", bad)
		} else if status, _ := facing.StatusOf(err); status != 400 {
			t.Fatalf("状态码有误 %v", err)
		}
	}
}

func TestAnalysisKeywordIntent(t *testing.T) {
	r := nativeReport(t, "seo_keyword_research", `{
		"query":"研究采购意图","market":"NZ","keywords":["咖啡机怎么选","咖啡机如何选","咖啡机价格","咖啡机无法启动"],
		"metrics":[{"keyword":"咖啡机价格","source":"提供者","volume":100,"difficulty":25},{"keyword":"咖啡机怎么选","source":"监测","impressions":50,"clicks":3,"volume":0,"difficulty":0}],
		"pages":[{"url":"/help","title":"咖啡机无法启动"}]
	}`)
	if len(r.Findings) != 3 || !strings.Contains(r.Summary, "NZ") || !strings.Contains(r.Findings[0].Detail, "咖啡机如何选") || r.Findings[2].URL != "/help" {
		t.Fatalf("%+v", r)
	}
	a := strings.Join(r.Findings[0].Evidence, " ")
	b := strings.Join(r.Findings[1].Evidence, " ")
	if !strings.Contains(a, "6.00%") || !strings.Contains(a, "搜索量 0") || strings.Contains(a, "优先值") || !strings.Contains(b, "优先值 12.0") {
		t.Fatalf("%s %s", a, b)
	}
	r = nativeReport(t, "seo_keyword_research", "buy keyboard, keyboard buy, how to repair keyboard")
	if len(r.Findings) != 2 || len(r.Findings[0].Evidence) != 0 {
		t.Fatalf("乱序同意图合并或无证据失败 %+v", r)
	}
}

func TestAnalysisGapActions(t *testing.T) {
	r := nativeReport(t, "seo_content_gap", `{
	"query":"核对主题","keywords":["咖啡机价格","咖啡机如何选","咖啡机无法启动","胶囊规格"],
	"pages":[{"title":"购买咖啡机","url":"/buy"},{"title":"咖啡机价格","url":"/offers"},{"title":"咖啡机怎么选","url":"/guide"},{"title":"咖啡机怎么选","url":"/guide/?utm_source=ad"}]
	}`)
	for i, want := range []string{"consolidate", "update", "extend", "create_candidate"} {
		if r.Findings[i].Kind != want {
			t.Fatalf("预期 %s，实际 %+v", want, r.Findings[i])
		}
	}
	if r.Findings[1].URL != "/guide" {
		t.Fatal(r)
	}
	if f := nativeReport(t, "seo_content_gap", "咖啡机价格").Findings[0]; f.Kind != "unverified" {
		t.Fatal("无站内材料时误报为缺口", f)
	}
}

func TestAnalysisWriterEvidence(t *testing.T) {
	r := nativeReport(t, "content_brief_writer", `{
	"query":"写咖啡机指南","audience":"小厨房用户","keywords":["咖啡机怎么选","咖啡机价格"],
	"sources":[{"title":"说明书","url":"/manual","excerpt":"咖啡机水箱可拆卸。"},{"title":"广告","excerpt":"保证100%无风险。"}]
	}`)
	if len(r.Outline) < 4 || !strings.Contains(r.Draft, "咖啡机水箱可拆卸") || strings.Contains(r.Draft, "100%") || !strings.Contains(r.Summary, "小厨房用户") || !strings.Contains(r.Draft, "咖啡机价格") || r.Findings[1].URL != "/manual" {
		t.Fatalf("%+v", r)
	}
}

func TestAnalysisAuditEvidence(t *testing.T) {
	r := nativeReport(t, "content_auditor", `{
	"query":"核查","text":"<script>保证第一。</script>\n<p>不保证成功。</p>\n水箱为 1.2 L。\n功率 1200 W。\n保证绝对安全。\n售价 160 元。\n能治疗疾病。",
	"sources":[{"title":"说明书","excerpt":"水箱为 1.2 L。功率 900 W。"}]
	}`)
	if len(r.Findings) != 5 || len(r.Findings[0].Evidence) != 1 || !strings.Contains(r.Findings[1].Evidence[0], "900 W") {
		t.Fatalf("%+v", r)
	}
	for i, kind := range []string{"claim", "conflict", "absolute", "freshness", "review"} {
		if r.Findings[i].Kind != kind || r.Findings[i].Line != i+3 {
			t.Fatalf("审核位置不符 %+v", r.Findings)
		}
	}
}

func TestAnalysisSERPAndCitation(t *testing.T) {
	r := nativeReport(t, "seo_serp_geo_analyzer", `{
	"query":"咖啡机","text":"咖啡机水箱为 1.2 L。",
	"serp":[{"url":"https://x.example/products/a","title":"产品","position":1},{"url":"https://x.example/products/a?utm_source=z","title":"产品"},{"url":"https://q.example/forum/a","title":"讨论"}],
	"sources":[{"title":"规格表","excerpt":"咖啡机水箱为 1.2 L。"}]
	}`)
	if !strings.Contains(r.Summary, "商品详情 1 条") || !strings.Contains(r.Summary, "讨论社区 1 条") || len(r.Findings) != 5 || r.Findings[4].Kind != "citation" || len(r.Findings[4].Evidence) != 1 {
		t.Fatalf("%+v", r)
	}
	if r := nativeReport(t, "seo_serp_geo_analyzer", "商品目录"); !strings.Contains(r.Summary, "未提供") || len(r.Limitations) == 0 || len(r.Findings) != 1 {
		t.Fatalf("无样本伪造结果 %+v", r)
	}
}

func TestAnalysisBuyingIntent(t *testing.T) {
	r := nativeReport(t, "seo_keyword_research", `{
	"query":"种植箱","keywords":["晴窗种植箱怎么买","晴窗种植箱如何买","晴窗种植箱在哪买","晴窗种植箱价格"],
	"metrics":[{"keyword":"晴窗种植箱怎么买","source":"测试样本","volume":240,"difficulty":20},{"keyword":"晴窗种植箱价格","source":"测试样本","volume":55,"difficulty":0}]
	}`)
	if len(r.Findings) != 1 || !strings.Contains(r.Findings[0].Detail, "交易") || len(r.Findings[0].Evidence) != 2 || !strings.Contains(r.Findings[0].Evidence[0], "优先值 36.0") || strings.Contains(r.Findings[0].Evidence[1], "优先值") {
		t.Fatalf("%+v", r)
	}
}

func TestAnalysisPageDesign(t *testing.T) {
	menu := nativeReport(t, "page_design", `{"query":"为山间餐厅制作菜单，预约晚餐","audience":"徒步旅行者","pages":[{"title":"预约","url":"/book"}]}`)
	school := nativeReport(t, "page_design", `{"query":"设计开学报名时间与课程流程"}`)
	shop := nativeReport(t, "page_design", `{"query":"设计选购页面","sources":[{"title":"手册","excerpt":"容量 100 ml。"}]}`)
	has := func(r *skilldto.SkillReport, kind string) bool {
		for _, f := range r.Findings {
			if f.Kind == kind {
				return true
			}
		}
		return false
	}
	if !has(menu, "tabs") || !has(menu, "form") || !has(menu, "button") || !strings.Contains(menu.Summary, "徒步旅行者") || !has(school, "timeline") || has(school, "tabs") || !has(shop, "table") || has(shop, "button") {
		t.Fatalf("%+v %+v %+v", menu, school, shop)
	}
}

func TestAnalysisPageSEO(t *testing.T) {
	check := nativeReport(t, "on_page_seo_checker", "为产品首页设计 SEO")
	if check.Findings[0].Kind != "checklist" || !strings.Contains(check.Summary, "未提供") {
		t.Fatalf("误把问题当页面 %+v", check)
	}
	r := nativeReport(t, "on_page_seo_checker", `{"query":"检查","text":"<html><head><meta name='robots' content='noindex'><link rel='canonical' href='https://a.example/b'></head>\n<body><h1>标题</h1><h3>跨级</h3><img src='/local.jpg'></body></html>","pages":[{"title":"页面","url":"https://a.example/a"}]}`)
	got := map[string]int{}
	for _, f := range r.Findings {
		got[f.Title] = f.Line
	}
	for _, rule := range []string{"title.missing", "canonical.path-mismatch", "robots.noindex", "description.count", "heading.order", "image.alt"} {
		if _, ok := got[rule]; !ok {
			t.Fatalf("缺少规则 %s %+v", rule, r)
		}
	}
	if got["heading.order"] != 2 {
		t.Fatalf("标题行号有误 %+v", r)
	}
}

func TestAnalysisUnavailableTargets(t *testing.T) {
	r := nativeReport(t, "seo_content_gap", `{"query":"保温杯价格","pages":[{"title":"保温杯价格","url":"/cup","coverage":"已下架 noindex"}]}`)
	if f := r.Findings[0]; f.Kind != "review" || f.URL != "" {
		t.Fatalf("下架页不可直接复用 %+v", f)
	}
	r = nativeReport(t, "seo_content_gap", `{"query":"保温杯价格","pages":[{"title":"保温杯价格","url":"https://example.test/cup#details"},{"title":"保温杯价格","url":"/cup/"}]}`)
	if r.Findings[0].Kind != "update" {
		t.Fatalf("相同 URL 被重复计算 %+v", r)
	}
}

func TestAnalysisAuditOrderedList(t *testing.T) {
	in := skilldto.AnalysisInput{
		Query:   "审核种植箱说明",
		Text:    "核对以下各项：\n1. 颜色与尺寸是否为浅色、45 厘米；\n2. 先量一下窗台。\n3. 水盘容量 1.8 升。\n4.\n  5)\t遮挡率 20%。\n2024. 改款记录。\n1.8 升适用。\n2025 年发布。",
		Sources: []skilldto.AnalysisSource{{Title: "说明书", Excerpt: "水盘容量 1.8 升。"}},
	}
	report := auditContent(in)
	want := []struct {
		line    int
		content string
	}{{2, "45 厘米"}, {4, "1.8 升"}, {6, "20%"}, {7, "2024"}, {8, "1.8 升"}, {9, "2025 年"}}
	if len(report.Findings) != len(want) {
		t.Fatalf("列表序号被误报，或正文漏报 %+v", report.Findings)
	}
	for i, w := range want {
		f := report.Findings[i]
		if f.Line != w.line || !strings.Contains(f.Title, w.content) {
			t.Errorf("第 %d 项应为 %+v，实际 %+v", i, w, f)
		}
	}
	if len(report.Findings[1].Evidence) != 1 {
		t.Fatal("去掉序号后仍应能匹配原句证据")
	}
}

func TestDesignPageIndustryReview(t *testing.T) {
	for _, tc := range []struct{ brief, component, task string }{
		{"咖啡豆系列首页", "tabs", "冲煮器具"},
		{"音频产品对比", "table", "输入输出接口"},
		{"家具图片", "gallery", "净空量法"},
		{"工业设备规格", "table", "工作环境"},
		{"旅游行程", "timeline", "换乘"},
	} {
		t.Run(tc.brief, func(t *testing.T) {
			r := nativeReport(t, "page_design", tc.brief)
			if len(r.Outline) != 2 || len(r.Findings) != 5 || r.Findings[1].Kind != tc.component || !strings.Contains(r.Findings[1].Detail, tc.task) {
				t.Fatalf("行业任务与提纲不符 %+v", r)
			}
			for i, want := range []string{"品牌名", "减弱动态效果", "焦点回到触发项"} {
				f := r.Findings[i+2]
				if !strings.Contains(f.Detail+f.Action, want) {
					t.Fatalf("缺少评审步骤 %s %+v", want, f)
				}
			}
		})
	}
}
