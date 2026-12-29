package viewtest

import (
	"bytes"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	securitydto "go_wp/internal/module/security/dto"
	securitymodel "go_wp/internal/module/security/model"
	securityservice "go_wp/internal/module/security/service"
	"go_wp/pkg/geoip"
	"go_wp/pkg/pagination"
	projecttest "go_wp/pkg/test"
	engine "go_wp/pkg/view/engine"
	"go_wp/pkg/view/jet"
	"go_wp/pkg/waf"
	"go_wp/public/test/support/templatefixture"
	"golang.org/x/net/html"
)

var securityPaths = []string{"/admin/security", "/admin/security/websites", "/admin/security/events", "/admin/security/lists", "/admin/security/screen", "/admin/security/regions", "/admin/security/traffic", "/admin/security/rules", "/admin/security/exclusive", "/admin/security/reports", "/admin/security/settings"}

func securityTemplate(t *testing.T) (*engine.Template, engine.VarMap) {
	return loadSecurityPage(t, "admin/security/security.html")
}

func loadSecurityPage(t *testing.T, path string) (*engine.Template, engine.VarMap) {
	t.Helper()
	root := filepath.Dir(filepath.Dir(templatefixture.SourceDir()))
	if err := projecttest.InstallNamedRoutePortForPackage("/admin", filepath.Join(root, "internal/module/*/inbound/http/*_router.go")); err != nil {
		t.Fatal(err)
	}
	loader, err := templatefixture.Loader()
	if err != nil {
		t.Fatal(err)
	}
	set := engine.NewSet(loader, engine.WithTemplateNameExtensions([]string{"", ".html"}), jet.WithAdminSugar())
	jet.InjectGlobalsForTest(set)
	tmpl, err := set.GetTemplate(path)
	if err != nil {
		t.Fatal(err)
	}
	vars := (jet.RenderScope{Lang: "zh-CN", Translate: func(_ string, fallback string) string { return fallback }}).VarMap()
	vars.Set("canAccess", func(_ string, _ ...string) bool { return true })
	return tmpl, vars
}

