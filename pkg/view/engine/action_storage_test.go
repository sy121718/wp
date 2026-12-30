package engine

import (
	"strings"
	"testing"
)

func TestParsedActionStorage(t *testing.T) {
	const source = "{{ x := \"<item>\" }}\n{{ v := x; echo(v) | upper | echo }}{{ x }}"
	set := NewSet(NewInMemLoader())
	tpl, err := set.Parse("action.jet", source)
	if err != nil {
		t.Fatal(err)
	}
	if len(tpl.Root.Nodes) != 4 {
		t.Fatalf("动作或换行丢失：%s", tpl)
	}
	assign := tpl.Root.Nodes[0].(*ActionNode)
	multi := tpl.Root.Nodes[2].(*ActionNode)
	one := tpl.Root.Nodes[3].(*ActionNode)
	if assign.Set == nil || assign.Pipe != nil ||
		multi.Set == nil || multi.Pipe == nil || len(multi.Pipe.Cmds) != 3 ||
		one.Set != nil || one.Pipe == nil || len(one.Pipe.Cmds) != 1 {
		t.Fatalf("赋值、组合动作或单命令结构变化：%s", tpl)
	}
	first := multi.Pipe.Cmds[0]
	if multi.Pos != Pos(strings.Index(source, "v :=")) || multi.Line != 2 ||
		multi.Pipe.Pos != Pos(strings.IndexByte(source, '|')) || multi.Pipe.Line != 2 ||
		first.Pos != multi.Pipe.Pos || first.Type() != NodeCommand ||
		first.CallExprNode.Pos != Pos(strings.Index(source, "echo(")) || first.CallExprNode.Line != 2 || first.CallExprNode.Type() != NodeCallExpr {
		t.Fatalf("动作、管道或调用位置变化：%+v %+v %+v %+v", multi.NodeBase, multi.Pipe.NodeBase, first.NodeBase, first.CallExprNode.NodeBase)
	}
	vars := VarMap{}.Set("echo", func(s string) string { return s }).Set("upper", strings.ToUpper)
	var out strings.Builder
	if err := tpl.Execute(&out, vars, nil); err != nil {
		t.Fatal(err)
	}
	if out.String() != "\n&lt;ITEM&gt;&lt;item&gt;" {
		t.Fatalf("管道顺序或转义变化：%q", out.String())
	}
}

func TestParsedEmptyList(t *testing.T) {
	loader := NewInMemLoader()
	loader.Set("layout.jet", "base")
	loader.Set("lib.jet", `{{block sample()}}sample{{end}}`)
	for _, dev := range []bool{false, true} {
		set := NewSet(loader, DevelopmentMode(dev))
		for _, src := range []string{"", `{{extends "layout.jet"}}`, `{{import "lib.jet"}}`} {
			tpl, expanded, err := set.ParseWithSource("empty.jet", src)
			if err != nil {
				t.Fatal(err)
			}
			if expanded != src || tpl.Root == nil || len(tpl.Root.Nodes) != 0 {
				t.Fatalf("空列表或展开结果变化：%q", src)
			}
		}
	}
}

func BenchmarkParseActionList(b *testing.B) {
	set := NewSet(NewInMemLoader())
	source := strings.Repeat(`<p>{{ title }} {{ echo(value) | upper }}</p>`, 32)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := set.Parse("actions.html", source); err != nil {
			b.Fatal(err)
		}
	}
}
