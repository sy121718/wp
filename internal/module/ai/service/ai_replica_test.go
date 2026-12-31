package aiservice

import (
	"strings"
	"testing"

	"go_wp/pkg/builder"
	"go_wp/pkg/httpclient/reference"
)

func replicaSample() *reference.CaptureResult {
	l := reference.Layout{Width: 1440, ContentWidth: 1140, Height: 390, Columns: 3, FontSize: 15, Background: "rgb(12, 34, 56)", Color: "#ffffff"}
	m := reference.Layout{Width: 390, ContentWidth: 352, Height: 600, Columns: 1, FontSize: 16}
	return &reference.CaptureResult{URL: "https://example.org/", Title: "标题", Sections: []reference.Section{
		{Kind: "carousel", Desktop: l, Mobile: m, Images: []string{"https://example.org/hero.png", "https://example.org/detail.jpg"}, MobileImages: []string{"https://example.org/phone.png"}},
		{Kind: "content", Desktop: l, Mobile: m, Title: "原页标题", Paragraphs: []string{"保留实际文字"}, Images: []string{"https://example.org/2.webp", "javascript:alert(1)", "http://unsafe.example.org/xx"}, Actions: []reference.Action{{Label: "去购买", URL: "https://example.org/store/"}}},
		{Kind: "faq", Desktop: l, Mobile: m, FAQ: []reference.FAQ{{Question: "开始？", Answer: "<script>不执行</script>"}}},
	}}
}

func TestReplicaNativeDocument(t *testing.T) {
	src := replicaSample()
	raw, count, err := replicaDocument(src, nil)
	if err != nil || count != 3 {
		t.Fatal(err, count)
	}
	page, err := builder.ParsePage(raw)
	if err != nil {
		t.Fatal(err)
	}
	if incomplete, err := builder.ValidatePageTolerant(page); err != nil || len(incomplete) > 0 {
		t.Fatal(incomplete, err)
	}
	for _, part := range []string{"core.container", "core.heading", "core.text", "core.faq", "core.imagecarousel", "core.image", "core.button", "https://example.org/phone.png", "原页标题", "保留实际文字", "1140px"} {
		if !strings.Contains(string(raw), part) {
			t.Errorf("缺少 %s", part)
		}
	}
	for _, part := range []string{"unsafe.example.org", "javascript:", "<script>", "core.html", "rawHtml", `"bg":`, `"textColor":`} {
		if strings.Contains(string(raw), part) {
			t.Errorf("包含 %s", part)
		}
	}
	if !strings.Contains(string(raw), `"backgroundColor"`) {
		t.Errorf("复刻按钮应通过 advanced.backgroundColor 传递背景色: %s", string(raw))
	}
}

func TestReplicaKeepsBetterComparison(t *testing.T) {
	first := &reference.Comparison{Desktop: reference.Difference{MeanError: 19}, Mobile: reference.Difference{MeanError: 10}}
	next := &reference.Comparison{Desktop: reference.Difference{MeanError: 14}, Mobile: reference.Difference{MeanError: 20}}
	if betterReplica(first, next) {
		t.Fatal("不应采纳变差的修正")
	}
	next.Mobile.MeanError = 9
	if !betterReplica(first, next) {
		t.Fatal("应保留两端均改善的候选")
	}
}

func TestDraftRecoveryIntent(t *testing.T) {
	for text, want := range map[string]string{
		"请创建页面草稿 /news/ ，包含 FAQ。":            "/news",
		"为首页创建一份网页草稿，路径为 /Promo，暂不发布。":       "/Promo",
		"不要创建页面草稿 /news":                     "",
		"如何创建页面草稿 /news":                     "",
		"解释“创建页面草稿 /news”即可":                 "",
		"把 https://example.org/foo 作为页面草稿目标": "",
		"新建页面草稿 /a 或 /b":                     "",
		"新建页面草稿 /admin/settings":             "",
		"修改页面草稿 /news":                       "",
	} {
		if got := recoveryPath(text); got != want {
			t.Errorf("%s 匹配 %q", text, got)
		}
	}
}

func TestDraftRecoverySplitCount(t *testing.T) {
	for text, want := range map[string][2]int{
		"18 个独立图文区块":    {18, 3},
		"创建 13分区":       {13, 3},
		"18 sections":   {18, 3},
		"200 个内容板块":     {-1, 0},
		"共12个区块，包含3个模块": {-1, 0},
		"以上为业务需求":       {0, 2},
	} {
		n, segments := draftRecoveryPlan(text)
		if n != want[0] || segments != want[1] {
			t.Fatalf("分区数量不符 %q %d %d", text, n, segments)
		}
	}
}

func TestReplicaLargeLinkGroup(t *testing.T) {
	l := reference.Layout{Width: 1440, ContentWidth: 1120, Height: 580, ImageWidth: 96, FontSize: 28}
	s := reference.Section{Kind: "content", Title: "Customers", Headings: []string{"Customers"}, Paragraphs: []string{"Examples"}, Images: []string{"https://example.org/logo.avif"}, Desktop: l, Mobile: l}
	for i := 0; i < 18; i++ {
		s.Actions = append(s.Actions, reference.Action{Label: "View Case Study of example", URL: "https://example.org/" + string(rune('a'+i))})
	}
	raw, _, err := replicaDocument(&reference.CaptureResult{Sections: []reference.Section{s}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	page, err := builder.ParsePage(raw)
	if err != nil {
		t.Fatal(err)
	}
	if incomplete, err := builder.ValidatePageTolerant(page); err != nil || len(incomplete) > 0 {
		t.Fatal(incomplete, err)
	}
	root := page.Root[0]
	last := root.Children[len(root.Children)-1]
	if len(last.Children) != len(s.Actions) || !strings.Contains(string(last.Props), `"engine":"grid"`) || !strings.Contains(string(last.Props), `"mobile":1`) || strings.Contains(string(root.Props), `"desktop":"row`) {
		t.Fatalf("多链接应在独立自适应网格中，原始数量 %d，网格数量 %d", len(s.Actions), len(last.Children))
	}
}
