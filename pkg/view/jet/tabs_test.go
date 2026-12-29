package jet

import (
	engine "go_wp/pkg/view/engine"
	"go_wp/pkg/view/ui"
	"strings"
	"testing"
)

func TestTabsInitialSelection(t *testing.T) {
	set := NewJetSetFromLoader(NewFSLoader(ui.TemplatesFS(), []string{"admin/partials/tabs_shell.html"}))
	tpl, err := set.Parse("tabs.html", `
<div x-tabs :active="initial()">
 <div><div x-tab-list t:ariaLabel="tabLabel|报表与明细">
  <button x-tab panel="a" t="testTab">概览</button>
  <button x-tab panel="b"><span>{{.Title}}</span></button>
 </div></div>
 <div x-tab-panel panel="a">概览</div>
 <div x-tab-panel panel="b">
  <div x-tabs active="sub">
   <div x-tab-list><button x-tab panel="sub" label="明细"></button></div>
   <div x-tab-panel panel="sub">明细</div>
  </div>
 </div>
 <div x-tab-panel panel="c" lazy>末项</div>
</div>`)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	vars := engine.VarMap{}
	vars.Set("t", func(key, fallback string) string { return fallback })
	calls := 0
	vars.Set("initial", func() string { calls++; return "b" })
	if err := tpl.Execute(&out, vars, map[string]string{"Title": "<详情>"}); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("父级选择求值 %d 次", calls)
	}
	for _, want := range []string{`role="tablist" data-slot="tabs-list" aria-label="报表与明细"`, `aria-controls="a" aria-selected="false" tabindex="-1">概览`, `aria-controls="b" aria-selected="true"><span>&lt;详情&gt;</span>`, `aria-controls="sub" aria-selected="true">明细`, `aria-labelledby="a-tab" hidden>`, `aria-labelledby="b-tab">`, `aria-labelledby="sub-tab">`, `aria-labelledby="c-tab" data-lazy-panel hidden>`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("未渲染 %s，得到 %s", want, out.String())
		}
	}
}

func TestTabsProtectOwnedAttributes(t *testing.T) {
	for _, src := range []string{`<div x-tab-list role="tablist"></div>`, `<div x-tab-list class="local"></div>`, `<div x-tabs data-tabs></div>`, `<div x-tabs data-slot="tabs"></div>`} {
		if _, err := ExpandAdminSugar("tabs.html", src); err == nil {
			t.Errorf("不应允许覆盖页签受管属性 %s", src)
		}
	}
}

func TestTabsFormValues(t *testing.T) {
	set := NewJetSetFromLoader(NewFSLoader(ui.TemplatesFS(), []string{"admin/partials/tabs_shell.html"}))
	tpl, err := set.Parse("tabs.html", `<div x-tabs input="traffic-view">
		<button x-tab panel="a" value="paths" label="路径"></button>
		<button x-tab panel="b" :value=".Ref"><span>来源</span></button>
		<button x-tab panel="c" value="" label="全部"></button>
	</div>`)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := tpl.Execute(&out, nil, map[string]string{"Ref": "a&b"}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`data-tabs-input="traffic-view"`, `value="paths"`, `value="a&amp;b"`, `value=""`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("缺少 %s，实际 %s", want, out.String())
		}
	}
}