func securityData(path string) map[string]any {
	at := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	stats := &securityservice.Statistics{Range: "7d", From: at.AddDate(0, 0, -6), Until: at, AsOf: at, Period: securityservice.Counts{Events: 31, MatchedEvents: 18, LimitedEvents: 11, ErrorEvents: 2, RuleMatches: 27, UnlocatedEvents: 9}, Today: securityservice.Counts{Events: 7, MatchedEvents: 5, LimitedEvents: 2, RuleMatches: 8, UnlocatedEvents: 3}, UnlocatedEvents: 9,
		Trend:       []securityservice.Daily{{Day: "2026-12-21", EventCounts: securityservice.Counts{Events: 1, MatchedEvents: 1}}, {Day: "2026-12-22", EventCounts: securityservice.Counts{Events: 4, MatchedEvents: 2, LimitedEvents: 2}}, {Day: "2026-12-23", EventCounts: securityservice.Counts{Events: 3, MatchedEvents: 2, LimitedEvents: 1}}, {Day: "2026-12-24", EventCounts: securityservice.Counts{Events: 6, MatchedEvents: 3, LimitedEvents: 3}}, {Day: "2026-12-25", EventCounts: securityservice.Counts{Events: 5, MatchedEvents: 2, LimitedEvents: 2}}, {Day: "2026-12-26", EventCounts: securityservice.Counts{Events: 5, MatchedEvents: 3, LimitedEvents: 1}}, {Day: "2026-12-27", EventCounts: securityservice.Counts{Events: 7, MatchedEvents: 5, LimitedEvents: 2}}},
		TopRules:    []securityservice.RuleCount{{RuleID: 942100, Events: 12, Matches: 12}, {RuleID: 941100, Events: 9, Matches: 15}},
		TopIPs:      []securityservice.DimensionCount{{Value: "192.0.2.10", EventCounts: securityservice.Counts{Events: 12, MatchedEvents: 7}}, {Value: "198.51.100.20", EventCounts: securityservice.Counts{Events: 10, MatchedEvents: 6}}, {Value: "203.0.113.30", EventCounts: securityservice.Counts{Events: 9, MatchedEvents: 5}}},
		TopRoutes:   []securityservice.DimensionCount{{Value: "/api/site/product/catalog", EventCounts: securityservice.Counts{Events: 12, MatchedEvents: 8}}, {Value: "/workbench/preview", EventCounts: securityservice.Counts{Events: 11, MatchedEvents: 6}}, {Value: "/api/media/upload", EventCounts: securityservice.Counts{Events: 8, MatchedEvents: 4}}},
		TopCoverage: []securityservice.DimensionCount{{Value: "full", EventCounts: securityservice.Counts{Events: 20, MatchedEvents: 18}}, {Value: "multipart", EventCounts: securityservice.Counts{Events: 11}}},
		Countries:   []securityservice.CountryCount{{CountryCode: "CN", EventCounts: securityservice.Counts{Events: 10, MatchedEvents: 6}}, {CountryCode: "US", EventCounts: securityservice.Counts{Events: 6, MatchedEvents: 5}}, {CountryCode: "DE", EventCounts: securityservice.Counts{Events: 2, MatchedEvents: 2}}, {CountryCode: "HK", EventCounts: securityservice.Counts{Events: 2, MatchedEvents: 1}}, {CountryCode: "SG", EventCounts: securityservice.Counts{Events: 2, MatchedEvents: 1}}}}
	return map[string]any{"Settings": securitymodel.SettingsEntity{Version: 3, Enabled: true, BodyLimit: 1048576, ParanoiaLevel: 1}, "Runtime": waf.Status{Config: waf.DefaultConfig(), EngineVersion: "test-engine", CRSVersion: "test-crs", Requests: 1038, Matched: 22, Skipped: 17, Errors: 2}, "Statistics": stats, "GeoIP": geoip.Status{Enabled: true, Ready: true, DatabaseType: "Country test fixture", BuildTime: at},
		"EdgeReads": uint64(73), "Risk": securityservice.RiskState{Mode: "login", Checked: 18, Suggested: 2, Denied: 1, Recent: []securityservice.RiskEvent{{At: at, Action: "admin_login", Reasons: "actor_failures", RequestID: "<script>secret</script>", Status: 429, Suggested: true, Denied: true}}},
		"Filter": securitydto.EventQuery{}, "QueueSize": 1, "Dropped": uint64(2), "PersistFailures": uint64(3), "CleanupFailures": uint64(4), "SyncFailures": uint64(5), "SyncHealthy": false, "RuntimeVersion": int64(3),
		"Events": pagination.NewResult([]securitymodel.EventEntity{{RequestID: "<script>secret</script>", Route: "/api/example/{id}", Method: "POST", ClientIP: "192.0.2.10", CountryCode: "CN", BodyInspection: waf.BodyInspectionMultipart, Matches: []waf.Match{{ID: 942100, Severity: 2}}, CreateTime: at}}, int64(41), 1, 20),
		"lang":   "zh-CN", "csrf_token": "security-csrf", "HasSubnav": false, "SidebarPinned": false, "NavCurrentPath": path, "req_path": path}
}

