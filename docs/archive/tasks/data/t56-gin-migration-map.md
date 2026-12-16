# T56 gin → pkg/web 迁移映射表

工具：`go run ./cmd/t56-codemod`（默认 dry-run，`-write` 执行改写，`-report out.json` 出结构化报告）。
自动规则只覆盖**能证明等价**的替换；凡需要看上下文才能判断的，一律进人工清单，工具不动它。

## 一、自动改写（`cmd/t56-codemod/rewrite.go` 的 `autoRewrites`）

| 原形状 | 迁移后 | 等价理由 |
|---|---|---|
| `import "github.com/gin-gonic/gin"` | `import "go_wp/pkg/web"` | 唯一底座替换 |
| `*gin.Context` | `*web.Ctx` | 同职责的请求上下文 |
| `gin.Context` | `web.Ctx` | 同上（值类型写法） |
| `gin.HandlerFunc` | `web.Handler` | `func(*Ctx) web.Result`；存量处理器用 `web.H(...)` 包一层 |
| `gin.H{...}` | `map[string]any{...}` | gin.H 本身就是 `map[string]any` 的类型别名 |
| `*gin.Engine` / `*gin.RouterGroup` / `gin.IRoutes` | `*web.Router` | 同一套 Group/Use/GET 语义 |
| `c.Data(code, contentType, body)` | `c.Bytes(code, contentType, body)` | 参数与写出结果一致，仅改名避免与绑定语义混淆 |
| `c.Status(code)` | `c.WriteHeader(code)` | gin 的 `Status` 是写状态码；web 的 `Status()` 是**读**已写状态码，必须区分 |

## 二、必须人工处理（工具只统计，不改写）

| 原形状 | 处置 | 为什么不能自动改 |
|---|---|---|
| `gin.New()` / `gin.Default()` | `web.New(renderer)` | 渲染器必须显式传入，不能有隐式全局默认 |
| `gin.SetMode(...)` / `gin.Mode()` / `gin.TestMode` / `gin.ReleaseMode` | 删除 | web 没有运行模式概念；测试与生产的差异由显式配置表达 |
| `gin.CreateTestContext(w)` | `webtest.Context(req, w)` | Ctx 由 Router 产生，测试里用 `pkg/web/webtest` 的两个入口 |
| `gin.WrapH` / `gin.WrapF` | 直接注册 `web.Handler` | Handler 本身就是 `(w,r)` 之上的薄包装 |
| `gin.Dir` / `gin.StaticFS` | `Router.Static(prefix, root)` | 路径与目录都在注册处声明，路由表只多一条 |
| `c.SetCookie(七参数)` | `c.SetCookie(&http.Cookie{...})` | cookie 安全属性要显式声明，不能有位置参数默认值 |
| `ShouldBind*` 家族 | `pkg/binding` 三入口 / `OnScene` | 架构上已禁止直调；同一端点只接受一种编码 |
| `gin.ResponseWriter` | `http.ResponseWriter` / `c.Status()` | 读状态码走 Ctx，写走标准接口 |
| `gin.Recovery()` / `gin.Logger()` | `internal/middleware` 的显式中间件 | 恢复与访问日志由项目自己的中间件承担 |

## 三、迁移后的形状对照

| 场景 | gin 时代 | pkg/web |
|---|---|---|
| 注册页面路由 | `group.GET("/x", mw.Authz(...), h.Index)` | 同形，handler 类型换成 `web.Handler` |
| 路径参数 | `c.Param("id")` | `c.Param("id")`（同形） |
| 查询串 | `c.Query("q")` / `c.DefaultQuery` | `c.QueryValue("q")` / `c.QueryDefault("q", d)` |
| 表单绑定 | `c.ShouldBind(&req)`（已禁） | `c.Form[Req]()` / `OnScene(scene).BindForm` |
| JSON 出口 | `response.Success(c, data)` | 同形，签名从 `*gin.Context` 变 `*web.Ctx` |
| 片段渲染 | `c.HTML(200, tpl, data)` | `c.HTML(200, tpl, data)`（同形）或返回 `web.View(...)` |
| 静态目录 | `r.Static("/static", dir)` | `Router.Static("/static", dir)`（同形） |
| 404 / 405 | gin 内置（不可定制形状） | `Router.NoRoute` / `Router.NoMethod`，带 `Allow` 头 |
| SSE | `c.SSEvent(...)` + Flush | `web.SSE(func(w web.SSEWriter) error {...})` |
| 测试夹具 | `gin.SetMode(gin.TestMode)` + `gin.New()` + `gin.CreateTestContext` | `webtest.NewRouter()` / `webtest.Context(req, nil)` / `webtest.GET(r, "/x")` |

## 四、进度台账

`public/test/architecture/gin_dependency_test.go` + `testdata/gin_baseline.txt`（当前 650 个文件）：
禁止基线之外的新使用，迁完的文件必须同步从基线删除（双向登记）。全部迁移完成后，
连同基线一起删除，换成「禁止 import gin」的硬判据。
