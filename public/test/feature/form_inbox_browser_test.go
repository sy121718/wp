package feature

import (
	"bytes"
	"context"
	"crypto/rand"

	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"go_wp/pkg/web"
	"golang.org/x/crypto/bcrypt"

	admindto "go_wp/internal/module/admin/dto"
	adminmodel "go_wp/internal/module/admin/model"
	adminservice "go_wp/internal/module/admin/service"
	"go_wp/internal/routers"
	"go_wp/pkg/database"
	json "go_wp/pkg/jsonx"
	"go_wp/public/test/support"
)

// TestPublishedFormInboxBrowser 从匿名访客的真实报名，经后台页面列表交给单独授权的运营；不用查库代替认领。
func TestPublishedFormInboxBrowser(t *testing.T) {
	if os.Getenv("GOWP_FORM_INBOX_BROWSER") != "1" {
		t.Skip("设置 GOWP_FORM_INBOX_BROWSER=1 运行真实报名收件验收")
	}
	script, err := filepath.Abs("testdata/form_inbox_browser.py")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PGHOST", "127.0.0.1")
	t.Setenv("PGDATABASE", "wp_test")
	t.Setenv("WP_TEST_TPL_CLEANUP", "0")
	t.Setenv("GOWP_REQUIRE_PG", "1")
	t.Setenv("GOWP_REQUIRE_REDIS", "1")
	t.Setenv("DOCKER_HOST", "unix://"+filepath.Join(t.TempDir(), "disabled.sock"))
	startAccountTestRedis(t)
	cfg := support.NewComponentTestConfig(t)
	t.Setenv("GOWP_AUTH_SESSION_SECRET", rand.Text()+rand.Text())
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	t.Chdir(t.TempDir())
	var assembly *routers.Assembly
	engine, cleanup, err := support.SetupTestBootstrap(support.BootstrapOptions{ConfigPath: cfg, InitComponents: true, RouteRegistrar: func(e *web.Router) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		assembly = routers.StartAssembly(ctx, e, nil)
		assembly.Stop()
	}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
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
	admin, err := support.LoginAdminSession(t, engine, support.TestAdminUsername, support.TestAdminPassword)
	if err != nil {
		t.Fatal(err)
	}
	const fields = `"fields":[{"name":"name","label":"姓名","type":"text","required":true},{"name":"contact","label":"联系方式","type":"text","required":true}]`
	const primary = `{"id":"signup","type":"core.form","props":{"submitLabel":"提交报名",` + fields + `}}`
	const second = `{"id":"newsletter","type":"core.form","props":{"submitLabel":"订阅通知",` + fields + `}}`
	project, other := uuid.NewString(), uuid.NewString()
	support.SeedProjectRow(t, db, project, "手作报名测试工程")
	support.SeedProjectRow(t, db, other, "另一报名测试工程")
	const host, otherHost = "signup.example.test", "other.example.test"
	siteID := support.ActivateBrowserSite(t, db, project, host)
	otherID := support.ActivateBrowserSite(t, db, other, otherHost)
	if _, err := assembly.ReloadHosts(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	_, path := publishAccountTestPage(t, engine, admin, project, siteID, "/workshop-signup", "home", "["+primary+","+second+"]")
	_, otherPath := publishAccountTestPage(t, engine, admin, other, otherID, "/other-signup", "home", "["+primary+"]")
	// 通过正式的后台授权服务发放菜单权限，验证该收件能力既能单独授予也能不授予。
	login := func(name string, perms ...string) string {
		t.Helper()
		password := rand.Text()
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
		if err != nil {
			t.Fatal(err)
		}
		user := adminmodel.AdminEntity{Username: name, Password: string(hash), Status: 1}
		if err := db.Create(&user).Error; err != nil {
			t.Fatal(err)
		}
		var ids []uint64
		// 同一权限可能同时对应菜单与行操作，只授予有独立入口的菜单。
		for _, code := range perms {
			var matches []uint64
			if err := db.Model(&adminmodel.MenuEntity{}).Where("permission_code = ? AND path <> ''", code).Pluck("id", &matches).Error; err != nil || len(matches) != 1 {
				t.Fatalf("权限 %s 应对应一个页面入口，实际 %v：%v", code, matches, err)
			}
			ids = append(ids, matches[0])
		}
		if _, err := adminservice.NewService(db).AdminMenuSave(t.Context(), &admindto.AdminMenuSaveReq{OperatorID: 1, UserID: user.ID, MenuIDs: ids}); err != nil {
			t.Fatal(err)
		}
		session, err := support.LoginAdminSession(t, engine, name, password)
		if err != nil {
			t.Fatal(err)
		}
		return session.Cookie
	}
	server := support.NewBrowserSiteServer(t, engine, host)
	otherServer := support.NewBrowserSiteServer(t, engine, otherHost)
	in, err := json.Marshal(map[string]string{"origin": server.URL, "otherOrigin": otherServer.URL, "page": path, "other": otherPath, "operator": login("form_operator", "page:list", "page:form_inbox"), "reader": login("page_reader", "page:list")})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", script)
	cmd.Stdin = bytes.NewReader(in)
	out, err := cmd.CombinedOutput()
	t.Logf("%s", out)
	if err != nil {
		t.Fatal(err)
	}
}
