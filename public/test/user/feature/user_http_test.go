package feature

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"go_wp/internal/middleware/builtin"
	userhttp "go_wp/internal/module/user/inbound/http"
	usermodel "go_wp/internal/module/user/model"
	"go_wp/internal/templates"
	"go_wp/pkg/captcha"
	"go_wp/pkg/platform"
	"go_wp/pkg/risk"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type userHTTPEnv struct {
	router *web.Router
	db     *gorm.DB
	mail   *fakeMail
}

func newUserHTTPEnv(t *testing.T) *userHTTPEnv {
	t.Helper()
	return newUserHTTPWithProtection(t, nil)
}

func newUserHTTPWithProtection(t *testing.T, configure func(*userhttp.UserDeps)) *userHTTPEnv {
	t.Helper()

	if err := support.SetupRedisForTest(t); err != nil {
		t.Skipf("本地 Redis 不可用，跳过访客 HTTP 链路测试: %v", err)
	}
	db := support.NewMigratedPGTestDB(t)

	router := web.New(nil)
	view.InstallOnRouter(router)
	// 真实路由标记先于访客守卫生效，两种协议均按生产模板出口响应。
	router.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "internal/templates"), false))
	router.Use(view.FailureMiddleware(view.RenderFailure), templates.FailedRenderMiddleware(func(c *web.Ctx, err error) {
		view.FailScene(c, "template", err)
	}), func(c *web.Ctx) { view.AttachScope(c); c.Next() })

	mail := &fakeMail{}
	// 访客会话存储、登录探针与访客面路由都从 user 模块入口装配。
	deps := userhttp.UserDeps{
		Platform: &platform.Platform{DB: db, Router: router, API: router.Group("/api")},
		Mail:     mail, SiteName: "go_wp",
	}
	if configure != nil {
		configure(&deps)
	}
	userMod := userhttp.NewUserModule(deps)
	if err := userMod.Setup(); err != nil {
		t.Fatalf("装配 user 模块失败: %v", err)
	}
	return &userHTTPEnv{router: router, db: db, mail: mail}
}

func (e *userHTTPEnv) get(t *testing.T, path string, cookies []*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return rec
}

func (e *userHTTPEnv) postForm(
	t *testing.T, path string, form map[string]string, cookies []*http.Cookie, csrfHeader ...string,
) *httptest.ResponseRecorder {
	t.Helper()
	values := url.Values{}
	for k, v := range form {
		values.Set(k, v)
	}
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(values.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if len(csrfHeader) > 0 {
		req.Header.Set("X-CSRF-Token", csrfHeader[0])
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return rec
}

func head(s string) string {
	if len(s) > 900 {
		return s[:900] + "\n...(截断)"
	}
	return s
}

func strEq(p *string, want string) bool {
	return p != nil && *p == want
}

func seedActiveUser(t *testing.T, db *gorm.DB, username, email, password string) *usermodel.UserEntity {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("生成密码哈希失败: %v", err)
	}
	nick := username
	u := &usermodel.UserEntity{
		Username: username,
		Email:    email,
		Password: string(hash),
		Nickname: &nick,
		Status:   usermodel.UserStatusActive,
	}
	if err := db.Create(u).Error; err != nil {
		t.Fatalf("写入测试账号失败: %v", err)
	}
	return u
}

func TestUserRegisterRejectsMissingCSRF(t *testing.T) {
	env := newUserHTTPEnv(t)

	rec := env.postForm(t, "/api/site/user/register", map[string]string{
		"username": "nocsrf",
		"email":    "nocsrf@example.com",
		"password": "password123",
	}, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("缺 CSRF token 的注册应被拒（403），实际 %d，body=%s", rec.Code, head(rec.Body.String()))
	}

	var count int64
	if err := env.db.Model(&usermodel.UserEntity{}).Where("username = ?", "nocsrf").Count(&count).Error; err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if count != 0 {
		t.Fatalf("被 CSRF 拦下的请求仍然写入了账号（count=%d）", count)
	}
}

func TestUserPendingAccountCannotLogin(t *testing.T) {
	env := newUserHTTPEnv(t)

	hash, err := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("生成密码哈希失败: %v", err)
	}
	pendingNick := "待验证"
	pending := &usermodel.UserEntity{
		Username: "pendinguser",
		Email:    "pending@example.com",
		Password: string(hash),
		Nickname: &pendingNick,
		Status:   usermodel.UserStatusPending,
	}
	if err := env.db.Create(pending).Error; err != nil {
		t.Fatalf("写入待验证账号失败: %v", err)
	}

	page := env.get(t, "/api/site/user/session", nil)
	token := page.Header().Get("X-CSRF-Token")

	rec := env.postForm(t, "/api/site/user/login", map[string]string{
		"csrf_token": token,
		"account":    "pendinguser",
		"password":   "password123",
	}, page.Result().Cookies())

	if rec.Code == http.StatusOK {
		t.Fatalf("待验证账号不应该能登录")
	}
}

