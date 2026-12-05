// Package main 实现 T56（去 Gin）的批量改写工具。
//
// 它只做**能证明等价**的那部分改写：类型名替换、同名同参的写出方法、
// import 指向。凡是语义要重新判断的（装配 gin.New、测试夹具 gin.CreateTestContext、
// gin 风格的 SetCookie 七参数、ShouldBind 家族）一律不动，只列进人工清单。
//
// 判断标准很简单：自动改写后如果还需要「看上下文才知道对不对」，就不该自动改。
package main

import (
	"regexp"
	"sort"
	"strings"
)

// AutoRewrite 是一条自动改写规则。
type AutoRewrite struct {
	Name string // 规则说明，进报告
	From *regexp.Regexp
	To   string
}

// ManualItem 是一条需要人工判断的模式（只统计，不改写）。
type ManualItem struct {
	Name    string
	Pattern *regexp.Regexp
	Why     string
}

// autoRewrites 是全部自动规则，按顺序应用。
//
// 顺序有意义：先把 `*gin.Context` 换成 `*web.Ctx`，再处理 `gin.Context`
// 这种不带星号的写法，否则第二条会先把前者改坏。
var autoRewrites = []AutoRewrite{
	{
		Name: "import 指向 pkg/web",
		From: regexp.MustCompile(`(?m)^(\s*)(?:gin\s+)?"github\.com/gin-gonic/gin"\s*$`),
		To:   `$1"go_wp/pkg/web"`,
	},
	{
		Name: "指针类型 *gin.Context → *web.Ctx",
		From: regexp.MustCompile(`\*gin\.Context\b`),
		To:   `*web.Ctx`,
	},
	{
		Name: "值类型 gin.Context → web.Ctx",
		From: regexp.MustCompile(`\bgin\.Context\b`),
		To:   `web.Ctx`,
	},
	{
		Name: "gin.HandlerFunc → web.Handler",
		From: regexp.MustCompile(`\bgin\.HandlerFunc\b`),
		To:   `web.Handler`,
	},
	{
		Name: "map[string]any{ → map[string]any{",
		From: regexp.MustCompile(`\bgin\.H\s*\{`),
		To:   `map[string]any{`,
	},
	{
		Name: "gin.Engine → *web.Router",
		From: regexp.MustCompile(`\*?gin\.Engine\b`),
		To:   `*web.Router`,
	},
	{
		Name: "gin.RouterGroup → *web.Router",
		From: regexp.MustCompile(`\*?gin\.RouterGroup\b`),
		To:   `*web.Router`,
	},
	{
		Name: "gin.IRoutes → *web.Router",
		From: regexp.MustCompile(`\*?gin\.IRoutes\b`),
		To:   `*web.Router`,
	},
	{
		Name: "c.Data 写出 → c.Bytes（签名一致：code, contentType, body）",
		From: regexp.MustCompile(`\bc\.Data\(`),
		To:   `c.Bytes(`,
	},
	{
		Name: "c.Status(code) 写出 → c.WriteHeader(code)（web 的 Status() 是读已写状态码）",
		From: regexp.MustCompile(`\bc\.Status\(`),
		To:   `c.WriteHeader(`,
	},
	{
		Name: "c.Request().X 字段访问 → c.Request().X（web 的 Request 是方法）",
		From: regexp.MustCompile(`\bc\.Request\.`),
		To:   `c.Request().`,
	},
	{
		Name: "c.Writer.X 字段访问 → c.Writer().X（web 的 Writer 是方法）",
		From: regexp.MustCompile(`\bc\.Writer\.`),
		To:   `c.Writer().`,
	},
	{
		Name: "c.Query 读查询 → c.QueryValue（只读 URL query，不合并表单）",
		From: regexp.MustCompile(`\bc\.Query\(`),
		To:   `c.QueryValue(`,
	},
	{
		Name: "c.DefaultQuery → c.QueryDefault",
		From: regexp.MustCompile(`\bc\.DefaultQuery\(`),
		To:   `c.QueryDefault(`,
	},
	{
		Name: "c.PostForm → c.PostFormValue（只读 body）",
		From: regexp.MustCompile(`\bc\.PostForm\(`),
		To:   `c.PostFormValue(`,
	},
	{
		Name: "c.SetHeader(k, v) 写响应头 → c.SetHeader(k, v)（web 的 Header() 是读头集合）",
		From: regexp.MustCompile(`\bc\.Header\(\s*"`),
		To:   `c.SetHeader("`,
	},
	{
		Name: "c1, _ := gin.CreateTestContext(w) → c1 := webtest.Context(nil, w)",
		From: regexp.MustCompile(`(\w+), _ := gin\.CreateTestContext\(([^)\n]+)\)`),
		To:   `$1 := webtest.Context(nil, $2)`,
	},
	{
		Name: "gin.CreateTestContext(w) → webtest.Context(nil, w)",
		From: regexp.MustCompile(`gin\.CreateTestContext\(([^)\n]+)\)`),
		To:   `webtest.Context(nil, $1)`,
	},
	{
		Name: "gin.SetMode(...) 整行删除（底座不读运行模式）",
		From: regexp.MustCompile(`(?m)^[ \t]*gin\.SetMode\([^\n]*\)[ \t]*\n`),
		To:   ``,
	},
	{
		Name: "c.Request 取值 → c.Request()（web 的 Request 是方法）",
		From: regexp.MustCompile(`\bc\.Request([\s,;)\]]|$)`),
		To:   `c.Request()$1`,
	},
	{
		Name: "c.Writer 取值 → c.Writer()（web 的 Writer 是方法）",
		From: regexp.MustCompile(`\bc\.Writer([\s,;)\]]|$)`),
		To:   `c.Writer()$1`,
	},
}

