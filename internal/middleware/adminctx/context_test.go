package adminctx

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	admincontract "go_wp/internal/module/admin/contract"
	admindto "go_wp/internal/module/admin/dto"
	"go_wp/pkg/web"
)

type authzStub struct {
	codes []string
	aerr  error

	buttonList []string
	berr       error

	tree []admindto.MenuTreeNode
	terr error

	effectiveCalls  int
	buttonCalls     int
	treeCalls       int
	lastButtonCodes []string
}

func (s *authzStub) IsSuperAdmin(context.Context, uint64) (bool, error) { return false, nil }
func (s *authzStub) GetRoleCodesByUserID(context.Context, uint64) ([]string, error) {
	return nil, nil
}
func (s *authzStub) GetPermissionCodesByIDs(context.Context, []uint64) ([]string, error) {
	return nil, nil
}
func (s *authzStub) ListByCodes(context.Context, []string) ([]admindto.PermBrief, error) {
	return nil, nil
}
func (s *authzStub) ExistsEnabledCode(context.Context, string) (bool, error) { return false, nil }

func (s *authzStub) ListEnabledPermissions(context.Context) ([]admindto.PermBrief, error) {
	return nil, nil
}

func (s *authzStub) ListByPathMethod(context.Context, string, string) ([]admindto.PermBrief, error) {
	return nil, nil
}

func (s *authzStub) EffectivePermissionCodes(context.Context, uint64) ([]string, error) {
	s.effectiveCalls++
	return s.codes, s.aerr
}

func (s *authzStub) AuthorizedButtonCodes(_ context.Context, codes []string) ([]string, error) {
	s.buttonCalls++
	s.lastButtonCodes = codes
	return s.buttonList, s.berr
}

func (s *authzStub) BuildAuthorizedTree(_ context.Context, codes []string) ([]admindto.MenuTreeNode, error) {
	s.treeCalls++
	return s.tree, s.terr
}

func servePermContext(t *testing.T, authz admincontract.AuthzContextService, before web.Middleware) *web.Ctx {
	t.Helper()
	var reached bool
	snapshot := web.NewContext(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/admin/pages", nil))
	r := web.New(nil)
	if before != nil {
		r.Use(before)
	}
	r.Use(PermContextMiddleware(authz))
	r.GET("/admin/pages", func(c *web.Ctx) {
		reached = true
		for _, k := range []string{PermSetKey, NavTreeKey} {
			if v, ok := c.Get(k); ok {
				snapshot.Set(k, v)
			}
		}
		c.WriteHeader(http.StatusNoContent)
	})
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/admin/pages", nil))
	if !reached {
		t.Fatal("handler 未被到达：权限上下文中间件没有 c.Next()（整页会空白）")
	}
	return snapshot
}

func withUser(uid any) web.Middleware {
	return func(c *web.Ctx) {
		c.Set("user_id", uid)
		c.Next()
	}
}

func permSetOf(t *testing.T, c *web.Ctx) map[string]bool {
	t.Helper()
	v, ok := c.Get(PermSetKey)
	if !ok {
		t.Fatal("上下文里没有 perm_set 键（Prepare 注入的 PermSet 会恒为空 map，按钮与菜单全消失）")
	}
	m, ok := v.(map[string]bool)
	if !ok {
		t.Fatalf("perm_set 的类型不是 map[string]bool：%T（Prepare 的类型断言会失败）", v)
	}
	return m
}

func TestContextKeysAreWireContract(t *testing.T) {
	if PermSetKey != "perm_set" || NavTreeKey != "nav_tree" {
		t.Fatalf("上下文键漂移：perm_set=%q nav_tree=%q", PermSetKey, NavTreeKey)
	}
}

func TestMiddlewareWritesBothSetsAndTree(t *testing.T) {
	tree := []admindto.MenuTreeNode{{ID: 1, Type: 1, Title: "内容"}}
	st := &authzStub{codes: []string{"page:view"}, tree: tree}

	c := servePermContext(t, st, withUser(int64(7)))

	set := permSetOf(t, c)
	if len(set) != 1 || !set["page:view"] {
		t.Fatalf("权限集与桩返回不一致：%#v", set)
	}
	got, ok := c.Get(NavTreeKey)
	if !ok {
		t.Fatal("授权树没写进上下文（侧栏会整块为空）")
	}
	if tree2, ok := got.([]admindto.MenuTreeNode); !ok || len(tree2) != 1 || tree2[0].Title != "内容" {
		t.Fatalf("上下文里的授权树与桩返回不一致：%#v", got)
	}
	if st.effectiveCalls != 1 || st.buttonCalls != 0 || st.treeCalls != 1 {
		t.Fatalf("成功路径应查权限与建树各一次且不查废弃按钮集，实际 effective=%d button=%d tree=%d", st.effectiveCalls, st.buttonCalls, st.treeCalls)
	}
}

func TestMiddlewareFailClosedOnPermissionQueryError(t *testing.T) {
	st := &authzStub{
		codes:      []string{"*:*", "page:view"},
		aerr:       errors.New("权限上下文查询失败（桩）"),
		buttonList: []string{"page.edit"},
		tree:       []admindto.MenuTreeNode{{ID: 1, Type: 1, Title: "内容"}},
	}

	c := servePermContext(t, st, withUser(int64(7)))

	set := permSetOf(t, c)
	if len(set) != 0 {
		t.Fatalf("查询失败时权限集必须为空，实际 %#v（fail-open：日志说空集、行为却照授权）", set)
	}
	if v, ok := c.Get(NavTreeKey); ok {
		t.Fatalf("查询失败时不得注入授权树，实际 %#v", v)
	}
	if st.buttonCalls != 0 || st.treeCalls != 0 {
		t.Fatalf("查询失败后按钮查询与建树都不该被调用，实际 button=%d tree=%d（丢弃 codes 必须连带跳过下游）", st.buttonCalls, st.treeCalls)
	}
}

func TestMiddlewareWithoutUserLeavesSetsEmpty(t *testing.T) {
	cases := []struct {
		name   string
		before web.Middleware
	}{
		{"无 user_id", func(c *web.Ctx) { c.Next() }},
		{"user_id 类型不符", withUser("7")},
		{"user_id 为 0", withUser(int64(0))},
		{"user_id 为负数", withUser(int64(-1))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := &authzStub{codes: []string{"page:view"}}
			c := servePermContext(t, st, tc.before)
			if set := permSetOf(t, c); len(set) != 0 {
				t.Fatalf("权限集必须为空，实际 %#v", set)
			}
			if v, ok := c.Get(NavTreeKey); ok {
				t.Fatalf("不得注入授权树，实际 %#v", v)
			}
			if st.effectiveCalls != 0 || st.buttonCalls != 0 || st.treeCalls != 0 {
				t.Fatalf("无可信身份时不该查任何东西，实际 effective=%d button=%d tree=%d", st.effectiveCalls, st.buttonCalls, st.treeCalls)
			}
		})
	}
}

