package core

import (
	"fmt"
	"strings"
	"testing"
)

func TestRegisterRejectsMissingOrDuplicateView(t *testing.T) {
	const typeName = "core.test_registration"
	component := fakeComponent{t: typeName}
	t.Cleanup(func() { delete(registry, typeName) })

	mustReject := func(buildView NodeViewFunc, reason string) {
		t.Helper()
		defer func() {
			if got := fmt.Sprint(recover()); !strings.Contains(got, reason) {
				t.Fatalf("期望拒绝登记并报告 %q，实际 %s", reason, got)
			}
		}()
		Register(component, buildView)
	}
	mustReject(nil, "视图构建函数")
	if _, err := Lookup(typeName); err == nil {
		t.Fatal("视图缺失的组件不得进入注册表")
	}
	Register(component, fakeNodeView)
	mustReject(func(*Node, bool, *RenderContext) (*NodeView, error) {
		t.Fatal("重复登记不得替换已有视图")
		return nil, nil
	}, "重复登记")
	buildView, ok := LookupViewBuilder(typeName)
	if !ok {
		t.Fatal("重复登记不得清掉已有视图")
	}
	if view, err := buildView(&Node{ID: "original", Type: typeName}, false, nil); err != nil || view == nil || view.NodeID != "original" {
		t.Fatalf("已有视图未保留: %+v, %v", view, err)
	}
}