func loginAs(t *testing.T, env *userHTTPEnv, account, password string, userAgent ...string) []*http.Cookie {
	t.Helper()
	state := env.get(t, "/api/site/user/session", nil)
	cookies := siteCookies(nil, state)
	rec := siteForm(t, env, "/api/site/user/login",
		map[string]string{"account": account, "password": password},
		state.Header().Get("X-CSRF-Token"), cookies, userAgent...)
	siteData(t, rec, http.StatusOK)
	return siteCookies(cookies, rec)
}

func csrfFromAccount(t *testing.T, env *userHTTPEnv, cookies []*http.Cookie) (string, string) {
	t.Helper()
	rec := env.get(t, "/api/site/user/session", cookies)
	siteData(t, rec, http.StatusOK)
	return rec.Header().Get("X-CSRF-Token"), rec.Body.String()
}

func TestUserUpdateProfileThroughHTTP(t *testing.T) {
	env := newUserHTTPEnv(t)
	seedActiveUser(t, env.db, "profileuser", "profile@example.com", "password123")
	cookies := loginAs(t, env, "profileuser", "password123")
	token, _ := csrfFromAccount(t, env, cookies)

	rec := env.postForm(t, "/api/site/user/account/profile", map[string]string{
		"csrf_token": token,
		"nickname":   "新昵称",
		"firstName":  "三",
		"lastName":   "张",
		"gender":     "1",
		"birthday":   "1990-05-20",
		"bio":        "写点介绍",
		"city":       "杭州",
		"company":    "示例公司",
	}, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("保存资料期望 200，实际 %d: %s", rec.Code, head(rec.Body.String()))
	}

	var u usermodel.UserEntity
	if err := env.db.Where("username = ?", "profileuser").First(&u).Error; err != nil {
		t.Fatalf("读取账号失败: %v", err)
	}
	if u.Nickname == nil || *u.Nickname != "新昵称" {
		t.Fatalf("昵称没有写回 users 表: %v", u.Nickname)
	}

	var p usermodel.UserProfileEntity
	if err := env.db.Where("user_id = ?", u.ID).First(&p).Error; err != nil {
		t.Fatalf("用户资料行没有建立: %v", err)
	}
	if !strEq(p.FirstName, "三") || !strEq(p.City, "杭州") || !strEq(p.Company, "示例公司") {
		t.Fatalf("扩展资料没有正确落库: %+v", p)
	}
	if p.Birthday == nil {
		t.Fatalf("生日没有解析落库（期望 1990-05-20）")
	}
}

