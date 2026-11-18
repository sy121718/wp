package builder

import (
	"testing"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

func diagnosePage(nodes ...*core.Node) *Page {
	return &Page{
		Settings: PageSettings{Layout: PageLayout{Mode: LayoutFull}},
		Root:     nodes,
	}
}

func diagnoseHeading(id string, props json.RawMessage) *core.Node {
	return &core.Node{ID: id, Type: "core.heading", Props: props}
}

func assertIssue(t *testing.T, issues []NodeIssue, path, nodeID, severity string) {
	t.Helper()
	for _, issue := range issues {
		if issue.Path == path {
			if issue.NodeID != nodeID || issue.Severity != severity {
				t.Fatalf("路径 %s 的问题定位不符: %+v", path, issue)
			}
			return
		}
	}
	t.Fatalf("缺少路径 %s 的问题，实际: %+v", path, issues)
}

func TestDiagnosePage(t *testing.T) {
	t.Run("1incomplete加2invalid共3条且顺序稳定", func(t *testing.T) {
		page := diagnosePage(&core.Node{
			ID: "body", Type: "core.container", Props: containerProps(),
			Children: []*core.Node{
				{ID: "empty-text", Type: "core.text", Props: json.RawMessage(`{"mode":"plaintext","text":""}`)},
				{ID: "bad-list", Type: "core.list", Props: json.RawMessage(`{"style":"bad"}`)},
				{ID: "unknown", Type: "core.unknown"},
			},
		})
		issues := DiagnosePage(page)
		if len(issues) != 3 {
			t.Fatalf("应得到 3 条问题，实际 %d: %+v", len(issues), issues)
		}
		want := []struct{ path, id, severity string }{
			{"root[0].children[0]", "empty-text", SeverityIncomplete},
			{"root[0].children[1]", "bad-list", SeverityInvalid},
			{"root[0].children[2]", "unknown", SeverityInvalid},
		}
		for i, w := range want {
			if issues[i].Path != w.path || issues[i].NodeID != w.id || issues[i].Severity != w.severity {
				t.Fatalf("第 %d 条顺序/定位不符: %+v，期望 %+v", i, issues[i], w)
			}
		}
	})

	t.Run("合法container内坏heading只1条", func(t *testing.T) {
		page := diagnosePage(&core.Node{
			ID: "body", Type: "core.container", Props: containerProps(),
			Children: []*core.Node{
				diagnoseHeading("bad-heading", json.RawMessage(`{"text":"标题","weight":"abc"}`)),
			},
		})
		issues := DiagnosePage(page)
		if len(issues) != 1 {
			t.Fatalf("非法配置不应记到合法父节点: %+v", issues)
		}
		assertIssue(t, issues, "root[0].children[0]", "bad-heading", SeverityInvalid)
	})

	t.Run("两个root同ID", func(t *testing.T) {
		page := diagnosePage(
			diagnoseHeading("same", json.RawMessage(`{"text":"一"}`)),
			diagnoseHeading("same", json.RawMessage(`{"text":"二"}`)),
		)
		issues := DiagnosePage(page)
		if len(issues) != 1 {
			t.Fatalf("应只有重复 ID 一条，实际: %+v", issues)
		}
		assertIssue(t, issues, "root[1]", "same", SeverityInvalid)
	})

	t.Run("不同子树同ID", func(t *testing.T) {
		page := diagnosePage(&core.Node{
			ID: "body", Type: "core.container", Props: containerProps(),
			Children: []*core.Node{
				{ID: "left", Type: "core.container", Props: containerProps(), Children: []*core.Node{
					diagnoseHeading("dup", json.RawMessage(`{"text":"左"}`)),
				}},
				{ID: "right", Type: "core.container", Props: containerProps(), Children: []*core.Node{
					diagnoseHeading("dup", json.RawMessage(`{"text":"右"}`)),
				}},
			},
		})
		issues := DiagnosePage(page)
		if len(issues) != 1 {
			t.Fatalf("跨子树重复 ID 应只记一次，实际: %+v", issues)
		}
		assertIssue(t, issues, "root[0].children[1].children[0]", "dup", SeverityInvalid)
	})

	t.Run("自定义ID冲突", func(t *testing.T) {
		page := diagnosePage(
			diagnoseHeading("a", json.RawMessage(`{"text":"甲","advanced":{"customId":"hero"}}`)),
			diagnoseHeading("b", json.RawMessage(`{"text":"乙","advanced":{"customId":"hero"}}`)),
		)
		issues := DiagnosePage(page)
		if len(issues) != 1 {
			t.Fatalf("自定义 ID 冲突应只记一次，实际: %+v", issues)
		}
		assertIssue(t, issues, "root[1]", "b", SeverityInvalid)
	})

	t.Run("父子同时非法分别定位", func(t *testing.T) {
		page := diagnosePage(&core.Node{
			ID: "body", Type: "core.container",
			Props: json.RawMessage(`{"tag":"section","layout":{"engine":"bad"}}`),
			Children: []*core.Node{
				diagnoseHeading("child", json.RawMessage(`{"text":"子","weight":"abc"}`)),
			},
		})
		issues := DiagnosePage(page)
		if len(issues) != 2 {
			t.Fatalf("父子非法应分别定位，实际: %+v", issues)
		}
		assertIssue(t, issues, "root[0]", "body", SeverityInvalid)
		assertIssue(t, issues, "root[0].children[0]", "child", SeverityInvalid)
	})

	t.Run("nil子节点", func(t *testing.T) {
		page := diagnosePage(&core.Node{
			ID: "body", Type: "core.container", Props: containerProps(),
			Children: []*core.Node{nil},
		})
		issues := DiagnosePage(page)
		if len(issues) != 1 {
			t.Fatalf("nil 子节点应记一条，实际: %+v", issues)
		}
		assertIssue(t, issues, "root[0].children[0]", "", SeverityInvalid)
	})

	t.Run("未知类型", func(t *testing.T) {
		issues := DiagnosePage(diagnosePage(&core.Node{ID: "mystery", Type: "core.unknown"}))
		if len(issues) != 1 {
			t.Fatalf("未知类型应记一条，实际: %+v", issues)
		}
		assertIssue(t, issues, "root[0]", "mystery", SeverityInvalid)
	})

	t.Run("settings非法", func(t *testing.T) {
		page := &Page{Settings: PageSettings{}, Root: []*core.Node{
			diagnoseHeading("ok", json.RawMessage(`{"text":"标题"}`)),
		}}
		issues := DiagnosePage(page)
		if len(issues) != 1 {
			t.Fatalf("settings 非法应记一条，实际: %+v", issues)
		}
		if issues[0].Path != "settings.layout.mode" || issues[0].NodeID != "" || issues[0].Severity != SeverityInvalid {
			t.Fatalf("页面级问题定位不符: %+v", issues[0])
		}
	})

	t.Run("越界深度后分支停止", func(t *testing.T) {
		deep := &core.Node{ID: "c-11", Type: "core.container", Props: containerProps(), Children: []*core.Node{
			{ID: "too-deep", Type: "core.unknown"},
		}}
		cur := deep
		for i := 10; i >= 1; i-- {
			cur = &core.Node{ID: "c-" + itoa(i), Type: "core.container", Props: containerProps(), Children: []*core.Node{cur}}
		}
		issues := DiagnosePage(diagnosePage(cur))
		if len(issues) != 1 {
			t.Fatalf("越界深度应只记一条并剪枝，实际: %+v", issues)
		}
		if issues[0].NodeID != "c-11" || issues[0].Severity != SeverityInvalid {
			t.Fatalf("越界问题定位不符: %+v", issues[0])
		}
	})

	t.Run("坏props不连累缺省值", func(t *testing.T) {
		page := diagnosePage(
			&core.Node{ID: "broken", Type: "core.text", Props: json.RawMessage(`{bad`)},
			&core.Node{ID: "spacer", Type: "core.spacer", Props: json.RawMessage(`{}`)},
		)
		issues := DiagnosePage(page)
		if len(issues) != 1 {
			t.Fatalf("只有坏 props 节点应报错，缺省值节点不应被连累: %+v", issues)
		}
		assertIssue(t, issues, "root[0]", "broken", SeverityInvalid)
	})

	t.Run("缺省props不误报", func(t *testing.T) {
		page := diagnosePage(
			&core.Node{ID: "spacer", Type: "core.spacer", Props: json.RawMessage(`{}`)},
			&core.Node{ID: "divider", Type: "core.divider", Props: json.RawMessage(``)},
		)
		if issues := DiagnosePage(page); len(issues) != 0 {
			t.Fatalf("缺省 props 不应产生问题: %+v", issues)
		}
	})
}

func TestDiagnosticsDoNotMutatePage(t *testing.T) {
	page := incompletePreviewPage()
	before, err := json.Marshal(page)
	if err != nil {
		t.Fatal(err)
	}
	propsBefore := make([][]byte, 0, 3)
	for _, child := range page.Root[0].Children {
		propsBefore = append(propsBefore, append([]byte(nil), child.Props...))
	}

	issues := DiagnosePage(page)
	if len(issues) == 0 {
		t.Fatal("测试文档应产生诊断")
	}

	after, err := json.Marshal(page)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatalf("诊断修改了页面对象:\nbefore=%s\nafter=%s", before, after)
	}
	for i, child := range page.Root[0].Children {
		if string(child.Props) != string(propsBefore[i]) {
			t.Fatalf("诊断修改了节点 %s 的 props: %s", child.ID, child.Props)
		}
	}
}
