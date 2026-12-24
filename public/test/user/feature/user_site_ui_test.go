package feature

import (
	"crypto/rand"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/net/html"

	userenums "go_wp/internal/module/user/enums"
	"go_wp/pkg/i18n"
)

const siteUserBase = "/api/site/user/"

// assertUserReceipt 对账整个回执：只有注册携带入队事实，不夹带账号、令牌或导航。
func assertUserReceipt(t *testing.T, rec *httptest.ResponseRecorder, queued, text string) {
	t.Helper()
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("期望不可缓存的 HTML 回执，实际状态 %d，类型 %s", rec.Code, rec.Header().Get("Content-Type"))
	}
	for _, h := range []string{"Location", "HX-Redirect", "HX-Location", "HX-Refresh"} {
		if rec.Header().Get(h) != "" {
			t.Fatalf("片段不应设置 %s", h)
		}
	}
	z := html.NewTokenizer(strings.NewReader(strings.TrimSpace(rec.Body.String())))
	if z.Next() != html.StartTagToken {
		t.Fatal("缺少回执根元素")
	}
	root := z.Token()
	attrs := map[string]string{}
	for _, attr := range root.Attr {
		attrs[attr.Key] = attr.Val
	}
	_, receipt := attrs["data-user-receipt"]
	mail, hasMail := attrs["data-user-mail-queued"]
	if root.Data != "p" || attrs["role"] != "status" || !receipt || hasMail != (queued != "") || mail != queued {
		t.Fatal("回执根未提供当前操作的正确事实")
	}
	if z.Next() != html.TextToken || strings.TrimSpace(z.Token().Data) != text || z.Next() != html.EndTagToken || z.Token().Data != root.Data || z.Next() != html.ErrorToken {
		t.Fatal("回执译文不符或夹带额外数据")
	}
}

func assertUserFailure(t *testing.T, rec *httptest.ResponseRecorder, status int, text string) {
	t.Helper()
	body := rec.Body.String()
	if rec.Code != status || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") || !strings.Contains(body, "data-ui-error") || !strings.Contains(body, "<p>"+text+"</p>") || strings.Contains(body, "<html") || strings.Contains(body, "data-user-receipt") {
		t.Fatalf("期望局部 HTML 失败（%d），实际状态 %d，类型 %s", status, rec.Code, rec.Header().Get("Content-Type"))
	}
}

func loadUserTerms(t *testing.T, env *userHTTPEnv, keys ...string) map[string]map[string]string {
	t.Helper()
	var rows []struct{ ItemKey, Lang, ItemValue string }
	if err := env.db.Table("sys_i18n").Where("item_key IN ? AND status = 1", keys).Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	terms := make(map[string]map[string]string, len(keys))
	for _, key := range keys {
		terms[key] = make(map[string]string)
	}
	for _, row := range rows {
		terms[row.ItemKey][row.Lang] = row.ItemValue
	}
	i18n.InjectForTest(terms, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })
	return terms
}