func TestUserUpdatePreferenceThroughHTTP(t *testing.T) {
	env := newUserHTTPEnv(t)
	seedActiveUser(t, env.db, "prefuser", "pref@example.com", "password123")
	cookies := loginAs(t, env, "prefuser", "password123")
	token, _ := csrfFromAccount(t, env, cookies)

	rec := env.postForm(t, "/api/site/user/account/preference", map[string]string{
		"csrf_token":        token,
		"pageSize":          "50",
		"profileVisibility": "members",
		"timezone":          "Asia/Shanghai",
		"emailNotify":       "1",
	}, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("保存偏好期望 200，实际 %d: %s", rec.Code, head(rec.Body.String()))
	}

	var u usermodel.UserEntity
	if err := env.db.Where("username = ?", "prefuser").First(&u).Error; err != nil {
		t.Fatalf("读取账号失败: %v", err)
	}
	var pref usermodel.UserPreferenceEntity
	if err := env.db.Where("user_id = ?", u.ID).First(&pref).Error; err != nil {
		t.Fatalf("用户偏好行没有建立: %v", err)
	}
	if pref.PageSize != 50 {
		t.Fatalf("每页条数没有保存: %d", pref.PageSize)
	}
	if pref.ProfileVisibility != "members" {
		t.Fatalf("可见性没有保存: %s", pref.ProfileVisibility)
	}
	if !pref.EmailNotify {
		t.Fatalf("邮件通知没有保存")
	}

	if pref.SmsNotify {
		t.Fatalf("未勾选的短信通知应为 false，实际 true")
	}
}

func TestUserChangePasswordRevokesSessions(t *testing.T) {
	env := newUserHTTPEnv(t)
	seedActiveUser(t, env.db, "pwduser", "pwd@example.com", "password123")
	cookies := loginAs(t, env, "pwduser", "password123")
	token, _ := csrfFromAccount(t, env, cookies)

	rec := env.postForm(t, "/api/site/user/account/password", map[string]string{
		"csrf_token":  token,
		"oldPassword": "password123",
		"newPassword": "newpassword456",
	}, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("改密码期望 200，实际 %d: %s", rec.Code, head(rec.Body.String()))
	}

	after := env.get(t, "/api/site/user/account", cookies)
	if after.Code != http.StatusUnauthorized {
		t.Fatalf("改密码后旧会话应失效（期望 401），实际 %d", after.Code)
	}

	fresh := loginAs(t, env, "pwduser", "newpassword456")
	if env.get(t, "/api/site/user/account", fresh).Code != http.StatusOK {
		t.Fatalf("用新密码登录后打不开账号中心")
	}

	page := env.get(t, "/api/site/user/session", nil)
	oldToken := page.Header().Get("X-CSRF-Token")
	old := env.postForm(t, "/api/site/user/login", map[string]string{
		"csrf_token": oldToken,
		"account":    "pwduser",
		"password":   "password123",
	}, page.Result().Cookies())
	if old.Code == http.StatusOK {
		t.Fatalf("旧密码在改密后仍然可以登录")
	}
}

func TestUserChangePasswordRejectsWrongOldPassword(t *testing.T) {
	env := newUserHTTPEnv(t)
	seedActiveUser(t, env.db, "pwdguard", "pwdguard@example.com", "password123")
	cookies := loginAs(t, env, "pwdguard", "password123")
	token, _ := csrfFromAccount(t, env, cookies)

	rec := env.postForm(t, "/api/site/user/account/password", map[string]string{
		"csrf_token":  token,
		"oldPassword": "wrong-old-password",
		"newPassword": "newpassword456",
	}, cookies)
	if rec.Code == http.StatusOK {
		t.Fatalf("旧密码错误却改密成功了")
	}

	if env.get(t, "/api/site/user/account", loginAs(t, env, "pwdguard", "password123")).Code != http.StatusOK {
		t.Fatalf("改密被拒后原密码不能登录了")
	}
}

