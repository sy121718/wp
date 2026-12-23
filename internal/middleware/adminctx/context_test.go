package adminctx

import (
	"context"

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

	tree []admindto.MenuTreeNode
	terr error

	effectiveCalls int
	treeCalls      int
}

func (s *authzStub) IsSuperAdmin(context.Context, uint64) (bool, error) { return false, nil }
func (s *authzStub) GetRoleCodesByUserID(context.Context, uint64) ([]string, error) {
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

func (s *authzStub) BuildAuthorizedTree(_ context.Context, canAccess func(string, string) bool) ([]admindto.MenuTreeNode, error) {
	s.treeCalls++
	return s.tree, s.terr
}

func servePermContext(t *testing.T, authz admincontract.NavigationService, before web.Middleware) *web.Ctx {
	t.Helper()
	var reached bool
	snapshot := web.NewContext(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/admin/pages", nil))
	r := web.New(nil)
	if before != nil {
		r.Use(before)
	}
	r.Use(Navigation(authz))
	r.Page().GET("/admin/pages", func(c *web.Ctx) {
		reached = true
		for _, k := range []string{NavTreeKey} {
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

func TestNavigationOnlyBuildsAuthenticatedPages(t *testing.T) {
	st := &authzStub{tree: []admindto.MenuTreeNode{{ID: 1}}}
	for _, uid := range []any{nil, int64(0), "7", int64(7)} {
		c := servePermContext(t, st, withUser(uid))
		if _, ok := c.Get(NavTreeKey); ok != (uid == int64(7)) {
			t.Fatalf("用户 %v 导航异常", uid)
		}
	}
	r := web.New(nil)
	r.Use(withUser(int64(7)), Navigation(st))
	r.Fragment().GET("/part", func(c *web.Ctx) { c.WriteHeader(204) })
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/part", nil))
	if st.treeCalls != 1 || st.effectiveCalls != 0 {
		t.Fatalf("导航查询 %d 次，权限码查询 %d 次", st.treeCalls, st.effectiveCalls)
	}
}

func (*authzStub) ResourceLabels(context.Context) (map[admincontract.ResourceKey]admincontract.ResourceLabel, error) {
	return nil, nil
}
