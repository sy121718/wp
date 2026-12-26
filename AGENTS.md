# AGENTS.md

go_wp = CMS + Visual Website Builder + Static Publishing Engine。**本文件是全仓唯一规则源**：架构判据、层边界、流程、门禁。
其他文档只引用本文件，不复制、不派生第二份判据。产品背景见 [README.md](README.md) / [goal-and-requirements.md](goal-and-requirements.md)。

开发阶段不做兼容：旧形状有问题就直接改掉——同步修改调用方与过期测试、删掉旧接口/适配层/双轨实现，不拿「时间紧」「重构成本高」维持错误架构。

## 架构

**MVC + Service**：

```text
View      internal/templates/**、pkg/view/ui/** 等  Jet + 原生 HTML / CSS / TypeScript（结构 / 显示格式 / 取词 / 交互）
Controller internal/module/<mod>/inbound/http  绑定与 DTO 校验 → 编排一个或多个 Service → 转交结果
Service    internal/module/<mod>/service  业务规则、校验、事务、查询编排及结果计算
Model      internal/module/<mod>/model    本模块表访问
```

- **Go = 后端**。Jet 模板、HTML、TS/JS、CSS 属前端，按资产职责分布在应用模板、公共 UI、编辑器与组件目录。不能仅凭父目录判断前后端。
- `internal/templates/**` 的 Go 仅供应用模板适配与资产嵌入等共享渲染设施使用。内化的通用 Jet 引擎在 `pkg/view/engine`，请求作用域、模板函数及渲染适配在 `pkg/view/jet`。这些位置都不放业务逻辑。
- 前端开发体验对标 Laravel Blade 的易用性（模板继承 / 布局 / 组件复用 / 全局取词 / 表单与统一交互能力）。这只是**体验目标**，不引入 Laravel 依赖、不照搬其全部功能、不在本仓再加一层包装链。
- 依赖方向单向：`cmd → routers → module/* → pkg/*`；`pkg` 不 import `internal`；`contract` 不被越级穿透。依赖按实际调用判断，包括组合根注入的回调。
- **启动层显式构造与接线**：`internal/routers` 负责平台基础、服务构造顺序、跨模块契约端口、HTTP 注册及生命周期。Service 构造函数接收数据库与实际契约依赖，在模块内部组合 Model；路由函数只接成品服务及实际挂载参数。组合根可以依赖 service/outbound，不直接依赖业务 model/dto。

## 语言

回复、分析、计划、报告、注释一律简体中文；代码标识符、命令、上游数据保留原文。

## 常用命令

```bash
go run ./cmd/assetbuild      # 首次克隆或改动 TS/CSS 源后先生成前端资产（go:embed 依赖）
go run ./cmd
go build -o app ./cmd        # 生产构建用包路径，且在 git 工作区内执行

# 以下整仓验收仅在用户明确要求时执行
go test ./...                # 全量（可 -race）
go vet ./...
bash scripts/check-all.sh    # 门禁全集（--with-db 含需要库的那组）
```

## 查证（不确定就先查，禁止凭记忆断言）

任何「某个库/框架能不能做 X」「它的签名/行为是什么」的判断，三档依次走，命中即停：

1. **本机源码与文档**。先查当前实际调用的实现与测试。仓内 HTTP 底座看 `pkg/web`，内化 Jet 看 `pkg/view/engine` 与其 [上游基线](pkg/view/engine/UPSTREAM.md)，项目接线看 `pkg/view/jet`。外部依赖按 `go.mod` 版本查 `$GOMODCACHE/<mod>@<ver>/` 的源码、README、文档与用例。上游说明不能覆盖仓内改动。
2. **context7**：本地未命中时按 `context7.json` 的映射查（`jet → /cloudykit/jet`），接口 `https://context7.com/api/v1/<owner>/<repo>?topic=..&tokens=..&type=txt`；查到新事实回填该文件。
3. **最小可跑样例**：文档说不清时写 10 行 `go run` 实测，把输出贴进结论。

判据：结论里出现「某库不支持 / 做不到 / 只能这样」而手里没有文档路径或样例输出 → 判失败。

## 响应协议

| 场景 | 形态 |
|---|---|
| 后台页面与局部界面请求 | 路由绑定视图或控制器显式选模板，Jet 渲染业务事实并返回 HTML。整页与局部响应复用同一区域结构 |
| 整页或片段失败 | 真实状态码与[公共错误模板](pkg/view/ui/templates/admin/errors/)。局部失败只更新发起宿主的错误区，保留输入 |
| 只需操作消息的界面写入 | `error` 处理器自动使用 Action，JSON 消息回执，响应头 `X-UI-Action: 1`，`code` 等于真实 HTTP 状态 |
| 数据消费者（外部 API、编辑器结构化数据） | JSON `{code, message, data}` + 真实状态码 |
| 独立文档与字节流（编译预览、下载、图片、SSE、采集 204） | 各自明确协议；已写 body 后用 `response.ErrHandled` 表示已处理 |

