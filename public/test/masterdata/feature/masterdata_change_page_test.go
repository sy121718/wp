package feature

import (
	"context"
	pageview "go_wp/pkg/view"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"

	masterdataenums "go_wp/internal/module/masterdata/enums"
	masterdatahttp "go_wp/internal/module/masterdata/http"
	productdto "go_wp/internal/module/product/dto"
	text "go_wp/pkg/view/jet"

	"go_wp/internal/templates"
	"go_wp/pkg/web"
)

func newMasterDataPageEngine(t *testing.T) (*web.Router, *mdFixture) {
	t.Helper()
	f := newMDFixture(t)
	if f == nil {
		return nil, nil
	}
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender(templateRoot(), true))
	pageview.InstallOnRouter(engine)
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	handle := masterdatahttp.NewHandle(f.changes, f.projects)
	engine.Scene("masterdata").GET("/admin/masterdata/changes",
		handle.MasterDataChangesPage).Page("admin/masterdata/masterdata_changes.html")
	engine.Scene("masterdata").GET("/admin/masterdata/changes/timeline", handle.EntityTimeline).Fragment()
	if err := engine.Group("/admin/masterdata/changes").BindViews(); err != nil {
		t.Fatal(err)
	}
	return engine, f
}

func templateRoot() string {
	return "../../../../internal/templates"
}

func TestMasterDataChangePageByEntity(t *testing.T) {
	engine, f := newMasterDataPageEngine(t)
	if engine == nil {
		return
	}
	sz := f.warehouse(t, "SZ", "苏州仓")
	p := f.product(t, "变更记录 T 恤", "tee", sz.ID)
	v := f.variant(t, p.ID)

	rec := httptestGet(engine, "/admin/masterdata/changes?project="+f.projectID)
	if rec.Code != http.StatusOK {
		t.Fatalf("变更记录页应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"变更记录", "字段级变更", "按实体汇总",
		"SKU 编码", "上下架状态",
		"变更记录 T 恤",
		operatorForTest,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("页面缺少 %q", want)
		}
	}

	rec = httptestGet(engine, "/admin/masterdata/changes?project="+f.projectID+
		"&entityType="+masterdataenums.EntityProductVariant+"&entityId="+v.ID)
	if rec.Code != http.StatusOK {
		t.Fatalf("按实体查询应 200，实际 %d", rec.Code)
	}
	body = rec.Body.String()

	for _, want := range []string{"实体 id", v.SKUCode, v.ID} {
		if !strings.Contains(body, want) {
			t.Fatalf("按实体查询的页面缺少 %q", want)
		}
	}

	if strings.Contains(body, "变更记录 T 恤") {
		t.Fatalf("按实体查询不应混入其它实体的记录")
	}

	rec = httptestGet(engine, "/admin/masterdata/changes?project="+f.projectID+"&field=sku_code")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "SKU 编码") {
		t.Fatalf("按字段筛选应命中 SKU 编码，实际 %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "上下架状态") && !strings.Contains(rec.Body.String(), "字段级变更") {
		t.Fatalf("按字段筛选应只保留该字段的记录")
	}

	rec = httptestGet(engine, "/admin/masterdata/changes?project="+f.projectID+"&entityId=not-a-uuid")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("非法实体 id 应返回 400，实际 %d", rec.Code)
	}
	pageBody := rec.Body.String()
	if !strings.Contains(pageBody, "参数不合法") {
		t.Fatalf("非法实体 id 是客户端输入问题，应回显可行动的「参数不合法」，实际未出现")
	}
	if strings.Contains(pageBody, masterdataenums.ErrInvalidParam) {
		t.Fatalf("页面不应出现 enums 裸 key %q —— 应由共享失败出口 取当前语言译文", masterdataenums.ErrInvalidParam)
	}
}

func TestEntityTimelineFragment(t *testing.T) {
	engine, f := newMasterDataPageEngine(t)
	if engine == nil {
		return
	}
	wh := f.warehouse(t, "SH", "上海仓")
	p := f.product(t, "样品 T 恤", "tee", wh.ID)
	other := f.product(t, "其他商品", "other", wh.ID)
	path := "/admin/masterdata/changes/timeline?projectId=" + f.projectID + "&entityType=product&entityId="
	rec := httptestGet(engine, path+p.ID+"&size=5")
	body := rec.Body.String()
	for _, want := range []string{"work-history", "样品 T 恤", "商品名", "新增", "字段变更记录", operatorForTest} {
		if rec.Code != http.StatusOK || !strings.Contains(body, want) {
			t.Fatalf("时间线缺少 %q，状态 %d，内容 %s", want, rec.Code, body)
		}
	}
	if strings.Contains(body, "<html") || strings.Contains(body, other.Name) || strings.Contains(body, "SKU 编码") {
		t.Fatalf("片段不应包含整页布局、其它商品或变体记录，实际 %s", body)
	}
	rec = httptestGet(engine, path+p.ID+"&size=1")
	if strings.Count(rec.Body.String(), "<li>") != 1 {
		t.Fatalf("应仅显示一条变更，实际 %s", rec.Body.String())
	}
	rec = httptestGet(engine, path+"invalid")
	if rec.Code != http.StatusBadRequest || strings.Contains(rec.Body.String(), "暂无字段变更记录") {
		t.Fatalf("非法编号不能作为空态，实际 %d %s", rec.Code, rec.Body.String())
	}
}

