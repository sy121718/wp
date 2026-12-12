# pkg 约定

## 定位
可被任何 `internal` 包 import 的基础设施与契约包。**pkg 不 import `internal/**`**，不带业务语义。
分层判据、取词规则、响应协议的唯一来源是 [AGENTS.md](../AGENTS.md)。

## 包清单（职责一句）
- 契约：`facing`（错误事实 key+状态码）、`response`（JSON 出口 `MessageOf` 取词产生 message，缺词时给归口文案）、`view`（视图结果、成功/失败出口、页面/片段渲染入口与请求级渲染接线；后台页面的 CSRF 与授权菜单树由应用经 `SetAdminPort` 注入）、`view/jet`（Jet 引擎、请求作用域、显示函数、缓冲渲染与失败接线）、`view/ui`（公共模板/控件/资产，唯一 UI 实现）、`view/ui/icons`（唯一 SVG 与目录源，Go 与浏览器同源）。
- `binding` 是请求绑定的唯一入口，三个入口各自给一份确定协议：`ParseForm`（只读 body、同一端点接受 urlencoded 与 multipart、其余编码直接报错）、`ParseJSON`、`ParseQuery`（只读查询串，按 `listquery` tag 回填）；显式错误交调用方，包内不写响应。`ListQuery` / `WithListQuery` 是辅助实现。不直接调 `ShouldBind`/`ShouldBindJSON`/`ShouldBindQuery`（按 Content-Type 自适应、合并 query、对 JSON 体静默返回空表单、绕过 ListQuery 回填）；文件上传是例外，用 `ginbinding.FormMultipart` 显式绑定并检查错误。具体判据见根规则。
- 装配：`platform`（应用启动期平台句柄）——只装基础设施对象：`DB`、`Router`、`API`/`BaseAPI`、`Registry`、`AdminPages`/`WorkbenchPages`、`Backlog`、`Fanout`、`Tools`。业务服务不进这里；模块入口通过 `platform.Platform` 取平台句柄，由各自 `New<Mod>Module` 构造 Service，`Link(Deps)` 接晚接端口，组合根负责顺序与共享实例。
- 框架能力：`builder`（编译、组件、样式、富文本、可视化工具资产；业务扩展留 `internal/builder/extensions`）、`publish`（Store/PublicationStore/Manifest/Artifact/Publisher/路径锁；`publish/staticasset` 描述 /static 复合资产的 TS 源与产物树）、`middleware`（通用请求与安全执行、路由组 `RouteGroup`（只做分组注册，不带权限声明）、`PermIndex`（按数据库策略构造的权限码→鉴权对象查询，供 AI/MCP 入口）；限流中间件 `RequestRateLimitMiddleware` / `OperationRateLimitMiddleware`）、`ratelimit`（按任意业务/请求键分片的令牌桶，只依赖标准库与 `x/time/rate`，HTTP 适配在 `middleware`）、`mcp`（工具运行机制）、`lifecycle`（初始化/就绪/逆序关闭、`PeriodicTask` 周期任务与 `BackgroundTask` 统一启停）、`seo`、`uispec`、`scaffold`、`database/retention`、`database/partition`。
- 基础设施：`i18n` `logger` `database` `cache` `rls` `jsonx` `pagination`、`storage`（磁盘与存储契约，上传策略在 `storage/upload`）、`utils`（含 `utils/money` 金额显示、`utils/tree` 树形构建、`utils/sitetz` 站点时区）。HTTP 底座与请求期工具统一在 `web` 子包：`web/pathkit`（路径与 URL 模式）、`web/safepath`（安全回跳）、`web/actor`（操作人）、`web/reqparams`（请求参数）、`web/reqscope`（同请求只查一次）、`web/bulkids`（批量 id）、`web/sitehttps`、`web/readyz`。
- 能力包（provider 型，实现放 `<pkg>/provider/`）：`auth` `casbin` `crypto` `captcha` `mailer` `queue` `validate`（`upload` 已归 `storage/upload`）。`queue` 是**平台级**队列：`sys_jobs` 无工程作用域（无 `project_id`、无 RLS）、载荷是 `jsonb`。需要工程作用域、强类型列与内容级幂等的**领域作业**留在模块自己的表里（如 l10n 的 `sys_l10n_job`：`project_id` + RLS + `slot_path`/`source_hash` 可查可约束），不要塞进 `sys_jobs` 的 jsonb —— 那不是重复建设，是两层不同职责。
- 小工具：`datarule` `enums` `httpclient/ssrf`（出站目标的 SSRF 判定，webhook、mail 回调与 httpclient 共用）、`database/sqlsplit`（SQL 分段解析，schema 装载与 lang-seed 共用）。操作人经 `web/actor` 由 ctx 传到 service，供发布会话 / 发布历史留痕，见 internal/middleware/builtin/actor_context.go。
- 测试基座：`test` 提供实例级假时钟、内存队列/缓存/存储、HTTP 断言和并发测试。`test/testenv` 提供真实依赖探测与 PostgreSQL 临时库，`test/browser` 提供 Chrome 会话、动作和故障采集。应用才负责真实 schema、种子、登录和业务场景。