- 浏览器链接和表单按原生语义发起请求。局部交互由 Jet 声明目标、交换方式与成功动作，共享 TypeScript 校验并更新区域。后台、画布和访客界面不引入 HTMX 运行时、请求属性或事件。
- **Jet 定义界面，Go 不写界面**。标签、属性、文案、界面 URL 和更新目标归模板。业务 Go 不拼 HTML、成品属性串、DOM 选择器或导航配置。
- **按服务结果选择控制器签名**。纯操作用 `func(c *web.Ctx) error`，绑定失败直接 `return err`，成功路径可直接 `return h.svc.Update(ctx, req)`。按原有守卫注册 `g.POST(path, guard, h.Update)` 即可，注册时确定 Action 协议，不需要模板或重复的成功包装。
- 固定视图或数据响应使用 `func(c *web.Ctx) (any, error)`，绑定失败 `return nil, err`，服务结果可直接 `return h.svc.List(ctx, req)`。Go 允许在这里返回 `(*dto.ListResp, error)` 等具体类型的结果。注册时识别的是控制器签名，不接受任意具体返回类型的函数。数据接口明确声明 `.JSON()`，HTML 入口必须[绑定视图](pkg/web/view_binding.go)。
- HTML 绑定可写在单条路由末尾 `.Page("路径.html")` / `.Fragment("路径.html")`，也可在模板文件头以 `{* @route GET /admin/example *}` 声明方法和完整路由模式。模板头默认绑定整页。可选 `block=块名` 或 `bare`，两者互斥，均确定为局部响应。`{* @route POST /workbench/diagnostics bare *}` 渲染独立片段，跳过后台导航与权限公共数据注入，保留原路由鉴权和请求语言。独立片段文件可用 `.Fragment()` 指定协议。路由末尾无参 `.Page()` / `.Fragment()` 在没有模板声明时按路由模式去掉首个斜杠并加 `.html`。组上的协议声明本身不启用默认路径。动态模式显式绑定。冲突、缺少绑定、无效目标和未注册声明在装配期拒绝。
- 需要按请求显式选模板、定制成功结果或处理独立响应等情况再使用 `func(c *web.Ctx) (web.Result, error)`，例如 `c.View`、`c.Fragment` 或 `c.Block`。这种签名需要消息回执时显式声明 `.Action()`。所有签名的错误都由共享出口按协议处理。
- `internal/routers` 一次装配视图端口。后台请求事实（CSRF、授权菜单树、资源名称和图标、权限判定等）经 `pkg/view.SetAdminPort` 提供。`pkg/view.InstallOnRouter` 接入公共数据准备、成功和失败出口，所有模块挂载后调用 `router.BindViews()`。独立测试按所用路由范围接线。业务模块不重复装配或另建直写、转发出口。
- 路由按真实职责声明响应协议，在鉴权、CSRF、限流、请求体拒绝之前可识别。不按路径前缀或请求头猜测协议，不机械复制 HTML/JSON 双端点。
- 输入与输出协议解耦：普通 form、明确 multipart、复杂编辑器 JSON 都可以返回 HTML。普通 UI 不再使用 JSON→DOM 解释器。
- 只提示结果、由发起模板决定刷新、关闭或跳转的操作使用 Action。回执包含 `code` 和已取词的 `message`，可选 `data.fields` 为字段名到消息的映射，`data.items` 为明细数组，每项有 `message`，可带字符串 `id`、`name`。不带业务对象、HTML、选择器或跳转指令。普通数据 JSON 不能触发界面成功动作。
- 需要新行、列表、预览、编辑表单、实体链接或多区域替换时仍用 HTML 片段并复用 Jet 结构。已有 HTML 端点不因返回通用成功结果而自动切换协议。
- 成功导航只由发起模板显式决定。界面提交不通过服务端重定向或专用响应头控制导航。失败、网络错误、非法类型和迟到响应不得执行成功动作。
- 错误片段不携带登录页或整页壳。错误模板自身失败时使用[内置最小模板](pkg/view/ui/fallback.tmpl)，保留原状态、请求语言、可用的请求 ID 和安全明细，不递归、不泄漏内部原文，已写出的流不重写。

## 分层判据

**按职责语义逐项判层**。业务层负责把请求所需的结果算好再交付。service 统一处理规则、计算与数据派生，model 执行表查询、聚合 SQL 和锁操作。视图基座、Jet 和 JS 不补算业务结果。真实内容及其译文仍是业务数据。

- **控制器只编排，零计算**。控制器不限制行数和语句数，按实际职责验收。通过统一绑定入口触发 DTO 基础校验，转交可信请求上下文，按需编排一个或多个业务服务，依路由协议选择模板和响应出口。绑定失败、服务报错等协议分支直接转交共享出口。多项独立取数可以直接编排，不为压缩代码或减少调用次数增加纯转发层。
- **业务判断和一致性归 service**。跨结果匹配、合并计算、筛选排序、分页、状态判断和需一致性保障的事务由业务层统筹。控制器及其私有辅助函数不做上述工作，不循环查数、不加工显示格式。需要关联的数据按契约批量取回，纯显示格式交给视图。
- **业务结果与显示分开**。金额、合计、比例、独立于界面的业务分级和当前状态允许的动作由 service 按统一口径给出。Jet 负责取词、纯显示格式、样式、界面路由与操作入口，浏览器按声明触发请求。业务动作资格与路由授权分别核验，提交时服务端重新校验，不能信任客户端回传的可用状态。
- **金额精度**。以分为单位的金额由 service 按十进制精确解析为 `int64`，换算前检查溢出。写入拒绝非法金额。读取可能缺失或损坏的金额时，交付明确的有效状态，区分合法零值。Jet 仅对有效整数分调用 `money`，禁止用乘法等表达式强转字符串或经浮点数中转。
- **样式完全由前端决定**。颜色、徽标视觉分档、图标、布局、控件显隐或置灰、动效由 Jet、CSS 与 JS 决定。整个后端包括共享 Go 辅助函数都不得替界面选样式，也不得把视觉选择包装成业务状态或等级。按字段来源和真实用途判断，不按名称判断。用户编辑并保存的主题与设计配置是业务数据，构建器可按这些输入编译产物。
- **查询式分页**。service 复用共享分页工具，归一查询条件、页码与每页条数，确定有效页和查询范围。model 按同一筛选口径执行计数与取数。service 随本页数据按需一次给齐总数、总页数、当前范围、前后页、页码窗口及省略位置、当前项与可用状态、目标页参数。调用方无需二次取数或计算。
- **分页交互**。公共部件直接遍历结果，模板声明路由并沿用当前筛选，点击即用给定参数发起请求。控制器、视图基座、模板函数和前端均不推算页号、边界、窗口或省略位置。业务 Go 不拼界面 URL、HTML、成品文案或 DOM 配置。
- **公共分页**。业务层通过 [共享分页结果](pkg/pagination/pagination.go) 的 `NewPage` 或 `NewResult` 交付分页事实。[公共部件入参](pkg/view/ui/props.go) 接收计算结果和模板指定的路径、参数名，[分页模板](pkg/view/ui/templates/admin/partials/pagination.html) 直接遍历并沿用筛选条件。其它列表按实际调用链核对，不在控制器、DTO 取值方法或渲染阶段补算。

