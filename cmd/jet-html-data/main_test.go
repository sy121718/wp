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
	if lookup("template", "x-switch").Name == "" || lookup("template", "x-default").ValueSet != "v" || !slices.Contains(lookup("template", "x-slot").Values, value{"actions"}) {
		t.Fatal("分支或具名插槽提示缺失")
	}
	if lookup("a", "x-resource").ValueSet != "v" || !slices.ContainsFunc(data.Global, func(a attribute) bool { return a.Name == "x-can" }) {
		t.Fatal("授权指令缺失")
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
