package architecture

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	viewjet "go_wp/pkg/view/jet"

	"golang.org/x/net/html"
)

var (
	nativeFormRe       = regexp.MustCompile(`(?s)<form\b[^>]*\bdata-write-target\s*=[^>]*>`)
	nativeActionRe     = regexp.MustCompile(`\saction\s*=\s*(?:"(\{\{.*?\}\}|[^"]*)"|'([^']*)')`)
	jetActionPathRe    = regexp.MustCompile(`"(/[^"]*)"`)
	submitActionRe     = regexp.MustCompile(`\sformaction\s*=\s*(?:"(\{\{.*?\}\}|[^"]*)"|'([^']*)')`)
	shellActionOpenRe  = regexp.MustCompile(`\b(?:formOpen|drawerOpen)\s*\([^)]*\baction\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	canAccessCallRe    = regexp.MustCompile(`\bcanAccess\s*\(\s*"([^"]+)"(?:\s*,\s*"([^"]+)")?\s*\)`)
	writeActionExprRe  = regexp.MustCompile(`(?s)\{\{.*?\}\}`)
	allowedTrueRe      = regexp.MustCompile(`(?:\ballowed\s*=\s*true\b|"allowed"\s*,\s*true\b)`)
	permCodeRemnantRe  = regexp.MustCompile(`(?:\bdata-perm\s*=|\bhasPerm\s*\(|\bwidgetSlot\s*\([^)]*\bperm\s*=)`)
	jetExprSegmentRe   = regexp.MustCompile(`\{\{.*?\}\}`)
	templateParamPermR = regexp.MustCompile(`(?:isset\(\.?(?:allowed|can[A-Z]\w*)\)|\.(?:Allowed|FormAllowed|Can[A-Z]\w*)|\b(?:allowed|canEdit|canWrite|canDelete|canManage|canCreate|canUpdate|canReply|canClose|canTransfer|canAssign|canRetry|canCancel|canRun|canSend|canAction)\b)`)
)

// allowedTrueWriteGatedTemplates 记录已核验的写门禁专页 / 写抽屉：
// 这些模板自身的 GET 路由在对应 router 中已使用 PageAuthzAs / GuardPageAs / GuardFragmentAs / CasbinMiddlewareForPathAs
// 校验写权限（或属于用户自助改密页 /admin/my/password），因此允许在 formClose / drawerClose / form_actions 里传 allowed=true。
// 任何读门禁页面或抽屉一律禁止写死 allowed=true，必须改用 canAccess(path, method)。
var allowedTrueWriteGatedTemplates = map[string]bool{
	"internal/templates/admin/block/block_new.html":                                          true,
	"internal/templates/admin/content/drawers/article_category_form.html":                    true,
	"internal/templates/admin/contenttemplate/content_template_new.html":                     true,
	"internal/templates/admin/contenttemplate/drawers/content_template_assign_form.html":     true,
	"internal/templates/admin/contenttemplate/drawers/content_template_conditions_form.html": true,
	"internal/templates/admin/inventory/drawers/inventory_cost_reval_form.html":              true,
	"internal/templates/admin/inventory/drawers/inventory_outbound_ship.html":                true,
	"internal/templates/admin/inventory/drawers/inventory_return_inbound_receive.html":       true,
	"internal/templates/admin/inventory/drawers/inventory_stock_import_preview.html":         true,
	"internal/templates/admin/mail/drawers/mail_campaign_assign_form.html":                   true,
	"internal/templates/admin/mail/mail_account_form.html":                                   true,
	"internal/templates/admin/mail/mail_campaign_form.html":                                  true,
	"internal/templates/admin/membership/drawers/membership_tier_form.html":                  true,
	"internal/templates/admin/my/password.html":                                              true,
	"internal/templates/admin/navigation/navigation_edit.html":                               true,
	"internal/templates/admin/navigation/navigation_new.html":                                true,
	"internal/templates/admin/order/drawers/aftersale_form.html":                             true,
	"internal/templates/admin/order/drawers/carrier_form.html":                               true,
	"internal/templates/admin/order/drawers/coupon_assign_form.html":                         true,
	"internal/templates/admin/order/drawers/coupon_form.html":                                true,
	"internal/templates/admin/order/drawers/order_adjust_form.html":                          true,
	"internal/templates/admin/order/drawers/order_assign_form.html":                          true,
	"internal/templates/admin/order/drawers/order_dispatch_form.html":                        true,
	"internal/templates/admin/order/drawers/order_finish_form.html":                          true,
	"internal/templates/admin/order/drawers/order_replace_form.html":                         true,
	"internal/templates/admin/page/drawers/page_new.html":                                    true,
	"internal/templates/admin/page/drawers/page_redirect_form.html":                          true,
	"internal/templates/admin/page/page_new.html":                                            true,
	"internal/templates/admin/page/page_redirect_form.html":                                  true,
	"internal/templates/admin/page/project_new.html":                                         true,
	"internal/templates/admin/product/drawers/product_assign_form.html":                      true,
	"internal/templates/admin/product/product_detail_template_new.html":                      true,
	"internal/templates/admin/project/drawers/site_edit.html":                                true,
	"internal/templates/admin/project/drawers/site_new.html":                                 true,
	"internal/templates/admin/purchase/drawers/purchase_assign_form.html":                    true,
	"internal/templates/admin/purchase/drawers/purchase_bill_form.html":                      true,
	"internal/templates/admin/purchase/drawers/purchase_payment_form.html":                   true,
	"internal/templates/admin/purchase/drawers/purchase_return_form.html":                    true,
	"internal/templates/admin/system/drawers/datarule_form.html":                             true,
	"internal/templates/admin/system/drawers/fx_rate_form.html":                              true,
	"internal/templates/admin/system/drawers/menu_form.html":                                 true,
	"internal/templates/admin/system/drawers/role_form.html":                                 true,
	"internal/templates/admin/system/i18n_form.html":                                         true,
}

// writeGatedRawDrawerTemplates 是同样已由写权限门禁路由（PageAuthzAs / CasbinMiddlewareForPathAs）保护、
// 但不使用 formClose/drawerClose（因此不写 allowed=true）的写抽屉。
var writeGatedRawDrawerTemplates = map[string]bool{
	"internal/templates/admin/inventory/drawers/inventory_transfer_new.html": true, // PageAuthzAs("/api/inventory/transfer/create", "POST")
	"internal/templates/admin/order/drawers/order_ship_form.html":            true, // CasbinMiddlewareForPathAs("/api/order/shipment/create", "POST")
	"internal/templates/admin/project/drawers/site_domains.html":             true, // PageAuthzAs("/api/project/update", "POST")
}

// writeActionPublicOrAuthExemptTemplates 是无需额外 Casbin 写权判断的公开/认证或纯自助模板。
var writeActionPublicOrAuthExemptTemplates = map[string]bool{
	"internal/templates/admin/layout.html":             true, // 仅包含退出登录 /admin/logout
	"internal/templates/admin/login.html":              true, // 登录表单
	"internal/templates/admin/my/password.html":        true, // 登录用户修改自己的密码
	"internal/templates/admin/system/login_modal.html": true, // 重新登录弹窗（若存在）
}

// TestAdminTemplateWriteActionsRequireAuthz 确保后台模板中所有写操作入口
// （原生 POST 表单、独立提交按钮和 Jet 表单部件）均受权限控制：
// 要么模板本身调用 canAccess(...) 显式校验，要么属于写门禁专页/抽屉，要么由父模板传入布尔权限参数。
func TestAdminTemplateWriteActionsRequireAuthz(t *testing.T) {
	root := repoRoot(t)
	adminDir := filepath.Join(root, "internal", "templates", "admin")

	var offenders []string
	err := filepath.WalkDir(adminDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".html") {
			return err
		}
		rawBytes, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)

		if writeActionPublicOrAuthExemptTemplates[rel] || allowedTrueWriteGatedTemplates[rel] || writeGatedRawDrawerTemplates[rel] {
			return nil
		}

		raw := jetCommentRe.ReplaceAllString(string(rawBytes), "")
		expanded, eerr := viewjet.ExpandAdminSugar(rel, raw)
		if eerr != nil {
			t.Errorf("%s 展开语法糖失败: %v", rel, eerr)
			return nil
		}

		writes := extractTemplateWriteTargets(expanded)
		if len(writes) == 0 {
			return nil
		}

		// 组件 / 局部片段如果由父模板注入权限布尔（如 allowed / .Can*），放行给调用方门禁校验。
		if strings.Contains(rel, "/components/") || strings.Contains(rel, "/partials/") {
			if strings.Contains(expanded, "canAccess(") || templateParamPermR.MatchString(expanded) {
				return nil
			}
		}

		// 抽屉 / 整页：如果用 handler 侧计算的 .Can* 布尔（如 livechat / order_pending），也视为受控；
		// 其余情况必须出现 canAccess( 调用。
		if strings.Contains(expanded, "canAccess(") {
			return nil
		}
		if templateParamPermR.MatchString(expanded) && (strings.Contains(expanded, ".Can") || strings.Contains(rel, "/drawers/")) {
			return nil
		}

		offenders = append(offenders, rel+" (writes: "+strings.Join(writes, ", ")+")")
		return nil
	})
	if err != nil {
		t.Fatalf("扫描后台模板失败: %v", err)
	}
	sort.Strings(offenders)
	if len(offenders) > 0 {
		t.Fatalf("以下后台模板包含写操作入口，但既未调用 canAccess(...)，也不在写门禁专页/抽屉清单中：\n  - %s\n"+
			"请按对应后端路由的鉴权路径在模板中补齐 canAccess(path, method) 门禁。", strings.Join(offenders, "\n  - "))
	}
}

// Jet 参数在动作内识别，原生布尔属性只与同一开始标签上的组件配对。
func hardcodedWriteAllowed(src string) bool {
	literal := false
	body := writeActionExprRe.ReplaceAllStringFunc(src, func(expr string) string {
		literal = literal || allowedTrueRe.MatchString(expr)
		return "JET"
	})
	if literal {
		return true
	}
	tokens := html.NewTokenizer(strings.NewReader(body))
	for {
		switch tokens.Next() {
		case html.ErrorToken:
			return false
		case html.StartTagToken, html.SelfClosingTagToken:
			tag := tokens.Token()
			component, allowed := false, false
			for _, attr := range tag.Attr {
				switch attr.Key {
				case "x-form-actions":
					component = tag.Data == "div"
				case "x-write", "x-drawer":
					component = tag.Data == "form"
				case "allowed":
					allowed = attr.Val == "" || attr.Val == "true"
				case ":allowed":
					if strings.TrimSpace(attr.Val) == "true" {
						return true
					}
				}
			}
			if component && allowed {
				return true
			}
		}
	}
}

func TestNativeFormActionsAllowedLiteral(t *testing.T) {
	for _, tc := range []struct {
		input     string
		hardcoded bool
	}{
		{`{{include "../partials/form_actions.html" map(
			"saveLabel", "保存",
			"allowed", true)}}`, true},
		{`{{yield formClose(
			allowed=true
		)}}`, true},
		{`{{yield formClose(
			allowed=canAccess("/save", "POST")
		)}}`, false},
		{`<div x-form-actions allowed></div>`, true},
		{`<div allowed="true" x-form-actions></div>`, true},
		{`<div x-form-actions allowed='true'></div>`, true},
		{`<div x-form-actions allowed="false"></div>`, false},
		{`<form x-write id="f" action="/save" allowed></form>`, true},
		{`<form x-drawer id="d" action="/save" allowed="false"></form>`, false},
		{`<p>allowed=true :allowed='true' allowed</p>`, false},
		{`<div x-form-actions></div><p allowed="true">ok</p>`, false},
		{`<div x-form-actions save-label="allowed"></div>`, false},
		{`<div x-form-actions :allowed='true'></div>`, true},
		{`<div x-form-actions :allowed  =  '  true  '></div>`, true},
		{`<div x-form-actions :allowed="  true  "></div>`, true},
		{`<div x-form-actions :allowed='canAccess("/admin/save", "POST")'></div>`, false},
		{`<div x-form-actions :allowed="false"></div>`, false},
	} {
		if _, err := viewjet.ExpandAdminSugar("form.html", tc.input); err != nil {
			t.Fatalf("测试模板展开失败 %s: %v", tc.input, err)
		}
		if hardcodedWriteAllowed(tc.input) != tc.hardcoded {
			t.Errorf("提交权限识别错误 %s", tc.input)
		}
	}
}

// TestAdminWriteShellAllowedTrueOnlyOnWriteGatedTemplates 双向锁死 allowed=true 的使用边界：
// 1. 新增模板禁止在 formClose / drawerClose / <form x-write> / <form x-drawer> / <div x-form-actions> 中硬编码 allowed=true，必须走 canAccess；
// 2. 清单内已改用 canAccess 的模板须同步从 allowedTrueWriteGatedTemplates 移除（只减不增）。
func TestAdminWriteShellAllowedTrueOnlyOnWriteGatedTemplates(t *testing.T) {
	root := repoRoot(t)
	adminDir := filepath.Join(root, "internal", "templates", "admin")

	found := map[string]bool{}
	err := filepath.WalkDir(adminDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".html") {
			return err
		}
		rawBytes, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)

		raw := jetCommentRe.ReplaceAllString(string(rawBytes), "")
		if hardcodedWriteAllowed(raw) {
			found[rel] = true
		}
		return nil
	})
	if err != nil {
		t.Fatalf("扫描 allowed=true 失败: %v", err)
	}

	var unexpected []string
	for rel := range found {
		if !allowedTrueWriteGatedTemplates[rel] {
			unexpected = append(unexpected, rel)
		}
	}
	sort.Strings(unexpected)
	if len(unexpected) > 0 {
		t.Errorf("以下模板硬编码了 allowed=true，禁止绕过提交按钮权限校验（请改用 canAccess(path, method)）：\n  - %s", strings.Join(unexpected, "\n  - "))
	}

	var stale []string
	for rel := range allowedTrueWriteGatedTemplates {
		if !found[rel] {
			stale = append(stale, rel)
		}
	}
	sort.Strings(stale)
	if len(stale) > 0 {
		t.Errorf("以下模板已不再硬编码 allowed=true，请同步从 allowedTrueWriteGatedTemplates 清单移除（只减不增）：\n  - %s", strings.Join(stale, "\n  - "))
	}
}

func hasTemplatePermCode(body string) bool {
	if permCodeRemnantRe.MatchString(body) {
		return true
	}
	// 只认同一 div 上的属性，避免把地址中的 perm= 或带比较运算的 Jet 表达式当作标签边界。
	tokens := html.NewTokenizer(strings.NewReader(body))
	for {
		switch tokens.Next() {
		case html.ErrorToken:
			return false
		case html.StartTagToken, html.SelfClosingTagToken:
			name, more := tokens.TagName()
			if string(name) != "div" {
				continue
			}
			var widget, perm bool
			for more {
				key, _, next := tokens.TagAttr()
				more = next
				switch string(key) {
				case "x-widget":
					widget = true
				case "perm", ":perm":
					perm = true
				}
			}
			if widget && perm {
				return true
			}
		}
	}
}

func TestNativeWidgetPermCodeGate(t *testing.T) {
	for _, body := range []string{
		`<div x-widget src="/data" perm="sales"></div>`,
		`<div :perm="legacy" x-widget src="/data"></div>`,
		`<div x-widget x-if="n > 0" :src="url" :perm="legacy"></div>`,
	} {
		if !hasTemplatePermCode(body) {
			t.Errorf("未识别权限码：%s", body)
		}
	}
	for _, body := range []string{
		`<div x-widget src="/data" authz="/sales"></div>`,
		`<div x-widget src="/data?perm=ok"></div>`,
		`<div x-widget src="/data"></div><div perm="other"></div>`,
	} {
		if hasTemplatePermCode(body) {
			t.Errorf("误判权限码：%s", body)
		}
	}
}

// TestAdminTemplatesForbidPermCodes 禁止在后台与公共 UI 模板中回潮前端权限码属性（perm= / data-perm= / hasPerm()）。
// 统一由后端路由权限闭环驱动：canAccess(path, method) 或 <div x-widget authz="..."></div>。
func TestAdminTemplatesForbidPermCodes(t *testing.T) {
	root := repoRoot(t)
	scanRoots := []string{
		filepath.Join(root, "internal", "templates", "admin"),
		filepath.Join(root, "pkg", "view", "ui", "templates"),
	}
	var offenders []string
	for _, dir := range scanRoots {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".html") {
				return err
			}
			b, rerr := os.ReadFile(path)
			if rerr != nil {
				return rerr
			}
			body := jetCommentRe.ReplaceAllString(string(b), "")
			if hasTemplatePermCode(body) {
				rel, _ := filepath.Rel(root, path)
				offenders = append(offenders, filepath.ToSlash(rel))
			}
			return nil
		})
		if err != nil {
			t.Fatalf("扫描权限码残留失败: %v", err)
		}
	}
	sort.Strings(offenders)
	if len(offenders) > 0 {
		t.Fatalf("以下模板出现已退役的前端权限码写法（perm=/data-perm=/hasPerm），请改用 canAccess(path, method) 或 <div x-widget authz=\"...\"></div>：\n  - %s", strings.Join(offenders, "\n  - "))
	}
}

func extractTemplateWriteTargets(expanded string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(method, rawURL string) {
		u := strings.TrimSpace(rawURL)
		if u == "" || strings.HasPrefix(u, "#") {
			return
		}
		if idx := strings.IndexByte(u, '?'); idx >= 0 {
			u = u[:idx]
		}
		u = jetExprSegmentRe.ReplaceAllString(u, "{expr}")
		key := strings.ToUpper(method) + " " + u
		if !seen[key] {
			seen[key] = true
			out = append(out, key)
		}
	}
	addAction := func(m []string) {
		raw := m[1] + m[2]
		if strings.HasPrefix(raw, "{{") {
			// 动态 action 的新建与更新分支必须同时纳入检查。
			if paths := jetActionPathRe.FindAllStringSubmatch(raw, -1); len(paths) > 0 {
				for _, path := range paths {
					add("POST", path[1])
				}
				return
			}
		}
		add("POST", raw)
	}
	for _, tag := range nativeFormRe.FindAllString(expanded, -1) {
		if m := nativeActionRe.FindStringSubmatch(tag); m != nil {
			addAction(m)
		}
	}
	for _, m := range submitActionRe.FindAllStringSubmatch(expanded, -1) {
		addAction(m)
	}
	for _, m := range shellActionOpenRe.FindAllStringSubmatch(expanded, -1) {
		val := m[1]
		if val == "" {
			val = m[2]
		}
		add("POST", val)
	}
	sort.Strings(out)
	return out
}

func TestTemplateWriteTargetsIncludeNativeActionBranches(t *testing.T) {
	targets := extractTemplateWriteTargets(`<form data-write method="post" action='{{safeURL(isNew ? "/api/items/create" : "/api/items/update")}}' data-write-target="result" data-write-swap="innerHTML">
        <button type="submit" formaction="/api/items/preview" data-write-target="result" data-write-swap="innerHTML"></button></form>
        <form method="get" action="/admin/items"></form>`)
	if got := strings.Join(targets, ", "); got != "POST /api/items/create, POST /api/items/preview, POST /api/items/update" {
		t.Fatalf("未完整识别原生表单与独立按钮的写入口：%s", got)
	}
}
