package engine

import (
	"context"
	"strings"
	"testing"
)

func mustContext(t *testing.T) context.Context {
	t.Helper()
	return context.Background()
}

func renderTemplate(t *testing.T, source string, vars VarMap) string {
	t.Helper()
	tpl := newTestTemplate(t, source)
	var out strings.Builder
	if err := tpl.Execute(&out, vars, nil); err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	return out.String()
}

func TestOnceRendersOnlyFirstTime(t *testing.T) {
	got := renderTemplate(t, "{{if once(\"boot\")}}A{{end}}{{if once(\"boot\")}}B{{end}}", nil)
	if got != "A" {
		t.Fatalf("once 应只命中一次，得到 %q", got)
	}
}

func TestPushAndStackCollectFragments(t *testing.T) {
	src := `{{push("scripts", "<script>1</script>")}}{{push("scripts", "<script>2</script>")}}{{push("other", "x")}}[{{stack("scripts")}}]`
	got := renderTemplate(t, src, nil)
	want := "[<script>1</script><script>2</script>]"
	if got != want {
		t.Fatalf("push/stack = %q，期望 %q", got, want)
	}
}

func TestAttrsMergesClassAndEscapesValues(t *testing.T) {
	src := `{{attrs("class=card", "class=p-4 card", "id=a&b", "data-x=1")}}`
	got := renderTemplate(t, src, nil)
	want := ` class="card p-4" id="a&amp;b" data-x="1"`
	if got != want {
		t.Fatalf("attrs = %q，期望 %q", got, want)
	}
}

func TestAttrsAcceptsMapAndRejectsBadNames(t *testing.T) {
	vars := make(VarMap).Set("m", map[string]any{"title": `say "hi"`, "on click": "x", "role": "note"})
	got := renderTemplate(t, `{{attrs(m)}}`, vars)
	if !strings.Contains(got, `title="say &#34;hi&#34;"`) {
		t.Fatalf("属性值应 HTML 转义，得到 %q", got)
	}
	if !strings.Contains(got, `role="note"`) {
		t.Fatalf("合法属性应保留，得到 %q", got)
	}
	if strings.Contains(got, "on click") {
		t.Fatalf("非法属性名必须被丢弃，得到 %q", got)
	}
}

func TestExecuteBlockContextRendersSingleBlock(t *testing.T) {
	set := NewSet(NewInMemLoader())
	tpl, err := set.Parse("blocks.jet", `{{block drawer()}}<div class="drawer">{{.Title}}</div>{{end}}{{block row()}}<tr>{{.Title}}</tr>{{end}}`)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}

	var out strings.Builder
	if err := tpl.ExecuteBlockContext(mustContext(t), &out, "drawer", nil, map[string]string{"Title": "编辑"}); err != nil {
		t.Fatalf("块渲染失败: %v", err)
	}
	if got, want := out.String(), `<div class="drawer">编辑</div>`; got != want {
		t.Fatalf("单块 = %q，期望 %q", got, want)
	}

	out.Reset()
	if err := tpl.ExecuteBlocksContext(mustContext(t), &out, []string{"row", "row"}, nil, map[string]string{"Title": "A"}); err != nil {
		t.Fatalf("多块渲染失败: %v", err)
	}
	if got, want := out.String(), "<tr>A</tr><tr>A</tr>"; got != want {
		t.Fatalf("多块 = %q，期望 %q", got, want)
	}

	if err := tpl.ExecuteBlockContext(mustContext(t), &out, "missing", nil, nil); err == nil {
		t.Fatal("缺失块应返回错误")
	}
}
