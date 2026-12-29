# pkg 约定

## 定位
可被任何 `internal` 包 import 的基础设施与契约包。**pkg 不 import `internal/**`**，不带业务语义。
全仓边界见 [AGENTS.md](../AGENTS.md)。跨包追踪见[框架入口索引](../docs/framework-contracts.md)。

## 包清单（职责一句）
- 请求与渲染从 `web` 的路由、请求上下文和结果类型查起。`facing` 保存错误事实，`response` 处理数据响应、操作回执和消息解析。`view` 接入公共页面上下文及成功、失败出口，`view/engine` 是内化 Jet 引擎，`view/jet` 负责请求作用域、显示函数和渲染适配，`view/ui` 提供公共模板、控件及资产。
- `binding` 的查询、表单、JSON 主入口与显式解析入口见 [绑定实现](binding/binding.go)。文件上传另查 [web.Ctx.FormMultipart](web/form.go)。查询回填 `ListQuery` 受 `listquery` 白名单限制，输入协议见[绑定与写操作技能](../.agents/skills/binding-and-write-actions/SKILL.md)。
- 装配时共享的基础设施句柄见 [platform.Platform](platform/platform.go)。模块契约与服务实例按根规则「架构不变量 8」由模块入口和组合根接线。业务依赖声明和[编译前生成的接线](../internal/routers/wiring_gen.go)留在 `internal`。
- 框架能力：`builder`（编译、组件、样式、富文本、可视化工具资产；业务扩展留 `internal/builder/extensions`）、`publish`（Store/PublicationStore/Manifest/Artifact/Publisher/路径锁；`publish/staticasset` 描述 /static 复合资产的 TS 源与产物树）、`middleware`（通用请求与安全执行、挂载期授权目标元数据；限流中间件 `RequestRateLimitMiddleware` / `OperationRateLimitMiddleware`）、`ratelimit`（按任意业务/请求键分片的令牌桶，只依赖标准库与 `x/time/rate`，HTTP 适配在 `middleware`）、`lifecycle`（初始化/就绪/逆序关闭、`PeriodicTask` 周期任务与 `BackgroundTask` 统一启停）、`seo`、`uispec`、`database/retention`、`database/partition`。
- 基础设施：`i18n` `logger` `database` `cache` `rls` `jsonx` `pagination`、`storage`（磁盘与存储契约，上传策略在 `storage/upload`）、`utils`（含 `utils/money` 金额显示、`utils/tree` 树形构建、`utils/sitetz` 站点时区）。HTTP 底座与请求期工具统一在 `web` 子包：`web/pathkit`（路径与 URL 模式）、`web/safepath`（安全回跳）、`web/actor`（操作人）、`web/reqparams`（请求参数）、`web/reqscope`（同请求只查一次）、`web/bulkids`（批量 id）、`web/sitehttps`、`web/readyz`。
- 能力包（provider 型，实现放 `<pkg>/provider/`）：`auth` `casbin` `crypto` `captcha` `mailer` `queue` `validate`（`upload` 已归 `storage/upload`）。`queue` 是**平台级**队列：`sys_jobs` 无工程作用域（无 `project_id`、无 RLS）、载荷是 `jsonb`。需要工程作用域、强类型列与内容级幂等的**领域作业**留在模块自己的表里（如 l10n 的 `sys_l10n_job`：`project_id` + RLS + `slot_path`/`source_hash` 可查可约束），不要塞进 `sys_jobs` 的 jsonb —— 那不是重复建设，是两层不同职责。
- 小工具：`datarule` `enums` `httpclient/ssrf`（出站目标的 SSRF 判定，webhook、mail 回调与 httpclient 共用）、`database/sqlsplit`（SQL 分段解析）。操作人经 `web/actor` 由 ctx 传到 service，供发布会话 / 发布历史留痕，见[请求操作人](../internal/middleware/builtin/actor_context.go)。
- 测试基座：`test` 提供实例级假时钟、内存队列/缓存/存储、HTTP 断言和并发测试。`test/testenv` 提供真实依赖探测与 PostgreSQL 临时库，`test/browser` 提供 Chrome 会话、动作和故障采集。应用才负责真实 schema、种子、登录和业务场景。

## 应用接线与公共工具

- [组合根](../internal/routers/) 接入应用中间件、服务、路由和任务生命周期。[应用中间件](../internal/middleware/) 提供请求上下文、访客静态访问守卫和缓存接线。[发布适配](../internal/builder/publish/) 把应用编译、守卫解析、主题、语言与路由快照交给发布内核。`cmd` 负责进程和工具入口。
- [视图装配](view/admin_page.go) 通过 `SetAdminPort` 提供后台请求事实，`InstallOnRouter` 安装公共出口。路由挂载后调用 [BindViews](web/view_binding.go)。请求语言和消息事实查 [AttachScope、Inject、FactOf](view/jet/request_text.go)。[共享回执](response/action.go) 解析成功与失败消息，[成功出口](view/success.go) 按声明选择 Action 或公共 HTML 提示。业务模块不重复接线。
- 有返回值的事务用 [rls.InProjectScopeTx](rls/rls.go) 或 [database.WithTx](database/tx.go)，根据数据归属选择。切片转换用 [utils.AnySlice](utils/any_slice.go)。Open API 的通用契约工具在 [openapi](openapi/)。

## 硬约束
- [应用配置](../config/snapshot.go) 位于独立的 `config` 包。`config.Current()` 返回 `*Config` 与 error。YAML 严格解码（`KnownFields`），未知键报告点分路径（如 `server.prot`）。支持覆盖的叶子字段可被 `GOWP_<段>_<字段>`（大写下划线，如 `GOWP_SERVER_PORT`）环境变量覆盖，空值不覆盖，非法值整体报错。
- [请求上下文池化](web/context.go)：`Ctx` 连同 `Params`、`values`、`assigned` 一起归 `sync.Pool` 复用，请求 `ServeHTTP` 返回后即被清空并交给下一个请求；**不得逃逸出请求生命周期**——协程、回调、队列 payload、长生命周期结构体里不能留存 `*Ctx` 或其内部 map，需要异步处理时只在同步段取出字符串/字段值。刻意不提供 `Clone()` 与加锁。
- JSON 只经 `jsonx`（import 写 `json "go_wp/pkg/jsonx"`）；时间只经 `utils.JSONTime`（JSON 出 unix 毫秒，页面给 `time.Time` 由模板格式化）；日志只经 `logger` 结构化字段。
- `facing` 只保存错误事实，不记录日志或取词。HTML 失败由 `view` 接入共享错误出口，回执和数据响应由 `response` 按请求语言解析，禁止将内部原文直接写入响应。
- 服务调用 [NewPage 或 NewResult](pagination/pagination.go) 计算分页事实。[公共分页模板](view/ui/templates/admin/partials/pagination.html) 沿用筛选条件并遍历结果。金额纯显示见 [utils/money](utils/money/)。
- 组件不决定进程退出：`Init()` 只返回 error；配置校验在自己包内完成。
- 新增 pkg 包的准入：无业务语义、有 unit 测试，且满足其一 —— 三处以上复用；或是任务书点名的可复用工具/框架能力（编辑器、发布内核、生命周期等），这类能力只要有对外调用入口就成立，不按调用点数量卡。
- 改 pkg 的导出签名 = 改全仓契约：先 `rg` 调用方，再改；`facing.Msg` 这类别名不要建第二份。
