package routers

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	json "go_wp/pkg/jsonx"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go_wp/config"
	adminmodel "go_wp/internal/module/admin/model"
	blueprintdto "go_wp/internal/module/blueprint/dto"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryservice "go_wp/internal/module/inventory/service"
	pagedto "go_wp/internal/module/page/dto"
	presentationdto "go_wp/internal/module/presentation/dto"
	productdto "go_wp/internal/module/product/dto"
	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/captcha"
	"go_wp/pkg/database"
	"go_wp/pkg/publish"
	"go_wp/pkg/test/testenv"
	"go_wp/pkg/web"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type freshE2ETelemetry struct {
	mu       sync.Mutex
	reqURLs  map[network.RequestID]string
	reqTypes map[network.RequestID]network.ResourceType
	assets   []struct {
		Type   string
		URL    string
		Status int64
	}
	jsExceptions []string
	consoleErrs  []string
}

// 只记录公开的控件诊断和脚本位置，避免把对象内容、请求参数或页面数据写入测试日志。
var freshConsoleDiagnostic = regexp.MustCompile(`^\[(?:rich-editor|WBUI|media-pick)\] (?:Trix 或扩展模块在重试后仍未就绪|模块加载失败：[a-z-]+\.js|懒加载模块失败|控件初始化失败|控件销毁失败|启动失败|分类树渲染失败|分类树加载失败)`)

func freshConsoleError(e *runtime.EventConsoleAPICalled) string {
	var parts []string
	for _, arg := range e.Args {
		if arg == nil {
			continue
		}
		var text string
		if json.Unmarshal(arg.Value, &text) == nil {
			if diagnostic := freshConsoleDiagnostic.FindString(text); diagnostic != "" {
				parts = append(parts, diagnostic)
				continue
			}
		}
		if arg.Subtype != "" {
			parts = append(parts, string(arg.Subtype))
		} else {
			parts = append(parts, string(arg.Type))
		}
	}
	if e.StackTrace != nil && len(e.StackTrace.CallFrames) > 0 {
		frame := e.StackTrace.CallFrames[0]
		if u, err := url.Parse(frame.URL); err == nil && strings.HasPrefix(u.Path, "/static/") {
			parts = append(parts, fmt.Sprintf("%s:%d:%d", u.EscapedPath(), frame.LineNumber+1, frame.ColumnNumber+1))
		}
	}
	return strings.Join(parts, " ")
}

func (ft *freshE2ETelemetry) reset() {
	ft.mu.Lock()
	defer ft.mu.Unlock()
	ft.reqURLs = make(map[network.RequestID]string)
	ft.reqTypes = make(map[network.RequestID]network.ResourceType)
	ft.assets = nil
	ft.jsExceptions = nil
	ft.consoleErrs = nil
}