func TestSiteUserUIRegistrationReceiptReflectsMailQueueAndLocale(t *testing.T) {
	env := newUserHTTPEnv(t)
	terms := loadUserTerms(t, env, "regMailQueued", "regMailRetry", "uiOpSuccess")
	guest := env.get(t, siteUserBase+"session", nil)
	cookies, csrf := siteCookies(nil, guest), guest.Header().Get("X-CSRF-Token")
	for i, tc := range []struct {
		lang, key, text string
		queued          bool
	}{
		{"zh-CN", "regMailQueued", "账号已创建。验证邮件已加入发送队列，请留意收件箱。", true},
		{"en-US", "regMailQueued", "Your account was created. Your verification email is queued for delivery. Please check your inbox.", true},
		{"zh-CN", "regMailRetry", "账号已创建，但验证邮件暂未发送。请稍后重新申请验证码。", false},
		{"en-US", "regMailRetry", "Your account was created, but the verification email was not sent. Please request a new code later.", false},
	} {
		env.mail.fail = !tc.queued
		username := fmt.Sprintf("receipt%d", i)
		if got := terms[tc.key][tc.lang]; got != tc.text {
			t.Fatalf("种子未提供 %s 的 %s 译文", tc.key, tc.lang)
		}
		rec := siteForm(t, env, siteUserBase+"ui/register?lang="+tc.lang, map[string]string{"username": username, "email": username + "@example.invalid", "password": rand.Text()}, csrf, cookies)
		assertUserReceipt(t, rec, strconv.FormatBool(tc.queued), tc.text)
	}
	// 邮件抑制是无错误但未入队的正常结果；注册只说明未入队，重发不透露原因。
	env.mail.fail, env.mail.suppressed = false, true
	const address = "held@example.invalid"
	held := siteForm(t, env, siteUserBase+"ui/register?lang=en-US", map[string]string{"username": "heldmail", "email": address, "password": rand.Text()}, csrf, cookies)
	resend := func() *httptest.ResponseRecorder {
		r := siteForm(t, env, siteUserBase+"resend", map[string]string{"email": address}, csrf, cookies)
		siteData(t, r, http.StatusOK)
		return r
	}
	quiet := resend()
	env.mail.suppressed = false
	if quiet.Body.String() != resend().Body.String() {
		t.Fatal("数据 API 的重发响应不应区分邮件抑制与普通受理")
	}
	for _, lang := range []string{"zh-CN", "en-US"} {
		rec := siteForm(t, env, siteUserBase+"ui/forgot?lang="+lang, map[string]string{"email": "unregistered@example.invalid"}, csrf, cookies)
		assertUserReceipt(t, rec, "", terms["uiOpSuccess"][lang])
	}
	assertUserReceipt(t, held, "false", terms["regMailRetry"]["en-US"])
}

func TestSiteUserUIWritesShareSessionAndJSONReads(t *testing.T) {
	env := newUserHTTPEnv(t)
	var cookies []*http.Cookie
	var csrf string
	readSession := func(authenticated bool) {
		t.Helper()
		rec := env.get(t, siteUserBase+"session", cookies)
		if siteData(t, rec, http.StatusOK)["data"].(map[string]any)["authenticated"] != authenticated || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("会话读取未反映当前访客身份或允许缓存")
		}
		csrf, cookies = rec.Header().Get("X-CSRF-Token"), siteCookies(cookies, rec)
		if csrf == "" || len(cookies) == 0 {
			t.Fatal("缺少可用于后续写入的访客令牌或 Cookie")
		}
	}
	readPrivate := func(operation string) any {
		t.Helper()
		rec := env.get(t, siteUserBase+operation, cookies)
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s 不得缓存个人数据", operation)
		}
		return siteData(t, rec, http.StatusOK)["data"]
	}
	post := func(operation string, values map[string]string) {
		t.Helper()
		// 与发布页表单 一致：普通字段在正文，访客令牌在请求头。
		rec := env.postForm(t, siteUserBase+"ui/"+operation, values, cookies, csrf)
		assertUserReceipt(t, rec, "", "操作成功")
		cookies, csrf = siteCookies(cookies, rec), rec.Header().Get("X-CSRF-Token")
	}
	lastCode := func(template string) string {
		t.Helper()
		for i := len(env.mail.calls) - 1; i >= 0; i-- {
			if m := env.mail.calls[i]; m.TemplateKey == template {
				if code, ok := m.Vars["code"].(string); ok && len(code) == 8 {
					return code
				}
			}
		}
		t.Fatal("测试收件器未收到业务验证码")
		return ""
	}
	const name, email = "publisheduser", "publisheduser@example.invalid"
	initial, changed, reset := rand.Text(), rand.Text(), rand.Text()
	readSession(false)
	rec := env.postForm(t, siteUserBase+"ui/register", map[string]string{"username": name, "password": initial, "email": email}, cookies, csrf)
	assertUserReceipt(t, rec, "true", "账号已创建。验证邮件已加入发送队列，请留意收件箱。")
	post("resend", map[string]string{"email": email})
	post("activate", map[string]string{"key": lastCode("register_verify")})
	before := csrf
	post("login", map[string]string{"account": name, "password": initial, "remember": "1"})
	if csrf == "" || csrf == before {
		t.Fatal("HTML 登录未轮换令牌")
	}
	loginCSRF := csrf
	readSession(true)
	if csrf != loginCSRF {
		t.Fatal("会话读回的令牌与登录轮换不一致")
	}
	post("account/profile", map[string]string{"nickname": "站点访客"})
	post("account/preference", map[string]string{"pageSize": "35", "emailNotify": "1", "smsNotify": "1", "showOnline": "1"})
	post("account/preference", map[string]string{"pageSize": "37"})
	account := readPrivate("account").(map[string]any)
	if account["nickname"] != "站点访客" || account["pageSize"] != float64(37) {
		t.Error("登录用户的资料或分页偏好未正确落库")
	}
	for _, key := range []string{"emailNotify", "smsNotify", "showOnline"} {
		if account[key] != false {
			t.Errorf("未勾选的 %s 应读回 false", key)
		}
	}
	// 另一个数据 API 客户端登录；本表单分别撤销单台和其他设备。
	const secondDevice = "UserFormsSecondDevice"
	other := loginAs(t, env, name, initial, secondDevice)
	devices := readPrivate("sessions").([]any)
	var otherID string
	for _, device := range devices {
		row := device.(map[string]any)
		if row["userAgent"] == secondDevice && row["current"] == false {
			otherID = row["id"].(string)
		}
	}
	if otherID == "" {
		t.Fatal("数据 API 登录未反映在设备清单")
	}
	post("sessions/revoke", map[string]string{"id": otherID})
	if env.get(t, siteUserBase+"account", other).Code != http.StatusUnauthorized {
		t.Fatal("撤销的设备仍有账号读取权限")
	}
	other = loginAs(t, env, name, initial)
	post("sessions/revoke-others", nil)
	if env.get(t, siteUserBase+"account", other).Code != http.StatusUnauthorized {
		t.Fatal("退出其他设备未清除其会话")
	}
	post("account/password", map[string]string{"oldPassword": initial, "newPassword": changed})
	readSession(false)
	post("login", map[string]string{"account": name, "password": changed})
	post("forgot", map[string]string{"email": email})
	post("reset", map[string]string{"email": email, "key": lastCode("password_reset"), "password": reset})
	readSession(false)
	post("login", map[string]string{"account": name, "password": reset})
	before = csrf
	post("logout", nil)
	if csrf == before {
		t.Fatal("登出不应回传已销毁的访客令牌")
	}
	readSession(false)
	if csrf == before {
		t.Fatal("登出后的首次读取未签发新令牌")
	}
	post("forgot", map[string]string{"email": email})
}