func TestUserRevokeOtherSessionsThroughHTTP(t *testing.T) {
	env := newUserHTTPEnv(t)
	seedActiveUser(t, env.db, "multidev", "multidev@example.com", "password123")

	first := loginAs(t, env, "multidev", "password123")
	baseline := siteData(t, env.get(t, "/api/site/user/sessions", first), http.StatusOK)["data"].([]any)
	second := loginAs(t, env, "multidev", "password123")

	if env.get(t, "/api/site/user/account", first).Code != http.StatusOK {
		t.Fatalf("第一台设备打不开账号中心")
	}
	if env.get(t, "/api/site/user/account", second).Code != http.StatusOK {
		t.Fatalf("第二台设备打不开账号中心")
	}

	token, _ := csrfFromAccount(t, env, second)
	devices := siteData(t, env.get(t, "/api/site/user/sessions", second), http.StatusOK)["data"].([]any)
	if len(devices) != len(baseline)+1 {
		t.Fatalf("第二次登录应新增一台独立设备，之前%d，之后%d", len(baseline), len(devices))
	}

	rec := env.postForm(t, "/api/site/user/sessions/revoke-others", map[string]string{
		"csrf_token": token,
	}, second)
	if rec.Code != http.StatusOK {
		t.Fatalf("退出其它设备期望 200，实际 %d: %s", rec.Code, head(rec.Body.String()))
	}

	if env.get(t, "/api/site/user/account", first).Code != http.StatusUnauthorized {
		t.Fatalf("被踢出的设备应当失效")
	}
	if env.get(t, "/api/site/user/account", second).Code != http.StatusOK {
		t.Fatalf("发起操作的当前设备不该被踢出")
	}
}

func TestVisitorChallengeBeforeLoginAndRegistration(t *testing.T) {
	// 使用正式表单、CSRF 与响应出口。这里仅固定可信站点和风控判定，不访问第三方。
	host := "shop.example.org"
	required := true
	env := newUserHTTPWithProtection(t, func(deps *userhttp.UserDeps) {
		client := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
		t.Cleanup(func() {
			if err := client.Close(); err != nil {
				t.Error(err)
			}
		})
		challenge, err := captcha.NewVisitorChallenge("test-public", "test-private", []string{host}, true, true, client)
		if err != nil {
			t.Fatal(err)
		}
		deps.Challenge = challenge
		deps.PublicMiddleware = []web.Middleware{func(c *web.Ctx) {
			c.Set(builtin.SiteDomainKey, host)
			c.Set(builtin.SiteProjectIDKey, "p")
			c.Set(builtin.SiteIDKey, "s")
			ctx := risk.WithChallenge(c.Context())
			c.SetRequest(c.Request().WithContext(risk.WithCheck(ctx, func(a risk.Action, sub risk.Subject) error {
				if sub.Project != "p" || sub.Site != "s" || sub.VisitorChallenge != (host == "shop.example.org") {
					t.Fatal("未按站点取挑战策略")
				}
				if required {
					risk.RequireChallengeFor(ctx, a)
				}
				return nil
			})))
			c.Next()
		}}
	})
	guest := env.get(t, siteUserBase+"session", nil)
	cookies, csrf := siteCookies(nil, guest), guest.Header().Get("X-CSRF-Token")
	login := map[string]string{"account": "testalice", "password": "password123"}
	register := map[string]string{"username": "testalice", "email": "testalice@example.org", "password": "password123"}
	for _, prefix := range []string{"", "ui/"} {
		for path, form := range map[string]map[string]string{"login": login, "register": register} {
			rec := siteForm(t, env, siteUserBase+prefix+path+"?host=other.example.org", form, csrf, cookies)
			if rec.Code != http.StatusPreconditionRequired || rec.Header().Get("X-Gowp-Challenge-Key") != "test-public" || rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("%s%s 状态 %d 公钥或缓存不符 %s", prefix, path, rec.Code, head(rec.Body.String()))
			}
			if prefix == "" {
				siteData(t, rec, http.StatusPreconditionRequired)
			} else if !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
				t.Fatal("片段协议丢失")
			}
			if strings.Contains(rec.Body.String(), "test-private") {
				t.Fatal("不应输出验证密钥")
			}
		}
	}
	var n int64
	if err := env.db.Model(&usermodel.UserEntity{}).Where("username = ?", "testalice").Count(&n).Error; err != nil || n != 0 {
		t.Fatal("要求挑战时不得创建用户", err)
	}
	for _, other := range []bool{true, false} {
		if other {
			host = "other.example.org"
		} else {
			host = "shop.example.org"
			required = false
		}
		rec := siteForm(t, env, siteUserBase+"login", login, csrf, cookies)
		siteData(t, rec, http.StatusUnauthorized)
		if rec.Header().Get("X-Gowp-Challenge-Key") != "" {
			t.Fatal("未启用站点或低风险请求不应触发挑战")
		}
	}
}
