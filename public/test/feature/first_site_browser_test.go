package feature

import (
	"bytes"
	"context"
	"crypto/rand"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	pagemodel "go_wp/internal/module/page/model"
	projectmodel "go_wp/internal/module/project/model"
	"go_wp/internal/routers"
	"go_wp/pkg/database"
	"go_wp/pkg/jsonx"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

// TestFirstSiteBrowser 从真正无工程、无页面的站点开始，经后台创建与真实工作台核实归属。
func TestFirstSiteBrowser(t *testing.T) {
	if os.Getenv("GOWP_OWNER_BROWSER") != "1" {
		t.Skip("设置 GOWP_OWNER_BROWSER=1 运行本机首次建站交互验收")
	}
	script, err := filepath.Abs("testdata/first_site.py")
	if err != nil {
		t.Fatal(err)
	}
	for _, width := range []int{1366, 360, 375} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			t.Setenv("WP_TEST_TPL_CLEANUP", "0")
			t.Setenv("GOWP_REQUIRE_PG", "1")
			t.Setenv("GOWP_REQUIRE_REDIS", "1")
			t.Setenv("DOCKER_HOST", "unix://"+filepath.Join(t.TempDir(), "disabled.sock"))
			startAccountTestRedis(t)
			cfg := support.NewComponentTestConfig(t)
			t.Setenv("GOWP_SERVER_MODE", "test")
			t.Setenv("GOWP_AUTH_SESSION_SECRET", rand.Text()+rand.Text())
			t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
			t.Chdir(t.TempDir())
			var assembly *routers.Assembly
			r, cleanup, err := support.SetupTestBootstrap(support.BootstrapOptions{ConfigPath: cfg, InitComponents: true, RouteRegistrar: func(e *web.Router) {
				// 验收真实路由和守卫，不启动投递等后台循环。
				var buildErr error
				assembly, buildErr = routers.BuildAssembly(t.Context(), e, nil)
				if buildErr != nil {
					assembly.Stop()
					t.Fatal(buildErr)
				}
			}})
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
			// 只移除临时克隆库内的出厂站点，保留空站断言以捕获意外数据。
			support.StripSeededDefaultProject(t, db)
			for _, model := range []any{&projectmodel.ProjectEntity{}, &pagemodel.PageEntity{}} {
				var n int64
				if err := db.Model(model).Count(&n).Error; err != nil || n != 0 {
					t.Fatalf("首次建站前 %T 表应为空：%d / %v", model, n, err)
				}
			}
			if err := support.SeedTestAdmin(t, db, support.TestAdminUsername, support.TestAdminPassword); err != nil {
				t.Fatal(err)
			}
			admin, err := support.LoginAdminSession(t, r, support.TestAdminUsername, support.TestAdminPassword)
			if err != nil {
				t.Fatal(err)
			}
			server := httptest.NewServer(r)
			defer server.Close()
			// 新登录会替换旧管理员会话，必须在完成第一段浏览器操作之后再登录。
			run := func(cookie, phase, pageID, projectID string) []byte {
				t.Helper()
				input, err := jsonx.Marshal(map[string]any{"origin": server.URL, "cookie": cookie, "width": width, "phase": phase, "pageID": pageID, "projectID": projectID})
				if err != nil {
					t.Fatal(err)
				}
				ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
				defer cancel()
				cmd := exec.CommandContext(ctx, "python3", script)
				cmd.Stdin = bytes.NewReader(input)
				var out, stderr bytes.Buffer
				cmd.Stdout, cmd.Stderr = &out, &stderr
				if err := cmd.Run(); err != nil {
					t.Fatalf("浏览器未走完 %s：%v\n%s", phase, err, stderr.String())
				}
				t.Log(stderr.String())
				return out.Bytes()
			}
			var got struct{ ProjectID, ProjectName, PageID, Path string }
			if err := jsonx.Unmarshal(run(admin.Cookie, "create", "", ""), &got); err != nil {
				t.Fatal(err)
			}
			var project projectmodel.ProjectEntity
			var page pagemodel.PageEntity
			if err := db.First(&project, "id = ?", got.ProjectID).Error; err != nil {
				t.Fatal(err)
			}
			if err := db.First(&page, "id = ?", got.PageID).Error; err != nil {
				t.Fatal(err)
			}
			if project.Name != got.ProjectName || page.ProjectID != project.ID || page.SiteID == "" || page.DraftPath != got.Path {
				t.Fatal("工作台打开的工程或页面与实际新建记录不符")
			}
			if page.PublishedAt != nil || page.ActiveArtifactID != nil || page.ActivePath != nil {
				t.Fatal("只读预览不应发布页面或激活访问路径")
			}
			fresh, err := support.LoginAdminSession(t, r, support.TestAdminUsername, support.TestAdminPassword)
			if err != nil {
				t.Fatal(err)
			}
			if fresh.Cookie == admin.Cookie {
				t.Fatal("复查需要独立登录会话")
			}
			run(fresh.Cookie, "reopen", page.ID, project.ID)
			t.Logf("%dpx：创建 %s → %s → 正确工作台、只读预览、独立重登、冲突 409 与列表重开，PG 实体一致", width, project.Name, page.DraftPath)
		})
	}
}
