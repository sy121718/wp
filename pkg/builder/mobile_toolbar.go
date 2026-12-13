package builder

import (
	_ "embed"
	"fmt"
	"net/url"
	"strings"
	"sync"

	"go_wp/pkg/builder/core"
	jet "go_wp/pkg/view/engine"
)

const defaultMobileToolbarItems = "home,shop,cart,account"

type mobileToolbarItemSpec struct {
	Key      string
	Path     string
	Icon     string
	TextKey  string
	Fallback string
	IsCart   bool
}

var mobileToolbarCatalog = []mobileToolbarItemSpec{
	{Key: "home", Path: "/", Icon: "house", TextKey: "mbNavHome", Fallback: "首页"},
	{Key: "shop", Path: "/shop", Icon: "store", TextKey: "mbNavShop", Fallback: "商店"},
	{Key: "articles", Path: "/articles", Icon: "file-text", TextKey: "mbNavBlog", Fallback: "文章"},
	{Key: "cart", Path: "/cart", Icon: "shopping-bag", TextKey: "mbNavCart", Fallback: "购物车", IsCart: true},
	{Key: "orders", Path: "/orders", Icon: "clipboard-list", TextKey: "mbNavOrders", Fallback: "订单"},
	{Key: "account", Path: "/account", Icon: "user", TextKey: "mbNavAccount", Fallback: "我的"},
	{Key: "search", Path: "/search", Icon: "search", TextKey: "mbNavSearch", Fallback: "搜索"},
}

var mobileToolbarSpecByKey = func() map[string]mobileToolbarItemSpec {
	m := make(map[string]mobileToolbarItemSpec, len(mobileToolbarCatalog))
	for _, spec := range mobileToolbarCatalog {
		m[spec.Key] = spec
	}
	return m
}()

func validateMobileToolbar(mt ThemeMobileToolbar) error {
	switch strings.TrimSpace(mt.Enabled) {
	case "", "off", "mobile", "tablet":
	default:
		return fmt.Errorf("主题设置 移动端底部栏显示 模式值非法: %q", mt.Enabled)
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
	if _, err := parseMobileToolbarItems(mt.Items); err != nil {
		return err
	}
	return nil
}

func parseMobileToolbarItems(raw string) ([]mobileToolbarItemSpec, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		trimmed = defaultMobileToolbarItems
	}
	parts := strings.Split(trimmed, ",")
	seen := make(map[string]bool, len(parts))
	out := make([]mobileToolbarItemSpec, 0, len(parts))
	for _, part := range parts {
		k := strings.TrimSpace(part)
		if k == "" {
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
	if len(out) == 0 || len(out) > 5 {
		return nil, fmt.Errorf("主题设置 移动端底部栏按钮 值非法: %q", raw)
	}
	return out, nil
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

func compileMobileToolbar(cfg *compileConfig, ctx *core.RenderContext, features *core.FeatureSet) (htmlOut, cssOut string, bodyClasses []string, err error) {
	if cfg == nil || cfg.canvasSlotFrames || cfg.theme == nil {
		return "", "", nil, nil
	}
	mode := cfg.theme.MobileToolbarMode()
	if mode == "" {
		return "", "", nil, nil
	}
	specs, err := parseMobileToolbarItems(cfg.theme.MobileToolbar.Items)
	if err != nil {
		return "", "", nil, err
	}
	scheme := strings.TrimSpace(cfg.theme.MobileToolbar.Scheme)
	if scheme != "dark" {
		scheme = "light"
	}
	showLabels := strings.TrimSpace(cfg.theme.MobileToolbar.ShowLabels) != "off"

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
	items := make([]mobileToolbarItemView, 0, len(specs))
	hasCart := false
	for _, spec := range specs {
		href := ctx.ResolveSiteLink(spec.Path)
		iconInner, _ := core.IconInner(spec.Icon)
		active := normalizeToolbarRoutePath(spec.Path) == currentNorm || normalizeToolbarRoutePath(href) == currentNorm
		if spec.IsCart {
			hasCart = true
		}
		items = append(items, mobileToolbarItemView{
			Key:       spec.Key,
			Href:      href,
			Label:     ctx.Text(spec.TextKey, spec.Fallback),
			IconInner: iconInner,
			IsCart:    spec.IsCart,
			Active:    active,
		})
	}
	if hasCart && projectID != "" && features != nil {
		features.UseAttr("data-site-cart")
	}

	var sb strings.Builder
	v := mobileToolbarView{
		Breakpoint:     mode,
		Scheme:         scheme,
		ShowLabels:     showLabels,
		AriaLabel:      ctx.Text("mbNavAria", "底部快捷导航"),
		ProjectID:      projectID,
		CartSummaryURL: cartSummaryURL,
		Items:          items,
	}
	if err := mobileToolbarTemplate().Execute(&sb, nil, v); err != nil {
		return "", "", nil, fmt.Errorf("渲染 mobile_toolbar.jet 失败: %w", err)
	}
	bodyCls := []string{"sky-has-mobile-bar"}
	if mode == "tablet" {
		bodyCls = append(bodyCls, "sky-has-mobile-bar--tablet")
	}
	return sb.String(), mobileToolbarCSSSrc, bodyCls, nil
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