## 硬约束
- **配置**：viper 已移除，配置是 `yaml.v3` 解析出的强类型快照，`config.Current()` 返回 `*Config` 与 error；严格解码（`KnownFields`），未知键启动即失败并给出点分路径（如 `server.prot`）。任意键可被 `GOWP_<段>_<字段>`（大写下划线，如 `GOWP_SERVER_PORT`）环境变量覆盖，空值不覆盖，非法值整体报错。
- **`pkg/web` 的 `Ctx` 池化**：`Ctx` 连同 `Params`、`values`、`assigned` 一起归 `sync.Pool` 复用，请求 `ServeHTTP` 返回后即被清空并交给下一个请求；**不得逃逸出请求生命周期**——协程、回调、队列 payload、长生命周期结构体里不能留存 `*Ctx` 或其内部 map，需要异步处理时只在同步段取出字符串/字段值。刻意不提供 `Clone()` 与加锁。
- JSON 只经 `jsonx`（import 写 `json "go_wp/pkg/jsonx"`）；时间只经 `utils.JSONTime`（JSON 出 unix 毫秒，页面给 `time.Time` 由模板格式化）；日志只经 `logger` 结构化字段。
- 错误文案在 pkg 侧写中文原文或透出 err；业务错误的 key 与状态码由模块 `enums` 给。HTML 失败经 `view` 接线交 Jet 按事实取词，数据 JSON 失败由 `response` 取词；原始内部错误不直接写响应。
- `money` / `pagination` 按**函数职责**区分，不能整包当「纯显示」：
  - 数据库分页工具（service 在用）：`pagination.ClampPage`、`pagination.Slice` —— 夹页与内存切片，属后端分页计算，归 service/model 使用。
  - 模板显示函数（模板/渲染基础设施在用）：`pagination.Window`、`pagination.Derive`、`PageBase`/`QueryURL`，以及 `money.*` 金额显示格式 —— 页码窗口、链接与金额显示，归前端层调用。注：模板侧实际用的是 `pkg/view/jet/funcs.go` 的包装函数，它们调用 `pkg/utils/money`。
  - 金额求和、数据库筛选/count 始终归 service；新增函数按职责落位，不借文档调整迁代码。
- 组件不决定进程退出：`Init()` 只返回 error；配置校验在自己包内完成。
- 新增 pkg 包的准入：无业务语义、有 unit 测试，且满足其一 —— 三处以上复用；或是任务书点名的可复用工具/框架能力（编辑器、发布内核、生命周期等），这类能力只要有对外调用入口就成立，不按调用点数量卡。
- 改 pkg 的导出签名 = 改全仓契约：先 `rg` 调用方，再改；`facing.Msg` 这类别名不要建第二份。