func TestMasterDataChangePageAfterUpdate(t *testing.T) {
	engine, f := newMasterDataPageEngine(t)
	if engine == nil {
		return
	}
	sz := f.warehouse(t, "SZ", "苏州仓")
	p := f.product(t, "改价商品", "tee", sz.ID)
	v := f.variant(t, p.ID)

	if _, err := f.products.UpdateVariant(context.Background(), &productdto.UpdateVariantReq{
		ID: v.ID, Price: floatPtr(77), OperatorID: "carol",
	}); err != nil {
		t.Fatalf("改变体失败: %v", err)
	}

	rec := httptestGet(engine, "/admin/masterdata/changes?project="+f.projectID+
		"&entityType="+masterdataenums.EntityProductVariant+"&entityId="+v.ID+"&action=update")
	if rec.Code != http.StatusOK {
		t.Fatalf("页面应 200，实际 %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{"售价", "carol", "77.00", "修改", "0.00"} {
		if !strings.Contains(body, want) {
			t.Fatalf("页面缺少 %q", want)
		}
	}
	// BUG-246: 锁定单实体后仍须应用 action/field/operatorId 等筛选，不得混入 create 记录。
	if strings.Contains(body, "SKU 编码") {
		t.Fatalf("按 action=update 筛选单实体时不应混入 create 的 SKU 编码记录")
	}

	// 按字段与操作人进一步收窄单实体时间线：不匹配时结果应为空态。
	rec = httptestGet(engine, "/admin/masterdata/changes?project="+f.projectID+
		"&entityType="+masterdataenums.EntityProductVariant+"&entityId="+v.ID+
		"&field=price&operatorId=nobody")
	if rec.Code != http.StatusOK {
		t.Fatalf("按字段+操作人筛选单实体应 200，实际 %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "没有符合条件的变更记录") {
		t.Fatalf("锁定单实体后 operatorId=nobody 不应返回记录")
	}
}

func TestMasterDataChangePageMultiDeviceContract(t *testing.T) {
	engine, f := newMasterDataPageEngine(t)
	if engine == nil {
		return
	}
	sz := f.warehouse(t, "SZ", "苏州仓")
	p := f.product(t, "多端适配商品", "tee", sz.ID)
	_ = p

	rec := httptestGet(engine, "/admin/masterdata/changes?project="+f.projectID)
	if rec.Code != http.StatusOK {
		t.Fatalf("变更记录页应 200，实际 %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `class="stack masterdata-page"`) {
		t.Fatalf("页面缺少多端适配的根类 masterdata-page")
	}

	if !regexp.MustCompile(`table-wrap[^"]*"[ ]+tabindex="0"`).MatchString(body) {
		t.Fatalf("表格应包在可聚焦的滚动容器里（table-wrap + tabindex=0）")
	}

	tplRaw, terr := os.ReadFile(templateRoot() + "/admin/masterdata/masterdata_changes.html")
	if terr != nil {
		t.Fatalf("读变更记录页模板失败: %v", terr)
	}
	tpl := string(tplRaw)
	if strings.Contains(tpl, "<script") {
		t.Fatalf("变更记录页模板不应引入自定义 JS（交互由原生表单完成）")
	}

	if strings.Contains(tpl, `method="post"`) {
		t.Fatalf("变更记录是 append-only 的只读页，不该有写表单")
	}

	for _, want := range []string{"<input", "<select", "<button"} {
		if !strings.Contains(body, want) {
			t.Fatalf("页面缺少原生控件 %s", want)
		}
	}

	// theme.css 的属主是 pkg/view/ui/assets/css（公共 UI 资产），应用侧不保留副本。
	raw, err := os.ReadFile(templateRoot() + "/../../pkg/view/ui/assets/css/theme.css")
	if err != nil {
		t.Fatalf("读样式表失败: %v", err)
	}
	css := string(raw)
	for _, want := range []string{
		".filter-field .form-input",
		"width: 200px; min-width: 0; max-width: 100%;",
	} {
		if !strings.Contains(css, want) {
			t.Fatalf("样式表缺少变更记录页规则 %s", want)
		}
	}
	raw, err = os.ReadFile(templateRoot() + "/static/css/masterdata.css")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), ".masterdata-meta") || !strings.Contains(string(raw), "max-width: 720px") || strings.Count(tpl, "is-fixed is-stacked with-labels") != 2 {
		t.Fatal("变更记录应启用窄屏堆叠和列名回显")
	}
}