重构以真实消费者为准。先写清保留与改变的行为，再沿实际调用和装配检查输入、返回值及副作用。把整段页面加工搬去 service、给旧实现改名或多套一层转发都不算完成。改动范围覆盖完整调用链，避免顺手扩到无关模块。

### 业务模块（internal/module/<mod>/）

| 目录 | 只准 | 一律禁止 |
|---|---|---|
| dto | 请求基础校验（必填、类型、格式、长度、范围、数组元素的 tag / Validate），以及**返回给 JSON 调用方的响应对象** | 业务规则、数据库查询、表单编码适配；换语言就要重算的**界面**成品句（已取词的 Err/ErrMsg、后端为页面拼的标签句）、界面属性映射、语言注入字段、import service/model |
| service | 业务规则、校验、事务边界、CRUD/list、结果计算、分页与聚合、多表拼装成业务对象；交业务事实；跨模块一次性批量取数再本地匹配/计算（Fetch-First, Compute-Locally） | 取词（`i18n.Translate` / `TranslateFunc` / `templates.Translate`）、自造界面词条、把已取词句子或 HTML 塞进 data、`*PageResp`、import templates / pkg/view 的业务包装、循环内 N+1 或乒乓调跨模块端口、对外导出直接接收 `*model.Model` 的 `New*` 构造 |
| model | 本模块表的原子读写与 `*Tx` 原语（按语义分开：`CreateTx`/`CreateBatchTx`、`PatchTx`/`ReplaceTx`/`UpdateBatchTx`、`DeleteTx`/`DeleteBatchTx`，只接 `tx` 不自开事务）、**本模块内多表 `JOIN` / 关联**、统一轻量 `Basic` 投影（`GetBasic`/`ByIDs`/`ListAllBasic`）、独立分页筛选与重聚合 SQL | 业务规则、跨聚合事务、跨模块直连或 `JOIN` 别人的表、import service |
| contract | 接口 + 不可变 DTO（优先用 Go 类型别名 `type Xxx = dto.Xxx` 直透，减少结构体拷贝；跨模块读口优先提供轻量 `Basic` 投影的 `ByIDs`/`BySKUs`/`ListAllBasic` 批量方法） | import 别人的 service/model、反向依赖 builder/core、**在跨模块 contract 接口上引入泛型参数** |
| enums | 枚举、**业务错误声明**（key + 状态码；文案归词库，声明里不抄中文） | 取词、拼句；**不要求登记按钮/标题等界面 key** |
| inbound/http | 按「控制器只编排，零计算」绑定并校验 DTO、传递上下文、编排服务和选择出口（同一模块统一主 Handle，不按“页面 vs JSON”拆成 `*Handle` / `*PageHandle`） | 第二段业务逻辑、拼 map/串/前端 URL、取词、编译归一；直接 import `model`、数据库接口或驱动（含 `database/sql`、`gorm`）、`pkg/database`、`pkg/rls`、`pkg/casbin`；私造 `run*Write`/`bind*Form`/`toAnySlice` 薄包装 |
| outbound | 外部系统适配与真环断环适配 | 业务规则；非真环/单向依赖时为传字段强造二传手适配包 |

- **按语义复用**。DTO 与 service 使用的数据含义、来源和生命周期一致时直接复用，避免同形结构逐字段搬运。脱敏、外部解码或业务计算产生新语义时再转换。固定列更新由 model 提供语义明确的写原语，service 决定写入时机，不向上暴露任意列更新。
- **界面 key 与业务模块无关**：模板直接写 UI key + 中文兜底，用全局 `t`。**不在模块 enums 里登记按钮/标题这类界面 key**，也不从 handler/service 传翻译函数、不提前取词。
- **业务字段名称恰好含 Title/Text/Label 不是越界证据**：商品标题、文章正文、**真实译文数据（用户/编辑录入的多语言内容，不是界面词条）**、存储的 HTML 内容都是业务事实，可以进 dto 与 JSON。判据是「这是不是后端替**界面**拼的、换语言/换样式就要重算的成品句」，不是名字，也不是出现语言的字段。
- **模块粒度、单向契约与轻重分离**：核心业务模块保持领域独立粒度（通常 5k–20k 行，如 `payment`、`shipping` 等独立重域单独建模块，不硬塞进已有大模块也不把多域揉成一个巨包）；新模块优先设计为上下游单向依赖，同一 `Service` 对同一下游模块只持有一个精简 `contract` 字段（架构门禁 `TestServiceDownstreamContractFieldCap` 硬上限 ≤ 2），避免新增双向环、假 `outbound` 二传手（由 `TestCrossModuleOutboundAllowlist` 白名单锁死）与散落 `Set*`（晚接端口统一收进 `Link`）。数据访问坚持**轻重分离**：基础写原语按语义分开、基础读口提供统一轻量 `Basic` 投影与批量/`All` 查询（大表 `All` 必带范围或上限），重分页列表与统计聚合（新老客户、销售趋势、RFM 分级等）单独写专用 SQL。
- 按业务子域组织控制器与 service，禁止按单页/单动作机械拆碎片文件或抽低复用一两行包装；复用现有公共分页（`pagination.Result[T]`），**严禁**制造 `BaseRepository[T]` / `BaseCRUDService[T]` 泛型增删改查基类，不做 SPA 迁移。