func TestSiteUserUIGuardsUseDeclaredProtocolAndSharedQuota(t *testing.T) {
	env := newUserHTTPEnv(t)
	guest := env.get(t, siteUserBase+"session", nil)
	cookies, csrf := siteCookies(nil, guest), guest.Header().Get("X-CSRF-Token")
	assertUserFailure(t, siteForm(t, env, siteUserBase+"ui/logout", nil, "", cookies), http.StatusForbidden, "没有执行此操作的权限")
	assertUserFailure(t, siteForm(t, env, siteUserBase+"ui/account/profile", nil, csrf, cookies), http.StatusUnauthorized, "登录状态已失效，请重新登录")
	assertUserFailure(t, siteForm(t, env, siteUserBase+"ui/login", nil, csrf, cookies), http.StatusBadRequest, "参数有误，请检查后重试")

	loadUserTerms(t, env, userenums.ErrLoginRequired)
	for lang, want := range map[string]string{"zh-CN": "请输入账号和密码", "en-US": "Please enter your account and password"} {
		assertUserFailure(t, siteForm(t, env, siteUserBase+"ui/login?lang="+lang, nil, csrf, cookies), http.StatusBadRequest, want)
	}

	// 只做两次正常找回申请，余量应相邻；两种协议不可各自获得整份配额。
	values := map[string]string{"email": "quota@example.invalid"}
	data := siteForm(t, env, siteUserBase+"forgot", values, csrf, cookies)
	siteData(t, data, http.StatusOK)
	fragment := siteForm(t, env, siteUserBase+"ui/forgot", values, csrf, cookies)
	assertUserReceipt(t, fragment, "", "操作成功")
	first, err1 := strconv.Atoi(data.Header().Get("RateLimit-Remaining"))
	next, err2 := strconv.Atoi(fragment.Header().Get("RateLimit-Remaining"))
	if err1 != nil || err2 != nil || first != 9 || next != first-1 {
		t.Fatalf("两种出口必须共享找回操作原有的每 IP 配额，余量 %d → %d", first, next)
	}
}
