package feature

import (
	"bytes"
	"context"
	"crypto/rand"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"go_wp/pkg/web"
	"golang.org/x/crypto/bcrypt"

	mailmodel "go_wp/internal/module/mail/model"
	projectcontract "go_wp/internal/module/project/contract"
	usermodel "go_wp/internal/module/user/model"
	"go_wp/internal/routers"
	"go_wp/pkg/database"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/publish"
	"go_wp/public/test/support"
)

// TestPublishedAccountBrowser 验收访客实际访问的激活产物，不用测试页面或假接口代替业务链路。
func TestPublishedAccountBrowser(t *testing.T) {
	if os.Getenv("GOWP_ACCOUNT_BROWSER") != "1" {
		t.Skip("设置 GOWP_ACCOUNT_BROWSER=1 运行本地发布账号验收")
	}
	script, err := filepath.Abs("testdata/published-account/browser.py")
	if err != nil {
		t.Fatal(err)
	}
	// 在指定的测试端点克隆独立数据库；Redis 只监听本用例私有的 Unix 套接字。
	t.Setenv("WP_TEST_TPL_CLEANUP", "0")
	t.Setenv("GOWP_REQUIRE_PG", "1")
	t.Setenv("GOWP_REQUIRE_REDIS", "1")
	t.Setenv("DOCKER_HOST", "unix://"+filepath.Join(t.TempDir(), "disabled.sock"))
	startAccountTestRedis(t)
	cfg := support.NewComponentTestConfig(t)
	t.Setenv("GOWP_SERVER_MODE", "test")
	t.Setenv("GOWP_REDIS_ENABLED", "true")
	t.Setenv("GOWP_SERVER_RISK_MODE", "enforce")
	t.Setenv("GOWP_SERVER_RISK_SCORING", "true")
	t.Setenv("GOWP_SERVER_RISK_WINDOWS", "true")
	t.Setenv("GOWP_SERVER_RISK_SITE_LOGIN", "true")
	t.Setenv("GOWP_SERVER_RISK_REGISTER", "true")
	t.Setenv("GOWP_SERVER_VISITOR_TURNSTILE_SITE_KEY", "fixture-public")
	t.Setenv("GOWP_SERVER_VISITOR_TURNSTILE_HOSTS", "account.example.test")
	t.Setenv("GOWP_VISITOR_TURNSTILE_SECRET", "fixture-private")
	t.Setenv("GOWP_SERVER_CLOUDFLARE_PEERS", "192.0.2.9/32")
	t.Setenv("GOWP_AUTH_SESSION_SECRET", rand.Text()+rand.Text())
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	t.Chdir(t.TempDir())
	var assembly *routers.Assembly
	engine, cleanup, err := support.SetupTestBootstrap(support.BootstrapOptions{
		ConfigPath: cfg, InitComponents: true,
		RouteRegistrar: func(e *web.Router) {
			// 保留真实装配的路由、守卫、服务与模板，不启动投递和巡检等后台循环。
			var buildErr error
			assembly, buildErr = routers.BuildAssembly(t.Context(), e, nil)
			if buildErr != nil {
				assembly.Stop()
				t.Fatal(buildErr)
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		assembly.Stop()
		if err := cleanup(); err != nil {
			t.Error(err)
		}
	})
	db, err := database.GetDB()
	if err != nil {
		t.Fatal(err)
	}
	const projectID = "e89a76ee-b06b-47cb-a7bd-e3f9557c19ec"
	support.SeedProjectRow(t, db, projectID, "发布账号回归站点")
	if err := support.SeedTestAdmin(t, db, support.TestAdminUsername, support.TestAdminPassword); err != nil {
		t.Fatal(err)
	}
	admin, err := support.LoginAdminSession(t, engine, support.TestAdminUsername, support.TestAdminPassword)
	if err != nil {
		t.Fatal("无法建立用于创建夹具页面的测试管理会话")
	}
	password, nickname := rand.Text(), "发布页测试会员"
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	member := usermodel.UserEntity{Username: "browsermember", Email: "member@example.invalid", Password: string(hash), Nickname: &nickname, Status: usermodel.UserStatusActive}
	if err := db.Create(&member).Error; err != nil {
		t.Fatal(err)
	}
	secondNickname := "第二测试会员"
	second := usermodel.UserEntity{Username: "secondmember", Email: "second-member@example.invalid", Password: string(hash), Nickname: &secondNickname, Status: usermodel.UserStatusActive}
	if err := db.Create(&second).Error; err != nil {
		t.Fatal(err)
	}
	// 事务邮件拦截硬退信与投诉。真实硬退信名单可验证未入队回执，无需配置发信账号。
	const suppressed = "suppressed@example.invalid"
	if err := db.Create(&mailmodel.MailSuppressionEntity{Email: suppressed, Reason: mailmodel.SuppressionReasonHardBounce}).Error; err != nil {
		t.Fatal(err)
	}
	const host = "account.example.test"
	siteID := support.ActivateBrowserSite(t, db, projectID, host)
	support.EnableFeatures(t, db, projectID, siteID, projectcontract.FeatureLoyalty|projectcontract.FeatureAffiliate|projectcontract.FeatureSubscription|projectcontract.FeatureFunnel)
	if _, err := assembly.ReloadHosts(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	pageID, accountPath := publishAccountTestPage(t, engine, admin, projectID, siteID, "/member", "home", `[{"id":"entry","type":"core.userForms","props":{"mode":"login","showLoyalty":true,"showAffiliate":true,"showSubscription":true,"showFunnel":true}},{"id":"neighbor","type":"core.userForms","props":{"mode":"preference","showLoyalty":true}}]`)
	_, plainPath := publishAccountTestPage(t, engine, admin, projectID, siteID, "/plain", "archive", `[{"id":"title","type":"core.heading","props":{"text":"普通页面正文"}}]`)
	var hold atomic.Bool
	entered, release := make(chan struct{}, 1), make(chan struct{}, 1)
	// 缓冲正式路由产生的真实响应，仅延后网络交付，覆盖换号后的迟到顺序。
	delayed := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Test-Risk") == "challenge" {
			r.RemoteAddr = "192.0.2.9:443"
			r.Header.Set("CF-Connecting-IP", "198.51.100.9")
			r.Header.Set("X-Gowp-Bot-Score", "2")
		}
		switch r.URL.Path {
		case "/__test/benefits/arm":
			hold.Store(true)
			w.WriteHeader(http.StatusNoContent)
			return
		case "/__test/benefits/entered":
			if len(entered) > 0 {
				w.WriteHeader(http.StatusNoContent)
			} else {
				w.WriteHeader(http.StatusAccepted)
			}
			return
		case "/__test/benefits/release":
			release <- struct{}{}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.URL.Path == "/api/site/loyalty/card" && hold.Swap(false) {
			rec := httptest.NewRecorder()
			engine.ServeHTTP(rec, r)
			entered <- struct{}{}
			select {
			case <-release:
			case <-t.Context().Done():
				return
			}
			for key, values := range rec.Header() {
				w.Header()[key] = append([]string(nil), values...)
			}
			w.WriteHeader(rec.Code)
			if _, err := w.Write(rec.Body.Bytes()); err != nil {
				t.Logf("迟到卡片连接已关闭: %v", err)
			}
			return
		}
		engine.ServeHTTP(w, r)
	})
	server := support.NewBrowserSiteServer(t, delayed, host)
	input, err := json.Marshal(map[string]string{
		"origin": server.URL, "account": accountPath, "plain": plainPath, "preview": "/workbench/preview?id=" + pageID,
		"adminCookie": admin.Cookie, "username": member.Username, "secondUsername": second.Username, "secondNickname": secondNickname, "password": password, "nickname": nickname, "suppressed": suppressed,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", script)
	cmd.Stdin = bytes.NewReader(input)
	out, err := cmd.CombinedOutput()
	t.Logf("%s", out)
	if err != nil {
		t.Errorf("本机 Chromium 验收失败：%v", err)
	}
	var blocked int64
	if err := db.Model(&mailmodel.MailLogEntity{}).Where("to_email = ? AND status = ?", suppressed, mailmodel.LogStatusSuppressed).Count(&blocked).Error; err != nil || blocked != 1 {
		t.Fatalf("注册应有一次对应的硬退信抑制记录，实际 %d：%v", blocked, err)
	}
	t.Log("PG 核对：注册邮件硬退信抑制记录 1 条")
}

func startAccountTestRedis(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	socket := filepath.Join(dir, "redis.sock")
	cmd := exec.Command("redis-server", "--port", "0", "--unixsocket", socket, "--unixsocketperm", "700", "--dir", dir, "--save", "", "--appendonly", "no")
	if err := cmd.Start(); err != nil {
		t.Fatalf("启动私有 Redis 失败：%v", err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		if conn, err := net.DialTimeout("unix", socket, 100*time.Millisecond); err == nil {
			_ = conn.Close()
			t.Setenv("TEST_REDIS_ADDR", socket)
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("私有 Redis 未监听测试套接字；不回退到共享服务")
}

func publishAccountTestPage(t *testing.T, engine *web.Router, admin *support.AdminSession, projectID, siteID, path, kind, nodes string) (string, string) {
	t.Helper()
	post := func(operation string, body any) *httptest.ResponseRecorder {
		t.Helper()
		r, err := support.SendRequest(engine, support.RequestOptions{Method: http.MethodPost, Path: "/api/page/" + operation,
			Headers: map[string]string{"Cookie": admin.Cookie, "X-CSRF-Token": admin.CSRFToken}, Body: body})
		if err != nil {
			t.Fatal(err)
		}
		if r.Code != http.StatusOK {
			response, err := support.ParseStandardResponse(r)
			if err != nil {
				t.Fatalf("%s %s：HTTP %d，未返回 JSON", operation, path, r.Code)
			}
			t.Fatalf("%s %s：HTTP %d，%s", operation, path, r.Code, response.Message)
		}
		return r
	}
	var page struct{ ID string }
	created := post("create", map[string]any{"projectId": projectID, "siteId": siteID, "kind": kind, "contentTargetType": "none", "draftPath": path,
		"draftDocument": map[string]any{"settings": map[string]any{
			"layout": map[string]string{"mode": "full"},
			"seo":    map[string]string{"title": "会员服务 " + path, "description": "会员服务与账号管理的发布验收页面。"},
		}, "root": json.RawMessage(nodes)}})
	if err := support.DecodeResponseData(created, &page); err != nil || page.ID == "" {
		t.Fatalf("创建 %s 未取得页面 ID：%v", path, err)
	}
	req := map[string]string{"id": page.ID, "lang": "zh-CN"}
	var build struct{ StagedHash string }
	var active struct{ ActiveHash string }
	if err := support.DecodeResponseData(post("build", req), &build); err != nil {
		t.Fatal(err)
	}
	if err := support.DecodeResponseData(post("publish", req), &active); err != nil || active.ActiveHash == "" || active.ActiveHash != build.StagedHash {
		t.Fatalf("%s 实际激活的产物不是刚编译的草稿：%v", path, err)
	}
	store := &publish.LocalStore{Root: publish.DefaultArtifactRoot()}
	art, err := store.GetArtifact(publish.ArtifactLocator(active.ActiveHash))
	if err != nil {
		t.Fatal(err)
	}
	return page.ID, art.CanonicalPath
}