func TestMiddlewareNilAuthzDoesNotPanic(t *testing.T) {
	c := servePermContext(t, nil, withUser(int64(7)))
	if set := permSetOf(t, c); len(set) != 0 {
		t.Fatalf("权限集必须为空，实际 %#v", set)
	}
	if v, ok := c.Get(NavTreeKey); ok {
		t.Fatalf("不得注入授权树，实际 %#v", v)
	}
}

func TestMiddlewarePartialFailuresKeepTheOtherHalves(t *testing.T) {
	t.Run("建树失败", func(t *testing.T) {
		st := &authzStub{
			codes: []string{"page:view"},
			terr:  errors.New("导航菜单树构建失败（桩）"),
		}
		c := servePermContext(t, st, withUser(int64(7)))
		if set := permSetOf(t, c); !set["page:view"] {
			t.Fatalf("建树失败不该影响权限集：%#v", set)
		}
		if v, ok := c.Get(NavTreeKey); ok {
			t.Fatalf("建树失败时不得注入授权树，实际 %#v", v)
		}
	})
}

func TestMiddlewareSkipsNavTreeOnFragmentRoute(t *testing.T) {
	tree := []admindto.MenuTreeNode{{ID: 1, Type: 1, Title: "内容"}}
	st := &authzStub{codes: []string{"page:view"}, tree: tree}

	snapshot := web.NewContext(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/admin/widget", nil))
	var reached bool
	r := web.New(nil)
	r.Use(withUser(int64(7)), PermContextMiddleware(st))
	r.GET("/admin/widget", func(c *web.Ctx) {
		reached = true
		for _, k := range []string{PermSetKey, NavTreeKey} {
			if v, ok := c.Get(k); ok {
				snapshot.Set(k, v)
			}
		}
		c.WriteHeader(http.StatusNoContent)
	}).Fragment()
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/admin/widget", nil))

	if !reached {
		t.Fatal("handler 未被到达")
	}
	if set := permSetOf(t, snapshot); !set["page:view"] {
		t.Fatalf("片段路由仍需注入权限集，实际 %#v", set)
	}
	if st.treeCalls != 0 {
		t.Fatalf("片段路由不应构建侧栏菜单树，实际 BuildAuthorizedTree 调用 %d 次", st.treeCalls)
	}
	if v, ok := snapshot.Get(NavTreeKey); ok {
		t.Fatalf("片段路由不应注入 NavTreeKey，实际 %#v", v)
	}
}
