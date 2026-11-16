package aihttp

import (
	"testing"

	mw "go_wp/pkg/middleware"
)

// 未注入索引必须按拒绝处理：AI 两个入口（站内 Runner / 外部 MCP）的授权闭包
// 读到 nil 一律 fail closed，装配方只有在数据库策略读出来之后才构造索引。
func TestPermIndexRejectsBeforeInjection(t *testing.T) {
	var index *mw.PermIndex
	if ok, err := casbinAuthorizer(index, 1, "product:create"); err != nil || ok {
		t.Fatalf("未注入索引必须拒绝：ok=%v err=%v", ok, err)
	}
	empty := mw.BuildPermIndex(nil)
	if ok, err := casbinAuthorizer(empty, 1, "product:create"); err != nil || ok {
		t.Fatalf("空索引必须拒绝：ok=%v err=%v", ok, err)
	}
}

// 索引按权限码命中，并带回真实鉴权对象（obj/act 来自数据库策略）。
func TestPermIndexSeesAllRegistrations(t *testing.T) {
	index := mw.BuildPermIndex([]mw.RouteSpec{
		{Method: "POST", Path: "/api/content/create", Perm: "content:create", AuthObject: "/api/content/create", AuthMethod: "POST"},
	})
	if index.Has("product:create") {
		t.Fatal("索引外的权限码不应命中")
	}
	if !index.Has("content:create") {
		t.Fatal("已登记受保护操作应命中")
	}
	specs := index.Of("content:create")
	if len(specs) != 1 || specs[0].AuthObject != "/api/content/create" || specs[0].AuthMethod != "POST" {
		t.Fatalf("索引应带回真实鉴权对象：%+v", specs)
	}
}

// 索引不可变：返回的是副本，调用方改不动内部状态。
func TestPermIndexReturnsCopies(t *testing.T) {
	index := mw.BuildPermIndex([]mw.RouteSpec{
		{Method: "POST", Path: "/api/a", Perm: "a:write"},
	})
	got := index.Of("a:write")
	if len(got) != 1 || got[0].Path != "/api/a" {
		t.Fatalf("索引应命中：%+v", got)
	}
	got[0].Path = "/api/mutated"
	if again := index.Of("a:write"); again[0].Path != "/api/a" {
		t.Fatalf("Of 必须返回副本：%+v", again)
	}
}

func TestPermIndexPermsSorted(t *testing.T) {
	index := mw.BuildPermIndex([]mw.RouteSpec{
		{Method: "POST", Path: "/api/b", Perm: "b:write"},
		{Method: "POST", Path: "/api/a", Perm: "a:write"},
	})
	perms := index.Perms()
	if len(perms) != 2 || perms[0] != "a:write" || perms[1] != "b:write" {
		t.Fatalf("权限码应排序返回：%v", perms)
	}
}
