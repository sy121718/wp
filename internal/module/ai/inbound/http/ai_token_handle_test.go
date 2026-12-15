package aihttp

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"go_wp/pkg/web/webtest"
)

func TestTokenHandleIsSuperAdminRejectsNonZeroWithoutAdminSession(t *testing.T) {
	h := NewTokenHandle(nil, nil)

	// 未登录：uid=0 必为 false。
	anonReq := httptest.NewRequest(http.MethodPost, "/api/ai/token/purge-revoked", nil)
	anonCtx := webtest.Context(anonReq, nil)
	if h.isSuperAdmin(anonCtx) {
		t.Fatal("anonymous user must not be treated as super admin")
	}

	// 普通已登录管理员（非超管会话）：即使 user_id 非零也绝不能被当成超管放行全站权限。
	userReq := httptest.NewRequest(http.MethodPost, "/api/ai/token/purge-revoked", nil)
	userCtx := webtest.Context(userReq, nil)
	userCtx.Set("user_id", int64(42))
	if h.isSuperAdmin(userCtx) {
		t.Fatal("logged-in non-super-admin user must not be treated as super admin")
	}
}
