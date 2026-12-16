package builder

import (
	_ "embed"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"unicode/utf8"

	"go_wp/pkg/builder/core"
	jet "go_wp/pkg/view/engine"
)

const (
	defaultMobileToolbarItems = "home,shop,cart,account"

	// MobileToolbarNoBuiltins 表示明确关闭全部内置底栏按钮（仅展示自定义项）。
	MobileToolbarNoBuiltins = "none"

	// MobileToolbarMaxItems 限制手机底部栏展示总项数，保证 320px/375px 视口下每个按钮满足触控热区。
	MobileToolbarMaxItems = 6

	// MobileToolbarMaxCustom 限制用户可追加的自定义入口条数。
	MobileToolbarMaxCustom = 4
)

// MobileToolbarBuiltinDef 描述移动端底部栏的内置可选入口定义。
type MobileToolbarBuiltinDef struct {
	Key       string
	Path      string
	Icon      string
	TextKey   string
	Fallback  string
	DefaultOn bool
	isCart    bool
}

var mobileToolbarCatalog = []MobileToolbarBuiltinDef{
	{Key: "home", Path: "/", Icon: "house", TextKey: "mbNavHome", Fallback: "首页", DefaultOn: true},
	{Key: "shop", Path: "/shop", Icon: "store", TextKey: "mbNavShop", Fallback: "商店", DefaultOn: true},
	{Key: "cart", Path: "/cart", Icon: "shopping-bag", TextKey: "mbNavCart", Fallback: "购物车", DefaultOn: true, isCart: true},
	{Key: "account", Path: "/account", Icon: "user", TextKey: "mbNavAccount", Fallback: "我的", DefaultOn: true},
	{Key: "articles", Path: "/articles", Icon: "file-text", TextKey: "mbNavBlog", Fallback: "文章"},
	{Key: "orders", Path: "/orders", Icon: "clipboard-list", TextKey: "mbNavOrders", Fallback: "订单"},
	{Key: "search", Path: "/search", Icon: "search", TextKey: "mbNavSearch", Fallback: "搜索"},
}

var mobileToolbarSpecByKey = func() map[string]MobileToolbarBuiltinDef {
	m := make(map[string]MobileToolbarBuiltinDef, len(mobileToolbarCatalog))
	for _, spec := range mobileToolbarCatalog {
		m[spec.Key] = spec
	}
	return m
}()

var mobileToolbarCustomIcons = []string{
	"star",
	"sparkles",
	"tag",
	"gift",
	"message-circle",
	"phone",
	"compass",
	"flame",
	"heart",
	"bookmark",
	"link",
	"globe",
	"shield-check",
	"truck",
}

// MobileToolbarBuiltins 返回全部可选内置底栏入口清单（副本）。
func MobileToolbarBuiltins() []MobileToolbarBuiltinDef {
	out := make([]MobileToolbarBuiltinDef, len(mobileToolbarCatalog))
	copy(out, mobileToolbarCatalog)
	return out
}

// MobileToolbarCustomIcons 返回自定义底栏菜单支持的内置图标名清单。
func MobileToolbarCustomIcons() []string {
	out := make([]string, len(mobileToolbarCustomIcons))
	copy(out, mobileToolbarCustomIcons)
	return out
}

// MobileToolbarItemKeys 解析已启用的内置菜单 key 切片；空串返回默认 4 项，"none" 返回空切片。
func MobileToolbarItemKeys(raw string) []string {
	specs, err := parseMobileToolbarBuiltins(raw)
	if err != nil {
		return []string{"home", "shop", "cart", "account"}
	}
	out := make([]string, len(specs))
	for i, s := range specs {
		out[i] = s.Key
	}
	return out
}

