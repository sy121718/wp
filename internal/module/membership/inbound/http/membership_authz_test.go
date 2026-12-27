package membershiphttp

import (
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/web"
	"net/http"
	"testing"
)

func TestMembershipAssignmentKeepsWriteAsPrimaryGuard(t *testing.T) {
	r := web.New(nil)
	setupMembershipRoutes(r.Group("/api"), nil, &stubMembershipService{}, nil)
	for _, tc := range []struct {
		path  string
		extra []mw.AuthzTarget
	}{
		{"/api/membership/assign/set", []mw.AuthzTarget{{Obj: "/api/customer/list", Act: http.MethodGet}, {Obj: "/api/membership/tier/list", Act: http.MethodGet}}},
		{"/api/membership/assign/unlock", []mw.AuthzTarget{{Obj: "/api/customer/list", Act: http.MethodGet}}},
	} {
		raw, ok := r.RouteMeta(http.MethodPost, tc.path, mw.RouteAuthzMetaKey)
		if !ok {
			t.Fatal("缺主守卫", tc.path)
		}
		target, ok := raw.(mw.AuthzTarget)
		if !ok || target.Obj != tc.path || target.Act != http.MethodPost {
			t.Fatalf("主授权对象必须保持本动作 %s %+v", tc.path, raw)
		}
		raw, ok = r.RouteMeta(http.MethodPost, tc.path, mw.AdditionalAuthzKey)
		extras, typed := raw.(*[]mw.AuthzTarget)
		if !ok || !typed || len(*extras) != len(tc.extra) {
			t.Fatalf("追加读守卫缺失 %s %+v", tc.path, raw)
		}
		for i, want := range tc.extra {
			if (*extras)[i] != want {
				t.Fatalf("追加读守卫不符 %s %+v", tc.path, *extras)
			}
		}
	}
}
