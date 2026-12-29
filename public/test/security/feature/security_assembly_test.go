package feature

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"go_wp/internal/routers"
	"go_wp/pkg/casbin"
	"go_wp/pkg/database"
	"go_wp/pkg/queue/spool"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

func TestSecurityProductionRoutesRequireSessionSuperAdminAndCSRF(t *testing.T) {
	t.Setenv("GOWP_ENV", "test")
	dir := filepath.Join(t.TempDir(), "queue")
	t.Setenv("GOWP_SERVER_SECURITY_SPOOL_DIR", dir)
	t.Setenv("GOWP_SERVER_SECURITY_SPOOL_MB", "8")
	t.Setenv("GOWP_SERVER_RISK_FEEDBACK", "true")
	t.Setenv("GOWP_SERVER_RISK_MODE", "observe")
	t.Setenv("GOWP_SERVER_CLOUDFLARE_PEERS", "192.0.2.1/32")
	t.Setenv("GOWP_SERVER_MODE", "debug")
	t.Setenv("GOWP_DATABASE_LOG_LEVEL", "silent")
	t.Setenv("GOWP_APP_SECRET", "isolated-security-routes-test-secret-value")
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	configPath := support.NewComponentTestConfig(t)
	root, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOWP_GEOIP_DATABASE_PATH", filepath.Join(root, "pkg/geoip/testdata/GeoIP2-Country-Test.mmdb"))
	t.Chdir(root)
	var assembly *routers.Assembly
	r, cleanup, err := support.SetupTestBootstrap(support.BootstrapOptions{
		ConfigPath: configPath, InitComponents: true,
		RouteRegistrar: func(r *web.Router) {
			var err error
			assembly, err = routers.BuildAssembly(t.Context(), r, nil)
			if err != nil {
				t.Fatal(err)
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		assembly.Stop()
		q, err := spool.Open(filepath.Join(dir, "events.db"), 4<<20)
		if err != nil {
			t.Error(err)
		} else if err := q.Close(); err != nil {
			t.Error(err)
		}
		if err := cleanup(); err != nil {
			t.Error(err)
		}
	})
	db, err := database.GetDB()
	if err != nil {
		t.Fatal(err)
	}
	if err := support.SeedTestAdmin(t, db, support.TestAdminUsername, support.TestAdminPassword); err != nil {
		t.Fatal(err)
	}
	super, err := support.LoginAdminSession(t, r, support.TestAdminUsername, support.TestAdminPassword)
	if err != nil {
		t.Fatal(err)
	}
	var version int64
	if err := db.Table("sys_security_settings").Select("version").Scan(&version).Error; err != nil {
		t.Fatal(err)
	}
	body := []byte(url.Values{"version": {strconv.FormatInt(version, 10)}, "enabled": {"true"}, "bodyLimit": {"1048576"}, "paranoiaLevel": {"1"}}.Encode())
	check := func(method, path, cookie, csrf string, want int) *httptest.ResponseRecorder {
		t.Helper()
		rec, err := support.SendRequest(r, support.RequestOptions{Method: method, Path: path, RawBody: body,
			Headers: map[string]string{"Cookie": cookie, "X-CSRF-Token": csrf, "Content-Type": "application/x-www-form-urlencoded"}})
		if err != nil {
			t.Fatal(err)
		}
		if rec.Code != want {
			t.Fatalf("%s %s 返回 %d，预期 %d: %.600s", method, path, rec.Code, want, rec.Body.String())
		}
		return rec
	}
	check(http.MethodGet, "/admin/security", "", "", http.StatusUnauthorized)
	check(http.MethodPost, "/admin/security/settings", "", super.CSRFToken, http.StatusUnauthorized)
	check(http.MethodPost, "/admin/security/settings", super.Cookie, "", http.StatusForbidden)
	check(http.MethodPost, "/admin/security/settings", super.Cookie, "invalid-token", http.StatusForbidden)
	var afterRejected int64
	if err := db.Table("sys_security_settings").Select("version").Scan(&afterRejected).Error; err != nil || afterRejected != version {
		t.Fatalf("拒绝请求不得修改配置: version=%d want=%d err=%v", afterRejected, version, err)
	}
	securityPages := []string{"/admin/security", "/admin/security/websites", "/admin/security/events", "/admin/security/lists", "/admin/security/screen", "/admin/security/regions", "/admin/security/traffic", "/admin/security/rules", "/admin/security/exclusive", "/admin/security/reports", "/admin/security/settings"}
	for _, path := range securityPages {
		rec := check(http.MethodGet, path, super.Cookie, "", http.StatusOK)
		if path == "/admin/security/settings" && !strings.Contains(rec.Body.String(), "本机持久队列") {
			t.Error("设置页缺少持久队列状态")
		}
	}
	var navParent int64
	if err := db.Table("sys_resource").Where("id = ?", 1195).Select("parent_id").Scan(&navParent).Error; err != nil || navParent != 119 {
		t.Fatalf("WAF 导航应归系统设置，实际 parent=%d err=%v", navParent, err)
	}
	accepted := check(http.MethodPost, "/admin/security/settings", super.Cookie, super.CSRFToken, http.StatusOK)
	if accepted.Header().Get("X-UI-Action") != "1" {
		t.Fatalf("保存设置未使用 Action 协议: %v", accepted.Header())
	}
	// 即使误授了路由权限，普通管理员仍不能读取或修改平台全局安全数据。
	var ordinaryID uint64
	if err := db.Raw(`INSERT INTO sys_admin (username,password,status,is_admin)
		SELECT 'security-reader',password,1,0 FROM sys_admin WHERE is_admin=1 ORDER BY id LIMIT 1 RETURNING id`).Scan(&ordinaryID).Error; err != nil {
		t.Fatal(err)
	}
	for _, policy := range [][]string{
		{strconv.FormatUint(ordinaryID, 10), "/admin/security", "GET", "security:view"},
		{strconv.FormatUint(ordinaryID, 10), "/admin/security/settings", "POST", "security:settings_save"},
	} {
		if _, err := casbin.GetEnforcer().AddPolicy(policy); err != nil {
			t.Fatal(err)
		}
	}
	ordinary, err := support.LoginAdminSession(t, r, "security-reader", support.TestAdminPassword)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range securityPages {
		check(http.MethodGet, path, ordinary.Cookie, "", http.StatusForbidden)
	}
	check(http.MethodPost, "/admin/security/settings", ordinary.Cookie, ordinary.CSRFToken, http.StatusForbidden)
	// 用隔离可信网关的风险信号产生一条真实可复核事件。请求 ID 不可用作写入凭据。
	rec, err := support.SendRequest(r, support.RequestOptions{Method: http.MethodPost, Path: "/api/admin/login",
		Headers: map[string]string{"CF-Connecting-IP": "198.51.100.18", "X-Gowp-Bot-Score": "2", "User-Agent": "security-test"},
		Body:    map[string]any{"username": "feedback-test", "password": "fixture", "captcha_id": "expired", "captcha": "invalid"}})
	if err != nil || rec.Code != http.StatusBadRequest {
		t.Fatalf("登录验证响应异常 %v %v", rec, err)
	}
	traffic := check(http.MethodGet, "/admin/security/traffic", super.Cookie, "", http.StatusOK)
	match := regexp.MustCompile(`name="eventId" value="([0-9a-f]{32})"`).FindStringSubmatch(traffic.Body.String())
	if len(match) != 2 {
		t.Fatalf("未找到可复核的事件，edge=%v，feedback=%v", strings.Contains(traffic.Body.String(), "edge_bot"), strings.Contains(traffic.Body.String(), "/admin/security/feedback"))
	}
	const review = "/admin/security/feedback"
	body = []byte(url.Values{"version": {"1"}, "eventId": {match[1]}, "verdict": {"false_positive"}}.Encode())
	check(http.MethodPost, review, "", super.CSRFToken, http.StatusUnauthorized)
	check(http.MethodPost, review, super.Cookie, "", http.StatusForbidden)
	check(http.MethodPost, review, ordinary.Cookie, ordinary.CSRFToken, http.StatusForbidden)
	saved := check(http.MethodPost, review, super.Cookie, super.CSRFToken, http.StatusOK)
	if saved.Header().Get("X-UI-Action") != "1" {
		t.Fatal("反馈未返回 Action 回执")
	}
	check(http.MethodPost, review, super.Cookie, super.CSRFToken, http.StatusConflict)
	reviewed := check(http.MethodGet, "/admin/security/traffic", super.Cookie, "", http.StatusOK)
	if !strings.Contains(reviewed.Body.String(), `name="verdict" value="clear"`) || strings.Contains(reviewed.Body.String(), "#{id}") {
		t.Fatal("未展示复核结果或未完成操作人取词")
	}
	const secretMarker = "security-test-secret-never-store"
	attack := httptest.NewRequest(http.MethodGet, "/api/captcha?probe="+url.QueryEscape("1' OR '1'='1-- "+secretMarker), nil)
	attack.RemoteAddr = "81.2.69.160:1234"
	attack.Header.Set("X-Forwarded-For", "127.0.0.1")
	attack.Header.Set("CF-IPCountry", "CN")
	observedResponse := httptest.NewRecorder()
	r.ServeHTTP(observedResponse, attack)
	if observedResponse.Code != http.StatusOK {
		t.Fatalf("观察模式改变了正式公开路由响应: %d", observedResponse.Code)
	}
	if err := assembly.WaitAfterHTTP(t.Context()); err != nil {
		t.Fatalf("排空后冲刷观察事件失败: %v", err)
	}
	var observed int64
	if err := db.Raw("SELECT count(*) FROM sys_security_events WHERE route = '/api/captcha' AND jsonb_array_length(matches) > 0").Scan(&observed).Error; err != nil || observed == 0 {
		t.Fatalf("正式公开路由的 CRS 命中未持久化: count=%d err=%v", observed, err)
	}
	var located int64
	if err := db.Raw("SELECT count(*) FROM sys_security_events WHERE route = '/api/captcha' AND country_code = 'GB' AND client_ip = '81.2.69.160'").Scan(&located).Error; err != nil || located == 0 {
		t.Fatalf("国家字段应来自可信客户端地址的本地库查询，不能信任伪造国家头: count=%d err=%v", located, err)
	}
	var leaked int64
	if err := db.Raw("SELECT count(*) FROM sys_security_events e WHERE to_jsonb(e)::text LIKE ?", "%"+secretMarker+"%").Scan(&leaked).Error; err != nil || leaked != 0 {
		t.Fatalf("观察事件不应持久化请求参数原文: count=%d err=%v", leaked, err)
	}
}

func TestSecurityAssemblyRejectsUnreadablePersistedConfig(t *testing.T) {
	t.Setenv("GOWP_ENV", "test")
	t.Setenv("GOWP_SERVER_MODE", "debug")
	t.Setenv("GOWP_DATABASE_LOG_LEVEL", "silent")
	t.Setenv("GOWP_APP_SECRET", "isolated-security-assembly-test-secret-value")
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	configPath := support.NewComponentTestConfig(t)
	root, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	var assembly *routers.Assembly
	var assemblyErr error
	r, cleanup, err := support.SetupTestBootstrap(support.BootstrapOptions{
		ConfigPath: configPath, InitComponents: true,
		RouteRegistrar: func(r *web.Router) {
			db, dbErr := database.GetDB()
			if dbErr != nil {
				t.Fatal(dbErr)
			}
			// 只破坏由 support 克隆的临时测试库；线上与业务库不在这条调用链。
			if err := db.Exec("ALTER TABLE sys_security_settings RENAME TO unavailable_security_settings").Error; err != nil {
				t.Fatal(err)
			}
			assembly, assemblyErr = routers.BuildAssembly(context.Background(), r, nil)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if assembly != nil {
			assembly.Stop()
		}
		if err := cleanup(); err != nil {
			t.Error(err)
		}
	})
	if assemblyErr == nil || !strings.Contains(assemblyErr.Error(), "装载 WAF 安全配置失败") {
		t.Fatalf("持久化配置不可读时装配必须失败，实际 %v", assemblyErr)
	}
	// 平台路由已经登记，但成品服务未接齐；即使调用方错误地暴露该 Router，也不能默默放行。
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/livez", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("未完成安全装配的路由应明确未就绪，实际 %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "unavailable_security_settings") || strings.Contains(rec.Body.String(), "SQLSTATE") {
		t.Fatalf("未就绪响应泄露了内部数据库细节: %s", rec.Body.String())
	}
}
