package feature

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	adminmodel "go_wp/internal/module/admin/model"
	contentdto "go_wp/internal/module/content/dto"
	contentservice "go_wp/internal/module/content/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/internal/routers"
	"go_wp/pkg/database"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web"
	"go_wp/pkg/web/actor"
	"go_wp/public/test/support"

	"golang.org/x/crypto/bcrypt"
)

func TestArticleHistoryFrontEndMigrationBrowser(t *testing.T) {
	if os.Getenv("GOWP_ARTICLE_HISTORY_BROWSER") != "1" {
		t.Skip("设置 GOWP_ARTICLE_HISTORY_BROWSER=1 运行文章编辑与变更记录真实浏览器验收")
	}
	script, err := filepath.Abs("testdata/article-history-browser.py")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOWP_REQUIRE_PG", "1")
	t.Setenv("GOWP_REQUIRE_REDIS", "1")
	t.Setenv("WP_TEST_TPL_CLEANUP", "0")
	t.Setenv("DOCKER_HOST", "unix://"+filepath.Join(t.TempDir(), "disabled.sock"))
	startArticleHistoryBrowserRedis(t)
	cfg := support.NewComponentTestConfig(t)
	t.Setenv("GOWP_SERVER_MODE", "test")
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	t.Chdir(t.TempDir())
	var assembly *routers.Assembly
	engine, cleanup, err := support.SetupTestBootstrap(support.BootstrapOptions{ConfigPath: cfg, InitComponents: true, RouteRegistrar: func(e *web.Router) {
		var buildErr error
		assembly, buildErr = routers.BuildAssembly(t.Context(), e, nil)
		if buildErr != nil {
			if assembly != nil {
				assembly.Stop()
			}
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
	projects := projectservice.NewService(db)
	home, err := projects.Create(t.Context(), &projectdto.CreateReq{Name: "文章浏览器工程"})
	if err != nil {
		t.Fatal(err)
	}
	away, err := projects.Create(t.Context(), &projectdto.CreateReq{Name: "文章隔离工程"})
	if err != nil {
		t.Fatal(err)
	}
	svc := contentservice.NewService(db, nil, nil)
	svc.Link(contentservice.ContentLinkDeps{Projects: projects})
	ctx := actor.WithActor(t.Context(), actor.Actor{ID: 77, Name: "初始编辑员"})
	item, err := svc.Create(ctx, &contentdto.CreateReq{ProjectID: home.ID, EntityType: "article", Slug: "history-demo", Data: map[string]any{"title": "初始文章", "body": "<p>浏览器正文</p>"}})
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 6; i++ {
		if _, err := svc.Update(ctx, &contentdto.UpdateReq{ProjectID: home.ID, ID: item.ID, PatchArticle: true, Data: map[string]any{"title": fmt.Sprintf("文章版本%d", i)}}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.Create(ctx, &contentdto.CreateReq{ProjectID: home.ID, EntityType: "article", Slug: "taken", Data: map[string]any{"title": "已占用路径"}}); err != nil {
		t.Fatal(err)
	}
	if err := support.SeedTestAdmin(t, db, support.TestAdminUsername, support.TestAdminPassword); err != nil {
		t.Fatal(err)
	}
	admin, err := support.LoginAdminSession(t, engine, support.TestAdminUsername, support.TestAdminPassword)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("ArticleLimited123!"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	limited := &adminmodel.AdminEntity{Username: "article-browser-limited", Password: string(hash), Status: adminmodel.AdminStatusActive}
	if err := db.Create(limited).Error; err != nil {
		t.Fatal(err)
	}
	limitedSession, err := support.LoginAdminSession(t, engine, limited.Username, "ArticleLimited123!")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(engine)
	t.Cleanup(server.Close)
	input, err := json.Marshal(map[string]any{"origin": server.URL, "cookie": admin.Cookie, "limitedCookie": limitedSession.Cookie, "limitedCSRF": limitedSession.CSRFToken, "projectId": home.ID, "foreignProjectId": away.ID, "articleId": item.ID, "evidenceDir": os.Getenv("GOWP_ARTICLE_HISTORY_EVIDENCE_DIR")})
	if err != nil {
		t.Fatal(err)
	}
	browserCtx, cancel := context.WithTimeout(t.Context(), 100*time.Second)
	defer cancel()
	cmd := exec.CommandContext(browserCtx, "python3", script)
	cmd.Stdin = bytes.NewReader(input)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("文章变更浏览器验收失败：%v\n%s", err, output)
	}
	t.Log(string(output))
	stored, err := svc.Get(t.Context(), &contentdto.GetReq{ProjectID: home.ID, ID: item.ID})
	if err != nil || stored.Data["title"] != "浏览器保存文章" || stored.Slug != "history-demo" {
		t.Fatalf("编辑持久化不符：%+v %v", stored, err)
	}
	history, err := svc.ArticleHistory(t.Context(), &contentdto.ArticleHistoryQuery{ProjectID: home.ID, ID: item.ID})
	if err != nil || history.Total != 7 || history.Revision != 8 || len(history.Rows) == 0 || history.Rows[0].OperatorName != support.TestAdminUsername {
		t.Fatalf("失败不得增加记录，成功一次应只计一次且保留可信操作人：%+v %v", history, err)
	}
}

func startArticleHistoryBrowserRedis(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	socket := filepath.Join(dir, "redis.sock")
	cmd := exec.Command("redis-server", "--port", "0", "--unixsocket", socket, "--unixsocketperm", "700", "--dir", dir, "--save", "", "--appendonly", "no")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := cmd.Process.Kill(); err != nil {
			t.Logf("关闭隔离Redis：%v", err)
		}
		if err := cmd.Wait(); err != nil {
			t.Logf("隔离Redis退出：%v", err)
		}
	})
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		conn, err := net.DialTimeout("unix", socket, 100*time.Millisecond)
		if err == nil {
			if err := conn.Close(); err != nil {
				t.Fatal(err)
			}
			t.Setenv("TEST_REDIS_ADDR", socket)
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("测试专用Redis未就绪")
}
