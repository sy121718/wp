package sysconfighttp_test

import (
	"context"
	sysconfigenums "go_wp/internal/module/sysconfig/enums"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	sysconfigdto "go_wp/internal/module/sysconfig/dto"
	sysconfighttp "go_wp/internal/module/sysconfig/inbound/http"
	"go_wp/internal/templates"
	json "go_wp/pkg/jsonx"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

type apiSecurityStub struct {
	sysconfigcontract.Service
	groups    map[string]sysconfigdto.Group
	savedOne  *sysconfigdto.SetGroupReq
	savedMany *sysconfigdto.SetGroupsReq
}

func (s *apiSecurityStub) GetGroup(_ context.Context, key string) (*sysconfigdto.Group, error) {
	g, ok := s.groups[key]
	if !ok {
		return nil, sysconfigcontract.ErrGroupNotFound
	}
	cp := g
	cp.Data = make(map[string]any, len(g.Data))
	for k, v := range g.Data {
		cp.Data[k] = v
	}
	return &cp, nil
}

func (s *apiSecurityStub) ListGroups(_ context.Context) ([]sysconfigdto.Group, error) {
	out := make([]sysconfigdto.Group, 0, len(s.groups))
	for _, g := range s.groups {
		out = append(out, g)
	}
	return out, nil
}

func (s *apiSecurityStub) SetGroup(_ context.Context, req *sysconfigdto.SetGroupReq) (*sysconfigdto.Group, error) {
	s.savedOne = req
	g := s.groups[req.GroupKey]
	g.Data = req.Data
	g.Version = req.Version + 1
	s.groups[req.GroupKey] = g
	return &g, nil
}

func (s *apiSecurityStub) SetGroups(_ context.Context, req *sysconfigdto.SetGroupsReq) ([]sysconfigdto.Group, error) {
	s.savedMany = req
	out := make([]sysconfigdto.Group, 0, len(req.Groups))
	for _, g := range req.Groups {
		out = append(out, sysconfigdto.Group{Key: g.GroupKey, Version: g.Version + 1, Data: g.Data})
	}
	return out, nil
}

func (s *apiSecurityStub) ListDictOptions(_ context.Context, kind string) ([]sysconfigdto.DictOption, error) {
	if kind == "currency" {
		return []sysconfigdto.DictOption{{Code: "CNY"}, {Code: "USD"}}, nil
	}
	return []sysconfigdto.DictOption{{Code: "zh-CN"}, {Code: "en-US"}}, nil
}

func (s *apiSecurityStub) ListCountryOptions(_ context.Context, _ string) ([]sysconfigdto.CountryOption, error) {
	return []sysconfigdto.CountryOption{{Code: "CN"}, {Code: "US"}}, nil
}

func (s *apiSecurityStub) EncryptCDNToken(plain string) (string, error) {
	return "ENC(" + plain + ")", nil
}

func (s *apiSecurityStub) EnsureCDNGroup(context.Context) error        { return nil }
func (s *apiSecurityStub) EnsureAppearanceGroup(context.Context) error { return nil }

func newAPISecurityRouter(h *sysconfighttp.AdminHandle) *web.Router {
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	engine.Use(pageview.FailureMiddleware(pageview.RenderFailure))
	pageview.InstallOnRouter(engine)
	engine.Use(func(c *web.Ctx) {
		text.AttachScope(c)
		c.Set("user_id", uint64(1))
		c.Next()
	})
	engine.JSON().GET("/api/sysconfig/get", h.APIList)
	engine.JSON().POST("/api/sysconfig/save", h.APISave).OnSuccess(sysconfigenums.MsgGroupSaved)
	engine.POST("/api/sysconfig/system/save", h.APISystemSave)
	engine.JSON().POST("/admin/system/diagnostics/capture", h.DiagnosticsCapture)
	return engine
}

func TestSysConfigAPISaveAllowlistMergeAndTokenRedaction(t *testing.T) {
	stub := &apiSecurityStub{
		groups: map[string]sysconfigdto.Group{
			"i18n": {Key: "i18n", Version: 1, Data: map[string]any{"default_lang": "zh-CN", "site_lang_url_mode": "default_plain", "lang_url_codes": map[string]any{"en-AU": "en"}}},
			"cdn":  {Key: "cdn", Version: 1, Data: map[string]any{"edge_max_age": "0", "cf_enabled": "false", "cf_api_token_enc": "SECRET_CIPHER_123", "cf_zone_id": "", "cf_zone_map": "", "cf_scheme": "", "cf_debounce": "1s"}},
		},
	}
	h := sysconfighttp.NewAdminHandle(stub)
	router := newAPISecurityRouter(h)

	// BUG-253: GET /api/sysconfig/get 不得返回 cf_api_token_enc 密文。
	recGet := httptest.NewRecorder()
	router.ServeHTTP(recGet, httptest.NewRequest(http.MethodGet, "/api/sysconfig/get", nil))
	if recGet.Code != http.StatusOK {
		t.Fatalf("GET status=%d body=%s", recGet.Code, recGet.Body.String())
	}
	if strings.Contains(recGet.Body.String(), "SECRET_CIPHER_123") || strings.Contains(recGet.Body.String(), "cf_api_token_enc") {
		t.Fatalf("GET 响应泄露了密文: %s", recGet.Body.String())
	}
	if !strings.Contains(recGet.Body.String(), `"cf_has_token":true`) {
		t.Fatalf("GET 响应应包含 cf_has_token=true: %s", recGet.Body.String())
	}

	// BUG-039: 拒绝未知分组、未知字段、直写 cf_api_token_enc。
	for _, tc := range []struct {
		name string
		body string
	}{
		{"unknown group", `{"groupKey":"evil","version":1,"data":{"k":"v"}}`},
		{"unknown field", `{"groupKey":"i18n","version":1,"data":{"extra":"bad"}}`},
		{"raw token_enc", `{"groupKey":"cdn","version":1,"data":{"cf_api_token_enc":"fake"}}`},
		{"bad lang", `{"groupKey":"i18n","version":1,"data":{"default_lang":"xx-YY"}}`},
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/sysconfig/save", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s 应返回 400，实际 %d: %s", tc.name, rec.Code, rec.Body.String())
		}
	}

	// BUG-039: 合法更新只合并白名单字段，不覆盖未编辑字段（如 lang_url_codes）。
	reqOK := httptest.NewRequest(http.MethodPost, "/api/sysconfig/save", strings.NewReader(`{"groupKey":"i18n","version":1,"data":{"default_lang":"en-US"}}`))
	reqOK.Header.Set("Content-Type", "application/json")
	recOK := httptest.NewRecorder()
	router.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("合法保存应 200，实际 %d: %s", recOK.Code, recOK.Body.String())
	}
	if stub.savedOne == nil || stub.savedOne.Data["lang_url_codes"] == nil {
		t.Fatalf("合并保存不得丢失已有非表单字段: %+v", stub.savedOne)
	}

	// BUG-039 + BUG-253: 保存明文 cf_api_token 会自动加密落库，且响应不泄露密文。
	reqCDN := httptest.NewRequest(http.MethodPost, "/api/sysconfig/save", strings.NewReader(`{"groupKey":"cdn","version":1,"data":{"cf_api_token":"plain-tok-999","cf_enabled":"true","cf_zone_id":"z1"}}`))
	reqCDN.Header.Set("Content-Type", "application/json")
	recCDN := httptest.NewRecorder()
	router.ServeHTTP(recCDN, reqCDN)
	if recCDN.Code != http.StatusOK {
		t.Fatalf("CDN 保存应 200，实际 %d: %s", recCDN.Code, recCDN.Body.String())
	}
	if stub.savedOne.Data["cf_api_token_enc"] != "ENC(plain-tok-999)" {
		t.Fatalf("明文 Token 应被加密落库，实际 %+v", stub.savedOne.Data)
	}
	if strings.Contains(recCDN.Body.String(), "ENC(plain-tok-999)") || strings.Contains(recCDN.Body.String(), "plain-tok-999") {
		t.Fatalf("APISave 响应不得泄露 Token 或密文: %s", recCDN.Body.String())
	}
	var resp struct {
		Data struct {
			Data map[string]any `json:"data"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recCDN.Body.Bytes(), &resp); err != nil {
		t.Fatalf("解析响应失败: %v", err)
	}
	if resp.Data.Data["cf_has_token"] != true {
		t.Fatalf("APISave 响应应包含 cf_has_token=true: %+v", resp.Data.Data)
	}
}

func TestSysConfigSystemSaveSkipsUnchangedCDNAndRequiresVersions(t *testing.T) {
	stub := &apiSecurityStub{
		groups: map[string]sysconfigdto.Group{
			"i18n":       {Key: "i18n", Version: 1, Data: map[string]any{"default_lang": "zh-CN", "site_lang_url_mode": "default_plain"}},
			"trade":      {Key: "trade", Version: 1, Data: map[string]any{"default_country": "CN", "default_currency": "CNY"}},
			"appearance": {Key: "appearance", Version: 1, Data: map[string]any{"theme_mode": "light", "theme_palette": "mono", "custom_primary": "", "login_preset": "orbit", "login_style": "dither", "brand_domain": "kilnea.com"}},
			"cdn":        {Key: "cdn", Version: 1, Data: map[string]any{"edge_max_age": "0", "cf_enabled": "false", "cf_api_token_enc": "", "cf_zone_id": "", "cf_zone_map": "", "cf_scheme": "", "cf_debounce": "1s"}},
		},
	}
	h := sysconfighttp.NewAdminHandle(stub)
	router := newAPISecurityRouter(h)

	// BUG-038: 保存语言/交易且表单携带未改动的默认 appearanceVersion/cdnVersion 时，不应提交 appearance 或 cdn 分组。
	body := "defaultLang=en-US&siteLangURLMode=default_plain&defaultCountry=CN&defaultCurrency=CNY&i18nVersion=1&tradeVersion=1&appearanceVersion=1&themeMode=light&themePalette=mono&loginPreset=orbit&loginStyle=dither&brandDomain=kilnea.com&cdnVersion=1&cdnEdgeMaxAge=0&cdnCfDebounce=1s"
	req := httptest.NewRequest(http.MethodPost, "/api/sysconfig/system/save", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("正常保存应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	if stub.savedMany == nil || len(stub.savedMany.Groups) != 2 {
		t.Fatalf("未改动的 appearance/cdn 不应被写入，实际 groups=%+v", stub.savedMany)
	}

	// BUG-256: 修改外观但缺失 appearanceVersion（或为 0）时必须返回 400。
	bodyApp := "defaultLang=en-US&siteLangURLMode=default_plain&defaultCountry=CN&defaultCurrency=CNY&i18nVersion=1&tradeVersion=1&themeMode=dark&themePalette=mono&loginPreset=orbit&loginStyle=dither&brandDomain=kilnea.com"
	reqApp := httptest.NewRequest(http.MethodPost, "/api/sysconfig/system/save", strings.NewReader(bodyApp))
	reqApp.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recApp := httptest.NewRecorder()
	router.ServeHTTP(recApp, reqApp)
	if recApp.Code != http.StatusBadRequest {
		t.Fatalf("缺少 appearanceVersion 修改外观应 400，实际 %d: %s", recApp.Code, recApp.Body.String())
	}

	// BUG-256: 修改 CDN 但缺失 cdnVersion（或为 0）时必须返回 400。
	bodyCDN := "defaultLang=en-US&siteLangURLMode=default_plain&defaultCountry=CN&defaultCurrency=CNY&i18nVersion=1&tradeVersion=1&cdnEdgeMaxAge=3600"
	reqCDN := httptest.NewRequest(http.MethodPost, "/api/sysconfig/system/save", strings.NewReader(bodyCDN))
	reqCDN.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recCDN := httptest.NewRecorder()
	router.ServeHTTP(recCDN, reqCDN)
	if recCDN.Code != http.StatusBadRequest {
		t.Fatalf("缺少 cdnVersion 修改 CDN 应 400，实际 %d: %s", recCDN.Code, recCDN.Body.String())
	}
}

func TestSysConfigDiagnosticsCaptureRequiresIsAdmin(t *testing.T) {
	stub := &apiSecurityStub{groups: map[string]sysconfigdto.Group{}}
	h := sysconfighttp.NewAdminHandle(stub)
	h.SetTraceCapture(func(string) (string, error) { return "/tmp/trace-ok.trace", nil })
	h.SetSuperAdminChecker(func(_ context.Context, uid uint64) (bool, error) {
		return uid == 1, nil
	})
	engine := web.New(nil)
	pageview.InstallOnRouter(engine)
	engine.Use(pageview.FailureMiddleware(pageview.RenderFailure))
	engine.Scene("sysconfig").JSON().POST("/as-normal", func(c *web.Ctx) { c.Set("user_id", int64(2)); c.Next() }, h.DiagnosticsCapture)
	engine.Scene("sysconfig").JSON().POST("/as-super", func(c *web.Ctx) { c.Set("user_id", int64(1)); c.Next() }, h.DiagnosticsCapture)

	recDeny := httptest.NewRecorder()
	engine.ServeHTTP(recDeny, httptest.NewRequest(http.MethodPost, "/as-normal", nil))
	if recDeny.Code != http.StatusForbidden {
		t.Fatalf("非超管抓拍应 403，实际 %d: %s", recDeny.Code, recDeny.Body.String())
	}

	recOK := httptest.NewRecorder()
	engine.ServeHTTP(recOK, httptest.NewRequest(http.MethodPost, "/as-super", nil))
	if recOK.Code != http.StatusOK || !strings.Contains(recOK.Body.String(), `"snapshot":"trace-ok.trace"`) {
		t.Fatalf("真实超管（is_admin==1）抓拍应 200，实际 %d: %s", recOK.Code, recOK.Body.String())
	}
}
