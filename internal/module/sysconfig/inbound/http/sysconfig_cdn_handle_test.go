package sysconfighttp_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	sysconfighttp "go_wp/internal/module/sysconfig/inbound/http"
	sysconfigservice "go_wp/internal/module/sysconfig/service"
	"go_wp/internal/templates"
	"go_wp/pkg/publish"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"go_wp/public/schema"
	"go_wp/public/test/support"
)

func TestSystemPageRendersCDNTabAndSavesWithoutLeakingToken(t *testing.T) {
	ctx := context.Background()
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		t.Skip("本地 PostgreSQL 不可用，跳过")
	}
	if err := schema.Apply(db); err != nil {
		t.Fatalf("执行种子数据失败: %v", err)
	}
	var changedCount int
	svc := sysconfigservice.NewServiceWithSecret(db, func() {
		changedCount++
	}, "handler-test-secret-32-chars-ok!")
	svc.InvalidateCDN()
	t.Cleanup(svc.InvalidateCDN)
	handle := sysconfighttp.NewAdminHandle(svc)

	router := web.New(nil)
	router.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	router.Use(pageview.FailureMiddleware(pageview.RenderFailure))
	pageview.InstallOnRouter(router)
	router.Use(func(c *web.Ctx) {
		text.AttachScope(c)
		c.Next()
	})
	// /admin/system 前缀下含其他模块的 @route 声明（如 fx_settings.html），单测使用独立叶子路径做 BindViews。
	router.GET("/admin/system", handle.SystemPage)
	if err := router.Group("/admin/system").BindViews(); err != nil {
		t.Fatal(err)
	}
	router.POST("/api/sysconfig/system/save", handle.APISystemSave)
	if err := router.Group("/admin/system").BindViews(); err != nil {
		t.Fatal(err)
	}

	// 1. 读取页面：应自动初始化 cdn 分组并渲染 sys-cdn 标签页。
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/system", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /admin/system status=%d body=%s", rec.Code, rec.Body.String())
	}
	html := rec.Body.String()
	if !strings.Contains(html, `name="cdnEdgeMaxAge"`) || !strings.Contains(html, `name="cdnCfZoneId"`) {
		t.Fatalf("系统设置页未渲染 CDN 表单控件")
	}

	// 2. 通过表单保存 CDN 配置（含明文 Token）。
	i18nG, err := svc.GetGroup(ctx, sysconfigcontract.GroupI18n)
	if err != nil {
		t.Fatalf("GetGroup(i18n): %v", err)
	}
	tradeG, err := svc.GetGroup(ctx, sysconfigcontract.GroupTrade)
	if err != nil {
		t.Fatalf("GetGroup(trade): %v", err)
	}
	cdnG, err := svc.GetGroup(ctx, sysconfigcontract.GroupCDN)
	if err != nil {
		t.Fatalf("GetGroup(cdn): %v", err)
	}

	form := url.Values{
		"defaultLang":     {"zh-CN"},
		"siteLangURLMode": {"default_plain"},
		"defaultCountry":  {"CN"},
		"defaultCurrency": {"CNY"},
		"i18nVersion":     {strconv.FormatInt(i18nG.Version, 10)},
		"tradeVersion":    {strconv.FormatInt(tradeG.Version, 10)},
		"cdnVersion":      {strconv.FormatInt(cdnG.Version, 10)},
		"cdnEdgeMaxAge":   {"3600"},
		"cdnCfEnabled":    {"true"},
		"cdnCfApiToken":   {"super-secret-cf-token-xyz"},
		"cdnCfZoneId":     {"zone-abc-123"},
		"cdnCfZoneMap":    {"shop.example.com=zone-shop"},
		"cdnCfScheme":     {"https"},
		"cdnCfDebounce":   {"2s"},
	}
	req := httptest.NewRequest(http.MethodPost, "/api/sysconfig/system/save", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	saveRec := httptest.NewRecorder()
	router.ServeHTTP(saveRec, req)
	if saveRec.Code != http.StatusOK {
		t.Fatalf("保存 CDN 设置失败 status=%d body=%s", saveRec.Code, saveRec.Body.String())
	}

	// 3. 再次渲染页面：绝不能把明文或密文 Token 暴露进 HTML，同时能展示清空勾选框与配置值。
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/admin/system", nil))
	html2 := rec2.Body.String()
	if strings.Contains(html2, "super-secret-cf-token-xyz") {
		t.Fatal("页面 HTML 绝不能泄露明文 API Token")
	}
	if !strings.Contains(html2, `name="cdnCfClearToken"`) || !strings.Contains(html2, `value="zone-abc-123"`) {
		t.Fatalf("保存后页面未正确回显已保存状态")
	}

	// 4. onChanged 回调已触发且无需手动失效缓存，服务侧立即可读到新配置与解密后的真实 Token。
	if changedCount == 0 {
		t.Fatal("保存 CDN 配置后未触发 onChanged 回调")
	}
	age, got := svc.ResolveEffectiveCDN(ctx, 0, publish.CloudflareConfig{})
	if age != 3600 || !got.Enabled || got.APIToken != "super-secret-cf-token-xyz" || got.ZoneID != "zone-abc-123" {
		t.Fatalf("GetCDN 状态不符")
	}

	// 5. 留空 Token 再次保存：应保留原有加密 Token。
	i18nG2, _ := svc.GetGroup(ctx, sysconfigcontract.GroupI18n)
	tradeG2, _ := svc.GetGroup(ctx, sysconfigcontract.GroupTrade)
	cdnG2, _ := svc.GetGroup(ctx, sysconfigcontract.GroupCDN)
	form2 := url.Values{
		"defaultLang":     {"zh-CN"},
		"siteLangURLMode": {"default_plain"},
		"defaultCountry":  {"CN"},
		"defaultCurrency": {"CNY"},
		"i18nVersion":     {strconv.FormatInt(i18nG2.Version, 10)},
		"tradeVersion":    {strconv.FormatInt(tradeG2.Version, 10)},
		"cdnVersion":      {strconv.FormatInt(cdnG2.Version, 10)},
		"cdnEdgeMaxAge":   {"1800"},
		"cdnCfEnabled":    {"true"},
		"cdnCfApiToken":   {""},
		"cdnCfZoneId":     {"zone-abc-123"},
		"cdnCfScheme":     {"https"},
		"cdnCfDebounce":   {"1s"},
	}
	req2 := httptest.NewRequest(http.MethodPost, "/api/sysconfig/system/save", strings.NewReader(form2.Encode()))
	req2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	saveRec2 := httptest.NewRecorder()
	router.ServeHTTP(saveRec2, req2)
	if saveRec2.Code != http.StatusOK {
		t.Fatalf("二次保存 CDN 设置失败 status=%d body=%s", saveRec2.Code, saveRec2.Body.String())
	}
	age2, got2 := svc.ResolveEffectiveCDN(ctx, 0, publish.CloudflareConfig{})
	if age2 != 1800 || got2.APIToken != "super-secret-cf-token-xyz" {
		t.Fatalf("留空 Token 二次保存后应保留原 Token")
	}

	// 6. 勾选清空 Token 再次保存：应清除已存 Token。
	i18nG3, _ := svc.GetGroup(ctx, sysconfigcontract.GroupI18n)
	tradeG3, _ := svc.GetGroup(ctx, sysconfigcontract.GroupTrade)
	cdnG3, _ := svc.GetGroup(ctx, sysconfigcontract.GroupCDN)
	form3 := url.Values{
		"defaultLang":     {"zh-CN"},
		"siteLangURLMode": {"default_plain"},
		"defaultCountry":  {"CN"},
		"defaultCurrency": {"CNY"},
		"i18nVersion":     {strconv.FormatInt(i18nG3.Version, 10)},
		"tradeVersion":    {strconv.FormatInt(tradeG3.Version, 10)},
		"cdnVersion":      {strconv.FormatInt(cdnG3.Version, 10)},
		"cdnEdgeMaxAge":   {"0"},
		"cdnCfEnabled":    {"false"},
		"cdnCfClearToken": {"true"},
	}
	req3 := httptest.NewRequest(http.MethodPost, "/api/sysconfig/system/save", strings.NewReader(form3.Encode()))
	req3.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	saveRec3 := httptest.NewRecorder()
	router.ServeHTTP(saveRec3, req3)
	if saveRec3.Code != http.StatusOK {
		t.Fatalf("清空 Token 保存失败 status=%d body=%s", saveRec3.Code, saveRec3.Body.String())
	}
	age3, got3 := svc.ResolveEffectiveCDN(ctx, 0, publish.CloudflareConfig{})
	if age3 != 0 || got3.Enabled || got3.APIToken != "" {
		t.Fatalf("清空 Token 后应为空")
	}
}
