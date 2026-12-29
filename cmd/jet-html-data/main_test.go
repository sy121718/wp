package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go_wp/pkg/view/jet"
)

func TestNativeAttributes(t *testing.T) {
	reg := jet.AdminSugarRegistry()
	data := build(reg)
	lookup := func(element, name string) attribute {
		t.Helper()
		for _, tag := range data.Tags {
			if tag.Name != element {
				continue
			}
			for _, a := range tag.Attributes {
				if a.Name == name {
					return a
				}
			}
		}
		return attribute{}
	}
	for _, host := range data.Tags {
		for _, attr := range host.Attributes {
			switch attr.Name {
			case "x-badge", "x-data-list", "x-empty", "x-bulk-btn":
				t.Errorf("%s 仍提供已退役的 %s 提示", host.Name, attr.Name)
			}
		}
	}
	for _, name := range reg.Tags() {
		spec, _ := reg.Lookup(name)
		elements := spec.WrapElements
		if spec.Element != "" {
			elements = []string{spec.Element}
		}
		for _, element := range elements {
			if got := lookup(element, name); got.ValueSet != "v" || !strings.Contains(got.Description, spec.Block) {
				t.Errorf("%s 缺少 %s 的无值补全或组件信息", element, name)
			}
		}
	}
	write := lookup("form", "x-write")
	for _, part := range []string{"必填 id、action", "class → class-name", "save-label"} {
		if !strings.Contains(write.Description, part) {
			t.Errorf("x-write 缺少 %s", part)
		}
	}
	if lookup("div", "x-write").Name != "" || lookup("form", "action").Name != "" || lookup("div", "x-switch").Name != "" {
		t.Fatal("不应污染其他标签或覆盖 HTML 标准属性")
	}
	if lookup("template", "x-switch").Name == "" || !slices.ContainsFunc(data.Global, func(a attribute) bool { return a.Name == "x-default" && a.ValueSet == "v" }) ||
		!slices.ContainsFunc(data.Global, func(a attribute) bool { return a.Name == "x-case" }) || !slices.Contains(lookup("template", "x-slot").Values, value{"actions"}) {
		t.Fatal("分支或具名插槽提示缺失")
	}
	if lookup("a", "x-resource").ValueSet != "v" || !slices.ContainsFunc(data.Global, func(a attribute) bool { return a.Name == "x-can" }) {
		t.Fatal("授权指令缺失")
	}
	for _, tc := range []struct{ host, name, term string }{
		{"div", "x-tabs", "面板 ID"},
		{"div", "x-data-item", "value 与正文互斥"},
		{"td", "x-row-check", "check-form"},
		{"button", "x-tab", "正文"},
		{"div", "x-tab-panel", "x-tabs"},
		{"div", "x-date-range", "日期输入"},
		{"form", "x-action", "原生字段"},
		{"form", "x-action", "outerHTML"},
		{"button", "x-drawer-trigger", "标题"},
		{"table", "x-table", "data-label"},
		{"input", "x-field", "sr-only"},
		{"input", "x-field", "type=checkbox"},
		{"select", "x-field", "filter-field"},
		{"textarea", "x-field", "sr-only"},
		{"input", "x-field", "aria-describedby"},
		{"input", "x-field", "data-show-if-field"},
		{"select", "x-field", "data-show-if-value"},
		{"textarea", "x-field", "field-hidden"},
		{"select", "x-field", "aria-describedby"},
		{"textarea", "x-field", "aria-describedby"},
		{"div", "x-bulk-bar", "{n}"},
	} {
		if desc := lookup(tc.host, tc.name).Description; !strings.Contains(desc, tc.term) {
			t.Errorf("%s 的 %s 缺少 %s 提示，实际为 %q", tc.host, tc.name, tc.term, desc)
		}
	}
	table := lookup("table", "x-table")
	if !strings.Contains(table.Description, "必填插槽 head") {
		t.Error("公共表格需要 head 插槽提示")
	}
	_, params, _ := strings.Cut(table.Description, "可选 ")
	params, _, _ = strings.Cut(params, "。")
	fields := strings.Split(params, "、")
	for _, field := range []string{"selectable", "actions", "actions-label", "check-form"} {
		if !slices.Contains(fields, field) {
			t.Errorf("表格缺少 %s 提示", field)
		}
	}
	actions := lookup("td", "x-row-actions")
	if actions.ValueSet != "v" || !strings.Contains(actions.Description, "仅用于 x-table") || lookup("tr", "x-row-actions").Name != "" {
		t.Error("行操作指令只应在 td 提示")
	}
	for _, a := range []attribute{lookup("td", "x-empty-cell"), lookup("tr", "x-empty-row")} {
		if !strings.Contains(a.Description, "自动跨列") || strings.Contains(a.Description, "必填 cols") {
			t.Errorf("表内空态应可省略列数，实际提示 %q", a.Description)
		}
	}
	if !strings.Contains(lookup("tr", "x-empty-row").Description, "必填 title") ||
		!strings.Contains(lookup("td", "x-row-check").Description, "必填 value") {
		t.Error("表内空态标题与外部表单勾选框仍需必填参数提示")
	}
}

func TestCheckDoesNotRewrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "html.json")
	data := build(jet.AdminSugarRegistry())
	if err := syncFile(path, false, data); err != nil {
		t.Fatal(err)
	}
	if err := syncFile(path, true, build(jet.AdminSugarRegistry())); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{}"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := syncFile(path, true, data); err == nil {
		t.Fatal("应拒绝过期数据")
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "{}" {
		t.Fatal("检查模式不应写入")
	}
}
