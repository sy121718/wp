# AGENTS.md

go_wp = CMS + Visual Website Builder + Static Publishing Engine。**本文件是全仓唯一规则源**：架构判据、层边界、流程、门禁。
其他文档只引用本文件，不复制、不派生第二份判据。产品背景见 [README.md](README.md) / [goal-and-requirements.md](goal-and-requirements.md)。

开发阶段不做兼容：旧形状有问题就直接改掉——同步修改调用方与过期测试、删掉旧接口/适配层/双轨实现，不拿「时间紧」「重构成本高」维持错误架构。

## 架构

**MVC + Service**：

```text
View      internal/templates/**  Jet 模板 + HTMX（结构 / 样式 / 显示格式 / 取词）
Controller internal/module/<mod>/inbound/http  解析请求 → 调 Service → 选模板 + 带业务 data / 交 JSON
Service    internal/module/<mod>/service  业务规则、校验、事务、聚合与查询
Model      internal/module/<mod>/model    本模块表访问
```

- **Go = 后端**（`internal/**` 与 `pkg/**`、`cmd/**` 中的业务与控制代码）；**Jet 模板 + HTML/JS = 前端**（`internal/templates/**` 的模板与静态资产、`public/static/**`）。
- `internal/templates/**` 里现有的 Go（Jet 引擎适配 `jet_adapter.go`、嵌入 `*_embed.go`；Jet 引擎与模板函数在 `pkg/view/jet/` 的 `jet_render.go`、`funcs.go`）属**共享渲染基础设施**，不是业务后端代码，也不是可以在模板目录里写业务逻辑的许可。
- 前端开发体验对标 Laravel Blade 的易用性（模板继承 / 布局 / 组件复用 / 全局取词 / 表单与统一交互能力）。这只是**体验目标**，不引入 Laravel 依赖、不照搬其全部功能、不在本仓再加一层包装链。
- 依赖方向单向：`cmd → routers → module/* → pkg/*`；`pkg` 不 import `internal`；`contract` 不被越级穿透。
- **启动层显式构造与接线**：`internal/routers` 负责平台基础、服务构造顺序、跨模块契约端口、HTTP 注册及生命周期。Service 构造函数接收数据库与实际契约依赖，在模块内部组合 Model；路由函数只接成品服务及实际挂载参数。组合根可以依赖 service/outbound，不直接依赖业务 model/dto。

## 语言

回复、分析、计划、报告、注释一律简体中文；代码标识符、命令、上游数据保留原文。

## 常用命令

```bash
go run ./cmd/assetbuild      # 首次克隆或改动 TS/CSS 源后先生成前端资产（go:embed 依赖）
go run ./cmd
go build -o app ./cmd        # 生产构建用包路径，且在 git 工作区内执行
go test ./...                # 全量（可 -race）
go vet ./...
bash scripts/check-all.sh    # 门禁全集（--with-db 含需要库的那组）
```

## 查证（不确定就先查，禁止凭记忆断言）

任何「某个库/框架能不能做 X」「它的签名/行为是什么」的判断，三档依次走，命中即停：

1. **本机源码与文档**：`$GOMODCACHE/<mod>@<ver>/`（README、`docs/`、`_test.go` 里的用法）—— 版本与 `go.mod` 对齐，最可信。
2. **context7**：本地未命中时按 `context7.json` 的映射查（`jet → /cloudykit/jet`），接口 `https://context7.com/api/v1/<owner>/<repo>?topic=..&tokens=..&type=txt`；查到新事实回填该文件。
3. **最小可跑样例**：文档说不清时写 10 行 `go run` 实测，把输出贴进结论。

判据：结论里出现「某库不支持 / 做不到 / 只能这样」而手里没有文档路径或样例输出 → 判失败。

## 响应协议

| 场景 | 形态 |
|---|---|
| 后台页面与局部界面请求 | 控制器指定真实 Jet 模板 + 业务 data，返回 HTML；完整页面与局部更新复用同一份区域结构 |
| 界面请求失败 | 真实状态码 + Jet 错误模板；局部失败只进入发起宿主声明的错误区，保留输入 |
| 数据消费者（外部 API、编辑器结构化数据） | JSON `{code, message, data}` + 真实状态码 |
| 独立文档与字节流（编译预览、下载、图片、SSE、采集 204） | 各自明确协议；已写 body 后用 `response.ErrHandled` 表示已处理 |

