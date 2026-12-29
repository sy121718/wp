package jet

import (
	"strings"
	"testing"
)

func TestHTMLStructureAfterExpansion(t *testing.T) {
	for _, tc := range []struct{ src, problem string }{
		{`<table><div x-data-item label="编号"></div></table>`, "<table>"},
		{`<dl class="kv"><div x-data-item label="编号"></div></dl>`, ""},
		{`<div><div x-data-item label="编号"></div></div>`, "<dt>"},
		{`<table x-table><template x-slot="head"><th>ID</th></template><td>x</td></table>`, "<tbody>"},
		{`<table x-table><template x-slot="head"><div>ID</div></template></table>`, "<tr>"},
		{`<table x-table><template x-slot="head"><th>ID</th></template><tr><td>1</td></tr></table>`, ""},
		{`<form><form x-action method="post" action="/save"></form></form>`, "<form>"},
		{`<button><input x-field id="x" label="x"></button>`, "<button>"},
		{`<ul><template x-if=".X"><li>1</li></template></ul>`, ""},
		{`<table>{{if .OK}}<tr><td>x</td></tr>{{else}}<div>空</div>{{end}}</table>`, "<table>"},
	} {
		_, err := ExpandAdminSugar("sample.html", "{* 注释 *}\n"+tc.src)
		if tc.problem == "" && err != nil || tc.problem != "" && (err == nil || !strings.Contains(err.Error(), tc.problem) || !strings.Contains(err.Error(), "sample.html:2")) {
			t.Errorf("%s 期望 %q，实际 %v", tc.src, tc.problem, err)
		}
	}
}
