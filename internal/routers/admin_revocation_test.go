package routers_test

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"golang.org/x/crypto/bcrypt"

	"go_wp/config"
	adminmodel "go_wp/internal/module/admin/model"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryservice "go_wp/internal/module/inventory/service"
	masterdataservice "go_wp/internal/module/masterdata/service"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	orderservice "go_wp/internal/module/order/service"
	productdto "go_wp/internal/module/product/dto"
	productservice "go_wp/internal/module/product/service"
	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/internal/routers"
	"go_wp/pkg/casbin"
	"go_wp/pkg/database"
	"go_wp/pkg/enums"
	"go_wp/pkg/i18n"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

// 完整应用使用进程级配置、组件和登录状态。独立进程保证只向迁移库克隆和专用缓存写入。
func TestAdminSessionRouteRevocation(t *testing.T) {
	const child = "GOWP_REVOCATION_CHILD"
	if os.Getenv(child) != "1" {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(t.Context(), exe, "-test.v", "-test.run=^"+regexp.QuoteMeta(t.Name())+"$")
		cmd.Env = append(os.Environ(), child+"=1")
		out, err := cmd.CombinedOutput()
		for _, line := range strings.Split(string(out), "\n") {
			if strings.Contains(line, "撤权检查") || strings.Contains(line, "矩阵 ") || strings.Contains(line, "后台操作回放重验授权") {
				t.Log(line)
			}
		}
		if err != nil {
			t.Fatalf("逐页撤权失败 %v\n%s", err, out)
		}
		if strings.Contains(string(out), "--- SKIP: "+t.Name()+" ") {
			t.Skip("逐页撤权缺少隔离测试依赖")
		}
		if !strings.Contains(string(out), "--- PASS: "+t.Name()+" ") {
			t.Fatal("未执行逐页撤权检查")
		}
		return
	}
	verifyAdminRevocation(t)
}

