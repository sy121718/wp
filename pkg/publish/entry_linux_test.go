package publish

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParentAndChildPublishIndependently(t *testing.T) {
	for _, parentFirst := range []bool{true, false} {
		s, parent, child := switchFixture(t)
		steps := []PathChange{{Path: "/shop", After: parent}, {Path: "/shop/checkout", After: child}}
		if !parentFirst {
			steps[0], steps[1] = steps[1], steps[0]
		}
		for _, step := range steps {
			if err := s.Activate(step.Path, step.After); err != nil {
				t.Fatalf("激活 %s: %v", step.Path, err)
			}
		}
		inspect := func(path string, want Locator) {
			t.Helper()
			st, err := s.Inspect(path)
			if err != nil || st.Locator == nil || *st.Locator != want {
				t.Fatalf("%s：%+v %v", path, st, err)
			}
		}
		inspect("/shop", parent)
		inspect("/shop/checkout", child)
		if err := s.Switch(t.Context(), []PathChange{
			{Path: "/shop", Before: parent, After: child},
			{Path: "/shop/checkout/review", After: parent},
			{Path: "/shop/checkout", Before: child, After: parent},
		}); err != nil {
			t.Fatal(err)
		}
		inspect("/shop", child)
		inspect("/shop/checkout", parent)
		inspect("/shop/checkout/review", parent)
		if err := s.Deactivate("/shop/checkout"); err != nil {
			t.Fatal(err)
		}
		inspect("/shop", child)
		inspect("/shop/checkout/review", parent)
		if st, err := s.Inspect("/shop/checkout"); err != nil || st.Kind != PublicationNone {
			t.Fatalf("撤销异常：%+v %v", st, err)
		}
		if err := s.Deactivate("/shop/checkout/review"); err != nil {
			t.Fatal(err)
		}
		inspect("/shop", child)
	}
}

func TestRejectForeignAncestorForEveryPublicationOperation(t *testing.T) {
	s, loc, _ := switchFixture(t)
	outside := t.TempDir()
	file := filepath.Join(outside, "item")
	if err := os.WriteFile(file, []byte("原值"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(s.ActiveRoot, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(s.ActiveRoot, "bad")); err != nil {
		t.Fatal(err)
	}
	const path = "/bad/item"
	if err := s.Activate(path, loc); err == nil {
		t.Fatal("激活穿过外部链接")
	}
	if err := s.Switch(t.Context(), []PathChange{{Path: path, After: loc}}); err == nil {
		t.Fatal("批次穿过外部链接")
	}
	if _, err := s.Inspect(path); err == nil {
		t.Fatal("检查穿过外部链接")
	}
	if err := s.Deactivate(path); err == nil {
		t.Fatal("撤销穿过外部链接")
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != "原值" {
		t.Fatalf("外部文件受损：%q %v", data, err)
	}
}

func TestParentLinkRemainsInItsPublicationSpace(t *testing.T) {
	base, old, next := switchFixture(t)
	one, err := PublicationStoreForSpace(base.ActiveRoot, "one")
	if err != nil {
		t.Fatal(err)
	}
	two, err := PublicationStoreForSpace(base.ActiveRoot, "two")
	if err != nil {
		t.Fatal(err)
	}
	if err := two.Activate("/store", next); err != nil {
		t.Fatal(err)
	}
	if err := one.Switch(t.Context(), []PathChange{{Path: "/store", After: old}, {Path: "/store/cart", After: next}}); err != nil {
		t.Fatal(err)
	}
	for s, want := range map[*LocalPublicationStore]Locator{one: old, two: next} {
		st, err := s.Inspect("/store")
		if err != nil || st.Locator == nil || *st.Locator != want {
			t.Fatalf("%s 入口错位：%+v %v", s.SpaceID, st, err)
		}
	}
	if st, err := two.Inspect("/store/cart"); err != nil || st.Kind != PublicationNone {
		t.Fatalf("子页跨站：%+v %v", st, err)
	}
	if _, ok := ResolveActiveEntry(one.ActiveRoot, "store/"+directoryEntry); ok {
		t.Fatal("内部物理链接被当作可访问入口")
	}
	if err := one.Activate("/store/"+directoryEntry, next); err == nil {
		t.Fatal("内部物理链接被当作可发布路径")
	}
	if err := os.RemoveAll(filepath.Join(filepath.Dir(filepath.Dir(base.ActiveRoot)), old.Key)); err != nil {
		t.Fatal(err)
	}
	issues, checked, err := one.AuditActiveLinks()
	if err != nil || checked != 2 || len(issues) != 1 || issues[0].URLPath != "/store" {
		t.Fatalf("审计应报告真实父页地址：%+v %d %v", issues, checked, err)
	}
}
