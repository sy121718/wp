package feature

import (
	"context"
	customerhttp "go_wp/internal/module/customer/inbound/http"
	membershipdto "go_wp/internal/module/membership/dto"
	membershipenums "go_wp/internal/module/membership/enums"
	membershiphttp "go_wp/internal/module/membership/inbound/http"
	ordermodel "go_wp/internal/module/order/model"
	orderservice "go_wp/internal/module/order/service"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/internal/templates"
	"go_wp/pkg/casbin"
	"go_wp/pkg/jsonx"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/utils/sitetz"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	usercontract "go_wp/internal/module/user/contract"
	userenums "go_wp/internal/module/user/enums"
	usermodel "go_wp/internal/module/user/model"
	userservice "go_wp/internal/module/user/service"
	"go_wp/public/schema"
	"go_wp/public/test/support"
)

func TestCustomerMembershipExclusionsKeepPaginationAndCountAligned(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		return
	}
	users := userservice.NewService(db, nil, "会员筛选测试", nil)
	model := usermodel.NewUserModel(db)
	at := time.Now()
	ids := make([]int64, 3)
	for i, name := range []string{"mbr-filter-a", "mbr-filter-b", "mbr-filter-c"} {
		row := &usermodel.UserEntity{Username: name, Email: name + "@example.com", Status: 1, RegisteredAt: &at}
		if err := model.Create(context.Background(), row); err != nil {
			t.Fatal(err)
		}
		ids[i] = int64(row.ID)
	}
	result, err := users.ListCustomers(context.Background(), &usercontract.CustomerListReq{Keyword: "mbr-filter", Status: userenums.StatusAll, ExcludeUserIDs: []int64{ids[1]}, Page: 2, Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if result.Total != 2 || len(result.List) != 1 || result.List[0].ID != uint64(ids[0]) || result.Pagination.Page != 2 || result.Pagination.Pages != 2 {
		t.Fatalf("默认等级补集计数与取数不一致：%+v", result)
	}
	intersection, err := users.ListCustomers(context.Background(), &usercontract.CustomerListReq{Keyword: "mbr-filter", Status: userenums.StatusAll, UserIDs: []int64{ids[0], ids[1]}, ExcludeUserIDs: []int64{ids[1]}, Page: 1, Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	if intersection.Total != 1 || len(intersection.List) != 1 || intersection.List[0].ID != uint64(ids[0]) {
		t.Fatalf("其他条件与会员排除集合未取交集：%+v", intersection)
	}
}

func TestCustomerMembershipResourceCatalogHasNoIndependentMenu(t *testing.T) {
	catalog := schema.TableDataSQL("sys_resource")
	if strings.Contains(catalog, "/admin/membership/assignments") {
		t.Fatal("旧会员归属菜单仍在结构真源")
	}
	for _, want := range []string{
		"'/api/membership/assign/list', 'GET', 130, 2, '/api/membership/assign/list', 'GET', '', '', 1, 1",
		"'/api/membership/assign/set', 'POST', 130, 2",
		"'/api/membership/assign/unlock', 'POST', 130, 2",
	} {
		if !strings.Contains(catalog, want) {
			t.Errorf("客户管理缺少会员权限资源%s", want)
		}
	}
}

func TestCustomerMembershipHTTPAssignmentAndImmediateAutomaticRestore(t *testing.T) {
	env := newCustomerE2EEnv(t)
	if env == nil {
		return
	}
	env.engine = web.New(nil)
	pageview.InstallOnRouter(env.engine)
	env.engine.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	env.engine.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	env.engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	ctx := context.Background()
	users := userservice.NewService(env.db, nil, "客户会员链路", nil)
	projects := projectservice.NewService(env.db)
	customer := env.mkE2ECustomer(t, "membership-flow", "membership-flow@example.com", "会员测试客户", usermodel.UserStatusActive)
	enforcer, err := casbin.NewMemoryEnforcerForTest()
	if err != nil {
		t.Fatal(err)
	}
	restore := casbin.InstallEnforcerForTest(enforcer)
	defer restore()
	for _, permission := range [][2]string{{"/api/customer/list", "GET"}, {"/admin/membership", "GET"}, {"/api/membership/assign/set", "POST"}, {"/api/membership/assign/unlock", "POST"}} {
		if _, err := enforcer.AddPolicy("42", permission[0], permission[1], "customerMembership"); err != nil {
			t.Fatal(err)
		}
	}
	env.engine.Use(func(c *web.Ctx) { c.Set("user_id", int64(42)); c.Next() })
	p := &platform.Platform{DB: env.db, Router: env.engine, API: env.engine.Group("/api", mw.CasbinMiddleware()), AdminPages: env.engine.Group("/admin")}
	module := membershiphttp.NewMembershipModule(membershiphttp.MembershipDeps{Platform: p, Projects: projects, Users: users})
	orders := orderservice.NewService(orderservice.ServiceDeps{DB: env.db, Customers: users, Membership: module.Service})
	module.LinkPurchaseSource(projectservice.NewSiteService(env.db, nil), nil)(orders)
	module.Setup()
	customers := customerhttp.NewCustomerModule(customerhttp.CustomerDeps{Platform: p, Users: users, Projects: projects, Orders: orders, Membership: module.Service, MembershipAdmin: module.Service, MembershipTiers: module.Service})
	customers.Setup()
	can := func(c *web.Ctx, path, method string) bool {
		if path == "/admin/customers/membership/edit" {
			for _, guard := range [][2]string{{"/api/customer/list", "GET"}, {"/admin/membership", "GET"}, {"/api/membership/assign/set", "POST"}} {
				if ok, err := enforcer.Enforce("42", guard[0], guard[1]); err != nil || !ok {
					return false
				}
			}
			return true
		}
		ok, err := enforcer.Enforce("42", path, method)
		return err == nil && ok
	}
	pageview.SetAdminPort(pageview.AdminPort{CanAccess: can, Resource: func(_ *web.Ctx, path, method string) *pageview.Resource {
		return &pageview.Resource{URL: path, Title: "客户会员等级"}
	}})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	for _, prefix := range []string{"/admin/customers", "/admin/membership", "/api/customer", "/api/membership"} {
		if err := env.engine.Group(prefix).BindViews(); err != nil {
			t.Fatal(err)
		}
	}
	createTier := func(name string, sortOrder int, amount int64, manual bool, entitlements []membershipdto.EntitlementReq) *membershipdto.TierResp {
		t.Helper()
		tier, err := module.Service.CreateTier(ctx, &membershipdto.CreateTierReq{ProjectID: env.project, Name: name, SortOrder: sortOrder, ThresholdAmount: amount, AutoUpgrade: !manual, RuleMode: "all", DowngradePolicy: "immediate", Entitlements: entitlements})
		if err != nil {
			t.Fatal(err)
		}
		return tier
	}
	createTier("普通会员", 0, 0, false, nil)
	silver := createTier("银级会员", 10, 10000, false, []membershipdto.EntitlementReq{{Kind: membershipenums.KindDiscount, ValueInt: 95}})
	gold := createTier("金级会员", 20, 0, true, []membershipdto.EntitlementReq{{Kind: membershipenums.KindDiscount, ValueInt: 80}, {Kind: membershipenums.KindFreeShipping, ValueInt: 1}})
	paid := time.Now().Add(-time.Hour)
	uid := customer.ID
	order := &ordermodel.OrderEntity{ProjectID: env.project, OrderNo: "MEMBERSHIP-HTTP", Status: ordermodel.OrderStatusPaid, UserID: &uid, Total: 12000, BaseTotal: 12000, Currency: "CNY", PaidAt: &paid, CreateTime: paid, UpdateTime: paid, Attribution: jsonx.RawMessage("{}")}
	if err := env.orders.Create(ctx, order); err != nil {
		t.Fatal(err)
	}
	expiry := time.Now().AddDate(0, 0, 30).In(sitetz.Location()).Truncate(time.Second)
	form := url.Values{"projectId": {env.project}, "userId": {strconv.FormatUint(customer.ID, 10)}, "tierId": {strconv.FormatInt(gold.ID, 10)}, "expiresAt": {expiry.Format("2006-01-02T15:04:05")}}
	assertAction := func(rec *httptest.ResponseRecorder, want int) {
		t.Helper()
		if rec.Code != want || rec.Header().Get("X-UI-Action") != "1" || !strings.Contains(rec.Header().Get("Content-Type"), "application/json") {
			t.Fatalf("操作协议不符 HTTP=%d headers=%v body=%s", rec.Code, rec.Header(), rec.Body.String())
		}
		var payload struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		}
		if err := jsonx.Unmarshal([]byte(rec.Body.String()), &payload); err != nil || payload.Code != want || payload.Message == "" {
			t.Fatalf("操作回执不符：%s，错误=%v", rec.Body.String(), err)
		}
	}
	for _, path := range []string{"/admin/customers/detail", "/admin/customers/membership/edit"} {
		read := env.get(t, path+"?project="+env.project+"&id="+strconv.FormatUint(customer.ID, 10))
		if read.Code != 200 || !strings.Contains(read.Body.String(), "银级会员") {
			t.Fatalf("只读预览应显示当前达标等级，%s HTTP=%d", path, read.Code)
		}
		rows, err := module.Service.ListAssignments(ctx, &membershipdto.ListAssignmentsReq{ProjectID: env.project, UserID: customer.ID})
		if err != nil || len(rows) != 0 {
			t.Fatalf("%s 只读请求不应写入等级，行数 %d 错误 %v", path, len(rows), err)
		}
	}
	assertAction(env.post(t, "/api/membership/assign/set", form), http.StatusOK)
	member, err := module.Service.Resolve(ctx, env.project, customer.ID)
	if err != nil || member.TierID != gold.ID || member.Source != "manual" || member.DiscountPercent != 80 || !member.FreeShipping || member.ExpiresAt == nil || !member.ExpiresAt.Time().Equal(expiry) {
		t.Fatalf("手工等级未生效：%+v，错误=%v", member, err)
	}
	detail := env.get(t, "/admin/customers/detail?project="+env.project+"&id="+strconv.FormatUint(customer.ID, 10))
	for _, want := range []string{"金级会员", "手工指定", "恢复自动定级", expiry.Format("2006-01-02 15:04"), "80%"} {
		if detail.Code != 200 || !strings.Contains(detail.Body.String(), want) {
			t.Fatalf("详情未显示%q，HTTP=%d", want, detail.Code)
		}
	}
	drawerPath := "/admin/customers/membership/edit?project=" + env.project + "&id=" + strconv.FormatUint(customer.ID, 10)
	drawer := env.get(t, drawerPath)
	if drawer.Code != 200 || !strings.Contains(drawer.Body.String(), expiry.Format("2006-01-02T15:04:05")) || strings.Contains(drawer.Body.String(), "<html") || strings.Contains(drawer.Body.String(), "<template") {
		t.Fatalf("抽屉未保留有效期或泄漏整页壳：HTTP=%d %s", drawer.Code, drawer.Body.String())
	}
	for _, guard := range [][2]string{{"/api/customer/list", "GET"}, {"/admin/membership", "GET"}, {"/api/membership/assign/set", "POST"}} {
		if _, err := enforcer.RemovePolicy("42", guard[0], guard[1], "customerMembership"); err != nil {
			t.Fatal(err)
		}
		assertAction(env.post(t, "/api/membership/assign/set", form), http.StatusForbidden)
		if guard[0] == "/api/customer/list" {
			assertAction(env.post(t, "/api/membership/assign/unlock", url.Values{"projectId": {env.project}, "userId": {strconv.FormatUint(customer.ID, 10)}}), http.StatusForbidden)
		}
		if _, err := enforcer.AddPolicy("42", guard[0], guard[1], "customerMembership"); err != nil {
			t.Fatal(err)
		}
	}
	form.Set("expiresAt", "2000-01-01T00:00:00")
	invalid := env.post(t, "/api/membership/assign/set", form)
	assertAction(invalid, http.StatusBadRequest)
	if invalid.Header().Get("Location") != "" || strings.Contains(invalid.Body.String(), "<form") {
		t.Fatal("写入失败不得导航或返回替换表单")
	}
	var row struct {
		TierID    int64
		Source    string
		ExpiresAt *time.Time
	}
	if err := env.db.Table("membership_assignments").Select("tier_id,source,expires_at").Where("project_id=? AND user_id=?", env.project, customer.ID).Take(&row).Error; err != nil {
		t.Fatal(err)
	}
	if row.TierID != gold.ID || row.Source != "manual" || row.ExpiresAt == nil || !row.ExpiresAt.Equal(expiry) {
		t.Fatalf("失败写入修改了原等级：%+v", row)
	}
	assertAction(env.post(t, "/api/membership/assign/unlock", url.Values{"projectId": {env.project}, "userId": {strconv.FormatUint(customer.ID, 10)}}), http.StatusOK)
	member, err = module.Service.Resolve(ctx, env.project, customer.ID)
	if err != nil || member.TierID != silver.ID || member.Source != "auto" || member.DiscountPercent != 95 || member.FreeShipping || member.ExpiresAt != nil {
		t.Fatalf("恢复自动未立即重算：%+v，错误=%v", member, err)
	}
	var restored struct {
		TierID    int64
		Source    string
		ExpiresAt *time.Time
	}
	if err := env.db.Table("membership_assignments").Select("tier_id,source,expires_at").Where("project_id=? AND user_id=?", env.project, customer.ID).Take(&restored).Error; err != nil {
		t.Fatal(err)
	}
	if restored.TierID != silver.ID || restored.Source != "auto" || restored.ExpiresAt != nil {
		t.Fatalf("恢复自动未真实落库：%+v", restored)
	}
}