### 平台与横切（internal/ 其余）

| 包 | 只准 | 一律禁止 |
|---|---|---|
| routers | 平台装配、显式服务构造、跨模块契约接线、HTTP 注册与生命周期 | 业务逻辑、SQL、直接 import 业务 dto/model |
| builder/** | 构建期编译与组件；`builder/publish` 是应用侧发布适配层（把应用编译、守卫解析、主题合并、站点语言与路由快照注入 `pkg/publish`） | 控制面 DB 写、访客请求处理；发布内核实现与反向 import build/artifact |
| middleware | 应用中间件、后台请求上下文、访客静态访问守卫与缓存接线 | 业务规则、跨模块写 |
| templates/** | 模板资产及应用侧嵌入、加载与渲染适配，见 [模板目录](internal/templates/CLAUDE.md) | 业务规则、业务计算、控制器或服务语义 |
| 模板渲染调用 | 页面、局部界面与错误响应；按声明或显式选择真实模板并传业务事实 | Go 拼标签、属性、界面 URL 或浏览器 UI 配置 |

### 基础设施（pkg/）

| 包 | 只准 | 一律禁止 |
|---|---|---|
| binding | 按声明协议绑定与基础校验，具体入口见「写操作」。`ListQuery` / `WithListQuery` 辅助保留列表条件 | 业务校验、猜测协议、业务处理器绕过统一入口直接绑定（仅文件上传走严格 multipart） |
| facing | 错误事实（key + 状态码；`facing.Msg` 的兜底是**消息事实**，合法保留） | 取词、日志 |
| response | 数据 JSON、界面操作回执、共享消息解析与状态码 | 业务语义 |
| web | HTTP 底座、路由与协议元数据、`web.Result`、请求期 `Assign`、`BindViews`、服务结果分发与 `c.View` / `c.Fragment` / `c.Block` | 业务语义、拼界面、按请求头猜协议 |
| view | 视图公共上下文与出口，`InstallOnRouter` 装配 `PrepareResult`、`FailScene` 和成功提示等 | 业务逻辑、数据派生、按模块定制包装 |
| view/engine、view/jet、view/ui | 通用引擎、Jet 接线与显示函数、公共模板部件与交互资产分别归位。`FactOf` 和请求语言作用域在 `view/jet` | 引擎感知业务或具体浏览器请求实现、取词层读模型、Go 拼界面 HTML |
| middleware、openapi、lifecycle、seo、uispec、database/retention | 各自的通用能力，应用侧接线留在组合根或模块入口 | 业务规则、跨模块写 |
| pagination、utils/money | 共享分页计算供业务层复用，金额纯显示格式供模板调用 | 包内混入业务口径、控制器或渲染阶段推导结果、为业务层生成界面链接 |
| i18n logger database cache rls jsonx storage utils | 基础设施；`storage` 是磁盘与存储契约（上传策略在 `storage/upload`）；`web` 是 HTTP 底座与请求期工具（`web/pathkit` 路径与 URL 模式、`web/safepath` 安全回跳、`web/actor` 操作人、`web/reqparams` 请求参数、`web/reqscope` 同请求只查一次、`web/bulkids` 批量 id、`web/sitehttps`、`web/readyz`）；带返回值事务统一用 `rls.InProjectScopeTx[R]` / `database.WithTx[R]`（以 `Tx` 结尾对齐门禁），切片转 `[]any` 统一用 `utils.AnySlice[T]` | import internal/** |
| auth casbin crypto captcha mailer queue validate datarule enums | 能力包（provider 型带 `provider/` 实现） | 业务语义、import internal/** |

### 前端层与入口

| 位置 | 只准 | 一律禁止 |
|---|---|---|
| internal/templates/** | 模板资产：结构、样式、标题/菜单、徽标样式、空态、时间/金额显示格式、分页结果呈现、取词、表单初值；同目录的 Go 只做渲染基础设施（引擎适配、嵌入） | 业务规则的第二份实现、金额求和与库存合计、后端口径的聚合、**业务 Go 代码** |
| pkg/view/ui、pkg/builder/editor、internal/templates | 公共 UI、编辑器与应用专用资产，`internal/templates/static_embed.go` 按逻辑路径合成 `/static` 资源。`public/static` 不作为共享交互源 | 业务计算、复制公共部件或直接维护生成物 |
| cmd/** | 进程入口、装配、结构与系统数据装载命令 | 业务逻辑 |
| public/schema | **结构唯一来源**：一表一文件（建表 / 约束 / 索引 / 外键 / 系统数据分段）+ base.sql 全局对象 + defaults.sql 启动期补齐；**不承载 `sys_i18n` 词条数据** | Go 业务逻辑、逐版本迁移链 |
| public/lang | 系统词条默认源的**唯一维护源**：`{zh-CN,en-US}/<module>.json`，由本目录的 `go:embed` 资源包交给 `pkg/i18n` 装载；分组名与 `modulekit.Manifest.I18nShards` 对齐 | 业务逻辑、运营词条（运营改动只进 DB） |
| public/test/** | feature 链路测试与架构门禁（`architecture/` 纯扫描、`viewtest/` 真实渲染集成） | 被生产代码 import |

- **Go 与 TS 契约**。按真实序列化与请求编码，从 Go 类型生成浏览器使用的声明，随源同步生成物和消费处。已生成的字段不在 TS 另抄一份。网络输入先按未知值核验结构和实际消费字段，类型声明不代替运行时校验。DOM 句柄、焦点、未完成输入等浏览器状态由 TS 管理。普通 Jet 表单不生成客户端 SDK。
- **构建与分发**。类型检查覆盖声明自身，构建和检查使用 Go 模块锁定的工具。候选版本只在隔离快照中试验。声明不产生浏览器请求，普通后台页面不加载画布整包。通用交互先复用公共 UI，业务模块只管理自身状态和依赖。按实际使用加载重型脚本、样式和数据，隐藏面板存在不代表已启用。验收查构建产物的传递依赖和浏览器请求，覆盖未启用、首次启用、重复进入与切走后迟到。操作见 [前端契约与验收](docs/frontend-typescript.md)。
- **后台 UI 部件**。优先在原生 HTML 元素上使用 Jet 指令，复杂布局可直接 `yield` 公共块。新页面复用 [公共骨架](pkg/view/ui/templates/admin/partials/) 和全局短标签，禁止重复手写表单壳与裸成功 HTML。字段用原生 `input`、`select`、`textarea` 上的 `x-field`，具名插槽用 `<template x-slot="…">`。分页直接消费服务交付的结果。示例见 [部件手册](docs/ui-components.md)。
- **模板可读性**。优先保留原生标签、表单归属、字段名和可访问标签。日期区间在 `<div x-date-range>` 内按起止顺序放两个原生日期输入。空态用 `<div x-empty>` 包含实际正文，独立操作条用 `<div x-form-actions>` 显式绑定保存权限。新代码禁止用 `include + map(...)` 传组件参数，复杂复用可用具名参数与默认值。保留传递已有数据的必要 `include`、公共块与 `t` 的具名插值。只有一个调用点且仅转发的空壳可合并，保留独立路由、递归与作用域语义。
- **抽屉复用**。独立响应的抽屉保留路由和片段根。与整页共用表单时，可直接在抽屉文件内定义具名块，整页导入并调用该块。多个入口仅共享字段时，提交地址、保存权限与关闭行为留在各自的表单，按实际提交范围复用字段。
- **远程抽屉**。按 Jet 展开后的模板及其引用检查片段，编译期分支、插槽可以使用 `<template>`，最终响应禁止保留 `<template>` 等受限标签。带运行时模板的预览控件独立引入，远程抽屉中不用 `x-thumb`。多个动作有不同权限时，用明确的路由分别挂载守卫。需要同时读取和操作时，主守卫对应动作，追加读取守卫。所有守卫通过后才可显示入口，资源名称和图标取自主目标，复合路由不单独授予。
- **页面与操作**。按页面阅读顺序组织筛选、列表和行操作。含多层条件、循环或格式化的单元格分行写，复杂展示可提取到同文件具名块。只读时间区间可用 `<span x-time-range>`，徽标可用 `<span x-badge tone="success" t="discOn">启用</span>`。独立 `<form x-action method="post">` 可直接写原生字段与提交按钮，不能嵌套表单。外部按钮用 `form` 关联操作表单的唯一 `id`，按同一权限控制按钮与表单。非默认 `swap` 显式指定目标，保留错误区。抽屉按钮可自定义正文。两者按地址分别检查 POST 和 GET 权限，操作资格和额外写权限单独声明。
- **字段和局部控件**。紧凑筛选栏用 `x-filter-field`，已有容器且仅需读屏标签时加 `sr-only`。保留复合控件的分组、标签和交互属性。`x-field` 上成对声明的 `data-show-if-field` 和 `data-show-if-value` 作用于字段外层。`field-hidden` 控制外层初始隐藏，原生 `hidden` 仍作用于控件。`x-field` 自动关联非空帮助与错误，`aria-describedby` 只需补充额外说明。标签页初始面板在 `x-tabs` 上用 `active` 指定一次，按钮和面板共用 `panel`。`x-bulk-bar` 默认取已选数量词条，`x-bulk-btn` 直接使用原生提交属性。按钮正文与 `label` 只选其一。增强控件销毁时释放监听并恢复原生结构，重新挂载日期区间后仍能使用原有快捷按钮。
- **公共表格**。用 `<table x-table>` 时，模板按路由授权和业务资格分别声明批量选择 `:selectable` 与行操作 `:actions`，公共部件不从按钮或路径推断权限。表头插槽只写业务列。行首用 `x-row-check` 或 `x-row-check-for`，行末用 `x-row-actions`。树表在表格上保留 `data-tree-table`。批量表单在表外时，表格的 `check-form` 和行内 `x-row-check-for` 的 `form` 指向同一表单 ID。勾选字段用静态 `name` 对齐写入契约。行级 `:selectable` 为假时保留空格，`disabled` 保留禁用框。单个操作的条件写在操作格内。表内 `x-empty-row` 和 `x-empty-cell` 按实际表头跨列，不重复传表级开关或手算列数。
- **窄屏列名**。后台脚本按单行表头为列位明确的普通单元格补 `data-label`。需要自定义、无脚本也要显示或表格有多层表头、复杂合并行时，由模板显式提供标签。
- **元素与分支**。循环与条件优先用 `x-for`、`x-if`，动态属性用 `:attr`，正文与属性取词用 `t`、`t:attr`。同一字段的多项字符串比较可在 `<template x-switch="表达式">` 里分行写直接子级 `<template x-case="静态值">`，最后可加一个无值 `<template x-default>`。同一目标属性只声明一次。未知指令、用错宿主或分支、重复绑定等按 Jet 编译诊断定位原文件与行号。
- **编辑器提示**。[HTML 自定义数据](docs/html-custom-data.json) 提供指令补全、参数说明和插槽名候选。需要时在本地编辑器中将 `.jet` 关联到 HTML，并让 `html.customData` 指向该文件。实际参数、插槽归属与表达式以 Jet 编译及真实渲染为准。修改 [注册表](pkg/view/jet/sugar_components.go) 或模板组件声明后运行 `go run ./cmd/jet-html-data` 并同步生成物。`go run ./cmd/jet-html-data -check` 已纳入 `bash scripts/check-jetcheck.sh`。
- **按需加载与权限**。主内容随页输出，独立权限或重查询区域按需加载。链接和表单可用 `x-can`，指定资源链接用 `<a x-resource href="/…"></a>`，条件区块用 `canAccess(path, method)`。Jet 在服务端决定是否渲染。共用数据的页面和片段复用模板，页面可读不代表有权写入，服务端独立检查每次请求。
- **局部读取与生命周期**。局部 GET 用 `data-read-*`，按需区域可用 `<div x-widget>`。抽屉入口用 `data-drawer-open`，远程入口加 `data-drawer-src`，本地模板用 `data-drawer-open="#id"`。控件在动态插入后按作用域初始化，重复扫描不重复注册，移除或切换后不允许旧请求覆盖当前内容。
- **后台模块模板目录**。`internal/templates/admin/<mod>/` 顶层放继承 `../layout.html` 的完整页面。抽屉片段不带布局，放入 `drawers/`，由共享抽屉加载到 `[data-drawer-body]`。本模块专用部件与其他局部片段放入 `components/`。子目录引用全局部件用 `../../partials/…`。

## 取词与文案

- **词条 key 是完整、扁平的语义标识**：仅用 ASCII 字母数字，首字符为字母，长度 1–15；不含点或其他层级分隔符，不通过前缀、后缀、format 或模板动态拼接产生。分类用已有 category 字段，不编码为 key 路径；不机械截断，不用随机编号或哈希代替语义命名。
- 一个 key 表达完整语义，译文允许具名占位参数，不拆成多个词条拼句。同 key 可有多语言记录，数据库按 `(item_key, lang)` 唯一。UI key 直接写在 Jet；业务错误、消息事实的完整 key 在 enums 声明，调用处引用常量；Go 常量标识符不受 15 字符限制。
- 此约束不适用于路由名、业务状态、SEO 算法检查项、内容字段路径和内容翻译哈希。带参数的错误载荷不是 key 本体，不对整条载荷套用 15 字符限制。未整改模块如实列为待实施，不新增旧形状、兼容别名或放行白名单。
- key 改名同步真实消费者、词库与门禁；检查完整字面量、唯一性及真实中英文命中。迁移保留自定义译文与额外语言，目标冲突整批回滚；重复运行完整 seed 后不得补回已退役 key。不能因为扫描器只认识点分 key 而把短 key 漏查当通过。
- **词条默认源与恢复默认**：出厂值只在 `public/lang/{zh-CN,en-US}/<module>.json`；`sys_i18n.customized` 只保护运营改过的 `item_value`，`scope` / `http_code` 等代码元数据始终随种子同步。种子摘要不匹配时停止同步并阻止写服务就绪；升级、首次分类与恢复步骤见 [docs/i18n-l10n-upgrade.md](docs/i18n-l10n-upgrade.md)。

- **取词归共享出口**。模板用请求作用域的全局 `t(key, fallback, args...)`。响应消息由 `pkg/response` 按请求语言统一解析，见[操作回执与界面错误](pkg/response/action.go) 和[数据响应](pkg/response/response.go)。
- 按请求语言的**注入**只归共享渲染基础设施（`pkg/view/jet` 的 `AttachScope`/`Inject`、`pkg/view`）；模块不重复接线。
- Go 侧出现 `TranslateFunc(` / `templates.Translate(` / `Prepare*View(` 里的取词即越界。
- **业务错误**在声明处只给 key + 状态码（`enums.Err(key)` → `facing.WithStatus(...)`）；整页、片段错误和操作失败共用 `response.ResolveFailure`，操作成功用 `response.ResolveSuccess`。错误模板仅展示安全消息与明细，不另判状态选词。缺词给归口文案，不把裸 key、编码明细或内部原文交给前端。
- **不要求 service 为页面 UI 产出 `facing.Msg` / `facing.Labeled` 或业务枚举**；页面 UI 的文案归模板。
- 状态码沿真实语义：400/422 参数 / 401 未登录 / 403 无权限 / 404 不存在 / 409 冲突与版本 / 413 请求体 / 429 限流 / 500 其余。
- 401/403 按已声明的路由协议输出，不因客户端头改变鉴权结果，不跳转、不把登录页塞入局部界面。

## 架构不变量（注释以「AGENTS.md 不变量 N」引用）

**工程与站点分开判断**。一个 Project 可有多个 Site。工程决定数据归属与 RLS 范围，站点决定本站的展示、域名、发布空间和销售范围。站点作用域的操作在已授权工程内核验站点归属。共享实体的存在、站点投放和有效发布分别判断，不能互相替代。验证隔离时分开检查跨工程和同工程跨站点。

1. **控制面与访问面分离**：分四档判定，不要混为一谈。
   - **普通页面 GET（访客）**：在站点 Host 快照解析出的发布空间内，由 PublicationStore 的激活状态决定 URL 对应的静态文件。未知或已停用的访客域名不回落到其他站点。不查控制面数据库、不运行 Jet、不解释 AST。
   - **明确注册的访客业务端点**（购物车、会话、订单、AI 采集等）：按自身鉴权、CSRF、限流与模块契约处理。站点相关端点从可信 Host 上下文取归属，缺少归属时按端点协议处理，不接受客户端任意指定工程或站点。数据消费者用 JSON，实时业务区域可执行固定受控 Jet 模板。能力必须在数据库侧逐条登记鉴权策略（或明确列为访客面），并隔离会话、缓存、语言与产物版本。
   - **构建与预览**：在控制面解析文档与模板，不服务访客整页请求。
   - **禁止任意运行时文档渲染**：动态业务区域不得回读页面/区块 AST，不恢复已退役的任意文档片段出口，不改变访客完整页面的静态发布主链。

   两处既有特例仍然成立，但不是新例外：`POST /analytics/collect`（只写一条、响应恒 204）与 AccessGuard 只读访客会话（不查 PG、不写、不续期、fail closed）。
2. **两条发布路径共享同一管线**：Page 与 PresentationInstance 都走 Publish Compiler → ArtifactStore → PublicationStore。
3. **Blueprint 用完即弃**，ContentTemplate 每次构建参与。
4. **Binding 不是 Query DSL**：Document 只存白名单 FieldBinding/CollectionSource/MediaBinding。
5. **确定性构建**：同一输入产生相同 Artifact 字节。
6. **冻结边界不可越权**：模块、组件、协议各有负责与禁止范围（[internal/module/CLAUDE.md](internal/module/CLAUDE.md)、[internal/templates/CLAUDE.md](internal/templates/CLAUDE.md)）。
7. **构建期数据源依赖方向**：共享形状在 `pkg/builder/source`；契约包不得反向 import `builder/core`（`public/test/architecture/contract_deps_gate_test.go` 判传递闭包）。
8. **模块自装配 + 显式组合根**。模块在 `inbound/http/<mod>_router.go` 暴露 `New<Mod>Module` 与 `Setup`。模块自己的 `Deps` 逐项声明 `Platform *platform.Platform` 与所需的窄契约，读依赖只给读口。模块内部构造服务、组合本模块 Model，`Setup()` 使用已注入的依赖挂载路由和副作用。真环或晚接端口收成一个 `Link(Deps)`，采用回接函数时后构造模块的 Config 必须提供该函数。
   - `internal/routers` 按依赖顺序创建模块、分发共享实例、完成晚接并调用模块入口。开放 API 网关先于模块路由，发现信息在路由挂载后收集。模块提供任务，组合根统一注册、启停并管理生命周期。
   - `pkg/platform` 只承载平台句柄。不得查找业务服务、注册全局工厂或恢复反射容器、包级自动装配、进程级全局单例、统一业务服务参数袋。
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
- **授权与导航**。`sys_resource` 同时维护路由、层级、名称与翻译键、图标、排序和导航显隐。内部入口从已注册路由选择。地址允许留空，留空不改变类型。目录、空地址和 HTTP(S) 外链不产生本站授权。只有可导航的 GET 页面成为内部链接。服务端生成授权导航树，隐藏导航不撤销授权，子项授权不自动授予父项。
  - `pkg/casbin` 按实际授权目标的路径模式和 HTTP 方法执行策略。路由声明处理器、守卫及协议，模板与导航依据路由注册的授权元数据判断，动态路径先归一为模式，多个独立守卫须全部通过。代码不依赖菜单码、权限码或前端映射表。请求内只复用同一身份和授权目标的视图决策，真实请求的中间件独立执行。
  - 新增需要独立策略的后台入口，权限由数据库数据决定。人工（或 AI 开发时自己）在 `sys_resource` + `sys_casbin_rule` 补齐资源和策略；漏了就是该入口对所有角色 403（含超管），由 `check-permission-gaps.sh` 拦住。
  - Open API v1 入口用 Bearer 令牌鉴权，按令牌 scope ∩ 账号权限判定；`/api/site/**` 是访客面，走访客会话、CSRF 与限流。
- RLS 顺序：先包 `pkg/rls.InProjectScope` → 再把连接角色换成非超级 → 最后 `require_rls_role=true`。
- 聚合口径：同一屏上的两个数字若回答同一批行，筛选条件抽成共享常量；多序列共用横轴时聚合粒度必须一致且由调用方统一传；桶键读回来必须还是同一时刻（`AT TIME ZONE 'UTC'` 写两遍，`::date` 不用）。

## 业务一致性

- **错误必须可追踪**。Go、TS、脚本与检查工具显式捕获每个错误，包括回滚和清理失败。按原因传递或处理，保留主错误、失败步骤和排查上下文，对外仅返回安全信息。禁止空吞、假成功，禁止用注释或整段、整文件豁免绕过检查。

- **同一指标一个权威口径**。明细、汇总、导出与写入对齐归属、范围、时点、状态、单位和舍入规则，区分历史快照与当前值。部分时段缺明细时，整个窗口采用同一可验证口径并标明。跨模块对齐标识语义和规范化方式，区分缺失、读取失败与合法零值，读取失败不得报成功。
- **状态迁移可落库**。同一业务动作从不同入口进入时，合法前态、迁移条件和副作用一致。逐项核对数据库约束、触发器与写入条件，验证并发、重复请求和失败回滚后的状态。
- **资金与预占可追溯**。资金变动关联原业务、币种、金额及冲正依据，按累计已生效和处理中额度核对上限，流水能对回余额。预占、消耗与释放按归属对象和资源范围核对，不动用其他业务占用的份额。
- **批量关联有明确身份**。用稳定实体标识关联明细与请求值，核验归属、缺失、重复和数量边界，不靠排列顺序推断对应关系。外部副作用以业务身份和请求范围确定幂等边界，持久记录尝试与结果。结果未知时先对账再决定重试或补偿。自动重试耗尽后仍需有核对与恢复入口，重放不得重复生效。

## 写操作

- 普通写操作使用原生 POST 表单，Jet 在 `<form x-write>`、`<form x-drawer>` 上固定 POST，可省略 `method`。普通 `<form data-write>` 显式声明 `method="post"`、`action`、`data-write-target` 与 `data-write-swap`。确认由 `data-confirm` 声明。访客表单用 `data-write-session="visitor"` 区分会话与令牌。
- [原生表单](pkg/view/ui/src/js/ui/native-form.ts) 采集实际表单与提交按钮，复用[共享请求处理](pkg/view/ui/src/js/ui/request.ts) 的 CSRF、取消、响应校验、错误区和成功动作。普通提交防重复，允许替换的工作台面板按目标取消旧请求。多区域交换先验证全部片段，失败不部分替换。
- 查询用 `binding.Query[T]`，只读查询串并按 `listquery` tag 回填 `ListQuery`。普通写用 `binding.Form[T]`，只读 body，同一端点接受 urlencoded 与 multipart，非表单编码报错。复杂输入用 `binding.JSON[T]`。三者返回 `(*T, error)`，控制器按「响应协议」处理结果。保留请求体上限与 `cmd/write-contracts` 静态对账。
- 文件上传是唯一例外。用 `c.FormMultipart(&req)`（`pkg/web/form.go`）只接收 multipart，显式检查绑定错误和必需文件，失败按参数错处理。不可用同时接受 urlencoded 的普通表单入口代替。
- 主入口包装绑定错误，普通参数错误为 400，超限保留 413。显式处理原始错误时用 `ParseForm` / `ParseJSON` / `ParseQuery`。表单与 JSON 设置 `Cache-Control: no-store`，查询绑定不主动设置。只有表单路径执行 `ValidatePresence`，`Form` 在字段解析前检查，`ParseForm` 在字段和自定义绑定完成后检查。具体顺序见 [绑定实现](pkg/binding/binding.go)。不新增猜测协议的万能 binder 或模块私有同义包装。
- DTO 不复用展示响应对象作为请求；操作人和授权范围等可信字段由服务端提供，不开放客户端绑定。归属、状态、事务与锁仍归 service。
- 原生字段名与请求 tag 一致，ID 保持字符串；明确 checkbox、空数字、0、缺失/清空集合和完整替换/PATCH 语义。不得假设底座自动理解任意嵌套表单下标，不新增通用 presence/表单 Schema。
- 普通表单不逐页拼 JSON。复杂编辑器的 `data-write-builder` 提供真实结构化对象，由共享请求处理发送，不把序列化后的 JSON 藏进普通字段。
- `x-write` 与 `x-drawer` 可用 `data-write-feedback` 为操作回执选择 `toast`、`inline` 或 `silent`。静默仅抑制成功提示，不隐藏失败。共享请求处理校验响应标记、类型、真实状态和消息结构，按文本呈现，操作回执不交换 HTML。
- 只有校验通过的 HTML 成功响应才允许交换内容。HTML 与操作消息都只在成功后执行模板声明的成功动作。失败保留输入、文件、富文本与未保存行，字段错误可定位到对应控件。非法类型、重定向、网络错误与迟到响应不得触发成功动作。真实数据消费者仍使用明确 JSON 协议。
- 模板落地见[模板索引](internal/templates/CLAUDE.md)，属性门禁见[脚本清单](scripts/README.md)。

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
- **真实 PG feature 包很贵，按用例下探**：真实夹具需准备或克隆模板库并初始化测试环境。改代码期间只用 `-run 'TestA|TestB'` 跑本次碰到的用例；**整包（不带 `-run`）每个模块只在收尾跑一次**，不要「改一处 → 整包 → 再改 → 再整包」。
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

- `public/test/architecture/`：`controller_shape_test.go`、`internal_error_leak_gate_test.go`、`service_db_boundary_gate_test.go`、`contract_deps_gate_test.go`、`controller_i18n_literals_gate_test.go`、`route_registration_placement_gate_test.go`、`media_single_source_gate_test.go`、`page_view_dto_gate_test.go`、`controller_pagination_test.go`、`controller_orchestration_test.go`、`text_domain_test.go`、`html_boundary_test.go`、`template_logic_test.go`、`module_boundary_test.go`、`router_boundary_test.go`、`raw_sql_boundary_test.go`、`json_import_boundary_test.go`、`model_gorm_tag_test.go`、`dto_shape_test.go`、`docs_pointer_test.go`、`shell_migration_test.go`、`write_surface_legacy_test.go`（旧写入口防回潮）。
- `scripts/`：`check-all.sh`、`check-permission-gaps.sh`、`check-i18n-*`、`check-empty-state-table-head.sh`、`check-write-attributes.sh`、`check-write-fields.sh`、`check-write-combinations.sh`、`check-write-endpoints.sh`、`check-htmx-api.sh`（阻止旧运行时回流）。纯静态 Go 扫描已统一迁入 `public/test/architecture/`，由 `check-static-scans.sh` 统一执行。

## 指针

[架构演进与重构复盘](docs/architecture-evolution.md)（历史背景）· [框架入口索引](docs/framework-contracts.md)（代码定位）· [README.md](README.md)（产品与快速开始）· [docs/ui-components.md](docs/ui-components.md)（后台 UI 部件字典）· [docs/quickstart.md](docs/quickstart.md)（二开速查）· [CONTRIBUTING.md](CONTRIBUTING.md)（本地起步、门禁、测试执行、提交）· [architecture.md](architecture.md)（拓扑、核心概念、部署形态）· [goal-and-requirements.md](goal-and-requirements.md)（产品目标与范围）· [SECURITY.md](SECURITY.md)（漏洞报告）· [internal/module/CLAUDE.md](internal/module/CLAUDE.md)（模块目录与分层细则）· [internal/templates/CLAUDE.md](internal/templates/CLAUDE.md)（模板与交互源码索引）· [pkg/CLAUDE.md](pkg/CLAUDE.md)（基础设施）· [public/CLAUDE.md](public/CLAUDE.md)（结构与静态资源）· [public/test/CLAUDE.md](public/test/CLAUDE.md)（feature 测试）· [scripts/README.md](scripts/README.md)（脚本清单）。