func renderSecurity(t *testing.T, tmpl *engine.Template, vars engine.VarMap, data map[string]any) string {
	t.Helper()
	var out bytes.Buffer
	if err := tmpl.Execute(&out, vars, data); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestSecuritySectionsRenderRealFactsAndNavigation(t *testing.T) {
	tmpl, vars := securityTemplate(t)
	for _, path := range securityPaths {
		t.Run(path, func(t *testing.T) {
			data := securityData(path)
			if path != "/admin/security" && path != "/admin/security/screen" && path != "/admin/security/reports" {
				delete(data, "Statistics")
			}
			markup := renderSecurity(t, tmpl, vars, data)
			for _, want := range []string{"WAF 防护", "test-engine", "test-crs", "配置刷新异常", "防护大屏", "黑白名单", "专属规则", "地区限制"} {
				if !strings.Contains(markup, want) {
					t.Errorf("缺少真实HTML内容 %q", want)
				}
			}
			doc, err := html.Parse(strings.NewReader(markup))
			if err != nil {
				t.Fatal(err)
			}
			tabs := findElement(doc, func(n *html.Node) bool { return n.Data == "nav" && strings.Contains(attribute(n, "class"), "waf-tabs") })
			if tabs == nil {
				t.Fatal("缺少 WAF 导航")
			}
			current := 0
			for child := tabs.FirstChild; child != nil; child = child.NextSibling {
				if child.Type == html.ElementNode && child.Data == "a" && attribute(child, "aria-current") == "page" {
					current++
					if attribute(child, "href") != path {
						t.Fatal("导航选中项与真实路由不符")
					}
				}
			}
			if current != 1 {
				t.Fatalf("导航必须仅有一个当前项: %d", current)
			}
			for _, href := range securityPaths {
				if !strings.Contains(markup, `href="`+href+`"`) {
					t.Errorf("缺少导航 %s", href)
				}
			}
			if strings.Contains(markup, "<script>secret</script>") {
				t.Fatal("事件数据未转义")
			}
			if path == "/admin/security/traffic" {
				for _, fact := range []string{"仅登录限流", "actor_failures", "73", "&lt;script&gt;secret&lt;/script&gt;", "429", "admin_login", "实际限流"} {
					if !strings.Contains(markup, fact) {
						t.Error("未展示风控事实", fact)
					}
				}
			}
			if path == "/admin/security/events" && !strings.Contains(markup, "&lt;script&gt;secret&lt;/script&gt;") {
				t.Fatal("没有真实渲染事件元信息")
			}
			if path != "/admin/security/settings" && strings.Contains(markup, `id="security-settings"`) {
				t.Fatal("设置表单泄漏到非设置标签")
			}
			if path == "/admin/security" && (!strings.Contains(markup, `data-country="CN"`) || !strings.Contains(markup, "已保存观察事件") || !strings.Contains(markup, "不代表全量流量")) {
				t.Fatal("概览缺少真实国家/统计口径")
			}
			if path == "/admin/security/screen" && (!strings.Contains(markup, "data-waf-screen") || !strings.Contains(markup, "data-waf-fullscreen")) {
				t.Fatal("大屏缺少独立显示宿主")
			}
			if path == "/admin/security/lists" || path == "/admin/security/rules" || path == "/admin/security/regions" {
				if !strings.Contains(markup, "尚未接入执行") {
					t.Fatal("未实现能力状态不准确")
				}
			}
			if dir := os.Getenv("GOWP_WAF_PREVIEW_DIR"); dir != "" {
				if err := os.MkdirAll(dir, 0755); err != nil {
					t.Fatal(err)
				}
				name := strings.TrimPrefix(path, "/admin/security")
				if name == "" {
					name = "overview"
				}
				name = strings.Trim(name, "/")
				if err := os.WriteFile(filepath.Join(dir, name+".html"), []byte(markup), 0644); err != nil {
					t.Fatal(err)
				}
				if path == "/admin/security" || path == "/admin/security/screen" {
					healthy := securityData(path)
					healthy["SyncHealthy"] = true
					healthyMarkup := renderSecurity(t, tmpl, vars, healthy)
					if err := os.WriteFile(filepath.Join(dir, name+"-healthy.html"), []byte(healthyMarkup), 0644); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.WriteFile(filepath.Join(dir, "README.txt"), []byte("仅用于隔离验收的真实 Jet 渲染页面。所有数值、IP、国家均为显式测试夹具，不是生产统计。\n"), 0644); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestSecurityEventLinksPreserveRuleAndFilters(t *testing.T) {
	tmpl, vars := securityTemplate(t)
	overview := renderSecurity(t, tmpl, vars, securityData("/admin/security"))
	if !strings.Contains(overview, `href="/admin/security/events?ruleId=942100"`) {
		t.Error("规则排行必须链接到对应的数字编号")
	}
	data := securityData("/admin/security/events")
	data["Filter"] = securitydto.EventQuery{RequestID: "a&b", RuleID: 942100, Coverage: "multipart"}
	data["req_path"] = "/admin/security/events?requestId=a%26b&ruleId=942100&coverage=multipart&page=1&limit=20"
	doc, err := html.Parse(strings.NewReader(renderSecurity(t, tmpl, vars, data)))
	if err != nil {
		t.Fatal(err)
	}
	var links int
	for n := range doc.Descendants() {
		if n.Data != "a" || attribute(n, "class") != "pagination-btn" {
			continue
		}
		u, err := url.Parse(attribute(n, "href"))
		if err != nil {
			t.Fatal(err)
		}
		q := u.Query()
		if u.Path != "/admin/security/events" || q.Get("requestId") != "a&b" || q.Get("ruleId") != "942100" || q.Get("coverage") != "multipart" || len(q["page"]) != 1 || q.Get("page") == "1" || q.Get("limit") != "20" {
			t.Errorf("翻页未保留筛选或页码错误：%s", u)
		}
		links++
	}
	if links == 0 {
		t.Fatal("缺少分页链接")
	}
}

func TestSecurityNativeSettingsFormAndSavePermission(t *testing.T) {
	tmpl, vars := securityTemplate(t)
	data := securityData("/admin/security/settings")
	markup := renderSecurity(t, tmpl, vars, data)
	for _, want := range []string{"security-csrf", "data-write-reload", `id="security-settings"`} {
		if !strings.Contains(markup, want) {
			t.Errorf("设置表单缺少 %q", want)
		}
	}
	doc, err := html.Parse(strings.NewReader(markup))
	if err != nil {
		t.Fatal(err)
	}
	settings := findElement(doc, func(n *html.Node) bool { return n.Data == "form" && attribute(n, "id") == "security-settings" })
	if settings == nil {
		t.Fatal("没有原生设置表单")
	}
	count := 0
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "button" && attribute(n, "type") == "submit" {
			count++
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(settings)
	if count != 1 {
		t.Fatalf("公共保存操作条数量错误: %d", count)
	}
	vars.Set("canAccess", func(path string, _ ...string) bool { return path != "/admin/security/settings" })
	markup = renderSecurity(t, tmpl, vars, data)
	if strings.Contains(markup, `id="security-settings"`) {
		t.Fatal("无保存权限时仍输出设置表单")
	}
}

func TestSecurityUnlocatedAndEmptyStatisticsRemainHonest(t *testing.T) {
	tmpl, vars := securityTemplate(t)
	data := securityData("/admin/security")
	data["Statistics"] = &securityservice.Statistics{Range: "7d", UnlocatedEvents: 4}
	data["GeoIP"] = geoip.Status{}
	markup := renderSecurity(t, tmpl, vars, data)
	for _, want := range []string{"离线定位未启用", "未定位事件", "当前期间没有已定位的观察事件", "没有符合条件的观察事件"} {
		if !strings.Contains(markup, want) {
			t.Errorf("缺少诚实空态 %q", want)
		}
	}
	if strings.Contains(markup, `data-country="CN"`) {
		t.Fatal("没有国家数据时生成了假国家命中")
	}
	if dir := os.Getenv("GOWP_WAF_PREVIEW_DIR"); dir != "" {
		if err := os.WriteFile(filepath.Join(dir, "overview-unlocated.html"), []byte(markup), 0644); err != nil {
			t.Fatal(err)
		}
	}
}

func attribute(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}
func findElement(n *html.Node, predicate func(*html.Node) bool) *html.Node {
	if n.Type == html.ElementNode && predicate(n) {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if found := findElement(c, predicate); found != nil {
			return found
		}
	}
	return nil
}

func TestAdminLoginProtectionControls(t *testing.T) {
	tmpl, vars := loadSecurityPage(t, "admin/login.html")
	for _, name := range []string{"login", "loginprotected", "loginadaptive"} {
		enabled := name != "login"
		adaptive := name == "loginadaptive"
		data := map[string]any{"lang": "zh-CN", "captcha_id": "test-id", "captcha_image": "data:image/png;base64,iVBORw0KGgo="}
		if enabled {
			data["TurnstileSiteKey"] = "fixture-public"
			data["OTPRequired"] = true
			data["TurnstileAdaptive"] = adaptive
		}
		body := renderSecurity(t, tmpl, vars, data)
		if strings.Contains(body, "https://challenges.cloudflare.com/turnstile/v0/api.js") != (enabled && !adaptive) || strings.Contains(body, `id="login-challenge-retry"`) != adaptive {
			t.Fatal("脚本加载与自适应开关不一致", name)
		}
		for _, want := range []string{`data-sitekey="fixture-public"`, `data-action="admin_login"`, `autocomplete="one-time-code"`} {
			if strings.Contains(body, want) != enabled {
				t.Fatal("登录开关异常", name, want)
			}
		}
		if dir := os.Getenv("GOWP_WAF_PREVIEW_DIR"); dir != "" {
			if err := os.WriteFile(filepath.Join(dir, name+".html"), []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
}