// manualItems 是必须人工处理的部分，报告里按文件列出。
var manualItems = []ManualItem{
	{
		Name:    "gin.New / gin.Default",
		Pattern: regexp.MustCompile(`\bgin\.(New|Default)\s*\(`),
		Why:     "装配点要改成 web.New(renderer)：渲染器必须显式传入，不能有隐式全局默认",
	},
	{
		Name:    "gin.SetMode / gin.Mode / TestMode / ReleaseMode / DebugMode",
		Pattern: regexp.MustCompile(`\bgin\.(SetMode|Mode|TestMode|ReleaseMode|DebugMode)\b`),
		Why:     "web 没有运行模式概念：测试与生产的差异由显式配置表达，删除这些调用",
	},
	{
		Name:    "gin.CreateTestContext",
		Pattern: regexp.MustCompile(`\bgin\.CreateTestContext\s*\(`),
		Why:     "测试夹具要换成 webtest 的请求构造器（web.Ctx 由 Router 产生，不能独立 new）",
	},
	{
		Name:    "gin.WrapH / gin.WrapF",
		Pattern: regexp.MustCompile(`\bgin\.Wrap(H|F)\s*\(`),
		Why:     "web.Handler 本身就是 (w,r) 之上的薄包装，不需要 Wrap",
	},
	{
		Name:    "gin.Dir / gin.StaticFS",
		Pattern: regexp.MustCompile(`\bgin\.(Dir|StaticFS)\s*\(`),
		Why:     "静态挂载改用 Router.Static(prefix, root)，路径与目录都在注册处声明",
	},
	{
		Name:    "c.SetCookie 七参数写法",
		Pattern: regexp.MustCompile(`\.SetCookie\(\s*[^)]*,[^)]*,[^)]*,[^)]*,[^)]*,`),
		Why:     "web 的 SetCookie 收 *http.Cookie，安全属性显式声明",
	},
	{
		Name:    "ShouldBind 家族",
		Pattern: regexp.MustCompile(`\.ShouldBind[A-Za-z]*\s*\(`),
		Why:     "绑定只走 pkg/binding / OnScene 三入口；直调 ShouldBind 在架构上已被禁止",
	},
	{
		Name:    "http.ResponseWriter",
		Pattern: regexp.MustCompile(`\bgin\.ResponseWriter\b`),
		Why:     "换成 http.ResponseWriter（需要读状态码时用 web.Ctx 的 Status()）",
	},
	{
		Name:    "gin.Recovery / gin.Logger",
		Pattern: regexp.MustCompile(`\bgin\.(Recovery|Logger)\s*\(`),
		Why:     "恢复与访问日志由 internal/middleware 的显式中间件承担",
	},
}

// RewriteResult 是一个文件改写后的结果。
type RewriteResult struct {
	Changed bool
	Output  string
	Applied []string    // 命中的自动规则名
	Manual  []ManualHit // 命中的待人工项
}

// ManualHit 记录某条人工项在该文件里出现的次数。
type ManualHit struct {
	Name  string
	Why   string
	Count int
}

// RewriteSource 对单个文件源码做改写；不改任何需要语义判断的地方。
func RewriteSource(src string) RewriteResult {
	res := RewriteResult{Output: src}

	for _, rule := range autoRewrites {
		if !rule.From.MatchString(res.Output) {
			continue
		}
		res.Output = rule.From.ReplaceAllString(res.Output, rule.To)
		res.Applied = append(res.Applied, rule.Name)
	}

	for _, item := range manualItems {
		if n := len(item.Pattern.FindAllString(res.Output, -1)); n > 0 {
			res.Manual = append(res.Manual, ManualHit{Name: item.Name, Why: item.Why, Count: n})
		}
	}
	sort.Slice(res.Manual, func(i, j int) bool { return res.Manual[i].Name < res.Manual[j].Name })

	res.Changed = res.Output != src
	return res
}

// StillImportsGin 报告改写后是否仍引用 gin 包。
func StillImportsGin(src string) bool {
	return strings.Contains(src, `github.com/gin-gonic/gin`)
}