// TestMultiStorefrontFreshInstallE2E 从全新空 PostgreSQL 数据库开始，
// 不手工修改任何业务表，使用完整真实应用 Router、Casbin、CSRF、Session、
// 模板、静态资产与真实 Chrome（chromedp）端到端验收多前台站点核心运营链路：
// 全新 schema/seed 初始化 → 登录 → 菜单与 /admin/sites 页面 →
// 创建工程（自动默认草稿站）→ 皮肤创建 → 后台创建官网 A（showcase）与商城 B（commerce）→
// 缺域名拒绝 → DNS TXT 验证与启用 → 独立修改外观 → 删除源皮肤 →
// 两站同路径 / 发布 → 真实 Chrome 访问两站（含 /_assets/js/runtime-*.js 200 与 0 控制台错误）→
// 未知 Host 返回 404 → 共享商品创建仅投 B → /admin/products/{id} 浏览器回显勾选状态 →
// B 站发布商品详情 → 目录隔离（A=0, B=1）→ 展示站加购 403 →
// 撤回 A 站投放并验证不可见/不复活 → SEO OpenAPI 按站同步。
func TestMultiStorefrontFreshInstallE2E(t *testing.T) {
	chromePath, err := exec.LookPath("google-chrome")
	if err != nil {
		t.Skip("环境未安装 google-chrome，跳过真实浏览器端到端验收")
	}
	srcCfg := filepath.Join("..", "..", "config.yaml")
	rawCfg, err := os.ReadFile(srcCfg)
	if err != nil {
		t.Skipf("读取根 config.yaml 失败: %v", err)
	}
	// 配置、数据库和路由依赖的组件都是进程级单例。隔离新装流程，
	// 避免测试顺序、重复执行或上一个用例初始化过的连接改变实际写入目标。
	const freshProcess = "GOWP_FRESH_INSTALL_PROCESS"
	if os.Getenv(freshProcess) != "1" {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(t.Context(), exe, "-test.v", "-test.run=^"+regexp.QuoteMeta(t.Name())+"$")
		cmd.Env = append(os.Environ(), freshProcess+"=1")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("新装子进程失败：%v\n%s", err, out)
		}
		if bytes.Contains(out, []byte("--- SKIP: "+t.Name()+" ")) {
			t.Skip("新装子进程未能获取测试环境，跳过端到端验收")
		}
		if !bytes.Contains(out, []byte("--- PASS: "+t.Name()+" ")) {
			t.Fatal("新装子进程未执行指定用例")
		}
		return
	}

	// 以应用读取的同一份配置解析管理端点，尤其是环境变量覆盖的主机和端口。
	cfg, err := config.LoadBytes(rawCfg)
	if err != nil {
		t.Fatal(err)
	}
	endpoint := cfg.Database
	if endpoint.Port == 0 {
		endpoint.Port = 5432
	}
	empty, err := testenv.PostgresDatabase(t, testenv.PGEndpoint{
		Host: endpoint.Host, Port: strconv.Itoa(endpoint.Port), User: endpoint.User, Password: endpoint.Password, Database: "postgres",
	}, "", "public,ext_shared", true)
	if errors.Is(err, testenv.ErrPGUnavailable) {
		t.Skipf("测试 PostgreSQL 不可用：%v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	var dbName string
	if err := empty.Raw("SELECT current_database()").Scan(&dbName).Error; err != nil || !strings.HasPrefix(dbName, "t_") {
		t.Fatalf("获取独立空库失败：%v", err)
	}
	t.Setenv("GOWP_DATABASE_DBNAME", dbName)

	// 1. 通过正式启动链执行一次全新迁移，先核对配置，再核对实际连接。
	if err := config.Init(srcCfg); err != nil {
		t.Fatal(err)
	}
	current, err := config.Current()
	if err != nil || current.Database.DBName != dbName || database.IsInited() {
		t.Fatalf("新装进程没有独占临时库配置：%v", err)
	}
	config.ForceMigrations()
	if err := config.InitComponents(); err != nil {
		t.Fatalf("config.InitComponents 失败: %v", err)
	}
	t.Cleanup(func() {
		if err := config.CloseComponents(); err != nil {
			t.Errorf("关闭新装组件失败：%v", err)
		}
	})
	db, err := database.GetDB()
	if err != nil {
		t.Fatal(err)
	}
	var actual string
	if err := db.Raw("SELECT current_database()").Scan(&actual).Error; err != nil || actual != dbName {
		t.Fatalf("启动连接与新建空库不一致：%v", err)
	}

	// 仅重置唯一内置超管 admin 的口令以便通过真实 /api/admin/login + 验证码登录（不改动任何业务表/权限/菜单种子）。
	testUser := "admin"
	testPass := "FreshE2E!2026"
	hash, err := bcrypt.GenerateFromPassword([]byte(testPass), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&adminmodel.AdminEntity{}).Where("username = ?", testUser).
		Updates(map[string]any{"password": string(hash), "status": adminmodel.AdminStatusActive}).Error; err != nil {
		t.Fatalf("设置测试超管登录口令失败: %v", err)
	}

	// 隔离发布根目录，确保不污染工作区 public/active。
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot, err := filepath.Abs(filepath.Join(origWD, "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	pubBase := t.TempDir()
	t.Setenv("GO_WP_ARTIFACT_ROOT", pubBase)
	t.Cleanup(func() {
		_ = os.Chdir(origWD)
	})
	// 切到仓库根目录以匹配内嵌/相对模板根 internal/templates。
	if err := os.Chdir(repoRoot); err != nil {
		t.Fatal(err)
	}

	// 2. 装配 100% 真实完整应用 Router。
	router := web.New(nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	asm := newAssembly(ctx, router)
	if err := runAssembly(asm, func() error { return nil }, false); err != nil {
		t.Fatalf("完整应用装配失败: %v", err)
	}
	if _, err := asm.handle().ReloadHosts(ctx, false); err != nil {
		t.Fatalf("初始 ReloadHosts 失败: %v", err)
	}
	srv := httptest.NewServer(router)
	defer srv.Close()
	port := strings.TrimPrefix(srv.URL, "http://127.0.0.1:")
	getHostEarly := func(host, path string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest(http.MethodGet, srv.URL+path, nil)
		req.Host = host + ":" + port
		resp, gerr := http.DefaultClient.Do(req)
		if gerr != nil {
			t.Fatal(gerr)
		}
		defer func() { _ = resp.Body.Close() }()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}

	// 3. 通过真实 /api/admin/login + 验证码登录取得会话 Cookie 与 CSRF Token。
	capID, capCode := captcha.Get().Generate()
	loginPayload, _ := json.Marshal(map[string]any{
		"username": testUser, "password": testPass,
		"captcha_id": capID, "captcha": capCode,
	})
	loginResp, err := http.Post(srv.URL+"/api/admin/login", "application/json", bytes.NewReader(loginPayload))
	if err != nil {
		t.Fatalf("真实登录请求失败: %v", err)
	}
	loginBody, _ := io.ReadAll(loginResp.Body)
	_ = loginResp.Body.Close()
	if loginResp.StatusCode != http.StatusOK {
		t.Fatalf("真实登录失败: status=%d body=%s", loginResp.StatusCode, loginBody)
	}
	var sessionCookie *http.Cookie
	for _, ck := range loginResp.Cookies() {
		if ck.Name == "gowp_session" && ck.Value != "" {
			sessionCookie = ck
		}
	}
	if sessionCookie == nil {
		t.Fatalf("登录响应缺少 gowp_session cookie")
	}
	var loginEnv struct {
		Data struct {
			CSRFToken string `json:"csrf_token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(loginBody, &loginEnv); err != nil || loginEnv.Data.CSRFToken == "" {
		t.Fatalf("登录响应缺少 csrf_token: err=%v body=%s", err, loginBody)
	}
	csrf := loginEnv.Data.CSRFToken
	cookieStr := sessionCookie.Name + "=" + sessionCookie.Value

	// 请求辅助：走真实 HTTP 端点，带真实 Cookie/CSRF。
	doJSON := func(method, host, path string, body any) (int, []byte) {
		t.Helper()
		var rd io.Reader
		if body != nil {
			b, merr := json.Marshal(body)
			if merr != nil {
				t.Fatal(merr)
			}
			rd = bytes.NewReader(b)
		}
		req, rerr := http.NewRequest(method, srv.URL+path, rd)
		if rerr != nil {
			t.Fatal(rerr)
		}
		if host != "" {
			req.Host = host
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		req.Header.Set("Cookie", cookieStr)
		req.Header.Set("X-CSRF-Token", csrf)
		resp, derr := http.DefaultClient.Do(req)
		if derr != nil {
			t.Fatal(derr)
		}
		defer func() { _ = resp.Body.Close() }()
		out, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, out
	}
	doForm := func(host, path string, form url.Values) (int, []byte) {
		t.Helper()
		req, rerr := http.NewRequest(http.MethodPost, srv.URL+path, strings.NewReader(form.Encode()))
		if rerr != nil {
			t.Fatal(rerr)
		}
		if host != "" {
			req.Host = host
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Cookie", cookieStr)
		req.Header.Set("X-CSRF-Token", csrf)
		resp, derr := http.DefaultClient.Do(req)
		if derr != nil {
			t.Fatal(derr)
		}
		defer func() { _ = resp.Body.Close() }()
		out, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, out
	}

	// 4. 创建工程（无域名，自动建立默认草稿站）+ 皮肤主题。
	st, body := doJSON(http.MethodPost, "", "/api/project/create", map[string]any{
		"name": "Fresh E2E Project", "defaultLang": "zh-CN", "enabledLangs": []string{"zh-CN"},
	})
	if st != http.StatusOK {
		t.Fatalf("创建工程失败: %d %s", st, body)
	}
	var projEnv struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &projEnv); err != nil || projEnv.Data.ID == "" {
		t.Fatalf("解析工程 ID 失败: %v %s", err, body)
	}
	projectID := projEnv.Data.ID

	// 创建皮肤样板。
	st, body = doJSON(http.MethodPost, "", "/api/theme/create", map[string]any{
		"projectId": projectID, "name": "共享基础皮肤",
		"settings": map[string]any{"colors": map[string]any{"primary": "#0055ff"}},
	})
	if st != http.StatusOK {
		t.Fatalf("创建皮肤失败: %d %s", st, body)
	}
	var themeEnv struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &themeEnv); err != nil || themeEnv.Data.ID == "" {
		t.Fatalf("解析皮肤 ID 失败: %v %s", err, body)
	}
	skinID := themeEnv.Data.ID

	// 5. 校验无域名手动新增站点必须失败。
	st, body = doJSON(http.MethodPost, "", "/api/sites/create", &projectdto.SiteCreateReq{
		ProjectID: projectID, Code: "nodom", Name: "无域名站点", PrimaryDomain: "",
	})
	if st == http.StatusOK {
		t.Fatalf("手动新增无域名站点应被拒绝，实际返回 200: %s", body)
	}

	// 6. 创建官网 A（showcase）与商城 B（commerce），复制同一皮肤。
	domainA := "alpha.fresh.example"
	domainB := "beta.fresh.example"
	createSite := func(code, name, domain, salesMode string) *projectcontract.SiteResp {
		t.Helper()
		rawSettings, _ := json.Marshal(map[string]any{"salesMode": salesMode})
		s, b := doJSON(http.MethodPost, "", "/api/sites/create", &projectdto.SiteCreateReq{
			ProjectID: projectID, Code: code, Name: name, PrimaryDomain: domain,
			ThemeID: skinID, DefaultLang: "zh-CN", EnabledLangs: []string{"zh-CN"},
			Settings: rawSettings,
		})
		if s != http.StatusOK {
			t.Fatalf("创建站点 %s 失败: %d %s", code, s, b)
		}
		var env struct {
			Data projectcontract.SiteResp `json:"data"`
		}
		if err := json.Unmarshal(b, &env); err != nil || env.Data.ID == "" {
			t.Fatalf("解析站点 %s 失败: %v %s", code, err, b)
		}
		return &env.Data
	}
	siteA := createSite("site-a", "官网A", domainA, "showcase")
	siteB := createSite("site-b", "商城B", domainB, "commerce")

	// 验证真实 GET /api/sites/{id} 路径参数路由 + Casbin 策略生效。
	st, body = doJSON(http.MethodGet, "", "/api/sites/"+siteA.ID+"?projectId="+projectID, nil)
	if st != http.StatusOK {
		t.Fatalf("GET /api/sites/{id} 失败: %d %s", st, body)
	}

	// 7. 使用生产 VerifyDomainDNS（仅注入 TXT 解析桩）完成双域名归属验证并激活两站。
	verifyAndActivate := func(site *projectcontract.SiteResp, domain string) {
		t.Helper()
		var claim struct {
			VerifyToken string
		}
		if err := db.Table("domain_claims").Select("verify_token").Where("domain = ? AND project_id = ?", domain, projectID).Scan(&claim).Error; err != nil || claim.VerifyToken == "" {
			t.Fatalf("查询 domain_claims 令牌失败: %s err=%v", domain, err)
		}
		fakeTXT := func(_ context.Context, name string) ([]string, error) {
			if strings.HasPrefix(name, "_gowp-challenge.") && strings.HasSuffix(name, domain) {
				return []string{claim.VerifyToken}, nil
			}
			return nil, fmt.Errorf("unexpected txt lookup: %s", name)
		}
		if err := asm.siteSvc.VerifyDomainDNS(ctx, projectID, site.ID, domain, fakeTXT); err != nil {
			t.Fatalf("VerifyDomainDNS %s 失败: %v", domain, err)
		}
		s, b := doForm("", "/admin/sites/activate", url.Values{"projectId": {projectID}, "siteId": {site.ID}})
		if s != http.StatusOK {
			t.Fatalf("激活站点 %s 失败: %d %s", domain, s, b)
		}
	}
	verifyAndActivate(siteA, domainA)
	verifyAndActivate(siteB, domainB)
	if _, err := asm.handle().ReloadHosts(ctx, false); err != nil {
		t.Fatalf("ReloadHosts 失败: %v", err)
	}

	// 8. 独立修改两站外观（#1122aa vs #cc3311），并删除源皮肤。
	applyColor := func(site *projectcontract.SiteResp, color string) {
		t.Helper()
		rawApp, _ := json.Marshal(map[string]any{"colors": map[string]any{"primary": color}})
		s, b := doJSON(http.MethodPost, "", "/api/sites/appearance", &projectdto.SiteAppearanceApplyReq{
			ProjectID: projectID, SiteID: site.ID, Appearance: rawApp,
		})
		if s != http.StatusOK {
			t.Fatalf("应用站点外观失败: %d %s", s, b)
		}
	}
	applyColor(siteA, "#1122aa")
	applyColor(siteB, "#cc3311")
	st, body = doJSON(http.MethodPost, "", "/api/theme/delete", map[string]any{"projectId": projectID, "id": skinID})
	if st != http.StatusOK {
		t.Fatalf("删除源皮肤失败: %d %s", st, body)
	}

	// 9. 两站同时创建并发布首页 /（不同内容）。
	publishHome := func(site *projectcontract.SiteResp, heading string) string {
		t.Helper()
		doc := json.RawMessage(fmt.Sprintf(`{"settings":{"layout":{"mode":"full"},"seo":{"title":"站点首页","description":"多站点发布验收的站点首页内容。"}},"root":[{"id":"hero","type":"core.heading","props":{"text":%q,"level":1}}]}`, heading))
		s, b := doJSON(http.MethodPost, "", "/api/page/create", &pagedto.CreateReq{
			ProjectID: projectID, SiteID: site.ID, Kind: "home", ContentTargetType: "none",
			DraftPath: "/", DraftDocument: doc,
		})
		if s != http.StatusOK {
			t.Fatalf("创建站点 %s 首页失败: %d %s", site.Code, s, b)
		}
		var env struct {
			Data struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		if err := json.Unmarshal(b, &env); err != nil || env.Data.ID == "" {
			t.Fatalf("解析首页 ID 失败: %v %s", err, b)
		}
		s, b = doJSON(http.MethodPost, "", "/api/page/build", &pagedto.BuildReq{ID: env.Data.ID, Lang: "zh-CN"})
		if s != http.StatusOK {
			t.Fatalf("构建首页 %s 失败: %d %s", site.Code, s, b)
		}
		s, b = doJSON(http.MethodPost, "", "/api/page/publish", &pagedto.PublishReq{ID: env.Data.ID, Lang: "zh-CN"})
		if s != http.StatusOK {
			t.Fatalf("发布首页 %s 失败: %d %s", site.Code, s, b)
		}
		return env.Data.ID
	}
	publishHome(siteA, "ALPHA-FRESH-HOME")
	publishHome(siteB, "BETA-FRESH-HOME")
	if code, body := getHostEarly(domainA, "/"); code != http.StatusOK {
		t.Fatalf("刚发布完 A 站首页后 HTTP %d: %s", code, body)
	}

	// 10. 未知 Host 必须返回 404，绝不回落默认站。
	unknownReq, _ := http.NewRequest(http.MethodGet, srv.URL+"/", nil)
	unknownReq.Host = "unknown.fresh.example:" + port
	unknownResp, err := http.DefaultClient.Do(unknownReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = unknownResp.Body.Close()
	if unknownResp.StatusCode != http.StatusNotFound {
		t.Fatalf("未知 Host 必须返回 404，实际 %d", unknownResp.StatusCode)
	}

	// 11. 创建默认仓库、SKU 与共享商品（通过真实 /api/product/create 表单，仅勾选站点 B）。
	sellable := true
	st, body = doJSON(http.MethodPost, "", "/api/inventory/warehouse/create", &inventorydto.CreateWarehouseReq{
		ProjectID: projectID, Code: "WHMAIN", Name: "主仓库", IsDefault: true, Sellable: &sellable,
	})
	if st != http.StatusOK {
		t.Fatalf("创建仓库失败: %d %s", st, body)
	}
	var warehouseID string
	if err := db.Raw(`SELECT id FROM inventory_warehouses WHERE project_id = ? AND is_default = true LIMIT 1`, projectID).Scan(&warehouseID).Error; err != nil || warehouseID == "" {
		t.Fatalf("查询默认仓库失败: err=%v id=%q", err, warehouseID)
	}
	skuCode := "SKU-FRESH-SHOE"
	invSvc := inventoryservice.NewService(db, projectservice.NewService(db), "", nil)
	if _, err := invSvc.CreateSKU(ctx, &inventorydto.CreateSKUReq{
		ProjectID: projectID, SKUCode: skuCode, Name: "Fresh Shared Shoe SKU",
	}); err != nil {
		t.Fatalf("创建 SKU 失败: %v", err)
	}
	prodForm := url.Values{
		"projectId":          {projectID},
		"name":               {"Fresh Shared Shoe"},
		"slug":               {"fresh-shared-shoe"},
		"productType":        {"simple"},
		"defaultPrice":       {"99"},
		"targetSitesPresent": {"1"},
		"targetSiteIds":      {siteB.ID},
	}
	st, body = doForm("", "/api/product/create", prodForm)
	if st != http.StatusOK {
		t.Fatalf("创建商品失败: %d %s", st, body)
	}
	reProdID := regexp.MustCompile(`product=([0-9a-f-]{36})`)
	pm := reProdID.FindStringSubmatch(string(body))
	if len(pm) != 2 {
		t.Fatalf("无法从商品创建成功片段解析商品 ID: %s", body)
	}
	productID := pm[1]
	var variantID string
	if err := db.Raw(`SELECT id FROM product_variants WHERE product_id = ? ORDER BY create_time ASC LIMIT 1`, productID).Scan(&variantID).Error; err != nil || variantID == "" {
		t.Fatalf("查询商品默认变体失败: err=%v id=%q", err, variantID)
	}
	// 通过真实 /api/product/variant/update 绑定 SKU 与构成行，并通过真实 /api/inventory/stock/change 入库。
	if s, b := doJSON(http.MethodPost, "", "/api/product/variant/update", &productdto.UpdateVariantReq{
		ProjectID: projectID, ID: variantID, SKUCode: &skuCode,
		SKULines: []productdto.SKULineReq{{SKUCode: skuCode, Qty: 1}},
	}); s != http.StatusOK {
		t.Fatalf("绑定变体 SKU 失败: %d %s", s, b)
	}
	if _, err := invSvc.EnsureStock(ctx, &inventorydto.EnsureStockReq{
		ProjectID: projectID, WarehouseID: warehouseID, ProductID: productID, VariantID: variantID, SKUCode: skuCode,
	}); err != nil {
		t.Fatalf("初始化库存行失败: %v", err)
	}
	if _, err := invSvc.ChangeStock(ctx, &inventorydto.ChangeStockReq{
		ProjectID: projectID, Direction: "in", ReasonCode: "purchase_in", SourceType: "manual",
		Lines: []inventorydto.StockChangeLineReq{{SKUCode: skuCode, ProductID: productID, VariantID: variantID, WarehouseID: warehouseID, Quantity: 10}},
	}); err != nil {
		t.Fatalf("入库失败: %v", err)
	}

	// 通过真实 /api/product/update (JSON) 上架商品并校验携带 targetSitesPresent=1 不会丢失 B 站投放。
	publishedStatus := "published"
	st, body = doJSON(http.MethodPost, "", "/api/product/update", &productdto.UpdateReq{
		ID: productID, ProjectID: projectID, Status: &publishedStatus,
		TargetSitesPresent: "1", TargetSiteIDs: []string{siteB.ID},
	})
	if st != http.StatusOK {
		t.Fatalf("更新商品投放失败: %d %s", st, body)
	}

	// 通过真实 /api/presentation/targets/list 校验回显仅含 siteB。
	st, body = doJSON(http.MethodGet, "", "/api/presentation/targets/list?projectId="+projectID+"&entityType=product&entityId="+productID, nil)
	if st != http.StatusOK {
		t.Fatalf("查询商品投放列表失败: %d %s", st, body)
	}
	if !strings.Contains(string(body), siteB.ID) || strings.Contains(string(body), siteA.ID) {
		t.Fatalf("商品投放状态错误（应仅含 B）: %s", body)
	}

	// 获取某站点真实访客会话 Cookie 与 CSRF Token，避免把 CSRF 403 误当业务 403。
	getVisitorSession := func(host string) ([]*http.Cookie, string) {
		t.Helper()
		req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/site/user/session", nil)
		req.Host = host + ":" + port
		resp, gerr := http.DefaultClient.Do(req)
		if gerr != nil {
			t.Fatal(gerr)
		}
		defer func() { _ = resp.Body.Close() }()
		raw, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("获取站点 %s 访客会话失败: %d %s", host, resp.StatusCode, raw)
		}
		tok := strings.TrimSpace(resp.Header.Get("X-CSRF-Token"))
		if tok == "" {
			reTok := regexp.MustCompile(`csrfToken["']?\s*[:=]\s*["']([^"']+)["']`)
			if m := reTok.FindSubmatch(raw); len(m) == 2 {
				tok = string(m[1])
			}
		}
		if tok == "" {
			t.Fatalf("站点 %s /api/site/user/session 未返回 CSRF Token: %s", host, raw)
		}
		return resp.Cookies(), tok
	}

	// 验证展示站 A 携带合法访客 CSRF 加购必须返回 403（即使携带伪造 projectId/siteId）。
	visCookiesA, visCSRFA := getVisitorSession(domainA)
	showReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/site/cart/add", strings.NewReader(url.Values{
		"projectId": {projectID}, "siteId": {siteB.ID},
		"variantId": {uuid.NewString()}, "quantity": {"1"},
	}.Encode()))
	showReq.Host = domainA + ":" + port
	showReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	showReq.Header.Set("X-CSRF-Token", visCSRFA)
	for _, ck := range visCookiesA {
		showReq.AddCookie(ck)
	}
	showResp, serr := http.DefaultClient.Do(showReq)
	if serr != nil {
		t.Fatal(serr)
	}
	showBody, _ := io.ReadAll(showResp.Body)
	_ = showResp.Body.Close()
	if showResp.StatusCode != http.StatusForbidden || !strings.Contains(string(showBody), "403") && strings.Contains(string(showBody), "CSRF") {
		t.Fatalf("展示站 A 加购必须被销售模式 403 拒绝（非 CSRF），实际 %d: %s", showResp.StatusCode, showBody)
	}

	// 验证 SEO OpenAPI 缺少 siteId 必须拒绝。
	st, body = doJSON(http.MethodPost, "", "/api/v1/seo/sitemap/sync", map[string]any{
		"projectId": projectID, "url": "https://" + domainA + "/",
	})
	if st == http.StatusOK {
		t.Fatalf("SEO OpenAPI 缺少 siteId 必须失败，实际 200: %s", body)
	}

	// 验证撤回 API 真实可执行（先启用 A 再停用 A，检查状态码 200 与列表不再包含 A）。
	st, body = doJSON(http.MethodPost, "", "/api/presentation/targets/set", &presentationdto.SetPublishTargetReq{
		ProjectID: projectID, SiteID: siteA.ID, EntityType: "product", EntityID: productID, Enabled: true,
	})
	if st != http.StatusOK {
		t.Fatalf("启用 A 站投放失败: %d %s", st, body)
	}
	st, body = doJSON(http.MethodPost, "", "/api/presentation/targets/set", &presentationdto.SetPublishTargetReq{
		ProjectID: projectID, SiteID: siteA.ID, EntityType: "product", EntityID: productID, Enabled: false,
	})
	if st != http.StatusOK {
		t.Fatalf("撤回 A 站投放失败: %d %s", st, body)
	}
	st, body = doJSON(http.MethodGet, "", "/api/presentation/targets/list?projectId="+projectID+"&entityType=product&entityId="+productID, nil)
	if st != http.StatusOK {
		t.Fatalf("撤回 A 后查询投放列表失败: %d %s", st, body)
	}
	var tgtEnv struct {
		Data []struct {
			SiteID   string `json:"siteId"`
			Enabled  bool   `json:"enabled"`
			Revision int64  `json:"revision"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &tgtEnv); err != nil {
		t.Fatalf("解析投放列表失败: %v %s", err, body)
	}
	var foundA, foundB bool
	for _, row := range tgtEnv.Data {
		if row.SiteID == siteA.ID {
			foundA = true
			if row.Enabled || row.Revision < 2 {
				t.Fatalf("站点 A 撤回后状态错误: %+v", row)
			}
		}
		if row.SiteID == siteB.ID {
			foundB = true
			if !row.Enabled {
				t.Fatalf("站点 B 投放状态被误改: %+v", row)
			}
		}
	}
	if !foundA || !foundB {
		t.Fatalf("投放列表缺少预期站点记录: %s", body)
	}

	// 12. 跨站蓝图复制：A 站创建 /bp-source → 另存为工程私有蓝图 → B 站从蓝图建 /bp-copy 并发布 → 删除 A 源页 → B 仍可访问且 A 为 404。
	bpDoc := json.RawMessage(`{"settings":{"layout":{"mode":"full"},"seo":{"title":"蓝图来源页","description":"多站点发布验收的蓝图来源页内容。"}},"root":[{"id":"bp-hero","type":"core.heading","props":{"text":"BLUEPRINT-SHARED-BODY","level":2}}]}`)
	st, body = doJSON(http.MethodPost, "", "/api/page/create", &pagedto.CreateReq{
		ProjectID: projectID, SiteID: siteA.ID, Kind: "home", ContentTargetType: "none",
		DraftPath: "/bp-source", DraftDocument: bpDoc,
	})
	if st != http.StatusOK {
		t.Fatalf("创建 A 站蓝图源页失败: %d %s", st, body)
	}
	var bpSrcEnv struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &bpSrcEnv); err != nil || bpSrcEnv.Data.ID == "" {
		t.Fatalf("解析蓝图源页 ID 失败: %v %s", err, body)
	}
	st, body = doJSON(http.MethodPost, "", "/api/page/build", &pagedto.BuildReq{ID: bpSrcEnv.Data.ID, Lang: "zh-CN"})
	if st != http.StatusOK {
		t.Fatalf("构建 A 站蓝图源页失败: %d %s", st, body)
	}
	st, body = doJSON(http.MethodPost, "", "/api/page/publish", &pagedto.PublishReq{ID: bpSrcEnv.Data.ID, Lang: "zh-CN"})
	if st != http.StatusOK {
		t.Fatalf("发布 A 站蓝图源页失败: %d %s", st, body)
	}
	st, body = doJSON(http.MethodPost, "", "/api/blueprint/save-from-page", &blueprintdto.SaveFromPageReq{
		ProjectID: projectID, Name: "跨站通用蓝图", Kind: "home", Document: bpDoc,
	})
	if st != http.StatusOK {
		t.Fatalf("另存为工程私有蓝图失败: %d %s", st, body)
	}
	var bpEnv struct {
		Data struct {
			ID        string `json:"id"`
			VersionID string `json:"versionId"`
			Version   struct {
				ID string `json:"id"`
			} `json:"version"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &bpEnv); err != nil {
		t.Fatalf("解析蓝图响应失败: %v %s", err, body)
	}
	bpVerID := bpEnv.Data.VersionID
	if bpVerID == "" {
		bpVerID = bpEnv.Data.Version.ID
	}
	if bpVerID == "" {
		// 若 save-from-page 返回体不含 versionId，通过 DB 核实最新版本 ID。
		_ = db.Raw(`SELECT id FROM blueprint_versions WHERE blueprint_id = ? ORDER BY version DESC LIMIT 1`, bpEnv.Data.ID).Scan(&bpVerID).Error
	}
	if bpVerID == "" {
		t.Fatalf("无法获取蓝图版本 ID: %s", body)
	}
	st, body = doJSON(http.MethodGet, "", "/api/blueprint/init-for-project?projectId="+projectID+"&versionId="+bpVerID, nil)
	if st != http.StatusOK {
		t.Fatalf("按工程初始化蓝图失败: %d %s", st, body)
	}
	var initDocEnv struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &initDocEnv); err != nil || len(initDocEnv.Data) == 0 {
		t.Fatalf("解析初始化蓝图文档失败: %v %s", err, body)
	}
	st, body = doJSON(http.MethodPost, "", "/api/page/create", &pagedto.CreateReq{
		ProjectID: projectID, SiteID: siteB.ID, Kind: "home", ContentTargetType: "none",
		DraftPath: "/bp-copy", DraftDocument: initDocEnv.Data,
	})
	if st != http.StatusOK {
		t.Fatalf("B 站从蓝图创建页面失败: %d %s", st, body)
	}
	var bpCopyEnv struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &bpCopyEnv); err != nil || bpCopyEnv.Data.ID == "" {
		t.Fatalf("解析 B 站蓝图副本 ID 失败: %v %s", err, body)
	}
	if s, b := doJSON(http.MethodPost, "", "/api/page/build", &pagedto.BuildReq{ID: bpCopyEnv.Data.ID, Lang: "zh-CN"}); s != http.StatusOK {
		t.Fatalf("构建 B 站蓝图副本失败: %d %s", s, b)
	}
	if s, b := doJSON(http.MethodPost, "", "/api/page/publish", &pagedto.PublishReq{ID: bpCopyEnv.Data.ID, Lang: "zh-CN"}); s != http.StatusOK {
		t.Fatalf("发布 B 站蓝图副本失败: %d %s", s, b)
	}
	if s, b := doJSON(http.MethodPost, "", "/api/page/delete", &pagedto.DeleteReq{ID: bpSrcEnv.Data.ID}); s != http.StatusOK {
		t.Fatalf("删除 A 站蓝图源页失败: %d %s", s, b)
	}
	getHost := func(host, path string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest(http.MethodGet, srv.URL+path, nil)
		req.Host = host + ":" + port
		resp, gerr := http.DefaultClient.Do(req)
		if gerr != nil {
			t.Fatal(gerr)
		}
		defer func() { _ = resp.Body.Close() }()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	if code, _ := getHost(domainA, "/bp-source"); code != http.StatusNotFound {
		t.Fatalf("删除 A 站蓝图源页后 /bp-source 应返回 404，实际 %d", code)
	}
	if code, body := getHost(domainA, "/"); code != http.StatusOK {
		spA := filepath.Join(publish.ActiveRoot(), "spaces", siteA.ID)
		entries, _ := os.ReadDir(spA)
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		lk, lerr := os.Readlink(filepath.Join(spA, "index"))
		t.Fatalf("删除 /bp-source 后 A 站首页异常 404: %d %s | activeRoot=%s dir=%v index=(%q,%v)", code, body, spA, names, lk, lerr)
	}
	if code, html := getHost(domainB, "/bp-copy"); code != http.StatusOK || !strings.Contains(html, "BLUEPRINT-SHARED-BODY") {
		t.Fatalf("删除 A 源页后 B 站蓝图副本应仍返回 200 且含正文，实际 code=%d len=%d", code, len(html))
	}

	// 13. 启动真实 Chrome（chromedp）验收后台页面（/admin/sites、/admin/products/edit 勾选保存与回显）与双站前台页面。
	resolverRules := fmt.Sprintf("MAP %s 127.0.0.1,MAP %s 127.0.0.1", domainA, domainB)
	allocOpts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.ExecPath(chromePath),
		chromedp.Flag("window-size", "1440,900"),
		chromedp.Flag("host-resolver-rules", resolverRules),
		chromedp.Flag("no-proxy-server", true),
	)
	allocCtx, cancelAlloc := chromedp.NewExecAllocator(context.Background(), allocOpts...)
	defer cancelAlloc()
	browserCtx, cancelBrowser := chromedp.NewContext(allocCtx, chromedp.WithLogf(t.Logf))
	defer cancelBrowser()
	runCtx, cancelRun := context.WithTimeout(browserCtx, 90*time.Second)
	defer cancelRun()

	tel := &freshE2ETelemetry{}
	tel.reset()
	if err := chromedp.Listen(runCtx, func(ev any) {
		switch e := ev.(type) {
		case *network.EventRequestWillBeSent:
			if e.Request == nil {
				return
			}
			tel.mu.Lock()
			tel.reqURLs[e.RequestID] = e.Request.URL
			tel.reqTypes[e.RequestID] = e.Type
			tel.mu.Unlock()
		case *network.EventResponseReceived:
			if e.Response == nil {
				return
			}
			if e.Type == network.ResourceTypeScript || e.Type == network.ResourceTypeStylesheet {
				tel.mu.Lock()
				tel.assets = append(tel.assets, struct {
					Type   string
					URL    string
					Status int64
				}{Type: string(e.Type), URL: e.Response.URL, Status: e.Response.Status})
				tel.mu.Unlock()
			}
		case *runtime.EventExceptionThrown:
			if e.ExceptionDetails == nil {
				return
			}
			tel.mu.Lock()
			tel.jsExceptions = append(tel.jsExceptions, e.ExceptionDetails.Text)
			tel.mu.Unlock()
		case *runtime.EventConsoleAPICalled:
			if e.Type == runtime.ConsoleAPICalledTypeError {
				tel.mu.Lock()
				tel.consoleErrs = append(tel.consoleErrs, freshConsoleError(e))
				tel.mu.Unlock()
			}
		}
	}); err != nil {
		t.Fatalf("chromedp.Listen 失败: %v", err)
	}
	if _, err := chromedp.Call(runCtx, network.Enable, network.EnableParams{}); err != nil {
		t.Fatalf("network.Enable 失败: %v", err)
	}
	if _, err := chromedp.Call(runCtx, runtime.Enable, cdp.Empty{}); err != nil {
		t.Fatalf("runtime.Enable 失败: %v", err)
	}
	if _, err := chromedp.Call(runCtx, network.SetCookie, network.SetCookieParams{
		Name: sessionCookie.Name, Value: sessionCookie.Value, Domain: "127.0.0.1", Path: "/",
	}); err != nil {
		t.Fatalf("network.SetCookie 失败: %v", err)
	}

	// 注入真实登录 Cookie 打开 /admin/sites。
	sitesPageHTML, err := chromedp.Run(runCtx,
		chromedp.Navigate(srv.URL+"/admin/sites?projectId="+projectID),
	)
	_ = sitesPageHTML
	if err != nil {
		t.Fatalf("浏览器打开 /admin/sites 失败: %v", err)
	}
	sitesHTML, err := chromedp.Run(runCtx, chromedp.Evaluate[string](`document.documentElement.outerHTML`))
	if err != nil {
		t.Fatalf("读取 /admin/sites HTML 失败: %v", err)
	}
	if !strings.Contains(sitesHTML, "官网A") || !strings.Contains(sitesHTML, "商城B") || !strings.Contains(sitesHTML, "/admin/sites") {
		t.Fatalf("/admin/sites 页面内容不完整")
	}
	assertTelemetryClean := func(label string) {
		t.Helper()
		tel.mu.Lock()
		defer tel.mu.Unlock()
		for _, a := range tel.assets {
			if a.Status >= 400 {
				t.Errorf("%s 静态资源加载失败: %s %s HTTP %d", label, a.Type, a.URL, a.Status)
			}
		}
		if len(tel.jsExceptions) > 0 {
			t.Errorf("%s JS 异常: %v", label, tel.jsExceptions)
		}
		if len(tel.consoleErrs) > 0 {
			t.Errorf("%s 控制台错误: %v", label, tel.consoleErrs)
		}
	}
	assertTelemetryClean("/admin/sites")

	// 打开真实商品编辑页 /admin/products/edit?project=...&product=... 验证多站点投放勾选回显。
	openProduct := func() {
		t.Helper()
		tel.reset()
		if _, err := chromedp.Run(runCtx, chromedp.Navigate(fmt.Sprintf("%s/admin/products/edit?project=%s&product=%s", srv.URL, projectID, productID))); err != nil {
			t.Fatalf("浏览器打开商品编辑页失败: %v", err)
		}
		// 同时等到 Trix 和扩展工具栏可用，防止仅检查到服务端输出的空编辑器。
		_, err := chromedp.Run(runCtx, chromedp.Poll[bool](`Boolean(document.querySelector('[data-rich-editor="descriptionHtml"] trix-editor')?.editor &&
			document.querySelector('[data-rich-editor="descriptionHtml"] [data-sre-insert="table"]'))`))
		assertTelemetryClean("/admin/products/edit")
		if err != nil {
			t.Fatalf("商品描述编辑器或扩展工具栏未就绪: %v", err)
		}
	}
	openProduct()
	prodChecked, err := chromedp.Run(runCtx, chromedp.Evaluate[[]string](`Array.from(document.querySelectorAll('input[name="targetSiteIds"]:checked')).map(el => el.value)`))
	if err != nil {
		t.Fatalf("读取 checked targetSiteIds 失败: %v", err)
	}
	prodUnchecked, err := chromedp.Run(runCtx, chromedp.Evaluate[[]string](`Array.from(document.querySelectorAll('input[name="targetSiteIds"]:not(:checked)')).map(el => el.value)`))
	if err != nil {
		t.Fatalf("读取 unchecked targetSiteIds 失败: %v", err)
	}
	if !containsStr(prodChecked, siteB.ID) || containsStr(prodChecked, siteA.ID) || !containsStr(prodUnchecked, siteA.ID) {
		t.Fatalf("商品编辑页投放复选框回显错误: checked=%v unchecked=%v wantChecked=%s wantUnchecked=%s", prodChecked, prodUnchecked, siteB.ID, siteA.ID)
	}

	// 在真实 Chrome 中勾选 A 站投放并点击保存，刷新后验证 A+B 均回显勾选，再取消 A 站并保存，刷新验证仅剩 B。
	toggleAndSave := func(targetSiteID string, wantChecked bool, expectChecked, expectUnchecked []string) {
		t.Helper()
		js := fmt.Sprintf(`(() => {
			const cb = document.querySelector('input[name="targetSiteIds"][value=%q]');
			if (!cb) return 'missing-cb';
			cb.checked = %v;
			cb.dispatchEvent(new Event('change', { bubbles: true }));
			const form = document.querySelector('#product-edit-main');
			const btn = document.querySelector('button[form="product-edit-main"][type="submit"]');
			if (!form || !btn || btn.form !== form || btn.disabled) return 'missing-save';
			form.addEventListener('write:success', () => { form.dataset.testSaved = '1'; }, {once: true});
			btn.click();
			return 'ok';
		})()`, targetSiteID, wantChecked)
		res, eerr := chromedp.Run(runCtx, chromedp.Evaluate[string](js))
		if eerr != nil || res != "ok" {
			t.Fatalf("浏览器切换投放并保存失败: res=%q err=%v", res, eerr)
		}
		// 保存成功只发回执，结果区保持为空。表单内部还有独立的“转为画布”按钮。
		if _, err := chromedp.Run(runCtx, chromedp.Poll[bool](`document.querySelector('#product-edit-main')?.dataset.testSaved === '1'`)); err != nil {
			t.Fatalf("商品主表单未收到保存成功回执: %v", err)
		}
		assertTelemetryClean("/api/product/update")
		openProduct()
		gotChecked, cerr := chromedp.Run(runCtx, chromedp.Evaluate[[]string](`Array.from(document.querySelectorAll('input[name="targetSiteIds"]:checked')).map(el => el.value)`))
		if cerr != nil {
			t.Fatalf("刷新后读取 checked 失败: %v", cerr)
		}
		for _, id := range expectChecked {
			if !containsStr(gotChecked, id) {
				t.Fatalf("刷新后期望站点 %s 已勾选，实际 checked=%v", id, gotChecked)
			}
		}
		for _, id := range expectUnchecked {
			if containsStr(gotChecked, id) {
				t.Fatalf("刷新后期望站点 %s 未勾选，实际 checked=%v", id, gotChecked)
			}
		}
	}
	toggleAndSave(siteA.ID, true, []string{siteA.ID, siteB.ID}, nil)
	toggleAndSave(siteA.ID, false, []string{siteB.ID}, []string{siteA.ID})

	// 14. 双站发布商品详情、验证目录隔离、撤回 A 站投放不影响 B 站，并通过商城 B 真实加购与结账落单记录来源站点与域名。
	prodTplDoc := json.RawMessage(`{"settings":{"layout":{"mode":"full"},"seo":{"title":"商品详情","description":"多站点发布验收的商品详情内容。"}},"root":[{"id":"pt-h","type":"core.heading","props":{"text":"PRODUCT-DETAIL-LIVE","level":1}}]}`)
	st, body = doJSON(http.MethodPost, "", "/api/contenttemplate/create", &contenttemplatedto.CreateReq{
		ProjectID: projectID, EntityType: "product", Name: "E2E商品模板", DraftDocument: prodTplDoc,
	})
	if st != http.StatusOK {
		t.Fatalf("创建商品内容模板失败: %d %s", st, body)
	}
	// 双站同时投放该商品并分别发布到各自 /products/fresh-shared-shoe。
	if s, b := doJSON(http.MethodPost, "", "/api/presentation/targets/replace", map[string]any{
		"projectId": projectID, "entityType": "product", "entityId": productID, "targetSiteIds": []string{siteA.ID, siteB.ID},
	}); s != http.StatusOK {
		t.Fatalf("双站投放商品失败: %d %s", s, b)
	}
	for _, site := range []*projectcontract.SiteResp{siteA, siteB} {
		if s, b := doJSON(http.MethodPost, "", "/api/presentation/create", &presentationdto.CreateInstanceReq{
			ProjectID: projectID, SiteID: site.ID, EntityType: "product", EntityID: productID, URLPath: "/products/fresh-shared-shoe",
		}); s != http.StatusOK {
			t.Fatalf("创建站点 %s 商品详情实例失败: %d %s", site.Code, s, b)
		}
		if s, b := doJSON(http.MethodPost, "", "/api/presentation/rebuild", &presentationdto.RebuildReq{
			ProjectID: projectID, SiteID: site.ID, EntityID: productID,
		}); s != http.StatusOK {
			t.Fatalf("发布站点 %s 商品详情实例失败: %d %s", site.Code, s, b)
		}
	}
	// 撤回 A 站投放：A 详情 404 且目录为空，B 详情 200 且目录保留。
	if s, b := doJSON(http.MethodPost, "", "/api/presentation/targets/set", &presentationdto.SetPublishTargetReq{
		ProjectID: projectID, SiteID: siteA.ID, EntityType: "product", EntityID: productID, Enabled: false,
	}); s != http.StatusOK {
		t.Fatalf("撤回 A 站商品投放失败: %d %s", s, b)
	}
	if code, _ := getHost(domainA, "/products/fresh-shared-shoe"); code != http.StatusNotFound {
		t.Fatalf("撤回 A 站投放后详情应 404，实际 %d", code)
	}
	if code, html := getHost(domainB, "/products/fresh-shared-shoe"); code != http.StatusOK || !strings.Contains(html, "PRODUCT-DETAIL-LIVE") {
		t.Fatalf("撤回 A 站后 B 站商品详情应仍 200，实际 code=%d len=%d", code, len(html))
	}
	// 故意向 A 站传伪造的 siteId=siteB.ID，验证可信 Host 上下文强覆盖且 A 目录仍不含该商品。
	if code, catA := getHost(domainA, "/api/site/product/catalog?projectId="+projectID+"&siteId="+siteB.ID+"&lang=zh-CN"); code != http.StatusOK || strings.Contains(catA, productID) {
		t.Fatalf("撤回 A 站后 A 目录不得含该商品: code=%d body=%s", code, catA)
	}
	if code, catB := getHost(domainB, "/api/site/product/catalog?projectId="+projectID+"&lang=zh-CN"); code != http.StatusOK || !strings.Contains(catB, productID) {
		t.Fatalf("B 站目录必须包含该商品: code=%d body=%s", code, catB)
	}

	// 商城 B 携带真实访客会话 + CSRF 加购与结账下单，校验 orders 持久化 source_site_id = siteB.ID、source_domain = domainB。
	visCookiesB, visCSRFB := getVisitorSession(domainB)
	addForm := url.Values{"projectId": {projectID}, "variantId": {variantID}, "quantity": {"1"}}
	addReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/site/cart/add", strings.NewReader(addForm.Encode()))
	addReq.Host = domainB + ":" + port
	addReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	addReq.Header.Set("X-CSRF-Token", visCSRFB)
	for _, ck := range visCookiesB {
		addReq.AddCookie(ck)
	}
	addResp, err := http.DefaultClient.Do(addReq)
	if err != nil {
		t.Fatal(err)
	}
	addBody, _ := io.ReadAll(addResp.Body)
	_ = addResp.Body.Close()
	if addResp.StatusCode != http.StatusOK {
		t.Fatalf("商城 B 加购失败: %d %s", addResp.StatusCode, addBody)
	}
	if rot := strings.TrimSpace(addResp.Header.Get("X-CSRF-Token")); rot != "" {
		visCSRFB = rot
	}
	cookieMap := make(map[string]*http.Cookie)
	for _, ck := range visCookiesB {
		cookieMap[ck.Name] = ck
	}
	for _, ck := range addResp.Cookies() {
		cookieMap[ck.Name] = ck
	}
	coForm := url.Values{
		"projectId":     {projectID},
		"requestId":     {"fresh-e2e-" + uuid.NewString()[:8]},
		"email":         {"buyer@fresh.example"},
		"name":          {"Fresh Buyer"},
		"phone":         {"13800138000"},
		"shipName":      {"Fresh Buyer"},
		"shipPhone":     {"13800138000"},
		"country":       {"CN"},
		"province":      {"Zhejiang"},
		"city":          {"Hangzhou"},
		"address":       {"100 West Lake Rd"},
		"zip":           {"310000"},
		"paymentMethod": {"bacs"},
	}
	coReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/site/cart/checkout", strings.NewReader(coForm.Encode()))
	coReq.Host = domainB + ":" + port
	coReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	coReq.Header.Set("X-CSRF-Token", visCSRFB)
	for _, ck := range cookieMap {
		coReq.AddCookie(ck)
	}
	coResp, err := http.DefaultClient.Do(coReq)
	if err != nil {
		t.Fatal(err)
	}
	coBody, _ := io.ReadAll(coResp.Body)
	_ = coResp.Body.Close()
	var orderSrc struct {
		SourceSiteID string
		SourceDomain string
	}
	if err := db.Raw(`SELECT COALESCE(source_site_id::text, '') AS source_site_id, source_domain FROM orders WHERE project_id = ? ORDER BY id DESC LIMIT 1`, projectID).Scan(&orderSrc).Error; err != nil {
		t.Fatalf("查询订单来源失败: %v", err)
	}
	if orderSrc.SourceSiteID != siteB.ID || orderSrc.SourceDomain != domainB {
		t.Fatalf("商城 B 结账订单来源记录错误: got=%+v wantSite=%s wantDomain=%s checkoutHTTP=%d body=%s",
			orderSrc, siteB.ID, domainB, coResp.StatusCode, coBody)
	}

	// 访问双站真实前台页面并校验 HTML/颜色/runtime JS 200/0 控制台错误。
	for _, tc := range []struct {
		domain string
		want   string
		color  string
	}{
		{domainA, "ALPHA-FRESH-HOME", "#1122aa"},
		{domainB, "BETA-FRESH-HOME", "#cc3311"},
	} {
		if code, body := getHost(tc.domain, "/"); code != http.StatusOK {
			t.Fatalf("HTTP 直连 %s/ 失败: code=%d body=%s", tc.domain, code, body)
		}
		tel.reset()
		if _, err := chromedp.Run(runCtx,
			chromedp.Navigate(fmt.Sprintf("http://%s:%s/", tc.domain, port)),
		); err != nil {
			t.Fatalf("浏览器访问 %s 失败: %v", tc.domain, err)
		}
		html, herr := chromedp.Run(runCtx, chromedp.Evaluate[string](`document.documentElement.outerHTML`))
		if herr != nil {
			t.Fatalf("读取站点 %s HTML 失败: %v", tc.domain, herr)
		}
		if !strings.Contains(html, tc.want) || !strings.Contains(strings.ToLower(html), tc.color) {
			snippet := html
			if len(snippet) > 800 {
				snippet = snippet[:800]
			}
			t.Fatalf("站点 %s 渲染内容不匹配: wantText=%s wantColor=%s html=%s", tc.domain, tc.want, tc.color, snippet)
		}
		assertTelemetryClean(tc.domain)
	}
}

func containsStr(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}
