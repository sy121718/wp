package builder

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestSyncGroupMarkupAndEnhanceInjection(t *testing.T) {
	set := crosscheckSet(t)
	enhSrc := crosscheckEnhanceSource(t)

	// 1. 普通页面（未设置 syncGroup）不得注入 data-sync-group 或 initSyncGroups。
	plainNodes := []*core.Node{
		{
			ID:    "cs0",
			Type:  "core.cardstack",
			Props: []byte(`{"trigger":"deck","count":3}`),
		},
	}
	plainCP := crosscheckCompile(t, set, plainNodes, WithEnhanceSource(enhSrc))
	if strings.Contains(plainCP.HTML, "data-sync-group") {
		t.Fatalf("未启用 syncGroup 的页面不应包含 data-sync-group")
	}
	plainEnh := mustEnhanceScript(t, plainCP.featureScan().attrs, enhSrc)
	if strings.Contains(plainEnh, "initSyncGroups") {
		t.Fatalf("未启用 syncGroup 的页面不应注入 initSyncGroups")
	}
	assertFeatureCrosscheck(t, plainCP)

	// 2. 启用 syncGroup 的 cardstack(左退右叠) + tabs(隐藏导航栏)。
	syncNodes := []*core.Node{
		{
			ID:    "cs1",
			Type:  "core.cardstack",
			Props: []byte(`{"trigger":"deck","deckLayout":"stage","count":3,"advanced":{"syncGroup":"demo-1","syncRole":"source"}}`),
		},
		{
			ID:    "tb1",
			Type:  "core.tabs",
			Props: []byte(`{"navStyle":"hidden","tabs":[{"label":"甲"},{"label":"乙"},{"label":"丙"}],"advanced":{"syncGroup":"demo-1","syncRole":"target"}}`),
			Children: []*core.Node{
				{ID: "p1", Type: "core.text", Props: []byte(`{"text":"面板一"}`)},
				{ID: "p2", Type: "core.text", Props: []byte(`{"text":"面板二"}`)},
				{ID: "p3", Type: "core.text", Props: []byte(`{"text":"面板三"}`)},
			},
		},
	}
	syncCP := crosscheckCompile(t, set, syncNodes, WithEnhanceSource(enhSrc))
	if !strings.Contains(syncCP.HTML, `data-sync-group="demo-1" data-sync-role="source"`) {
		t.Fatalf("缺少 source 联动属性: %s", syncCP.HTML)
	}
	if !strings.Contains(syncCP.HTML, `data-sync-group="demo-1" data-sync-role="target"`) {
		t.Fatalf("缺少 target 联动属性: %s", syncCP.HTML)
	}
	if !strings.Contains(syncCP.HTML, `data-deck-layout="stage"`) {
		t.Fatalf("cardstack 缺少 data-deck-layout=stage: %s", syncCP.HTML)
	}
	if !strings.Contains(syncCP.CSS, `data-deck-side="prev"`) {
		t.Fatalf("cardstack stage CSS 缺失: %s", syncCP.CSS)
	}
	if !strings.Contains(syncCP.CSS, `.sky-tabs-nav`) || !strings.Contains(syncCP.CSS, `display:none`) && !strings.Contains(syncCP.CSS, `display: none`) {
		t.Fatalf("tabs hidden CSS 缺失: %s", syncCP.CSS)
	}
	syncEnh := mustEnhanceScript(t, syncCP.featureScan().attrs, enhSrc)
	if !strings.Contains(syncEnh, "initSyncGroups") {
		t.Fatalf("启用 syncGroup 的页面应注入 initSyncGroups")
	}
	assertFeatureCrosscheck(t, syncCP)
}

func TestDeckStageCompileAndCrosscheck(t *testing.T) {
	set := crosscheckSet(t)
	enhSrc := crosscheckEnhanceSource(t)

	nodes := []*core.Node{
		{
			ID:   "ds1",
			Type: "core.deckstage",
			Props: []byte(`{
				"items":[
					{"title":"卡一","subtitle":"sub1","category":"Video","desc":"描述一","cover":"/static/img/arc-sample-1.svg","badge":"A","link":"/1"},
					{"title":"卡二","subtitle":"sub2","category":"3D","desc":"描述二","cover":"/static/img/arc-sample-2.svg","badge":"B","link":"/2"}
				],
				"showFilter":true,
				"showCounter":true,
				"showArrows":true,
				"advanced":{"syncGroup":"ds-sync"}
			}`),
		},
	}
	cp := crosscheckCompile(t, set, nodes, WithEnhanceSource(enhSrc))
	if !strings.Contains(cp.HTML, "data-deckstage") || !strings.Contains(cp.HTML, `data-sync-group="ds-sync"`) {
		t.Fatalf("deckstage HTML 缺少预期标记: %s", cp.HTML)
	}
	enh := mustEnhanceScript(t, cp.featureScan().attrs, enhSrc)
	if !strings.Contains(enh, "initDeckStages") || !strings.Contains(enh, "initSyncGroups") {
		t.Fatalf("deckstage 应注入 initDeckStages 与 initSyncGroups")
	}
	assertFeatureCrosscheck(t, cp)
}

func TestSyncGroupNewInteractiveComponents(t *testing.T) {
	set := crosscheckSet(t)
	enhSrc := crosscheckEnhanceSource(t)

	nodes := []*core.Node{
		{ID: "pt1", Type: "core.pricingtoggle", Props: []byte(`{"plans":[{"name":"A","monthlyPrice":"10","yearlyPrice":"8"}],"advanced":{"syncGroup":"g1"}}`)},
		{ID: "fc1", Type: "core.filterchips", Props: []byte(`{"items":[{"label":"全部"},{"label":"新品"}],"advanced":{"syncGroup":"g1"}}`)},
		{
			ID: "ac1", Type: "core.accordion",
			Props:    []byte(`{"items":[{"title":"一"},{"title":"二"}],"advanced":{"syncGroup":"g1"}}`),
			Children: []*core.Node{{ID: "at1", Type: "core.text", Props: []byte(`{"text":"1"}`)}, {ID: "at2", Type: "core.text", Props: []byte(`{"text":"2"}`)}},
		},
		{ID: "st1", Type: "core.stepper", Props: []byte(`{"steps":[{"label":"第一步"},{"label":"第二步"}],"advanced":{"syncGroup":"g1"}}`)},
	}
	cp := crosscheckCompile(t, set, nodes, WithEnhanceSource(enhSrc))
	if strings.Count(cp.HTML, `data-sync-group="g1"`) != 4 {
		t.Fatalf("四个新增联动组件都应注入 data-sync-group: %s", cp.HTML)
	}
	enh := mustEnhanceScript(t, cp.featureScan().attrs, enhSrc)
	for _, fn := range []string{"initSyncGroups", "initPricingToggles", "initFilterChips"} {
		if !strings.Contains(enh, fn) {
			t.Fatalf("缺少增强函数 %s", fn)
		}
	}
	if !core.SupportsSync("core.pricingtoggle") || !core.SupportsSync("core.filterchips") || !core.SupportsSync("core.accordion") || !core.SupportsSync("core.stepper") {
		t.Fatal("SupportsSync 应包含 pricingtoggle / filterchips / accordion / stepper")
	}
	if core.SupportsSync("core.button") || core.SupportsSync("core.text") || core.SupportsSync("core.container") {
		t.Fatal("SupportsSync 不应包含不支持索引联动的普通组件")
	}
	assertFeatureCrosscheck(t, cp)
}