- 浏览器链接/表单 → Controller 原生绑定与基础校验 → Service → Controller 选模板并传业务事实 → HTMX 更新 Jet 声明的区域。
- **Jet 定义界面，Go 不写界面**：标签、属性、文案、界面 URL、HTMX 目标归模板；Go 不拼 HTML/成品属性串，不返回 DOM 选择器或导航配置。
- 两种合法出口形状：控制器直接 `c.HTML(status, tpl, data)`，或走共享渲染基础设施（`pkg/view`、`pkg/view/jet`）注入语言与页面公共上下文后再渲染。共享基础设施只装配一次，不在每个模块重复接线；后台页面的请求事实（CSRF、授权菜单树）由 routers 在装配期经 `pkg/view.SetAdminPort` 注入。
- 路由按真实职责声明响应协议，且在鉴权、CSRF、限流、请求体拒绝之前可识别；不按 `/api`、`Accept` 或 `HX-Request` 猜测协议，不机械复制 HTML/JSON 双端点。
- 输入与输出协议解耦：普通 form、明确 multipart、复杂编辑器 JSON 都可以返回 HTML。普通 UI 不再使用 JSON→DOM 解释器。
- 成功导航只由发起模板显式决定；后端不发 302、`HX-Redirect`、`HX-Location`、`HX-Refresh`。失败、网络错误、非法类型、迟到响应不得执行成功动作。
- 错误模板不携带登录页或整页壳去替换局部表单；模板二次失败不递归、不泄漏内部原文，已写出的流不重写。

## 分层判据

**判据按职责语义归属，不按字段名黑名单归属。** 新增处理器先问「这段计算属于哪一层」，而不是等门禁逐个堵。

### 业务模块（internal/module/<mod>/）

| 目录 | 只准 | 一律禁止 |
|---|---|---|
| dto | 请求基础校验（必填、类型、格式、长度、范围、数组元素的 tag / Validate），以及**返回给 JSON 调用方的响应对象** | 业务规则、数据库查询、表单编码适配；换语言就要重算的**界面**成品句（已取词的 Err/ErrMsg、后端为页面拼的标签句）、`gin.H`、语言注入字段、import service/model |
| service | 业务规则、校验、事务边界、CRUD/list、数据库聚合、多表拼装成业务对象；交业务事实；跨模块一次性批量取数再本地匹配/计算（Fetch-First, Compute-Locally） | 取词（`i18n.Translate` / `TranslateFunc` / `templates.Translate`）、自造界面词条、把已取词句子或 HTML 塞进 data、`*PageResp`、import templates / pkg/view 的业务包装、循环内 N+1 或乒乓调跨模块端口、对外导出直接接收 `*model.Model` 的 `New*` 构造 |
| model | 本模块表的原子读写与 `*Tx` 原语（按语义分开：`CreateTx`/`CreateBatchTx`、`PatchTx`/`ReplaceTx`/`UpdateBatchTx`、`DeleteTx`/`DeleteBatchTx`，只接 `tx` 不自开事务）、**本模块内多表 `JOIN` / 关联**、统一轻量 `Basic` 投影（`GetBasic`/`ByIDs`/`ListAllBasic`）、独立分页筛选与重聚合 SQL | 业务规则、跨聚合事务、跨模块直连或 `JOIN` 别人的表、import service |
| contract | 接口 + 不可变 DTO（优先用 Go 类型别名 `type Xxx = dto.Xxx` 直透，减少结构体拷贝；跨模块读口优先提供轻量 `Basic` 投影的 `ByIDs`/`BySKUs`/`ListAllBasic` 批量方法） | import 别人的 service/model、反向依赖 builder/core、**在跨模块 contract 接口上引入泛型参数** |
| enums | 枚举、**业务错误声明**（key + 状态码；文案归词库，声明里不抄中文） | 取词、拼句；**不要求登记按钮/标题等界面 key** |
| inbound/http | `pkg/web` / `pkg/binding` 原生绑定 DTO → 调 service → 页面渲染、局部片段或 JSON 出口（同一模块统一主 Handle，不按“页面 vs JSON”拆成 `*Handle` / `*PageHandle`） | 第二段业务逻辑、拼 map/串/前端 URL、取词、编译归一；直接 import `model`/`gorm`/`pkg/casbin`；私造 `run*Write`/`bind*Form`/`toAnySlice` 薄包装 |
| outbound | 外部系统适配与真环断环适配 | 业务规则；非真环/单向依赖时为传字段强造二传手适配包 |

- **界面 key 与业务模块无关**：模板直接写 UI key + 中文兜底，用全局 `t` / `tf`。**不在模块 enums 里登记按钮/标题这类界面 key**，也不从 handler/service 传翻译函数、不提前取词。
- **业务字段名称恰好含 Title/Text/Label 不是越界证据**：商品标题、文章正文、**真实译文数据（用户/编辑录入的多语言内容，不是界面词条）**、存储的 HTML 内容都是业务事实，可以进 dto 与 JSON。判据是「这是不是后端替**界面**拼的、换语言/换样式就要重算的成品句」，不是名字，也不是出现语言的字段。
- **模块粒度、单向契约与轻重分离**：核心业务模块保持领域独立粒度（通常 5k–20k 行，如 `payment`、`shipping` 等独立重域单独建模块，不硬塞进已有大模块也不把多域揉成一个巨包）；新模块优先设计为上下游单向依赖，同一 `Service` 对同一下游模块只持有一个精简 `contract` 字段（架构门禁 `TestServiceDownstreamContractFieldCap` 硬上限 ≤ 2），避免新增双向环、假 `outbound` 二传手（由 `TestCrossModuleOutboundAllowlist` 白名单锁死）与散落 `Set*`（晚接端口统一收进 `Link`）。数据访问坚持**轻重分离**：基础写原语按语义分开、基础读口提供统一轻量 `Basic` 投影与批量/`All` 查询（大表 `All` 必带范围或上限），重分页列表与统计聚合（新老客户、销售趋势、RFM 分级等）单独写专用 SQL。
- 按业务子域组织控制器与 service，禁止按单页/单动作机械拆碎片文件或抽低复用一两行包装；复用现有公共分页（`pagination.Result[T]`），**严禁**制造 `BaseRepository[T]` / `BaseCRUDService[T]` 泛型增删改查基类，不做 SPA 迁移。