func validateMobileToolbar(mt ThemeMobileToolbar) error {
	switch strings.TrimSpace(mt.Enabled) {
	case "", "off", "mobile", "tablet":
	default:
		return fmt.Errorf("主题设置 移动端底部栏显示 模式值非法: %q", mt.Enabled)
	}
	switch strings.TrimSpace(mt.AutoHide) {
	case "", "on", "off":
	default:
		return fmt.Errorf("主题设置 移动端底部栏下滑隐藏 模式值非法: %q", mt.AutoHide)
	}
	switch strings.TrimSpace(mt.ShowLabels) {
	case "", "on", "off":
	default:
		return fmt.Errorf("主题设置 移动端底部栏标签 模式值非法: %q", mt.ShowLabels)
	}
	switch strings.TrimSpace(mt.Scheme) {
	case "", "light", "dark":
	default:
		return fmt.Errorf("主题设置 移动端底部栏配色 风格值非法: %q", mt.Scheme)
	}
	switch strings.TrimSpace(mt.ThemeToggle) {
	case "", "on", "off":
	default:
		return fmt.Errorf("主题设置 移动端底部栏亮暗切换 值非法: %q", mt.ThemeToggle)
	}
	builtins, err := parseMobileToolbarBuiltins(mt.Items)
	if err != nil {
		return err
	}
	if len(mt.Custom) > MobileToolbarMaxCustom {
		return fmt.Errorf("主题设置 移动端底部栏自定义按钮 最多 %d 项，实际 %d 项", MobileToolbarMaxCustom, len(mt.Custom))
	}
	for i, c := range mt.Custom {
		label := strings.TrimSpace(c.Label)
		rawURL := strings.TrimSpace(c.URL)
		icon := strings.TrimSpace(c.Icon)
		if label == "" || utf8.RuneCountInString(label) > 20 {
			return fmt.Errorf("主题设置 移动端底部栏第 %d 个自定义项名称需 1-20 字符: %q", i+1, c.Label)
		}
		if !isSafeMobileToolbarURL(rawURL) {
			return fmt.Errorf("主题设置 移动端底部栏第 %d 个自定义项链接非法: %q", i+1, c.URL)
		}
		if icon != "" {
			if _, ok := core.IconSVGClass(icon, ""); !ok {
				return fmt.Errorf("主题设置 移动端底部栏第 %d 个自定义项图标不存在: %q", i+1, c.Icon)
			}
		}
	}
	total := len(builtins) + len(mt.Custom)
	if strings.TrimSpace(mt.ThemeToggle) == "on" {
		total++
	}
	if total == 0 || total > MobileToolbarMaxItems {
		return fmt.Errorf("主题设置 移动端底部栏显示项总数为 %d，需在 1-%d 之间", total, MobileToolbarMaxItems)
	}
	return nil
}

func parseMobileToolbarBuiltins(raw string) ([]MobileToolbarBuiltinDef, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		trimmed = defaultMobileToolbarItems
	}
	if strings.EqualFold(trimmed, MobileToolbarNoBuiltins) {
		return nil, nil
	}
	parts := strings.Split(trimmed, ",")
	seen := make(map[string]bool, len(parts))
	out := make([]MobileToolbarBuiltinDef, 0, len(parts))
	for _, part := range parts {
		k := strings.TrimSpace(part)
		if k == "" {
			continue
		}
		if strings.EqualFold(k, MobileToolbarNoBuiltins) {
			continue
		}
		spec, ok := mobileToolbarSpecByKey[k]
		if !ok {
			return nil, fmt.Errorf("主题设置 移动端底部栏按钮 值非法: %q", raw)
		}
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, spec)
	}
	return out, nil
}

func isSafeMobileToolbarURL(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > 256 || strings.ContainsAny(s, "\r\n\x00") {
		return false
	}
	if strings.HasPrefix(s, "/") {
		return !strings.HasPrefix(s, "//")
	}
	if strings.HasPrefix(s, "#") && len(s) > 1 {
		return true
	}
	lower := strings.ToLower(s)
	return strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "mailto:") ||
		strings.HasPrefix(lower, "tel:")
}

// MobileToolbarMode 返回移动端底部栏的启用断点（"" 表示未启用）。
func (t *ThemeSettings) MobileToolbarMode() string {
	if t == nil {
		return ""
	}
	switch strings.TrimSpace(t.MobileToolbar.Enabled) {
	case "mobile", "tablet":
		return strings.TrimSpace(t.MobileToolbar.Enabled)
	default:
		return ""
	}
}

// MobileToolbarAutoHide 返回移动端底部栏是否在页面向下滚动时自动隐藏（默认开启）。
func (t *ThemeSettings) MobileToolbarAutoHide() bool {
	if t == nil {
		return true
	}
	return strings.TrimSpace(t.MobileToolbar.AutoHide) != "off"
}

type mobileToolbarItemView struct {
	Key       string
	Href      string
	Label     string
	IconInner string
	IsCart    bool
	Active    bool
}

type mobileToolbarView struct {
	Breakpoint     string
	Scheme         string
	ShowLabels     bool
	AutoHide       bool
	ThemeToggle    bool
	ToggleLabel    string
	AriaLabel      string
	ProjectID      string
	CartSummaryURL string
	Items          []mobileToolbarItemView
}

var (
	mobileToolbarTplOnce sync.Once
	mobileToolbarTpl     *jet.Template
)

func mobileToolbarTemplate() *jet.Template {
	mobileToolbarTplOnce.Do(func() {
		loader := jet.NewInMemLoader()
		loader.Set("mobile_toolbar", mobileToolbarJetSrc)
		t, err := jet.NewSet(loader).GetTemplate("mobile_toolbar")
		if err != nil {
			panic(fmt.Sprintf("加载 mobile_toolbar.jet 失败: %v", err))
		}
		mobileToolbarTpl = t
	})
	return mobileToolbarTpl
}

//go:embed mobile_toolbar.jet
var mobileToolbarJetSrc string

//go:embed mobile_toolbar.css
var mobileToolbarCSSSrc string

//go:embed mobile_toolbar.js
var mobileToolbarJSSrc string

