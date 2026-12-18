package view

import (
	"net/http"
	"net/url"
	"strings"

	"go_wp/pkg/csp"
	"go_wp/pkg/facing"
	"go_wp/pkg/i18n"
	"go_wp/pkg/jsonx"
	"go_wp/pkg/pagination"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
	"go_wp/pkg/web/reqparams"
)

// 后台页面渲染的公共事实在这里装配一次；应用只在装配期把请求事实的来源注入。
//
// 这里不读库、不取词、不派生展示状态：它只把中间件已经算好的权限 / 菜单 /
// CSRF 事实原样放进渲染数据。此前这些实现放在 internal/adminui，pkg 无法引用，
// 页面渲染因此分裂成两套入口；合并到这里后只有一套。

const (
	// PermSetKey / ButtonsKey / NavTreeKey 是应用中间件写入请求上下文的键名。
	// 值必须与中间件一致，否则页面权限集会恒为空 map（静默失效）。
	PermSetKey = "perm_set"
	ButtonsKey = "button_set"
	NavTreeKey = "nav_tree"

	// 会话身份事实：会话中间件写入，页面渲染只读，用于顶栏用户菜单。
	UserNameKey        = "username"
	UserDisplayNameKey = "user_name"
	UserEmailKey       = "user_email"
	UserAvatarKey      = "user_avatar"

	SidebarCookiePinned = "sidebar_pinned"
)

// CurrentUser 是顶栏展示所需的当前登录人事实；缺失字段按空串渲染。
type CurrentUser struct {
	Username string
	Name     string
	Email    string
	Avatar   string
}

// AdminNavNode 是导航原始事实：只带渲染所需字段，不做激活 / 展开 / 首链接派生。
type AdminNavNode struct {
	ID       uint64
	Title    string
	TitleKey string
	Path     string
	Icon     string
	Hidden   bool
	Children []AdminNavNode
}

// AdminPort 是应用在装配期注入的请求事实来源。
//
// 每个字段只回答一件事；缺失时页面照常渲染，只是对应的事实为空
// （权限按钮不可见、菜单为空），不会编造或回落到放行。
type AdminPort struct {
	// CSRFToken 返回本请求可用的 CSRF token；失败返回空串。
	CSRFToken func(c *web.Ctx) string
	// NavTree 返回本次请求已授权的菜单原始树。
	NavTree func(c *web.Ctx) []AdminNavNode
	// AssetVersion 返回静态资产构建版本号（模板拼接 ?v= 查询串）。
	AssetVersion func() string
	// CanAccess 返回当前请求用户是否对指定 (path, method) 具备权限；未装配时 fail-closed 返回 false。
	CanAccess func(c *web.Ctx, path, method string) bool
}

var adminPort AdminPort

// SetAdminPort 在路由装配处登记页面的请求事实来源。只允许装配一次。
func SetAdminPort(p AdminPort) { adminPort = p }