### 平台与横切（internal/ 其余）

| 包 | 只准 | 一律禁止 |
|---|---|---|
| routers | 平台装配、显式服务构造、跨模块契约接线、HTTP 注册与生命周期 | 业务逻辑、SQL、直接 import 业务 dto/model |
| view（`pkg/view`） | 视图结果、成功/失败出口、页面/局部渲染与公共上下文注入、Jet 失败出口 | 业务语义、数据派生、Go 拼界面 HTML |
| text | 按请求语言注入 `t`/`tf`/`tn` 与语言上下文（**共享渲染基础设施**）、`FactOf` 判定 | 业务语义、读模型、替业务拼成品句 |
| builder/** | 构建期编译与组件；`builder/publish` 是应用侧发布适配层（把应用编译、守卫解析、主题合并、站点语言与路由快照注入 `pkg/publish`） | 控制面 DB 写、访客请求处理；发布内核实现与反向 import build/artifact |
| permission middleware mcp seo shell uispec backref retention | 各自横切能力 | 业务规则、跨模块写 |
| templates/** | **模板资产 = 前端层**（HTML/Jet 模板、静态资源）；**代码 = 共享渲染基础设施**（Jet 引擎适配、模板函数、嵌入，现状即在本目录，见 [internal/templates/CLAUDE.md](internal/templates/CLAUDE.md)） | 业务规则、业务计算、controller/service 语义；不放业务 Go |
| 模板渲染调用 | 页面、局部界面与错误响应；Controller 选真实模板并传业务事实 | Go 拼标签、属性、界面 URL 或浏览器 UI 配置 |

### 基础设施（pkg/）

| 包 | 只准 | 一律禁止 |
|---|---|---|
| binding | **请求绑定的唯一入口**，三对入口各自给一份确定协议：`Form[T]`/`JSON[T]`/`Query[T]`（控制器 Result 出口用，绑定错变成 400 参数事实）与同规则的 `ParseForm`/`ParseJSON`/`ParseQuery`（需要显式错误处理的调用点）；表单入口只读 body、同一端点接受 urlencoded 与 multipart 两种编码、非表单编码直接报错；查询入口只读查询串并按 `listquery` tag 回填 `ListQuery`。全部统一 `no-store` + `ValidatePresence` + `Validate`；`ListQuery`/`WithListQuery` 是辅助实现 | 业务校验、按 Content-Type 猜协议的入口（同一端点 JSON 与表单二选一由路由声明，不靠请求头猜）、绕过三个入口直调 `ShouldBind`/`ShouldBindJSON`/`ShouldBindQuery`；文件上传是唯一例外，必须用 `ginbinding.FormMultipart` 显式绑定并检查错误（`ParseForm` 会接受 urlencoded，而 urlencoded 的 `file=sample` 会被绑成非 nil 的假文件头，service 拿到坏文件） |
| facing | 错误事实（key + 状态码；`facing.Msg` 的兜底是**消息事实**，合法保留） | 取词、日志 |
| response | JSON 出口取词与状态码（`MessageOf` 产生 message） | 业务语义 |
| view | 视图结果接口（`web.Result`）、请求期 `Assign` 视图赋值、页面/局部/区块渲染入口（`c.View`/`c.Fragment`/`c.Block`）、统一成功与失败出口（`InstallOnRouter` 装配 `FailScene`/成功提示/no-store/`PrepareResult`，不含模板引擎） | 模板引擎实现、业务逻辑、按模块定制包装、按请求头猜协议 |
| utils/money pagination | **按函数职责**：`pagination.Window`/`Derive`/`PageBase`/`QueryURL` 与 `templates` 的金额显示函数 → 前端展示；`pagination.ClampPage`/`Slice`/`Result[T]`（自动实现 `view.PageList`） → service/model 的数据库分页工具；`money.*` 的金额显示格式函数被模板侧调用 | 业务规则、金额求和、数据库筛选/count；**不要整包归一类** |
| i18n logger database cache rls jsonx storage utils web | 基础设施；`storage` 是磁盘与存储契约（上传策略在 `storage/upload`）；`web` 是 HTTP 底座与请求期工具（`web/pathkit` 路径与 URL 模式、`web/safepath` 安全回跳、`web/actor` 操作人、`web/reqparams` 请求参数、`web/reqscope` 同请求只查一次、`web/bulkids` 批量 id、`web/sitehttps`、`web/readyz`）；带返回值事务统一用 `rls.InProjectScopeTx[R]` / `database.WithTx[R]`（以 `Tx` 结尾对齐门禁），切片转 `[]any` 统一用 `utils.AnySlice[T]` | import internal/** |
| auth casbin crypto captcha mailer queue validate datarule enums | 能力包（provider 型带 `provider/` 实现） | 业务语义、import internal/** |

### 前端层与入口

| 位置 | 只准 | 一律禁止 |
|---|---|---|
| internal/templates/** | 模板资产：结构、样式、标题/菜单、徽标分档、空态、时间/金额显示格式、分页按钮窗口、取词、表单初值；同目录的 Go 只做渲染基础设施（引擎适配、模板函数、嵌入） | 业务规则的第二份实现、金额求和与库存合计、后端口径的聚合、**业务 Go 代码** |
| public/static/** | JS/CSS（HTMX 基座、协议层 `wp-htmx.js`） | 业务计算 |
| cmd/** | 进程入口、装配、结构与系统数据装载命令 | 业务逻辑 |
| public/schema | **结构唯一来源**：一表一文件（建表 / 约束 / 索引 / 外键 / 系统数据分段）+ base.sql 全局对象 + defaults.sql 启动期补齐；**不承载 `sys_i18n` 词条数据** | Go 业务逻辑、逐版本迁移链 |
| public/lang | 系统词条默认源的**唯一维护源**：`{zh-CN,en-US}/<module>.json`，由本目录的 `go:embed` 资源包交给 `pkg/i18n` 装载；分组名与 `modulekit.Manifest.I18nShards` 对齐 | 业务逻辑、运营词条（运营改动只进 DB） |
| public/test/** | feature 链路测试与架构门禁（`architecture/` 纯扫描、`viewtest/` 真实渲染集成） | 被生产代码 import |

- **后台 UI 部件库与短标签**：新后台页面一律复用 `pkg/view/ui/templates/admin/partials/` 公共骨架（`list_shell` / `form_shell` / `form_field` / `drawer_shell` / `bulk_bar`）与全局短标签（`badge` / `taskBadge` / `aiJobBadge` / `severityBadge` / `emptyState` / `pagerBar` / `csrfField` / `createdLink`），禁止手抄重复表单壳与裸成功 HTML；部件用法见 [docs/ui-components.md](docs/ui-components.md)。
- **后台模块模板三分层目录**：`internal/templates/admin/<mod>/` 顶层只放完整页面（带 `{{extends "../layout.html"}}`）；右侧抽屉写表单（无 layout，供 `hx-get` 渲染进 `#admin-drawer-body`）统一归入 `drawers/`；本模块专用的局部复用小组件与 HTMX 片段（供 `{{include}}` 或局部返回）统一归入 `components/`。子目录内引用全局公共部件时使用相对路径 `../../partials/...`；新模块从零遵守，老模块在统一目录归一任务中批量迁移。
- **后端**做数据库分页筛选 / count / limit / offset，交总数、当前页、每页条数等事实；**前端**做分页按钮与链接窗口、空态、徽标、显示格式。页码窗口与链接（`pagination.Window`/`Derive`/`PageBase`/`QueryURL`）与金额显示（`money.*`）由模板调用；`pagination.ClampPage`/`Slice`/`Result[T]` 属后端分页工具，归 service/model。

## 取词与文案

- **词条 key 是完整、扁平的语义标识**：仅用 ASCII 字母数字，首字符为字母，长度 1–15；不含点或其他层级分隔符，不通过前缀、后缀、format 或模板动态拼接产生。分类用已有 category 字段，不编码为 key 路径；不机械截断，不用随机编号或哈希代替语义命名。
- 一个 key 表达完整语义，译文允许具名占位参数，不拆成多个词条拼句。同 key 可有多语言记录，数据库按 `(item_key, lang)` 唯一。UI key 直接写在 Jet；业务错误、消息事实的完整 key 在 enums 声明，调用处引用常量；Go 常量标识符不受 15 字符限制。
- 此约束不适用于权限码、按钮权限标识、业务状态、SEO 算法检查项、内容字段路径和内容翻译哈希。带参数的错误载荷不是 key 本体，不对整条载荷套用 15 字符限制。未整改模块如实列为待实施，不新增旧形状、兼容别名或放行白名单。
- key 改名同步真实消费者、词库与门禁；检查完整字面量、唯一性及真实中英文命中。迁移保留自定义译文与额外语言，目标冲突整批回滚；重复运行完整 seed 后不得补回已退役 key。不能因为扫描器只认识点分 key 而把短 key 漏查当通过。
- **词条默认源与恢复默认**：出厂值只在 `public/lang/{zh-CN,en-US}/<module>.json`；`sys_i18n.customized` 只保护运营改过的 `item_value`，`scope` / `http_code` 等代码元数据始终随种子同步。种子摘要不匹配时停止同步并阻止写服务就绪；升级、首次分类与恢复步骤见 [docs/i18n-l10n-upgrade.md](docs/i18n-l10n-upgrade.md)。

- **取词只有两个出口**：模板的全局 `t` / `tf`（`pkg/view/jet` 的请求作用域，经 `pkg/view` 注入渲染数据），与 JSON 出口 `pkg/response.MessageOf`。
- 按请求语言的**注入**只归共享渲染基础设施（`pkg/view/jet` 的 `AttachScope`/`Inject`、`pkg/view`）；模块不重复接线。
- Go 侧出现 `TranslateFunc(` / `templates.Translate(` / `Prepare*View(` 里的取词即越界。
- **业务错误**在声明处只给 key + 状态码（`enums.Err(key)` → `facing.WithStatus(...)`）；HTML 出口传错误事实，由 Jet 取词，数据 JSON 出口由 `response.ErrorStatusAuto` 产生 message。缺词给归口文案，不把裸 key、编码明细或内部原文交给前端。
- **不要求 service 为页面 UI 产出 `facing.Msg` / `facing.Labeled` 或业务枚举**；页面 UI 的文案归模板。
- 状态码沿真实语义：400/422 参数 / 401 未登录 / 403 无权限 / 404 不存在 / 409 冲突与版本 / 413 请求体 / 429 限流 / 500 其余。
- 401/403 按已声明的路由协议输出，不因客户端头改变鉴权结果，不跳转、不把登录页塞入局部界面。

## 架构不变量（注释以「AGENTS.md 不变量 N」引用）

1. **控制面与访问面分离**：分四档判定，不要混为一谈。
   - **普通页面 GET（访客）**：只由 PublicationStore 定位静态产物 —— 不查控制面数据库、不运行 Jet、不解释 AST；URL→文件完全由发布状态决定。
   - **明确注册的访客业务端点**（购物车、会话、订单、AI 采集等）：按自身鉴权、CSRF、限流与模块契约处理；数据消费者用 JSON，实时业务区域可执行固定受控 Jet 模板。能力必须在数据库侧逐条登记鉴权策略（或明确列为访客面），并隔离会话、缓存、语言与产物版本。
   - **构建与预览**：在控制面解析文档与模板，不服务访客整页请求。
   - **禁止任意运行时文档渲染**：动态业务区域不得回读页面/区块 AST，不恢复已退役的任意文档片段出口，不改变访客完整页面的静态发布主链。

   两处既有特例仍然成立，但不是新例外：`POST /analytics/collect`（只写一条、响应恒 204）与 AccessGuard 只读访客会话（不查 PG、不写、不续期、fail closed）。
2. **两条发布路径共享同一管线**：Page 与 PresentationInstance 都走 Publish Compiler → ArtifactStore → PublicationStore。
3. **Blueprint 用完即弃**，ContentTemplate 每次构建参与。
4. **Binding 不是 Query DSL**：Document 只存白名单 FieldBinding/CollectionSource/MediaBinding。
5. **确定性构建**：同一输入产生相同 Artifact 字节。
6. **冻结边界不可越权**：模块、组件、协议各有负责与禁止范围（[internal/module/CLAUDE.md](internal/module/CLAUDE.md)、[internal/templates/CLAUDE.md](internal/templates/CLAUDE.md)）。
7. **构建期数据源依赖方向**：共享形状在 `pkg/builder/source`；契约包不得反向 import `builder/core`（`public/test/architecture/contract_deps_gate_test.go` 判传递闭包）。
8. **模块自装配 + 显式组合根**：模块在 `inbound/http/<mod>_router.go` 暴露 `New<Mod>Module` 与 `Setup`；构造函数组合本模块 Model，跨模块依赖用明确契约参数传入。真环/晚接端口收成一个 `Link(Deps)`，后构造模块的 Config 必填回接函数。模块 `Setup` 只接平台句柄与必要的页面读口，路由、任务与副作用由模块自己挂载。应用组合根只按顺序调用模块入口、分发共享实例、接真环并统一启停任务；不查找服务、不注册全局工厂。不得恢复反射容器、包级自动装配、进程级全局单例或统一业务服务参数袋。`pkg/platform` 只承载平台句柄；模块 `Deps` 直接声明 `Platform *platform.Platform` 与所需的只读契约（如工程读口 `Projects projectcontract.ProjectReader`），业务服务一律在模块自己的 `Deps` 里逐个声明。
9. **引擎不认识业务**：模块分层单向为「基础层（`project` / `i18n` / `media` / `sysconfig` / `admin`） ← 站点引擎（`block` / `contenttemplate` ← `page` / `presentation` / `navigation` / `publication`） ← 通用能力（`comment` / `masterdata`） ← 业务模块（`product` / `content` / `inventory` / `order` / `user` / `cart` / `membership` / `purchase` 等）」。站点引擎与通用能力的 `service` 层不得 `import` 具体业务模块的包；引擎需要业务数据源、引用反查、影响面查询或实体类型时，由下层定义只读端口或登记口，由上层/业务模块在组合根（`internal/routers`）主动登记。

> 控制面的后台页面与局部界面由 Jet 实时渲染；访客完整页面仍静态，只有明确业务区域使用固定模板，不执行任意页面文档。

## 数据库

- 表只被所属模块读写：**同模块内多表**允许且鼓励直接通过本模块 `model` 做 SQL `JOIN` / 关联查询；**跨模块**严禁直连或 `JOIN` 他表，一律走对方 `contract` 一次性批量取数后在本地匹配/计算。model 不声明列型（`public/test/architecture/model_gorm_tag_test.go`）。
  - 已批准例外只有两处，都是商品模块的**只读**读模型，只服务各自的列表页，不写、不改归属，也不给其他模块开同类口子：
    - 公开商品目录（`internal/module/product/model/product_public_catalog.go`）只读关联 `presentation_instances` / `presentation_publications` 两表，用于在一条语句内收敛「有有效发布的商品」候选并分页。
    - 发布记录页（`internal/module/product/model/publish_record_page.go`）只读关联 `presentation_instances` / `presentation_publications` / `presentation_artifacts` 三表，用于在一条语句内完成「商品级筛选 + 精确 total + 越界夹页 + 本页多实例多语言明细」，让 total 与本页行出自同一份语句快照。
- 时间列：新表用 `create_time`/`update_time`；业务时刻沿用 `*_at`；`timestamptz` + `time.Time`；对外 JSON 只给时刻（`utils.JSONTime` 输出 unix 毫秒；**显示格式由模板决定**）。软删除统一 `deleted_at`。
- 结构：`public/schema` 一表一文件，文件内按 `-- @phase pre|ddl|constr|idx|fk|comment|data` 分段；段序由 `schema.Apply` 固定，改结构直接改表文件。空库在一次事务内建完并写 `sys_baseline` 水位；已有同摘要水位跳过，摘要不符**拒绝重放**。现有库接入用 `scripts/schema-adopt.sh`（默认只核验）。
- 系统数据分两处来源，都是终态快照：
  - **系统词条**（`sys_i18n`）的唯一维护源是 `public/lang/{zh-CN,en-US}/<module>.json`（`go:embed`），装载归 `i18n.SyncDefaults`，不在 `schema.Apply` 里写词条 `INSERT`。启动顺序固定为「结构升级与首次分类完成 → `i18n.SyncDefaults` 提交 → 缓存装载 → 对外就绪」。同步、首次分类与运营写入共用 `pg_advisory_xact_lock(hashtextextended('sys_i18n:sync', 0))`；部署记录接受的种子 manifest 摘要，实例只同步匹配摘要的内嵌种子，摘要不匹配时停止同步并阻止写服务就绪，不允许新旧种子互相覆盖。`scope` / `http_code` / `category` / `remark` 是代码管理的元数据，始终随种子同步；`customized = true` 只保护运营改过的 `item_value`；`seeded` 标记该行由种子管理，退出种子且 `customized = false` 的 `seeded` 行自动清理，额外语言与运营自建 key 永不误删；恢复默认直接回读内嵌 JSON 出厂值。
  - **权限 / 菜单 / 字典 / 默认配置**仍写在各表的 `data` 段。装载期关闭用户触发器，避免插入再触发业务写入。工程级默认内容模板由 `defaults.sql` 在每次 `schema.Apply` 末尾按工程补齐（等价旧 seed 085/159），不是表数据段。业务数据不进 `public/schema`。
- 裸 SQL 只减不增（`raw_sql_boundary_test.go`）；唯一 JSON 入口 `pkg/jsonx`（`json_import_boundary_test.go`）。
- 主键：对外实体 uuid（应用层生成）；纯内部流水与字典 bigint identity；只增分区流水用 UUIDv7。
- 鉴权只读数据库：`pkg/casbin` 的 p 策略用 (路径, 方法) enforce，`sys_resource` 统一管理后台导航和授权资源。目录、外链和空地址不产生授权，内部入口只能选择已注册路由，服务端按实际授权目标过滤导航。**代码里不写权限码**——路由注册只声明 handler 与中间件，`*web.Router` 不带权限参数（`.Scene()` 归组，`.Page()/.Fragment()/.JSON()/.Stream()` 声明协议），也没有 Declare* / 启动期核对链。
  - 新增需要独立策略的后台入口，权限由数据库数据决定。人工（或 AI 开发时自己）在 `sys_resource` + `sys_casbin_rule` 补齐资源和策略；漏了就是该入口对所有角色 403（含超管），由 `check-permission-gaps.sh` 拦住。
  - Open API v1 入口用 Bearer 令牌鉴权，按令牌 scope ∩ 账号权限判定；`/api/site/**` 是访客面，走访客会话、CSRF 与限流。
- RLS 顺序：先包 `pkg/rls.InProjectScope` → 再把连接角色换成非超级 → 最后 `require_rls_role=true`。
- 聚合口径：同一屏上的两个数字若回答同一批行，筛选条件抽成共享常量；多序列共用横轴时聚合粒度必须一致且由调用方统一传；桶键读回来必须还是同一时刻（`AT TIME ZONE 'UTC'` 写两遍，`::date` 不用）。

## 写操作

- 普通提交使用 Jet 原生 form + HTMX 4 标准表单编码与 HTML 交换；上传明确 multipart，复杂编辑器明确 JSON 输入。`wp-htmx` 协议层（`pkg/view/ui/src/js/ui/wp-htmx.ts`）只接 CSRF、响应校验、错误区、生命周期和前端成功动作，不另写普通表单 fetch 执行器。
- 查询用 `binding.Query[T]`（只读查询串）；普通写 body 用 `binding.Form[T]`（同一端点接受 urlencoded 与 multipart，非表单编码直接报错）；复杂输入用 `binding.JSON[T]`；文件上传用 `ginbinding.FormMultipart` 显式绑定（只接受 multipart，urlencoded 会被绑出假文件头），失败按参数错处理。三者统一设 `Cache-Control: no-store`、执行 `ValidatePresence` + `Validate`，绑定错变成 400 参数事实，并受 `cmd/write-contracts` 静态对账；需要显式错误处理的调用点用 `ParseForm`/`ParseJSON`/`ParseQuery`（同一套规则，只是不返回 `web.Result` 形态）。控制器出口统一 `func(c *web.Ctx) (web.Result, error)`：成功 `return web.Success(), nil` 或 `return c.View(...), nil`，失败 `return nil, err`（`facing.WithStatus` 保留状态码）。不直接调 `ShouldBind`/`ShouldBindJSON`/`ShouldBindQuery`：`ShouldBind` 按 Content-Type 自适应并把 query 并进表单，`ShouldBindJSON` 对空体静默得零值、对表单体报错文案不统一；带默认值的 DTO 会把「没提交」写成「要求默认值」。不新增按请求头猜协议的万能 binder 或模块私有同义包装，保留请求体上限。
- DTO 不复用展示响应对象作为请求；操作人和授权范围等可信字段由服务端提供，不开放客户端绑定。归属、状态、事务与锁仍归 service。
- 原生字段名与请求 tag 一致，ID 保持字符串；明确 checkbox、空数字、0、缺失/清空集合和完整替换/PATCH 语义。不得假设 Gin 自动理解任意嵌套表单下标，不新增通用 presence/表单 Schema。
- 普通表单不逐页拼 JSON；复杂编辑器只提供真实业务对象，发送仍由 HTMX 执行，不 stringify 后藏进普通字段。旧字段整形、旧执行器、旧别名不保留。
- HTML 成功才允许交换和前端声明的成功动作；失败只更新明确错误区，保留文件、富文本、焦点与未保存行。非法类型、重定向、网络错误与迟到响应不得触发成功动作。真实数据消费者仍使用明确 JSON 协议。
- 模板落地与属性门禁见 [internal/templates/CLAUDE.md](internal/templates/CLAUDE.md)。未迁页面是待实施缺陷，不是恢复旧提交链的许可。

一次用户可感知的写操作涉及两处以上持久化写入时，必须同一事务；事务边界由 service 决定，句柄从 model 下传（`…Tx` 方法）。
读-改-写必须行锁或原子 SQL。跨库/外部系统的补偿必须幂等、留痕、可重放并写明理由。
冲突一律打回（列出可定位的数据），不自动加后缀、不静默合并。
**批量要么全成要么全败**：不推算 skipped、不返回逐条回执；拒绝时把 id / 名称 / 原因放 `data.items`。
门禁：`public/test/architecture/tx_boundary_scan_test.go`（启发式，绿灯不等于没问题）。

## 测试

- **需求决定实现，测试验证需求**：不为旧断言改变业务、不保留错误架构。
- 分层：模块内 unit 测纯逻辑；接口链路走 `public/test/<mod>/feature`（真实 PG）；组件测试在组件包内。
- 表结构一律来自 `public/schema`（`support.NewMigratedPGTestDB` 克隆已载入 schema 的模板库）；测试**不跑迁移链、不重放 seed**；禁止手抄 `CREATE TABLE`。
- 断言等式而非各自的值；错误断言状态码 + 对外文案且不含内部原文；页面断言真实 HTML 片段。
- 计数与命名不是判据：`rg -c` 只是筛查起点，结论前回读语义；门禁绿不等于没问题。
- 构建 / 权限 / 工程隔离 / 事务等**事实校验**仍然有意义，不能用「门禁计数」替代交付。
- **不要没事干去跑全量测试。针对功能做单测就行**：默认只为本次改动的功能编写并运行单元测试，用包/用例限定范围（`go test ./internal/module/<mod>/...`、`go test ./public/test/<mod>/feature -run <Case>`）；**不得自行运行全量测试**（`go test ./...` 等），全量只在用户明确要求时执行。
- **真实 PG feature 包很贵，按用例下探**：每个夹具会复制模板库并跑一遍种子。改代码期间只用 `-run 'TestA|TestB'` 跑本次碰到的用例；**整包（不带 `-run`）每个模块只在收尾跑一次**，不要「改一处 → 整包 → 再改 → 再整包」。
- **先改完模块代码，再统一改测试**：重构的功能面在动手前就已确定，不要每个功能点都停下来写一轮测试。顺序是「模块代码一次改完 → 按新契约统一更新测试 → 定向验证 → 整包一次」。中途失败先定位到具体用例，不要用整包重跑来复现。
- **模块内的 `internal/module/<mod>/...` 单测便宜**（无 PG），改完一处可以随手跑；贵的只有 `public/test/<mod>/feature`。

## 流程

1. **规划先行**：一次改动先写「层归属表」（每处改动属于哪层、该层允许什么）；判据不齐不动代码。
2. **直接在 main 上改**：不开分支、不建 worktree（用户 2026-11-01 明确要求）。
3. **一次完整交接**：主代理只规划与验收，指定编辑代理一次改完、集中验收，不细碎分批停工。
4. **批次**：一屏/一域一个提交；先删旧形状，再建新形状；每批只放该批改动。
5. **验收四件**：`go build ./...` 干净 · 相关包 + feature 测试绿（feature 用 `-run` 定向，收尾整包一次） · 本次涉及的门禁脚本绿 · 门禁台账减条。
   `scripts/check-all.sh` 会间接跑 `go vet ./...`（全仓测试编译）与 workbench 的一批测试，属于用户明确要求时的整仓验收；日常按批次只跑本次相关的门禁脚本（如 `check-write-attributes.sh`、`check-i18n-keys-seeded.sh`、`check-write-fields.sh <模块>`）。
6. **收口**：反查过期注释、重复实现、形状漂移；做完的区域比动手前更少。改到的文件顺手清掉指向已删文档的指针（`docs_pointer_test.go` 只减不增）。
7. **提交**：中文说明改动文件与内容；精确暂存（逐文件 add），暂存里出现不认识的文件先查证。
8. 改规则文件前重新读取（桌面端可能并发改写）；文档更新与代码提交分开。

**不做的事**：不建兼容层 / 适配旧出口 / 「暂保留旧形状」；用「有意保留」「迁移期」「存量兼容」为错误架构开口子一律算缺陷。
存量问题只能在文档里**如实标为待实施**，不能写成许可。

## 门禁（会变红的判据）

**判据先于实现**：新边界先落一条判据让现状变红，再逐条修到绿；台账类判据双向登记（新增与清理未同步都判失败）。判据要指向修复方向，不能只报「违规」。门禁绿不等于没问题——启发式与台账式判据结论前要回读语义。

- `public/test/architecture/`：`controller_shape_test.go`、`internal_error_leak_gate_test.go`、`service_db_boundary_gate_test.go`、`contract_deps_gate_test.go`、`controller_i18n_literals_gate_test.go`、`route_registration_placement_gate_test.go`、`media_single_source_gate_test.go`、`page_view_dto_gate_test.go`、`controller_objects_test.go`、`controller_orchestration_test.go`、`text_domain_test.go`、`html_boundary_test.go`、`template_logic_test.go`、`module_boundary_test.go`、`router_boundary_test.go`、`raw_sql_boundary_test.go`、`json_import_boundary_test.go`、`model_gorm_tag_test.go`、`dto_shape_test.go`、`docs_pointer_test.go`、`write_surface_legacy_test.go`（旧写入口防回潮）。
- `scripts/`：`check-all.sh`、`check-permission-gaps.sh`、`check-i18n-*`、`check-empty-state-table-head.sh`、`check-shell-migration.sh`、`check-write-attributes.sh`、`check-htmx-api.sh`（纯静态 Go 扫描已统一迁入 `public/test/architecture/`，由 `check-static-scans.sh` 统一执行）。

## 指针

[README.md](README.md)（产品与快速开始）· [docs/ui-components.md](docs/ui-components.md)（后台 UI 部件字典）· [docs/quickstart.md](docs/quickstart.md)（二开速查）· [CONTRIBUTING.md](CONTRIBUTING.md)（本地起步、门禁、测试执行、提交）· [architecture.md](architecture.md)（拓扑、核心概念、部署形态）· [goal-and-requirements.md](goal-and-requirements.md)（产品目标与范围）· [SECURITY.md](SECURITY.md)（漏洞报告）· [internal/module/CLAUDE.md](internal/module/CLAUDE.md)（模块目录与分层细则）· [internal/templates/CLAUDE.md](internal/templates/CLAUDE.md)（模板契约、取词、HTMX、写基座、多端）· [pkg/CLAUDE.md](pkg/CLAUDE.md)（基础设施）· [public/CLAUDE.md](public/CLAUDE.md)（结构与静态资源）· [public/test/CLAUDE.md](public/test/CLAUDE.md)（feature 测试）· [scripts/README.md](scripts/README.md)（脚本清单）。