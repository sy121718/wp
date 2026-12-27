package feature

import (
	"bytes"
	"context"
	"net"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	productmodel "go_wp/internal/module/product/model"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/internal/routers"
	"go_wp/pkg/database"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

// TestProductOperatorCreatesAndReopensDrafts 从实际仪表盘进入商品列表，核对两个创建入口及编辑后的持久化。
func TestProductOperatorCreatesAndReopensDrafts(t *testing.T) {
	if os.Getenv("GOWP_PRODUCT_OPERATOR_BROWSER") != "1" {
		t.Skip("设置 GOWP_PRODUCT_OPERATOR_BROWSER=1 运行隔离 PG、Redis 和 Chromium 验收")
	}
	script, err := filepath.Abs("testdata/product-operator-browser.py")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOWP_REQUIRE_PG", "1")
	t.Setenv("GOWP_REQUIRE_REDIS", "1")
	t.Setenv("WP_TEST_TPL_CLEANUP", "0")
	t.Setenv("DOCKER_HOST", "unix://"+filepath.Join(t.TempDir(), "disabled.sock"))
	startProductOperatorRedis(t)
	cfg := support.NewComponentTestConfig(t)
	t.Setenv("GOWP_SERVER_MODE", "test")
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	t.Chdir(t.TempDir())
	var assembly *routers.Assembly
	engine, cleanup, err := support.SetupTestBootstrap(support.BootstrapOptions{ConfigPath: cfg, InitComponents: true, RouteRegistrar: func(e *web.Router) {
		// 实际路由、服务、策略和嵌入资产；不运行投递等无关后台任务。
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
	// 工程按正常服务新建；不给无商品的工程补详情模板或默认仓，不用夹具掩盖真实空态。
	project, err := projectservice.NewService(db).Create(t.Context(), &projectdto.CreateReq{Name: "商品运营验收工程"})
	if err != nil {
		t.Fatal(err)
	}
	if err := support.SeedTestAdmin(t, db, support.TestAdminUsername, support.TestAdminPassword); err != nil {
		t.Fatal(err)
	}
	admin, err := support.LoginAdminSession(t, engine, support.TestAdminUsername, support.TestAdminPassword)
	if err != nil {
		t.Fatal("无法建立测试管理员会话")
	}
	server := httptest.NewServer(engine)
	t.Cleanup(server.Close)
	input, err := json.Marshal(map[string]string{"origin": server.URL, "cookie": admin.Cookie, "projectId": project.ID, "projectName": project.Name})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 85*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", script)
	cmd.Stdin = bytes.NewReader(input)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("商品运营浏览器验收失败：%v\n%s", err, output)
	}
	var edited map[string]string
	if err := json.Unmarshal(output, &edited); err != nil || len(edited) != 2 {
		t.Fatalf("浏览器未完成两个草稿的检索和编辑：%v", err)
	}
	var rows []productmodel.ProductEntity
	if err := db.Where("project_id = ?", project.ID).Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("两个入口各应只创建一件商品，得到 %d 件", len(rows))
	}
	for _, row := range rows {
		subtitle, ok := edited[row.Name]
		if !ok || subtitle == "" || row.Subtitle != subtitle || row.Status != "draft" {
			t.Fatalf("草稿与浏览器重开结果不一致：%s %s", row.Name, row.Status)
		}
	}
	t.Log("空态、页首各创建一件草稿，按名检索、编辑、重开及 PG 两条记录均一致")
}

func startProductOperatorRedis(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	socket := filepath.Join(dir, "redis.sock")
	cmd := exec.Command("redis-server", "--port", "0", "--unixsocket", socket, "--unixsocketperm", "700", "--dir", dir, "--save", "", "--appendonly", "no")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		conn, err := net.DialTimeout("unix", socket, 100*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			t.Setenv("TEST_REDIS_ADDR", socket)
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("测试专用 Redis 未就绪；不使用共享 Redis")
}