// CanAccess 判定当前请求用户是否可访问站内指定路径；method 可省略（默认 GET），支持 GET/POST/PUT/PATCH/DELETE。
func CanAccess(c *web.Ctx, rawURL string, method ...string) bool {
	raw := strings.Trim(rawURL, " ")
	if raw == "" {
		return false
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f || r == '\\' {
			return false
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "" || u.Host != "" || !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(u.Path, "//") {
		return false
	}
	act := http.MethodGet
	if len(method) > 0 && strings.TrimSpace(method[0]) != "" {
		act = strings.ToUpper(strings.TrimSpace(method[0]))
	}
	switch act {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
	default:
		return false
	}
	if c == nil || adminPort.CanAccess == nil {
		return false
	}
	return adminPort.CanAccess(c, u.Path, act)
}

// AssetVersion 返回静态资产构建版本号；未装配端口时返回空串。
func AssetVersion() string {
	if adminPort.AssetVersion == nil {
		return ""
	}
	return adminPort.AssetVersion()
}

// CSRF 返回本请求的 CSRF token；未装配端口时返回空串（模板输出空值，不报错）。
func CSRF(c *web.Ctx) string {
	if adminPort.CSRFToken == nil {
		return ""
	}
	return adminPort.CSRFToken(c)
}

// Facts 是「先算数据、再渲染」的处理器需要的那几项请求事实。
type Facts struct {
	CSRFToken    string
	T            func(key, fallback string) string
	PermSet      map[string]bool
	Buttons      map[string]bool
	LangRedirect string
	RequestPath  string
}

// PageFacts 返回本次请求的取词函数、CSRF 与权限集合。
func PageFacts(c *web.Ctx) Facts {
	f := Facts{
		T:            ScopeTranslate(c),
		CSRFToken:    CSRF(c),
		PermSet:      map[string]bool{},
		Buttons:      map[string]bool{},
		LangRedirect: ScopeLangRedirect(c),
		RequestPath:  ScopeRequestURI(c),
	}
	if v, ok := c.Get(PermSetKey); ok {
		if m, ok := v.(map[string]bool); ok {
			f.PermSet = m
		}
	}
	if v, ok := c.Get(ButtonsKey); ok {
		if m, ok := v.(map[string]bool); ok {
			f.Buttons = m
		}
	}
	return f
}

// PrepareFragment 只注入片段渲染所需的请求事实（取词、CSRF、CSP nonce、资产版本与权限集），
// 跳过整页壳才会用到的侧栏导航树、命令面板 JSON 与顶栏当前用户事实。
func PrepareFragment(c *web.Ctx, data map[string]any) map[string]any {
	if data == nil {
		data = map[string]any{}
	}
	data = InjectScope(c, data)
	data["csrf_token"] = CSRF(c)
	data["csp_nonce"] = requestCSPNonce(c)
	if v, ok := data["jsVer"]; !ok || v == "" || v == nil {
		if ver := AssetVersion(); ver != "" {
			data["jsVer"] = ver
		}
	}

	set := map[string]bool{}
	if v, ok := c.Get(PermSetKey); ok {
		if m, ok := v.(map[string]bool); ok {
			set = m
		}
	}
	data["PermSet"] = set

	buttons := map[string]bool{}
	if v, ok := c.Get(ButtonsKey); ok {
		if m, ok := v.(map[string]bool); ok {
			buttons = m
		}
	}
	data["Buttons"] = buttons
	if _, ok := data["canAccess"]; !ok {
		data["canAccess"] = func(rawURL string, method ...string) bool { return CanAccess(c, rawURL, method...) }
	}
	return data
}

// PreparePage 把请求级公共事实注入整页渲染数据（在片段公共事实基础上追加侧栏与用户信息）。
func PreparePage(c *web.Ctx, data map[string]any) map[string]any {
	data = PrepareFragment(c, data)

	// 导航事实的类型属于引擎适配层：根包只把投影结果原样交给模板。
	tree := adminNavTree(c)
	data["NavItems"] = ScopeNavItems(tree)
	data["NavItemsJSON"] = adminCommandJSON(tree)
	if c.Request() != nil && c.Request().URL != nil {
		data["NavCurrentPath"] = c.Request().URL.Path
	} else {
		data["NavCurrentPath"] = ""
	}

	data["SidebarPinned"] = sidebarPinned(c)
	data["CurrentUser"] = currentUser(c)
	return data
}

// currentUser 只搬会话中间件已经写入的身份事实，不查库、不取词。
func currentUser(c *web.Ctx) CurrentUser {
	return CurrentUser{
		Username: contextString(c, UserNameKey),
		Name:     contextString(c, UserDisplayNameKey),
		Email:    contextString(c, UserEmailKey),
		Avatar:   contextString(c, UserAvatarKey),
	}
}

func contextString(c *web.Ctx, key string) string {
	v, ok := c.Get(key)
	if !ok {
		return ""
	}
	s, _ := v.(string)
	return s
}

// PrepareBare 只注入取词作用域（不带权限、菜单与侧栏事实），供独立片段使用。
func PrepareBare(c *web.Ctx, data map[string]any) map[string]any {
	out := InjectScope(c, data)
	if out != nil {
		out["csp_nonce"] = requestCSPNonce(c)
		if v, ok := out["jsVer"]; !ok || v == "" || v == nil {
			if ver := AssetVersion(); ver != "" {
				out["jsVer"] = ver
			}
		}
	}
	return out
}

// requestCSPNonce 读取安全头中间件写入请求 context 的 CSP nonce。
func requestCSPNonce(c *web.Ctx) string {
	if c == nil {
		return ""
	}
	return csp.Nonce(c.Request().Context())
}

// ViewMap 把视图对象投影成渲染数据。
func ViewMap(v any) map[string]any {
	return MapOf(v)
}

// RenderPage 是整页渲染的统一入口：视图结果的状态与 no-store 语义在这里生效。
func RenderPage(c *web.Ctx, tpl string, data any) {
	status := http.StatusOK
	if r, ok := data.(Result); ok {
		if s := r.PageStatus(); s > 0 {
			status = s
		}
		if r.PageNoStore() {
			c.SetHeader("Cache-Control", "no-store")
		}
	}
	c.HTML(status, tpl, prepareView(c, data))
}

// RenderBare 渲染不带页面壳的独立视图。
func RenderBare(c *web.Ctx, tpl string, data any) {
	c.HTML(http.StatusOK, tpl, PrepareBare(c, ViewMap(data)))
}

// RenderFragment 是 HTML 片段的唯一渲染入口：取词、CSRF 与权限事实统一注入，跳过整页导航与用户信息。
func RenderFragment(c *web.Ctx, tpl string, data any) {
	c.HTML(http.StatusOK, tpl, prepareFragmentView(c, data))
}

// RenderFragmentStatus 是明确失败片段的渲染入口：状态码由调用方给出（4xx），
// 数据仍是业务事实、由模板取词。它与 RenderFragment 共用同一份片段请求事实注入，
// 区别只在状态码 —— c.Status 会被随后的 c.HTML(200) 覆盖，必须在这里给。
func RenderFragmentStatus(c *web.Ctx, status int, tpl string, data any) {
	c.HTML(status, tpl, prepareFragmentView(c, data))
}

// RenderFailure 只传失败事实给 Jet；错误模板不依赖登录态、菜单或业务查询。
func RenderFailure(c *web.Ctx, status int, scene string, err error) {
	if c.Written() {
		return
	}
	AttachScope(c)
	data := ScopeFailureData(status, ScopeFactOf(c, scene, err), err)
	c.SetHeader("Cache-Control", "no-store")
	tpl := "admin/errors/page.html"
	if IsFragment(c) {
		tpl = "admin/errors/failure.html"
	}
	c.HTML(status, tpl, data)
	if !c.Written() {
		// 错误模板自身失败：不递归、不改回 JSON；浏览器基座负责空响应的通用反馈。
		c.SetHeader("Content-Type", "text/html; charset=utf-8")
		c.WriteHeader(http.StatusInternalServerError)
	}
}

func prepareView(c *web.Ctx, data any) map[string]any {
	out := PreparePage(c, ViewMap(data))
	AttachPagination(out, data)
	return out
}

func prepareFragmentView(c *web.Ctx, data any) map[string]any {
	out := PrepareFragment(c, ViewMap(data))
	AttachPagination(out, data)
	return out
}

// PrepareResult 供 pkg/web 底座视图渲染钩子在写出前合并 Assign 数据、投影结构体并注入请求事实。
func PrepareResult(c *web.Ctx, bare bool, assigned web.Data, data any) (int, any) {
	status := http.StatusOK
	if r, ok := data.(Result); ok {
		if s := r.PageStatus(); s > 0 {
			status = s
		}
		if r.PageNoStore() && c != nil {
			c.SetHeader("Cache-Control", "no-store")
		}
	}
	if c != nil {
		AttachScope(c)
	}
	merged := make(map[string]any, len(assigned)+8)
	for k, v := range assigned {
		merged[k] = v
	}
	if data != nil {
		for k, v := range ViewMap(data) {
			merged[k] = v
		}
	}
	if bare {
		return status, PrepareBare(c, merged)
	}
	var out map[string]any
	if IsFragment(c) {
		out = PrepareFragment(c, merged)
	} else {
		out = PreparePage(c, merged)
	}
	AttachPagination(out, data)
	return status, out
}

// InstallOnRouter 在路由器装配期一次性接入共享错误出口、成功提示组件、视图上下文注入与 JSON 信封。
func InstallOnRouter(r *web.Router) {
	if r == nil {
		return
	}
	r.SetErrorHandler(FailScene)
	successWriter := NewSuccessWriter()
	r.SetSuccessHandler(func(c *web.Ctx, key, fallback string, args ...string) {
		if c == nil || c.Written() || c.GetBool(ctxSuccessWritten) {
			return
		}
		c.Set(ctxSuccessWritten, true)
		c.SetHeader("Cache-Control", "no-store")
		successWriter(c, SuccessFact{Key: key, Fallback: fallback, Args: args})
		if !c.Written() && len(c.Errors()) > 0 {
			errs := c.Errors()
			FailScene(c, "template", errs[len(errs)-1])
		}
	})
	r.SetViewPreparer(PrepareResult)
	r.SetJSONResponder(func(c *web.Ctx, status int, message string, data any) error {
		if status == http.StatusOK && message == "" {
			response.Success(c, data)
			return nil
		}
		if status == http.StatusOK {
			response.SuccessWithMessage(c, message, data)
			return nil
		}
		response.JSONWithMessage(c, status, message, data)
		return nil
	})
}

func adminNavTree(c *web.Ctx) []AdminNavNode {
	if adminPort.NavTree != nil {
		return adminPort.NavTree(c)
	}
	if v, ok := c.Get(NavTreeKey); ok {
		if tree, ok := v.([]AdminNavNode); ok {
			return tree
		}
	}
	return nil
}

// AdminNavNodeFrom 是应用把自有菜单树转成渲染事实的最小入口。
//
// 它让「没有装配 AdminPort 的测试与轻量装配」也能直接交出导航事实；
// 转换本身不读库、不取词，只做字段搬移。
func AdminNavNodeFrom(id uint64, title, titleKey, path, icon string, hidden bool, children []AdminNavNode) AdminNavNode {
	return AdminNavNode{
		ID: id, Title: title, TitleKey: titleKey, Path: path, Icon: icon,
		Hidden: hidden, Children: children,
	}
}

func sidebarPinned(c *web.Ctx) bool {
	if c.Request() == nil {
		return false
	}
	v, _ := c.Cookie(SidebarCookiePinned)
	return v == "1"
}

// ErrFact 是页面侧使用的错误事实形状。
type ErrFact = facing.Fact

// PageErrorFact 返回本次请求的错误事实（直连请求级取词作用域）。
func PageErrorFact(c *web.Ctx, scene string, err error) ErrFact {
	return ScopeFactOf(c, scene, err)
}

// PageErrorFactQuiet 返回错误事实，但不按场景记日志。
func PageErrorFactQuiet(_ *web.Ctx, _ string, err error) ErrFact {
	if err == nil {
		return ErrFact{}
	}
	if fact, ok := facing.FactOf(err); ok {
		return fact
	}
	return FailureKey()
}

// ErrorFactText 按请求语言取词后返回错误文案。
func ErrorFactText(c *web.Ctx, fact ErrFact) string {
	if fact.Key == "" {
		return ""
	}
	return ScopeTranslate(c)(fact.Key, fact.Fallback)
}

// InternalErrorFact 返回归口错误事实。
func InternalErrorFact() ErrFact { return FailureKey() }

// FailureKey 是归口错误事实（key + 兜底）；词条与兜底来自渲染作用域端口。
func FailureKey() ErrFact {
	return ErrFact{Key: ScopeInternalKey(), Fallback: ScopeInternalFallback()}
}

// InternalMsg 是归口错误消息事实，供页面侧拼装受控提示。
func InternalMsg() facing.Msg {
	k := FailureKey()
	return facing.Msg{Key: k.Key, Fallback: k.Fallback}
}

// AttachPaginationFacts 把计算好的分页事实放进渲染数据；
// path 非空时按筛选条件重建基础链接。
func AttachPaginationFacts(data map[string]any, path string, filters map[string]string, p pagination.Page) map[string]any {
	if data == nil {
		return data
	}
	if path != "" {
		p.Base = reqparams.FilterBaseURL(path, filters)
	}
	data[paginationKey] = p
	return data
}

// AttachPaginationView 把分页事实写回视图对象的分页字段；写不上返回 false。
func AttachPaginationView(viewResult any, path string, filters map[string]string, p pagination.Page) bool {
	if viewResult == nil {
		return false
	}
	if path != "" {
		p.Base = reqparams.FilterBaseURL(path, filters)
	}
	return AttachPage(viewResult, p)
}

// AttachPaginationViewValues 支持将多值 url.Values 筛选参数拼进分页基址并写回视图对象。
func AttachPaginationViewValues(viewResult any, path string, filters url.Values, p pagination.Page) bool {
	if viewResult == nil {
		return false
	}
	if path != "" {
		p.Base = reqparams.FilterBaseURLValues(path, filters)
	}
	return AttachPage(viewResult, p)
}

// SuccessTemplate 是唯一共享的成功提示组件（只输出一条消息，不解释业务 data）。
const SuccessTemplate = "admin/partials/write_success.html"

// NewSuccessWriter 返回统一成功出口：默认「操作成功」，自定义消息只消费明确消息事实。
//
// 它不接模板名、业务 data、实体 ID、HTML、URL 或导航配置；
// 成功后刷新 / 关闭 / 导航由发起页面声明、共享前端基座执行。
func NewSuccessWriter() SuccessWriter {
	return func(c *web.Ctx, fact SuccessFact) {
		if c == nil {
			return
		}
		AttachScope(c)
		c.SetHeader("Cache-Control", "no-store")
		c.HTML(http.StatusOK, SuccessTemplate, map[string]any{
			"HasSuccessMessage": fact.Key != "" || fact.Fallback != "",
			"SuccessKey":        fact.Key,
			"SuccessFallback":   fact.Fallback,
			"SuccessArgs":       fact.Args,
		})
	}
}

// WriteSuccess 兼容既有的直写调用点，统一走同一提示组件。
func WriteSuccess(c *web.Ctx) {
	SuccessWith(c, SuccessFact{})
}

type adminCommandItem struct {
	ID       uint64             `json:"id"`
	Title    string             `json:"title"`
	Zh       string             `json:"zh"`
	En       string             `json:"en"`
	Path     string             `json:"path"`
	Group    string             `json:"group,omitempty"`
	Children []adminCommandItem `json:"children,omitempty"`
}

func adminCommandJSON(nodes []AdminNavNode) string {
	var convert func([]AdminNavNode, string) []adminCommandItem
	convert = func(items []AdminNavNode, group string) []adminCommandItem {
		out := make([]adminCommandItem, 0, len(items))
		for _, n := range items {
			zh := n.Title
			en := n.Title
			if n.TitleKey != "" {
				zh = i18n.Translate(n.TitleKey, n.Title, "zh-CN")
				en = i18n.Translate(n.TitleKey, n.Title, "en-US")
			}
			if n.Path != "" {
				out = append(out, adminCommandItem{ID: n.ID, Title: zh, Zh: zh, En: en, Path: n.Path, Group: group})
				continue
			}
			if len(n.Children) > 0 {
				children := convert(n.Children, zh)
				out = append(out, adminCommandItem{ID: n.ID, Title: zh, Zh: zh, En: en, Group: group, Children: children})
			}
		}
		return out
	}
	raw, err := jsonx.Marshal(convert(nodes, ""))
	if err != nil {
		return "[]"
	}
	// 防止菜单标题里出现 </script> 提前闭合数据岛。
	return strings.ReplaceAll(strings.ReplaceAll(string(raw), "<", "\\u003c"), ">", "\\u003e")
}