func verifyAdminRevocation(t *testing.T) {
	cache := miniredis.RunT(t)
	t.Setenv("TEST_REDIS_ADDR", cache.Addr())
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	cfgPath := support.NewComponentTestConfig(t)
	t.Chdir("../..")
	if err := config.Init(cfgPath); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Current()
	if err != nil {
		t.Fatal(err)
	}
	if database.IsInited() || !strings.HasPrefix(cfg.Database.DBName, "t_") ||
		cfg.Database.DBName != os.Getenv("GOWP_DATABASE_DBNAME") ||
		len(cfg.Redis.Addrs) != 1 || cfg.Redis.Addrs[0] != cache.Addr() {
		t.Fatal("数据库或缓存没有使用临时测试配置")
	}
	config.DisableMigrations()
	if err := config.InitComponents(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := config.CloseComponents(); err != nil {
			t.Error(err)
		}
	})
	db, err := database.GetDB()
	if err != nil {
		t.Fatal(err)
	}
	projects := projectservice.NewService(db)
	project, err := projects.Create(t.Context(), &projectdto.CreateReq{Name: "逐页撤权测试", DefaultLang: "zh-CN"})
	if err != nil {
		t.Fatal(err)
	}
	siteID := support.ActivateBrowserSite(t, db, project.ID, "revocation.example.test")
	support.EnableFeatures(t, db, project.ID, siteID, projectcontract.FeatureTax|projectcontract.FeatureRecovery|projectcontract.FeaturePricing|projectcontract.FeatureBundle|projectcontract.FeatureMediaOptimize|projectcontract.FeatureCouponBatch)
	if err := projects.ReloadFeatures(t.Context()); err != nil {
		t.Fatal(err)
	}
	inv := inventoryservice.NewService(db, projects, "", nil)
	products := productservice.NewService(db, projects, masterdataservice.NewService(db, projects), nil)
	products.Link(productservice.ProductLinkDeps{Inventory: inv, Features: projects})
	inv.Link(inventoryservice.InventoryLinkDeps{VariantWarehouseStocks: products})
	wh, err := inv.CreateWarehouse(t.Context(), &inventorydto.CreateWarehouseReq{ProjectID: project.ID, Code: "A", Name: "权限仓", IsDefault: true, Sellable: support.BoolPtr(true)})
	if err != nil {
		t.Fatal(err)
	}
	code := "REVIEW-SKU"
	sku, err := inv.CreateSKU(t.Context(), &inventorydto.CreateSKUReq{ProjectID: project.ID, SKUCode: code, Name: "权限库存"})
	if err != nil {
		t.Fatal(err)
	}
	price := 10.0
	product, err := products.Create(t.Context(), &productdto.CreateReq{ProjectID: project.ID, Name: "权限商品", ProductType: "simple", Slug: "review-product", DefaultPrice: &price, SimpleSKULines: []productdto.SKULineReq{{SKUCode: code, Qty: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	detail, err := products.Get(t.Context(), &productdto.GetReq{ProjectID: project.ID, ID: product.ID})
	if err != nil || len(detail.Variants) != 1 {
		t.Fatalf("读取默认变体失败 %v", err)
	}
	variant, err := products.UpdateVariant(t.Context(), &productdto.UpdateVariantReq{ProjectID: project.ID, ID: detail.Variants[0].ID, SKUCode: &code})
	if err != nil {
		t.Fatal(err)
	}
	_, err = inv.ChangeStock(t.Context(), &inventorydto.ChangeStockReq{ProjectID: project.ID, Direction: "in", ReasonCode: "purchase_in", SourceType: "manual", Lines: []inventorydto.StockChangeLineReq{{VariantID: variant.ID, WarehouseID: wh.ID, Quantity: 5}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := products.UpdateStatus(t.Context(), &productdto.ProductStatusReq{ProjectID: project.ID, ID: product.ID, Status: "published"}); err != nil {
		t.Fatal(err)
	}
	orders := orderservice.NewService(orderservice.ServiceDeps{DB: db, Projects: projects, Features: projects, Sites: projectservice.NewSiteService(db, nil), Product: products, Inventory: inv})
	order, err := orders.CreateOrder(t.Context(), &orderdto.CreateOrderReq{ProjectID: project.ID, CustomerEmail: "buyer@example.test", CustomerName: "买家", Items: []orderdto.OrderItemReq{{VariantID: variant.ID, Quantity: 1}}, Shipping: orderdto.OrderAddress{Name: "买家", Phone: "13800000000", City: "深圳", Address: "测试路"}})
	if err != nil {
		t.Fatal(err)
	}
	orderID := strconv.FormatUint(order.ID, 10)
	theme, err := projects.CreateTheme(t.Context(), &projectdto.ThemeCreateReq{ProjectID: project.ID, Name: "权限主题", Settings: []byte("{}")})
	if err != nil {
		t.Fatal(err)
	}
	role := adminmodel.RoleEntity{RoleName: "测试读者", RoleCode: "revocation_reader", Status: adminmodel.RoleStatusEnabled}
	if err := db.Create(&role).Error; err != nil {
		t.Fatal(err)
	}
	roleID := strconv.FormatUint(role.ID, 10)
	app := web.New(nil)
	asm, err := routers.BuildAssembly(t.Context(), app, func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	defer asm.Stop()
	hash, err := bcrypt.GenerateFromPassword([]byte(support.TestAdminPassword), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	account := adminmodel.AdminEntity{Username: "route_reviewer", Password: string(hash), Status: adminmodel.AdminStatusActive}
	if err := db.Create(&account).Error; err != nil {
		t.Fatal(err)
	}
	session, err := support.LoginAdminSession(t, app, account.Username, support.TestAdminPassword)
	if err != nil {
		t.Fatal(err)
	}
	if err := support.SeedTestAdmin(t, db, support.TestAdminUsername, support.TestAdminPassword); err != nil {
		t.Fatal(err)
	}
	super, err := support.LoginAdminSession(t, app, support.TestAdminUsername, support.TestAdminPassword)
	if err != nil {
		t.Fatal(err)
	}
	subject := strconv.FormatUint(account.ID, 10)
	t.Run("后台操作回放重验授权", func(t *testing.T) {
		verifyAdminReplay(t, app, session, super, subject, project.ID)
	})
	e := casbin.GetEnforcer()
	denial := i18n.Translate(enums.ErrPermissionDenied, "", "zh-CN")
	if denial == "" {
		t.Fatal("缺少无权访问词条")
	}
	count := map[string]int{}
	check := func(r web.RouteInfo, targets []mw.AuthzTarget) {
		send := func(session *support.AdminSession, expected string) int {
			path := strings.ReplaceAll(r.Path, "{id}", project.ID)
			query := map[string]string{"project": project.ID}
			if strings.HasPrefix(path, "/admin/sites/") || strings.HasPrefix(path, "/admin/order-taxes") || strings.HasPrefix(path, "/admin/cart/abandoned") || strings.HasPrefix(path, "/admin/products/") {
				query["projectId"], query["site"], query["siteId"] = project.ID, siteID, siteID
			}
			switch {
			case strings.HasPrefix(path, "/admin/knowledge") || path == "/admin/ai/skills":
				query = nil
			case strings.HasPrefix(path, "/admin/products/") || path == "/api/product/publish-attempts":
				query["projectId"], query["product"], query["productId"] = project.ID, product.ID, product.ID
				if strings.HasPrefix(path, "/admin/products/variants/") {
					query["id"] = variant.ID
				}
			case strings.HasPrefix(path, "/admin/orders/"):
				query["orderId"], query["projectId"] = orderID, project.ID
			case path == "/admin/inventory/skus/edit":
				query["warehouseId"], query["sku"] = wh.ID, sku.SKUCode
			case strings.HasPrefix(path, "/admin/administrators/"):
				query["user_id"], query["id"] = subject, subject
			case path == "/admin/i18n/edit":
				query["key"], query["lang"] = enums.ErrPermissionDenied, "zh-CN"
			case path == "/admin/roles/edit" || path == "/admin/roles/permissions/drawer":
				query["id"], query["role_id"] = roleID, roleID
			case path == "/admin/themes/settings" || path == "/admin/themes/export":
				query["id"] = theme.ID
			}
			rec, err := support.SendRequest(app, support.RequestOptions{
				Method: r.Method, Path: path, Query: query,
				Headers: map[string]string{
					"Cookie": session.Cookie, "X-CSRF-Token": session.CSRFToken,
					"Content-Type": "application/x-www-form-urlencoded",
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			if expected != "" && !strings.Contains(rec.Body.String(), expected) {
				t.Errorf("%s %s 拒绝原因不符 %d %q", r.Method, r.Path, rec.Code, rec.Body.String()[:min(140, len(rec.Body.String()))])
			}
			return rec.Code
		}
		update := func(target mw.AuthzTarget, grant bool) {
			change := e.RemovePolicy
			if grant {
				change = e.AddPolicy
			}
			ok, err := change(subject, target.Obj, target.Act, "review:route")
			if err != nil || !ok {
				t.Fatalf("策略更新异常 %s %v %t %v", r.Path, target, grant, err)
			}
		}
		for _, target := range targets {
			update(target, true)
		}
		// 授权后仅发读取请求。没有实体样本的详情会返回参数错误或未找到，单列 HTTP 状态。
		// 写入口仅在撤掉一项必要授权后才请求，携带真实会话和 CSRF，核验权限拒绝文案。
		code := 0
		if r.Method == http.MethodGet {
			code = send(session, "")
			if r.Path == "/admin/ai/workbench/tasks/{id}/events" {
				bad, err := support.SendRequest(app, support.RequestOptions{Method: http.MethodGet, Path: strings.ReplaceAll(r.Path, "{id}", "1"), Headers: map[string]string{"Cookie": session.Cookie}})
				if err != nil {
					t.Fatal(err)
				}
				if bad.Code != http.StatusBadRequest || strings.Contains(bad.Body.String(), "SQLSTATE") {
					t.Errorf("无效任务标识应安全拒绝，实际 %d", bad.Code)
				}
			}
			if targets[0].Obj == "/admin/security" {
				// 安全观察服务还独立要求超管身份。普通账号授权仍须拒绝。
				if code != http.StatusForbidden {
					t.Errorf("%s 普通账号可访问安全观察 %d", r.Path, code)
				}
				code = send(super, "")
				if code != http.StatusOK {
					t.Errorf("%s 超管访问异常 %d", r.Path, code)
				}
				policies, err := e.GetFilteredPolicy(1, targets[0].Obj, targets[0].Act)
				if err != nil {
					t.Fatal(err)
				}
				for _, policy := range policies {
					if policy[0] == subject {
						continue
					}
					if ok, err := e.RemovePolicy(policy); err != nil || !ok {
						t.Fatalf("撤销超管策略 %v %v", ok, err)
					}
				}
				if got := send(super, denial); got != http.StatusForbidden {
					t.Errorf("超管 %s 撤权后应 403 实际 %d", r.Path, got)
				}
				for _, policy := range policies {
					if policy[0] == subject {
						continue
					}
					if ok, err := e.AddPolicy(policy); err != nil || !ok {
						t.Fatalf("恢复超管策略 %v %v", ok, err)
					}
				}
			}
			switch {
			case r.Path == "/admin/orders/detail" && targets[0].Obj == "/admin/orders/completed":
				if code != http.StatusForbidden {
					t.Errorf("仅可读已完成订单时，未付款订单详情应拒绝，实际 %d", code)
				}
			case r.Path == "/admin/orders/address-form":
				if code != http.StatusConflict {
					t.Errorf("待付款订单不可修改收货地址，实际 %d", code)
				}
			case r.Path == "/admin/orders/detail" || r.Path == "/admin/orders/profit":
				if code != http.StatusOK {
					t.Errorf("%s 应可读取测试订单，实际 %d", r.Path, code)
				}
			case code != http.StatusOK && code != http.StatusFound && code != http.StatusBadRequest && code != http.StatusNotFound && code != http.StatusUnprocessableEntity:
				t.Errorf("%s 授权后异常 %d", r.Path, code)
			}
		}
		for _, target := range targets {
			update(target, false)
			expected := denial
			if r.Path == "/admin/orders/profit" && target.Obj == "/admin/orders" {
				expected = i18n.Translate(orderenums.ErrActionDenied, "", "zh-CN")
				if expected == "" {
					t.Fatal("缺少订单操作拒绝词条")
				}
			}
			if got := send(session, expected); got != http.StatusForbidden {
				t.Errorf("%s %s 撤权 %v 后应 403 实际 %d", r.Method, r.Path, target, got)
			}
			if len(targets) > 1 {
				update(target, true)
			}
		}
		if len(targets) > 1 {
			for _, target := range targets {
				update(target, false)
			}
		}
		count[fmt.Sprintf("%s %s %d", r.Method, r.Protocol, code)]++
		t.Logf("矩阵 %s %s %s %d %d %v", r.Method, r.Path, r.Protocol, code, len(targets), targets)
	}
	for _, r := range app.Routes() {
		if r.Protocol != web.ProtocolHTMLPage && r.Protocol != web.ProtocolHTMLFragment {
			continue
		}
		if !strings.HasPrefix(r.Path, "/admin/") && !strings.HasPrefix(r.Path, "/workbench/") && !strings.HasPrefix(r.Path, "/api/") {
			continue
		}
		raw, has := app.RouteMeta(r.Method, r.Path, mw.RouteAuthzMetaKey)
		if !has {
			switch {
			case r.Path == "/admin/orders/detail":
				// 订单详情允许全部、待处理和已完成权限三选一，各自单独授权再撤权。
				for _, path := range []string{"/admin/orders", "/admin/orders/pending", "/admin/orders/completed"} {
					check(r, []mw.AuthzTarget{{Obj: path, Act: http.MethodGet}})
				}
			case r.Path == "/admin/lang" || r.Path == "/admin/theme":
				rec, err := support.SendRequest(app, support.RequestOptions{Method: r.Method, Path: r.Path})
				if err != nil {
					t.Fatal(err)
				}
				if rec.Code != http.StatusUnauthorized {
					t.Errorf("%s 匿名访问应拒绝 %v", r.Path, rec.Code)
				}
			case strings.HasPrefix(r.Path, "/api/") || r.Path == "/admin/login" || r.Path == "/admin/logout":
			default:
				t.Errorf("%s %s 缺授权声明", r.Method, r.Path)
			}
			continue
		}
		target := raw.(mw.AuthzTarget)
		if target.Obj == "" {
			target = mw.AuthzTarget{Obj: r.Path, Act: r.Method}
		}
		targets := []mw.AuthzTarget{target}
		if x, ok := app.RouteMeta(r.Method, r.Path, mw.AdditionalAuthzKey); ok {
			targets = append(targets, *x.(*[]mw.AuthzTarget)...)
		}
		// 利润控制器在主权限以外还核验订单可读范围，两者逐个撤掉。
		if r.Path == "/admin/orders/profit" {
			targets = append(targets, mw.AuthzTarget{Obj: "/admin/orders", Act: http.MethodGet})
		}
		check(r, targets)
	}
	if len(count) == 0 {
		t.Fatal("未检查任何后台路由")
	}
	t.Logf("撤权检查 %v", count)
}

// 复用真实装配和登录会话。局部守卫拒绝时不得占位，撤权后也不能读取此前的成功回执。
func verifyAdminReplay(t *testing.T, app *web.Router, session, super *support.AdminSession, subject, projectID string) {
	t.Helper()
	post := func(s *support.AdminSession, path, key, csrf, body string, code int, status string, replay bool) {
		t.Helper()
		resp, err := support.SendRequest(app, support.RequestOptions{
			Method: http.MethodPost, Path: path, RawBody: []byte(body),
			Headers: map[string]string{"Cookie": s.Cookie, "X-CSRF-Token": csrf,
				"Content-Type": "application/x-www-form-urlencoded", mw.IdempotencyKeyHeader: key},
		})
		if err != nil {
			t.Fatal(err)
		}
		h := resp.Header()
		if resp.Code != code || h.Get(mw.HeaderIdempotencyStatus) != status || (h.Get(mw.HeaderIdempotencyReplayed) == "true") != replay || (replay && h.Get("X-UI-Action") != "1") {
			t.Fatalf("%s 期望 %d %q 回放 %t，实际 %d %q 回放 %q，正文 %.180s", path, code, status, replay, resp.Code, h.Get(mw.HeaderIdempotencyStatus), h.Get(mw.HeaderIdempotencyReplayed), resp.Body.String())
		}
	}
	page, err := support.SendRequest(app, support.RequestOptions{
		Method: http.MethodGet, Path: "/admin/my/profile", Headers: map[string]string{"Cookie": super.Cookie},
	})
	if err != nil {
		t.Fatal(err)
	}
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), `<meta name="write-actor" content="`+support.TestAdminUsername+`"`) {
		t.Fatalf("资料页未输出当前登录账号的操作标识，状态 %d", page.Code)
	}

	const profile = "/admin/my/profile/update"
	const body = "name=reader"
	post(session, profile, "profile", session.CSRFToken, body, 403, "", false)
	e := casbin.GetEnforcer()
	if ok, err := e.AddPolicy(subject, profile, http.MethodPost, "review:replay"); err != nil || !ok {
		t.Fatalf("授权失败 %t %v", ok, err)
	}
	post(session, profile, "profile", "", body, 403, "", false)
	post(session, profile, "profile", session.CSRFToken, body, 200, "accepted", false)
	post(session, profile, "profile", session.CSRFToken, body, 200, "accepted", true)
	post(session, profile, "profile", session.CSRFToken, "name=changed", 409, "conflict", false)
	if ok, err := e.RemovePolicy(subject, profile, http.MethodPost, "review:replay"); err != nil || !ok {
		t.Fatalf("撤权失败 %t %v", ok, err)
	}
	post(session, profile, "profile", session.CSRFToken, body, 403, "", false)

	const brand = "/api/product/brand/create"
	form := url.Values{"projectId": {projectID}, "name": {"回放品牌"}, "slug": {"replay-brand"}}
	post(super, brand, "brand", super.CSRFToken, form.Encode(), 200, "accepted", false)
	post(super, brand, "brand", super.CSRFToken, form.Encode(), 200, "accepted", true)

	// 授权维护原先在基础 API 单独建组，验证它已使用同一台账，且不会把无效字段写入权限表。
	const roles = "/api/admin/role/save"
	post(super, roles, "roles", super.CSRFToken, "user_id=invalid", 400, "rejected", false)
	post(super, roles, "roles", super.CSRFToken, "user_id=changed", 409, "conflict", false)

	// 片段包含当时的页面状态，重复请求只提示已处理。
	const inspector = "/workbench/inspector"
	panel := url.Values{"nodeId": {"h1"}, "document": {`{"settings":{},"root":[{"id":"h1","type":"core.heading","props":{"text":"标题","tag":"h2"}}]}`}}
	post(super, inspector, "panel", super.CSRFToken, panel.Encode(), 200, "accepted", false)
	post(super, inspector, "panel", super.CSRFToken, panel.Encode(), 409, "completed", false)
}
