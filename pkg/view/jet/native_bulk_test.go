package jet

import (
	"strings"
	"testing"

	"go_wp/pkg/view/ui"
)

func TestNativeBulkSubmitter(t *testing.T) {
	set := NewJetSetFromLoader(NewFSLoader(ui.TemplatesFS(), []string{"admin/partials/bulk_bar.html"}), false, []string{"", ".html"})
	set.AddGlobal("t", func(key, fallback string) string { return fallback })
	calls := 0
	set.AddGlobal("target", func(path string) string { calls++; return path })
	set.AddGlobal("canAccess", func(path, method string) bool { return path == "/save?q=1&x=2" && method == "POST" })
	tpl, err := set.Parse("bulk.html", `<div x-bulk-bar>
 <button x-bulk-btn type="submit" x-can form="bulk" formmethod="post" :formaction="target(.Path)" name="status" :value=".Value" :disabled=".Locked" t="uiSave" danger confirm="继续？">保存</button>
 <button x-bulk-btn type="submit" x-can formmethod="post" :formaction="target(.Denied)">{{.Missing}}</button>
 <button x-bulk-btn type="submit" form="external" class="safe" :disabled="false" :formaction=".Unsafe"><span>{{.Value}}</span></button>
 <button x-bulk-btn type="submit" form="legacy" formnovalidate label="取消"></button>
 </div>`)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err = tpl.Execute(&out, nil, map[string]any{"Value": "<v>", "Path": "/save?q=1&x=2", "Denied": "/denied", "Unsafe": "javascript:alert(1)", "Locked": true}); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{`data-bulk-template="已选 {n} 项"`, `form="bulk"`, `formmethod="post"`, `formaction="/save?q=1&amp;x=2"`, `name="status"`, `value="&lt;v&gt;"`, `data-confirm="继续？"`, `data-confirm-danger`, `>保存</button>`, `form="external"`, `class="safe"`, `formaction="#"`, `<span>&lt;v&gt;</span></button>`, `form="legacy" formnovalidate>取消</button>`} {
		if !strings.Contains(got, want) {
			t.Errorf("缺少 %q：%s", want, got)
		}
	}
	if calls != 2 || strings.Count(got, "<button ") != 3 || strings.Count(got, " disabled") != 1 || strings.Contains(got, "/denied") {
		t.Errorf("守卫或按钮状态失效 %d: %s", calls, got)
	}
	for _, attrs := range []string{`label="重复">文字`, `type="button" label="错误">`, `confirm="提示" data-confirm="重复">文字`, `danger data-confirm-danger>文字`, `disabled :disabled=".D">文字`, `onclick="bad()">文字`} {
		if _, err := ExpandAdminSugar("bulk.html", `<button x-bulk-btn type="submit" `+attrs+`</button>`); err == nil {
			t.Errorf("未拒绝 %s", attrs)
		}
	}
}
