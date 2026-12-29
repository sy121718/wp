package feature

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/pquerna/otp/totp"

	"go_wp/internal/routers"
	"go_wp/pkg/captcha"
	"go_wp/pkg/database"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

func TestProtectedAdminLoginAssembly(t *testing.T) {
	for _, mode := range []string{"off", "fixed", "adaptive"} {
		t.Run(mode, func(t *testing.T) {
			human, adaptive := mode != "off", mode == "adaptive"
			t.Setenv("GOWP_SERVER_RISK_ADAPTIVE", fmt.Sprint(adaptive))
			t.Setenv("GOWP_SERVER_RISK_MODE", "login")
			t.Setenv("GOWP_SERVER_CLOUDFLARE_PEERS", "192.0.2.1/32")
			for _, key := range []string{"SCORING", "WINDOWS", "REPUTATION", "CORRELATION", "FEEDBACK"} {
				t.Setenv("GOWP_SERVER_RISK_"+key, fmt.Sprint(adaptive))
			}
			t.Setenv("GOWP_ENV", "test")
			t.Setenv("GOWP_DATABASE_LOG_LEVEL", "silent")
			t.Setenv("GOWP_SERVER_MODE", "debug")
			t.Setenv("GOWP_ENABLE_DEV_LOGIN", "1")
			t.Setenv("GOWP_SERVER_ADMIN_TOTP", "true")
			t.Setenv("GOWP_SERVER_RISK_SHARED", "true")
			t.Setenv("GOWP_REDIS_ENABLED", "true")
			t.Setenv("GOWP_SERVER_TURNSTILE_SITE_KEY", "")
			t.Setenv("GOWP_SERVER_TURNSTILE_HOSTNAME", "")
			t.Setenv("GOWP_SERVER_CSP_REPORT_ONLY", "false")
			t.Setenv("GOWP_APP_SECRET", "isolated-security-routes-test-secret-value-"+mode)
			t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
			if human {
				t.Setenv("GOWP_SERVER_TURNSTILE_SITE_KEY", "test-public")
				t.Setenv("GOWP_SERVER_TURNSTILE_HOSTNAME", "admin.example.org")
				t.Setenv("GOWP_TURNSTILE_SECRET", "test-private")
			}
			cfg := support.NewComponentTestConfig(t)
			// 各临时库的种子超管 ID 相同，独立 Redis 防止已消费时间步跨用例污染。
			t.Setenv("GOWP_REDIS_ADDRS", miniredis.RunT(t).Addr())
			root, err := filepath.Abs("../../../..")
			if err != nil {
				t.Fatal(err)
			}
			t.Chdir(root)
			key, err := totp.Generate(totp.GenerateOpts{Issuer: "Test", AccountName: "test", SecretSize: 20})
			if err != nil {
				t.Fatal(err)
			}
			var a *routers.Assembly
			r, cleanup, err := support.SetupTestBootstrap(support.BootstrapOptions{ConfigPath: cfg, InitComponents: true, RouteRegistrar: func(r *web.Router) {
				db, err := database.GetDB()
				if err != nil {
					t.Fatal(err)
				}
				if err := support.SeedTestAdmin(t, db, support.TestAdminUsername, support.TestAdminPassword); err != nil {
					t.Fatal(err)
				}
				var id uint64
				if err := db.Table("sys_admin").Select("id").Where("is_admin = ?", 1).Scan(&id).Error; err != nil || id == 0 {
					t.Fatal("未找到测试超管", err)
				}
				t.Setenv("GOWP_ADMIN_TOTP_SECRETS", fmt.Sprintf(`{"%d":"%s"}`, id, key.Secret()))
				a, err = routers.BuildAssembly(t.Context(), r, nil)
				if err != nil {
					t.Fatal(err)
				}
			}})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				a.Stop()
				if err := cleanup(); err != nil {
					t.Error(err)
				}
			})
			get := func(path string) *httptest.ResponseRecorder {
				rec := httptest.NewRecorder()
				r.ServeHTTP(rec, httptest.NewRequest("GET", "https://admin.example.org"+path, nil))
				return rec
			}
			page := get("/admin/login")
			body := page.Body.String()
			if page.Code != 200 || !strings.Contains(body, `id="login-otp"`) || strings.Contains(body, "/admin/dev-login") || strings.Contains(body, key.Secret()) || strings.Contains(body, "test-private") {
				t.Fatal("动态码登录页或凭据隔离异常", page.Code)
			}
			if strings.Contains(page.Header().Get("Content-Security-Policy"), "challenges.cloudflare.com") != human || strings.Contains(body, "challenges.cloudflare.com") != (human && !adaptive) {
				t.Fatal("未按模式隔离挑战脚本和 CSP")
			}
			if strings.Contains(get("/admin/security").Header().Get("Content-Security-Policy"), "challenges.cloudflare.com") {
				t.Fatal("其他页面放宽了 CSP")
			}
			if rec := get("/admin/dev-login"); rec.Code == 200 || rec.Code == 302 {
				t.Fatal("开发登录未关闭")
			}
			send := func(password, code string, want int) {
				t.Helper()
				id, answer, err := captcha.Get().IssueDigits(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				rec, err := support.SendRequest(r, support.RequestOptions{Method: http.MethodPost, Path: "/api/admin/login", Body: map[string]any{"username": support.TestAdminUsername, "password": password, "captcha_id": id, "captcha": answer, "otp": code}})
				if err != nil {
					t.Fatal(err)
				}
				if rec.Code != want || strings.Contains(rec.Body.String(), "csrf_token") != (want == 200) {
					t.Fatalf("登录响应或会话错误，得到 %d，期望 %d", rec.Code, want)
				}
			}
			code, err := totp.GenerateCode(key.Secret(), time.Now())
			if err != nil {
				t.Fatal(err)
			}
			if adaptive {
				send(support.TestAdminPassword, code, 200)
				// 隔离可信入口的另一条来源。允许请求恰好跨过自然分钟。
				for i := 0; i < 7; i++ {
					id, answer, err := captcha.Get().IssueDigits(t.Context())
					if err != nil {
						t.Fatal(err)
					}
					rec, err := support.SendRequest(r, support.RequestOptions{Method: http.MethodPost, Path: "/api/admin/login",
						Headers: map[string]string{"CF-Connecting-IP": "198.51.100.18", "X-Gowp-Bot-Score": "2", "User-Agent": "test-admin"},
						Body:    map[string]any{"username": support.TestAdminUsername, "password": support.TestAdminPassword, "captcha_id": id, "captcha": answer}})
					if err != nil {
						t.Fatal(err)
					}
					if rec.Code == http.StatusPreconditionRequired {
						if i < 3 || strings.Contains(rec.Body.String(), "csrf_token") {
							t.Fatal("提前升级或泄漏凭据")
						}
						if ok, err := captcha.Get().VerifyImage(t.Context(), id, answer); err != nil || !ok {
							t.Fatal("要求挑战时提前消费图形题", err)
						}
						return
					}
					if rec.Code != 401 {
						t.Fatalf("动态挑战第 %d 次状态异常 %d", i+1, rec.Code)
					}
				}
				t.Fatal("多次鉴权失败叠加可信高风险信号未要求挑战")
			}
			if human {
				send(support.TestAdminPassword, code, 403)
				return
			}
			send(support.TestAdminPassword, "", 401)
			send(support.TestAdminPassword, code, 200)
			send(support.TestAdminPassword, code, 401)
		})
	}
}
