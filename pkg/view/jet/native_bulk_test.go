package jet

import (
	"strings"
	"testing"

	"go_wp/pkg/view/ui"
)

func TestNativeBulkSubmitter(t *testing.T) {
	set := NewJetSetFromLoader(NewFSLoader(ui.TemplatesFS(), []string{"admin/partials/bulk_bar.html"}))
	set.AddGlobal("t", func(key, fallback string) string { return fallback })
	calls := 0
	set.AddGlobal("target", func(path string) string { calls++; return path })
	set.AddGlobal("canAccess", func(path, method string) bool { return path == "/save?q=1&x=2" && method == "POST" })
	tpl, err := set.Parse("bulk.html", `<div x-bulk-bar>
 <button type="submit" x-can form="bulk" formmethod="post" :formaction="target(.Path)" name="status" :value=".Value" :disabled=".Locked" class="btn btn-sm btn-danger" t="uiSave" data-confirm-danger t:data-confirm="uiAsk|继续？">保存</button>
 <button type="submit" x-can formmethod="post" :formaction="target(.Denied)">{{.Missing}}</button>
 <button type="submit" form="external" class="safe" :disabled="false" :formaction=".Unsafe"><span>{{.Value}}</span></button>
 <button type="submit" form="external" formnovalidate>取消</button>
 </div>`)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err = tpl.Execute(&out, nil, map[string]any{"Value": "<v>", "Path": "/save?q=1&x=2", "Denied": "/denied", "Unsafe": "javascript:alert(1)", "Locked": true}); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{`data-bulk-template="已选 {n} 项"`, `form="bulk"`, `class="btn btn-sm btn-danger"`, `formmethod="post"`, `formaction="/save?q=1&amp;x=2"`, `name="status"`, `value="&lt;v&gt;"`, `data-confirm="继续？"`, `data-confirm-danger`, `>保存</button>`, `form="external"`, `class="safe"`, `formaction="#"`, `<span>&lt;v&gt;</span></button>`, `form="external" formnovalidate>取消</button>`} {
		if !strings.Contains(got, want) {
			t.Errorf("缺少 %q：%s", want, got)
		}
	}
	if calls != 2 || strings.Count(got, `type="submit"`) != 3 || strings.Count(got, `type="button" class="bulk-clear-btn" data-bulk-clear`) != 1 || strings.Count(got, " disabled") != 1 || strings.Contains(got, "/denied") {
		t.Errorf("守卫或按钮状态失效 %d: %s", calls, got)
	}
	for _, attrs := range []string{`disabled :disabled=".D"`, `data-confirm="重复" t:data-confirm="uiAsk|提示"`, `formaction="/a" :formaction=".Path"`} {
		if _, err := ExpandAdminSugar("bulk.html", `<button type="submit" `+attrs+`>文字</button>`); err == nil {
			t.Errorf("未拒绝 %s", attrs)
		}
	}
}