func compileMobileToolbar(cfg *compileConfig, ctx *core.RenderContext, features *core.FeatureSet) (htmlOut, cssOut, jsOut string, bodyClasses []string, err error) {
	if cfg == nil || cfg.canvasSlotFrames || cfg.theme == nil {
		return "", "", "", nil, nil
	}
	mode := cfg.theme.MobileToolbarMode()
	if mode == "" {
		return "", "", "", nil, nil
	}
	if err := validateMobileToolbar(cfg.theme.MobileToolbar); err != nil {
		return "", "", "", nil, err
	}
	specs, err := parseMobileToolbarBuiltins(cfg.theme.MobileToolbar.Items)
	if err != nil {
		return "", "", "", nil, err
	}
	scheme := strings.TrimSpace(cfg.theme.MobileToolbar.Scheme)
	if scheme != "dark" {
		scheme = "light"
	}
	showLabels := strings.TrimSpace(cfg.theme.MobileToolbar.ShowLabels) != "off"
	autoHide := cfg.theme.MobileToolbarAutoHide()

	projectID := strings.TrimSpace(cfg.projectID)
	cartSummaryURL := "/api/site/cart"
	if projectID != "" {
		q := url.Values{}
		q.Set("projectId", projectID)
		if l := strings.TrimSpace(ctx.Lang); l != "" {
			q.Set("lang", l)
		}
		cartSummaryURL += "?" + q.Encode()
	}

	currentNorm := normalizeToolbarRoutePath(cfg.currentPath)
	items := make([]mobileToolbarItemView, 0, len(specs)+len(cfg.theme.MobileToolbar.Custom))
	hasCart := false
	for _, spec := range specs {
		href := ctx.ResolveSiteLink(spec.Path)
		iconInner, _ := core.IconInner(spec.Icon)
		active := normalizeToolbarRoutePath(spec.Path) == currentNorm || normalizeToolbarRoutePath(href) == currentNorm
		if spec.isCart {
			hasCart = true
		}
		items = append(items, mobileToolbarItemView{
			Key:       spec.Key,
			Href:      href,
			Label:     ctx.Text(spec.TextKey, spec.Fallback),
			IconInner: iconInner,
			IsCart:    spec.isCart,
			Active:    active,
		})
	}
	for i, c := range cfg.theme.MobileToolbar.Custom {
		rawURL := strings.TrimSpace(c.URL)
		href := rawURL
		active := false
		if strings.HasPrefix(rawURL, "/") {
			href = ctx.ResolveSiteLink(rawURL)
			active = normalizeToolbarRoutePath(rawURL) == currentNorm || normalizeToolbarRoutePath(href) == currentNorm
		}
		icon := strings.TrimSpace(c.Icon)
		if icon == "" {
			icon = "link"
		}
		iconInner, ok := core.IconInner(icon)
		if !ok {
			iconInner, _ = core.IconInner("link")
		}
		items = append(items, mobileToolbarItemView{
			Key:       fmt.Sprintf("custom-%d", i+1),
			Href:      href,
			Label:     strings.TrimSpace(c.Label),
			IconInner: iconInner,
			Active:    active,
		})
	}
	if hasCart && projectID != "" && features != nil {
		features.UseAttr("data-site-cart")
		// 购物车角标同时消费 data-site-read，同页没有其他读组件时也必须注入 site-data.js。
		features.UseAttr("data-site-read")
	}

	var sb strings.Builder
	v := mobileToolbarView{
		Breakpoint:     mode,
		Scheme:         scheme,
		ShowLabels:     showLabels,
		AutoHide:       autoHide,
		ThemeToggle:    strings.TrimSpace(cfg.theme.MobileToolbar.ThemeToggle) == "on",
		ToggleLabel:    ctx.Text("themeSwitch", "切换亮暗主题"),
		AriaLabel:      ctx.Text("mbNavAria", "底部快捷导航"),
		ProjectID:      projectID,
		CartSummaryURL: cartSummaryURL,
		Items:          items,
	}
	if err := mobileToolbarTemplate().Execute(&sb, nil, v); err != nil {
		return "", "", "", nil, fmt.Errorf("渲染 mobile_toolbar.jet 失败: %w", err)
	}
	bodyCls := []string{"sky-has-mobile-bar"}
	if mode == "tablet" {
		bodyCls = append(bodyCls, "sky-has-mobile-bar--tablet")
	}
	if autoHide {
		bodyCls = append(bodyCls, "sky-has-mobile-bar--autohide")
	}
	if autoHide || strings.TrimSpace(cfg.theme.MobileToolbar.ThemeToggle) == "on" {
		jsOut = mobileToolbarJSSrc
	}
	return sb.String(), mobileToolbarCSSSrc, jsOut, bodyCls, nil
}

func normalizeToolbarRoutePath(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if u, err := url.Parse(s); err == nil && u.Path != "" {
		s = u.Path
	}
	s = strings.TrimSuffix(s, "/")
	if s == "" || s == "/index" || s == "/index.html" {
		return "/"
	}
	return s
}
