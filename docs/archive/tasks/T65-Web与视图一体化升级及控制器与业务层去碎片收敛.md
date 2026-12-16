# T65｜`pkg/web` 与视图/路由/绑定一体化升级，及控制器与业务层去碎片收敛

> **历史脉络与定位**：
> - `T45`（吸收 `laravel/go` 底座）→ `T54 / T58 / T61`（内化 Jet 引擎 `pkg/view/engine`）→ `T56`（去 Gin 切回标准库 `pkg/web`）→ `T62`（清理 `internal/` 顶层、收拢 `pkg/` 微包、落地命名路由 `.Name(...)` 与模板 `route()`）。
> - `T63 / T64` 聚焦前端可视化构建器、云模板动态绑定与 301 SEO，与本任务完全正交、无文件冲突。
> - `T56` 当时只完成了“去 Gin 换底座（靠 `compat.go` + `web.H` 机械替换 `*gin.Context → *web.Ctx`）”，业务控制器、路由、视图与绑定层仍停留在 Gin 时代的旧写法，导致体验割裂、模板/JSON 双 Handle 分裂、以及商品等核心模块严重碎片化。
> - **本任务书目标**：补齐 `pkg/web` + Jet 一体化开发体验（对标 Laravel / ThinkPHP 控制器手感），确立全仓控制器与 Service 组织规范，并以 `internal/module/product` 作为首个完整样板落地，随后清理全仓过渡壳与同类碎片。

---

## 一、全仓扫描基线与核心痛点清单（实测事实）

开跑前已对当前代码库做全量扫描，以下为真实基线（执行完成后应对照清零或显著收敛）：

### 1. 底座层（`pkg/web` / `pkg/view` / `pkg/middleware` / `pkg/binding`）6 大卡点

| 编号 | 现状问题（实测证据） | 根因与后果 |
|---|---|---|
| B1 | **`web.Result` 被架空**：`pkg/web/router.go` 已定义 `type Handler func(c *Ctx) Result` 与 `web.View/Block/OK/Err`，但 `pkg/view`（`RenderPage`、`FailScene`、`Success`）仍是无返回值副作用写法。全仓出现 **507 处 `FailScene`** + **488 处 `FailParam`**。 | 业务控制器被迫继续写 `func(c *web.Ctx)`，每个方法重复 4–6 遍 `if err != nil { FailScene; return }`，写端点被迫套三层闭包的 `OnScene(...).RunForm[Req, Resp](...)`。 |
| B2 | **请求绑定与校验割裂在 3 个包**：`binding.ParseForm/JSON/Query` 不做 `ValidatePresence`/`Validate()`/`no-store`，必须改走 `pkg/view.OnScene`（全仓 **15 处**）；商品模块更有 **13 个写端点**绕开 `OnScene` 直调 `binding.ParseForm`，丢失 `no-store` 与预检。 | 开发者不知道该调 `binding` 还是 `view.OnScene`，且泛型闭包套娃严重影响可读性。 |
| B3 | **路由层残留双套壳与伪中间件**：`pkg/middleware/routes.go` 中 `mw.Registry` 已是空结构体 `struct{}`，`mw.RouteGroup` 仅包一层 `*web.Router` 且只转发 `GET`/`POST`，却牵连 **31 个文件**；协议声明用空跑 `c.Next()` 的假中间件 `pageview.HTMLFragment`（全仓 **481 处**）塞在 `...any` 变参里靠 `init()` 指针映射识别。 | 装配函数被迫同时传 `api *mw.RouteGroup, router *web.Router, registry *mw.Registry` 三个句柄；路由注册无法链式表达协议与场景。 |
| B4 | **每请求往 `c.values` 塞固定回调**：`FailureMiddleware`、`UseSuccess`、`UseRenderer` 每次请求都往 context map 里 `c.Set(...)` 写函数指针，且 `compat.go` 并存 `Abort`/`AbortWithStatus`/`AbortWithStatusJSON`/`AbortWith` 五套中止写法。 | 启动期固定的底座能力沦为请求期中间件开销，且“谁写了响应”语义分散。 |
| B5 | **视图传参冗长 + 已建好的 `route()` 未反哺控制器**：全仓 **33 处** `pageview.Objects(pageview.Object("K", v), ...)`；多个控制器仍在 Go 侧手拼前端 URL（如 `CancelHref: productAttributesPath + "?project=" + scope.ProjectID`）。 | 违背 `AGENTS.md`「Go 不拼界面 URL」，且模板已有 `route()` 能力却未利用。 |
| B6 | **`scene` 字符串满仓手传**：几乎每个 handler 都要手写 `"product"` / `productErrScene`，甚至同模块内混用 `"product"`、`productErrScene`、`productErrSceneSettings` 三套写法。 | 应作为路由组元数据（`.Scene("product")`）自动透传给错误出口与日志。 |

### 2. 全仓 37 个业务模块全景扫描基线（不只 `product`，全仓系统性问题）

#### （1）各模块控制器 / Service 碎片与旧写法分布（按 Handle 数与 Service 文件数降序，Top 20 重灾区）

| 模块 | HTTP 文件 | HTTP <50行 | Handle 结构体数 | Service 文件 | Service <50行 | `FailScene/Param/Status` 次数 | 手写 `ParseForm` 绕开 `OnScene` 次数 |
|---|---:|---:|---:|---:|---:|---:|---:|
| `order` | 17 | 2 | **10** | 22 | 0 | 124 | 22 |
| `product` | 14 | 2 | **7** | **51** | **10** | 161 | 18 |
| `ai` | 13 | 3 | **7** | 13 | 1 | 12 | 14 |
| `seo` | 8 | 2 | **6** | 21 | 1 | 86 | 18 |
| `mail` | 15 | 2 | **5** | **36** | **5** | **176** | **39** |
| `inventory` | 12 | 0 | **5** | 18 | 0 | 114 | 20 |
| `project` | 7 | 1 | **5** | 5 | 0 | 22 | 7 |
| `purchase` | 8 | 2 | **4** | 8 | 1 | 81 | 18 |
| `content` | 9 | 2 | 3 | 7 | 1 | 35 | 14 |
| `user` | 7 | 1 | 3 | 5 | 1 | 49 | 14 |
| `page` | 7 | 1 | 2 | **23** | 2 | 58 | 14 |
| `presentation` | 4 | 1 | 2 | **20** | 2 | 20 | 4 |
| `l10n` | 6 | 1 | 2 | 14 | 0 | 14 | 4 |
| `navigation` | 6 | 2 | 2 | 9 | 1 | 27 | 8 |
| `contenttemplate` | 5 | 1 | 2 | 8 | 1 | 31 | 4 |
| `block` | 4 | 1 | 2 | 7 | 2 | 32 | 4 |
| `admin` | 10 | 2 | 1 | 8 | 0 | 173 | 5 |
| `workbench` | 13 | **5** | 1 | 5 | **3** | 97 | 7 |
| `publication` | 4 | 3 | 1 | 7 | 2 | 3 | 1 |
| 其余 18 模块 | 2–5 | 0–2 | 0–2 | 0–5 | 0–1 | 2–28 | 0–4 |

> 全仓汇总：**24 个 `*PageHandle` 分裂**、**250+ 处手写 `binding.ParseForm` 绕开统一写校验**、**1000+ 处 `FailScene/FailParam/FailStatus` 重复样板**、**27 个 `<35` 行超微型源码文件**（不含 `manifest.go`）。

#### （2）全仓跨模块 6 类共性缺陷清单（逐一落到具体文件）

| 编号 | 共性缺陷 | 全仓实测命中清单 |
|---|---|---|
| M1 | **单模块 Handle 结构体泛滥（页面 / JSON / 子域乱拆）** | `order`（10 个）、`product`（7 个）、`ai`（7 个）、`seo`（6 个）、`mail`（5 个）、`inventory`（5 个）、`project`（5 个）、`purchase`（4 个）、`content`/`user`（各 3 个）及 10 个双 Handle 模块。 |
| M2 | **控制器越界直接 `import model`、`gorm` 或 `pkg/casbin`** | - **直引本模块 `model`（7 处）**：`admin/inbound/http/datarules_handle.go`、`ai/inbound/http/ai_mcp_endpoint_handle.go`、`block/inbound/http/blocks_handle.go`、`contenttemplate/inbound/http/contenttemplates_handle.go`、`mail/inbound/http/mail_automation_handle.go`、`mail/inbound/http/mail_tracking_handle.go`、`membership/inbound/http/membership_handle.go`。<br>- **直引 `gorm.io/gorm`（10 个模块）**：`admin`（含 `datarules_handle.go`）、`artifact`（`artifact_detail_handle.go`）、`contenttemplate`、`i18n`（`i18n_handle.go`）、`mail`、`media`、`order`、`product`、`purchase`、`webhook`。<br>- **直引 `pkg/casbin`（7 处）**：`ai_perm_index_handle.go`、`contenttemplate_assign_handle.go`、`mail_campaign_assign_handle.go`、`coupon_assign_handle.go`、`order_handle.go`、`product_assign_handle.go`、`purchase_assign_handle.go`。 |
| M3 | **6 份复制粘贴的 `*_assign_handle.go` 分配抽屉控制器** | `product_assign_handle.go`、`order_assign_handle.go`、`coupon_assign_handle.go`、`purchase_assign_handle.go`、`mail_campaign_assign_handle.go`、`contenttemplate_assign_handle.go` 全部在控制器里重复写同一套 `casbin.GetRoleCodesByUserID` + `assignment.Store` 查 `Subjects` + 拼 `checked` map + 硬编码 `Action: "/admin/.../assign"`，应抽为共享 `pkg/assignment` 表单助手或下沉 Service。 |
| M4 | **13 个绕过 `Service` 直接收 `*model.Model` 的导出 `NewL10n*` 构造** | `product`（4 个：`NewL10nProvider`/`NewCategoryL10nProvider`/`NewL10nDirectory`/`NewL10nCategoryDirectory`）、`block`（2 个）、`content`（2 个：`NewArticleL10nProvider`/`NewL10nDirectory`）、`navigation`（2 个）、`page`（2 个）、`presentation`（1 个）。其中 `product`/`block`/`content`/`navigation` 全仓零外部调用，`page`/`presentation` 仅被 `public/test/l10n/feature/` 偷懒直调。 |
| M5 | **20+ 处散落的晚接依赖 `Set*` setter 未收进 `Link(Deps)`** | Service 层：`ai`（`SetHTTPClient`）、`artifact`（`SetExternalContentRefs`）、`block`（`SetL10nEnqueuer`）、`content`（4 个：`SetL10nEnqueuer`/`SetPublishedLocator`/`SetProjects`/`SetSourceTranslator`）、`contenttemplate`（`SetReferencePort`）、`fx`（`SetPageProjects`）、`inventory`（2 个）、`knowledge`（`SetAI`）、`l10n`（`SetTranslator`）、`mail`（3 个）、`navigation`（`SetL10nEnqueuer`）、`product`（3 个）、`publication`（`SetPagePathKinds`）、`purchase`（3 个）、`seo`（2 个）。<br>Module 层：`content_router.go`（2 个）、`knowledge_router.go`（1 个）、`navigation_router.go`（1 个）、`product_router.go`（2 个）。 |
| M6 | **13 个模块 55+ 处 Go 控制器硬编码/手拼前端 URL** | `admin`（`CancelHref: "/admin/..."` 7 处）、`ai`（`BasePath`）、`comment`（`Base`）、`contenttemplate`（`Action`/`CancelHref`/`BasePath`）、`i18n`（`CancelHref`）、`mail`（`CancelHref`/`BasePath`/`Action` 8 处）、`membership`（`CancelHref`）、`order`（`CancelHref`/`BasePath`/`Action` 8 处）、`page`（`CancelHref`/query 拼接）、`product`（`CancelHref`/`BasePath`/`Action` 10 处）、`purchase`（`CancelHref`/`BasePath`/`Action` 6 处）、`user`（query 拼接 3 处）、`workbench`（query 拼接 2 处）。 |
| M7 | **全仓 27 个 `<35` 行超微型碎片文件（不含 `manifest.go`）** | `product_write_handle.go`（7行）、`workbench/service/dashboard_trend.go`（10行）、`presentation_public_index.go`（18行）、`workbench/inbound/http/schema_handle.go`（19行）、`page_reference_snapshot.go`（21行）、`presentation_reference_snapshot.go`（21行）、`publication_route_tx.go`（22行）、`sysconfig_diagnostics_handle.go`（22行）、`publication_receipts_handle.go`（25行）、`block_action_references.go`（26行）、`contenttemplate_action_references.go`（26行）、`ai_ports.go`（27行）、`purchase_correction_handle.go`（27行）、`ai_chat_handle.go`（28行）、`product_attributes_page.go`（28行）、`product_catalog_taxonomy.go`（28行）、`seo_audit_result.go`（28行）、`block/service/preset.go`（29行）、`navigation_ports.go`（29行）、`workbench/service/block_preview.go`（29行）、`workbench/inbound/http/block_preview_handle.go`（30行）、`purchase_in_transit.go`（31行）、`workbench/inbound/http/product_search_handle.go`（31行）、`content_search_handle.go`（32行）、`order_correction_handle.go`（32行）、`artifact_router.go`（33行）、`mail_service.go`（34行）。 |

### 3. `product` 模块作为首个样板的重点细项

- **控制器层（14 文件 → 8–9 文件，7 Handle → 1 主 + 1 公开）**：`ProductHandle` + `ProductPageHandle` + `productSettingsHandle` + `publishAttemptHandle` 合并为单 `ProductHandle`；访客面 3 个单方法 Handle 合并为单 `ProductPublicHandle`；修正 `product_router.go` 误将 4 条变体/套装写路由塞进 `if projects != nil` 的错误；清理死字段 `ProductPageHandle.modePort`、死常量 `productDetailTemplatePath` / `MsgProductsTitle`、冗余包装 `detailTemplateFinish` / `bulkDeleteResult` 与复制粘贴 3 遍的 `product_score_handle.go`；将 `product_settings_handle.go` 的模板筛选与审计串联下沉至 service。
- **Service 层（51 文件 → 19 文件）**：25 个 `<100` 行碎片按业务子域归拢（见 `T65-C` 逐文件对照表）；删除 4 个多余 `NewL10n*(*productmodel.Model)` 导出构造；收口 `SetSourceTranslator` / `SetL10nEnqueuer` 进 `Link`；内联低复用 1–3 行转调函数。

---

## 二、核心架构规范（新标准，后续全仓与脚手架统一执行）

### 规范 1：控制器视角下 `pkg/web` 与视图/JSON 合而为一（零循环依赖设计）

- **依赖方向严禁成环**：`pkg/web` 保持极薄（仅依赖标准库 + `pkg/jsonx`），**严禁**反向 import `pkg/view`、`pkg/response`、`pkg/binding`、`pkg/pagination`。
- **API 体验合而为一**：控制器原则上**只 import `pkg/web`（和业务 `dto`/`enums`）**，通过启动期一次性装配 `router.SetRenderer(...)`、`router.SetErrorHandler(...)`、`router.SetSuccessHandler(...)` 把 Jet 渲染、公共上下文注入（`csrf_token` / `nav_tree` / `t` / `tf` / `route`）和错误取词收进底座。
- **统一处理器签名**：新增/重构处理器一律采用返回结果与错误的直观形态：
  ```go
  type ResultHandler func(c *web.Ctx) (web.Result, error)
  ```
  - **渲染视图（支持 ThinkPHP/Laravel 风格按请求赋值，也支持直接传结构体或 `web.Data`）**：
    ```go
    c.Assign("Scope", scope)
    c.Assign("Result", result)
    // 或批量：c.AssignMap(web.Data{"Scope": scope, "Result": result})
    return c.View(ProductListPageTemplate), nil          // 整页 HTML（自动合并 c.Assign 数据与公共上下文）
    return c.Fragment(productCreatedTemplate, res), nil  // 局部片段 HTML
    return c.Block(tpl, "panel", data), nil              // Jet 命名块局部更新
    ```
    > 并发安全硬要求：`Assign` 数据严格存放在本次请求的 `*web.Ctx` 实例上，绝不允许任何包级/全局静态状态。
  - **返回 JSON 数据**：
    ```go
    return web.OK(list), nil
    return web.OKMsg(productenums.MsgListSuccess, list), nil
    ```
  - **写操作通用成功提示（共享 Jet 成功组件）**：
    ```go
    return web.Success(), nil
    return web.SuccessMessage(key, fallback, args...), nil
    ```
  - **失败出口**：直接 `return nil, err`（绑定失败、业务错误、鉴权失败均返回 `error`），由底座根据路由声明的 `c.Protocol`（`ProtocolHTMLPage` / `ProtocolHTMLFragment` / `ProtocolJSON` / `ProtocolStream`）与路由组 `.Scene(...)` 自动调用启动期注册的 `ErrorHandler`，**控制器内不再手写 `FailScene` / `FailParam`**。

### 规范 2：禁止按“页面 vs JSON”拆分 Handle 结构体

- 同一业务模块原则上只设**一个主控制器**（如 `ProductHandle`），页面渲染、HTMX 局部片段与 JSON 数据方法全部挂在同一个 `*ProductHandle` 上，按业务子域分文件组织。
- 构造参数统一收拢为单一 `HandleDeps` 结构体（如 `NewProductHandle(ProductHandleDeps)`），**严禁**出现 5–7 个位置参数或重复传入同一服务实例。
- 访客公开面（`/api/site/<mod>/*`）若仅依赖最小公开只读契约，可保留**最多一个**轻量的 `ProductPublicHandle`（合并所有访客只读端点），严禁一个方法建一个 Handle 结构体。

### 规范 3：路由声明替代伪中间件与双套壳

- **退场 `mw.RouteGroup` 与空 `mw.Registry`**：全仓统一直接使用 `*web.Router` 与 `router.Group(prefix, mw...)`。
- **协议与场景显式链式声明**：
  - 路由组支持 `.Scene("product")`（子组自动继承）与默认协议 `.Page()` / `.Fragment()` / `.JSON()`；
  - 单条路由支持链式覆盖：
    ```go
    g.POST("/create", h.Create).Fragment().Name("admin.product.create")
    ```
  - 彻底淘汰假中间件 `pageview.HTMLFragment` / `pageview.HTMLPage`。
- **严禁 Go 侧拼前端 URL**：控制器不再构造 `CancelHref`、`BasePath` 等路径字符串，统一使用 T62 落地的命名路由 + 模板全局函数 `route("admin.product.attributes", "project", Scope.ProjectID)`。

### 规范 4：绑定即校验，退役 `pkg/view.OnScene` 闭包套娃

- 绑定入口（`binding.Form[Req](c)` / `binding.JSON[Req](c)` / `binding.Query[Req](c)`，或在 `pkg/web` 提供同构入口）统一内置：
  1. 写入口（`Form` / `JSON`）自动设置 `Cache-Control: no-store`；
  2. `Form` 自动执行 `ValidatePresence(url.Values)`（若 `Req` 实现该接口）；
  3. 绑定完成后自动执行 `Validate() error`（若 `Req` 实现该接口）；
  4. 失败返回带 400 状态语义的错误，由控制器直接 `return nil, err` 交底座处理。
- 严禁再为写端点新增 `pkg/view.OnScene(...).RunForm/RunJSON` 嵌套闭包，也严禁私造 `run*Write`、`detailTemplateFinish`、`bulkDeleteResult` 等薄包装。

### 规范 5：模块依赖构造唯一归口 `*_service.go` 与 `Link(Deps)`

- 每个模块只允许在 `NewService(...)`（位于 `<mod>_service.go`）内部构造 `*<mod>model.Model`；
- **严禁**对外导出 `NewL10nProvider(*model.Model)`、`NewL10nDirectory(*model.Model)` 等直接接收 `model` 的构造函数；对外适配对象一律作为 `*Service` 的方法（如 `s.L10nProvider()`）从内部持有 `s.m` 产出；
- 所有晚接端口（含 `SourceTranslator`、`L10nEnqueuer`、`EditReader` 等）统一收进 `Link(Deps)`，不再散落独立 `Set*` 方法。

### 规范 6：按业务子域组织文件，禁止机械碎片化与无效拆分

- **文件拆分判据**：按**业务子域/聚合职责**组织（如商品主体、变体、分类与品牌、属性、标签、定价、详情模板、发布与失效、本地化、公开目录、设置与套装），而不是按“单个页面”“单个动作”“单个读函数”建文件。
- **反碎片红线**：
  - 禁止出现 <50 行、只含 1–2 个方法且明显隶属于已有子域的碎片文件（明确独立的协议文件如 `manifest.go` 除外）；
  - 禁止为 1–3 行且仅单处调用的判空/转调逻辑单独拆函数或建文件——直接内联在调用处；
  - 同一页面若需连续 4 次以上查询同一 Service，在 Service 层收敛为清晰的聚合读方法，避免控制器出现瀑布式调用。

---

## 三、分阶段实施清单（`T65-A` ~ `T65-F`）

> **执行原则**：遵循 `AGENTS.md`「开发阶段不做兼容，但不一次性打断全仓编译」——`T65-A` 先落齐新底座并同步升级全部门禁扫描器，`T65-B/C` 完成 `product` 完整样板验证，`T65-D/E` 批量清理全仓并最终彻底删掉 `compat.go`、`mw.RouteGroup` 与 `SceneAction` 过渡层。

### T65-A｜`pkg/web` + `pkg/view` + `pkg/binding` 一体化升级与门禁同步

1. **升级 `pkg/web`（保持零内部依赖、零循环依赖）**：
   - 新增 `type Data map[string]any`、`type ResultHandler func(c *Ctx) (Result, error)`、`type ErrorHandler func(c *Ctx, scene string, err error)`、`type SuccessHandler func(c *Ctx, key, fallback string, args ...string)`；
   - `Router` 增加：
     - `SetErrorHandler(ErrorHandler)`、`SetSuccessHandler(SuccessHandler)`；
     - `Group` 与 `Router` 支持 `.Scene(name string)`（子组继承）、默认协议 `.Page()` / `.Fragment()` / `.JSON()`；
     - `RouteHandle` 支持链式 `.Page()` / `.Fragment()` / `.JSON()` / `.Stream()` / `.Scene(name)` / `.Name(name)`；
     - `splitHandlers` 原生识别 `ResultHandler` / `func(*Ctx) (Result, error)`（保持 `handlerName` 准确指向真实源码方法名，供 `cmd/write-contracts` 静态对账）。
   - `Ctx` 增加并发安全的请求期视图赋值与结果构造：
     - `c.Assign(key string, val any)`、`c.AssignMap(m Data)`、`c.Assigned() Data`；
     - `c.View(tpl string, data ...any) Result`（自动合并 `c.Assigned()` 与可选入参）；
     - `c.Fragment(tpl string, data ...any) Result`；
     - `c.Block(tpl, block string, data ...any) Result`；
   - `pkg/web` 增加包级结果构造：`web.Success()`、`web.SuccessMessage(key, fallback, args...)`（渲染时调用 `Router` 装配的 `SuccessHandler`）。
2. **升级 `pkg/binding` 统一「绑定 + 校验」**：
   - 新增/升级 `binding.Form[Req](c)`、`binding.JSON[Req](c)`、`binding.Query[Req](c)`：
     - `Form` / `JSON` 自动设置 `Cache-Control: no-store`；
     - `Form` 自动执行 `ValidatePresence(url.Values)`；
     - 绑定后自动执行 `Validate() error`；
     - 绑定/校验错误包装为明确 400 错误，供控制器直接 `return nil, err`。
3. **启动层一次性接线（`internal/routers/platform.go`）**：
   - 在 `buildPlatform` 中通过 `router.SetErrorHandler(...)`、`router.SetSuccessHandler(...)` 接入既有 `view.FailScene` / `view.SuccessWith` 逻辑，让新旧写法在迁移期共享同一套协议感知错误模板与成功提示组件；
   - 确保 `web.View` / `web.Fragment` 经 `Renderer` 自动注入后台公共上下文（`PreparePage`：`csrf_token`、`nav_tree`、`perm_set`、`t`/`tf`、`route`）。
4. **同步升级全部 8 个门禁与扫描器（绝不允许覆盖缩水）**：
   - `cmd/write-contracts/main.go`（识别 `ResultHandler`、`binding.Form/JSON` 与链式 `.Fragment()`）
   - `public/test/architecture/controller_dto_test.go`
   - `public/test/architecture/controller_orchestration_test.go`
   - `public/test/architecture/controller_shape_test.go`
   - `public/test/architecture/write_binding_form_tag_test.go`
   - `scripts/check-page-endpoint-authz.py`
   - `scripts/page-view-scan.py`
   - `scripts/write-fields-scan.py`
5. **验收**：`pkg/web` 补齐 `Assign`/`View`/`Fragment`/`ResultHandler`/`ErrorHandler`/`Scene` 单测（含 `-race`）；`bash scripts/check-all.sh` 全绿。

---

### T65-B｜`product` 控制器层样板重构（14 文件 → 8 文件，7 Handle → 1 主 + 1 公开）

1. **合并 Handle 结构体**：
   - 合并 `ProductHandle` + `ProductPageHandle` + `productSettingsHandle` + `publishAttemptHandle` 为单一 **`ProductHandle`**，通过 `NewProductHandle(ProductHandleDeps)` 构造；
   - 合并访客面 3 个单方法 Handle（`ProductPublicHandle` / `ProductCatalogHandle` / `ProductOptionsHandle`）为单一轻量的 **`ProductPublicHandle`**（或直接归并至 `ProductHandle`，视公开契约隔离需要定夺，推荐保留 1 个轻量 `ProductPublicHandle` 仅依赖公开只读接口）；
   - 删除死字段 `modePort`（原 `ProductPageHandle`）、死常量 `productDetailTemplatePath` 与 `MsgProductsTitle`（删前确认全仓零引用）。
2. **文件按子域归拢（14 非测试文件 → 8 个）**：

   | 目标文件 | 归并来源 |
   |---|---|
   | `manifest.go` | 保留 |
   | `product_router.go` | 保留；合并 `setupProductRoutes` 与 `setupProductPages` 为单一装配逻辑，修正误塞进 `if projects != nil` 的 4 条写路由，收拢 `SetSourceTranslator`/`SetEditReader` 进 `Link`，路由组声明 `.Scene("product")` 与链式 `.Fragment()` |
   | `product_handle.go` | `product_handle.go` + `product_write_handle.go`（7行）+ `product_publish_record_handle.go`（56行）+ `product_score_handle.go`（59行，3 个方法合并为一个内部 helper）+ `product_assign_handle.go`（业务拼装下沉 service） |
   | `product_public_handle.go` | 3 个单方法 Handle 合并为 1 个 `ProductPublicHandle` |
   | `product_taxonomy_handle.go` | 分类 + 品牌（去掉 `bulkDeleteResult`、`CancelHref` 拼装） |
   | `product_attributes_handle.go` | 属性（去掉 `CancelHref` 拼装） |
   | `product_tag_handle.go` | 标签（去掉 `CancelHref` 拼装） |
   | `product_pricing_handle.go` | 定价（规则、预览、应用、历史） |
   | `product_detail_template_handle.go` | 详情模板（去掉 `detailTemplateFinish`，6 个写端点统一走 `binding.Form`） |
   | `product_settings_handle.go` | 合并进 `product_handle.go`（或作为设置独立子文件，业务编排 `buildFrontTemplateBindingResp`/`bindTemplate` 全部下沉至 `product/service/product_settings.go`） |

3. **全面切至 `func(c *web.Ctx) (web.Result, error)`**：
   - 所有 13 个绕开校验的写端点统一改用 `binding.Form[T]` / `binding.JSON[T]`；
   - 全面替换 `pageview.Objects(...)`、`pageview.FailScene`、`pageview.FailParam`、`productWrite.RunForm/RunJSON`；
   - 模板中的 `CancelHref` / `BasePath` 改用 `route(...)`，Go 侧停止拼前端 URL；
   - 同步更新 `internal/module/product/inbound/http/*_test.go` 与 `public/test/product/feature/*_test.go`、`public/test/cart/feature/cart_published_browser_test.go` 中旧 Handle 构造调用。

---

### T65-C｜`product` Service 层碎片收敛与装配收口（51 文件 → 18 文件）

1. **单一装配收口（`product_service.go`）**：
   - 删除 4 个零外部调用的导出构造函数：`NewL10nProvider`、`NewCategoryL10nProvider`、`NewL10nDirectory`、`NewL10nCategoryDirectory`，由 `*Service` 方法直接 `return &L10nProvider{model: s.m}`；
   - 将 `SetSourceTranslator`、`SetL10nEnqueuer` 收进 `ProductLinkDeps` + `Link(...)`（同步更新 `internal/routers/install_content.go`）。
2. **精确文件合并对照表（51 非测试文件 → 18 个清晰子域文件）**：

   | 目标文件 | 合并来源（原 51 个文件） | 说明 |
   |---|---|---|
   | `product_service.go` | `product_service.go` | 唯一 `Service` 定义、`NewService`、`Link` |
   | `product_shared.go` | `product_shared.go` + `product_ref_guard.go` + `product_publish_guard.go` | 作用域、写守卫、引用/发布前置校验 |
   | `product.go` | `product.go` + `product_resp.go` + `product_masterdata.go` | 商品主体 CRUD、响应组装、主数据审计快照 |
   | `product_page.go` | `product_page.go` + `product_edit_page.go` + `product_row.go` + `product_overview_facts.go` + `product_card_facts.go` + `product_catalog_scope.go` + `product_catalog_taxonomy.go` | 商品后台列表/新建/编辑/详情/概览读模型（收口控制器瀑布查询，内联 3 行判空转调） |
   | `product_bulk.go` | `product_bulk.go` | 批量删除与批量操作 |
   | `product_variant.go` | `product_variant.go` + `product_variant_bulk.go` + `product_variant_price.go` + `product_variant_search.go` + `product_variant_stock_rows.go` + `variant_facts.go` | 变体 CRUD、查选项、库存/价格汇总与批量改价 |
   | `product_variant_batch.go` | `product_variant_batch.go` + `product_variant_snapshots.go` | 变体批量保存与快照 |
   | `product_variant_generate.go` | `product_variant_generate.go` | 笛卡尔积生成与预览（632 行独立保留） |
   | `product_category.go` | `product_category.go` + `product_taxonomy_page.go` | 分类/品牌 CRUD 与目录查询 |
   | `product_attribute.go` | `product_attribute.go` + `product_attributes_page.go` | 属性 CRUD 与分页查询 |
   | `product_tag.go` | `product_tag.go` | 标签与规则引擎（908 行独立保留） |
   | `product_pricing.go` | `product_pricing.go` + `product_pricing_history.go` + `product_pricing_lock.go` + `product_bulk_pricing.go` | 定价规则、锁定、历史与批量定价 |
   | `product_detail_template.go` | `product_detail_template_ops.go` + `product_detail_template_page.go` | 详情模板操作与查询 |
   | `product_publish.go` | `product_invalidation.go` + `product_publish_record_page.go` + `product_publish_attempt_page.go` | 发布记录、发布尝试与失效联动 |
   | `product_public.go` | `product_public.go` + `product_public_options.go` + `product_catalog.go` | 访客公开面（目录、变体、选项） |
   | `product_seo.go` | `product_seo_score.go` + `product_seo_facts.go` | SEO 评分与事实 |
   | `product_extras.go` | `product_extras.go` + `product_bundle.go` + `product_settings.go` | 评分、套装、商品设置（承接从控制器下沉的模板绑定与设置审计编排） |
   | `l10n.go` | `l10n_provider.go` + `l10n_category_provider.go` + `l10n_directory.go` + `l10n_cat_directory.go` | 商品与分类的本地化 Provider / Directory |
   | `product_source.go` | `product_source.go` | 构建期实体源与集合源（1492 行独立保留） |

   *(注：合计 19 个清晰子域文件；合并过程严禁机械截断函数，同步内联单处调用的 1–3 行低复用包装函数。)*

---

### T65-D｜全仓共性边界缺陷清理（跨模块统一清零）

1. **清理全仓 13 个多余 `NewL10n*(*model.Model)` 导出构造**：
   - 6 个模块统一收口：`product`（4 个，已在 `T65-C` 处理）、`block`（2 个）、`content`（2 个）、`navigation`（2 个）、`page`（2 个）、`presentation`（1 个）；`public/test/l10n/feature/` 中直接传 `*model.Model` 的测试改为经 `Service` 或包内测试 helper 接入。
2. **收口全仓 20+ 处散落晚接 `Set*` 依赖 setter 进 `Link(Deps)`**：
   - 覆盖清单：`ai`、`artifact`、`block`、`content`（4 个 Service setter + 2 个 Module setter）、`contenttemplate`、`fx`、`inventory`、`knowledge`、`l10n`、`mail`、`navigation`、`publication`、`purchase`、`seo`（同步更新 `internal/routers/` 接线）。
3. **清理控制器越界 `import model`、`gorm`、`pkg/casbin` 与 6 份复制粘贴的分配抽屉**：
   - 解除 **7 处控制器直引本模块 `model`**（`admin/datarules_handle.go`、`ai/ai_mcp_endpoint_handle.go`、`block/blocks_handle.go`、`contenttemplate/contenttemplates_handle.go`、`mail/mail_automation_handle.go`、`mail/mail_tracking_handle.go`、`membership/membership_handle.go`），数据访问与模型转换归回 `service`；
   - 将 6 份复制粘贴的 `*_assign_handle.go`（`product` / `order` / `coupon` / `purchase` / `mail_campaign` / `contenttemplate`）收拢到 `pkg/assignment` 提供的共享读取/构建助手（角色获取与 `checked` 匹配统一内聚），消灭控制器直接 `import pkg/casbin` 与 `gorm.io/gorm`；
   - 消除 `inbound/http` 其余 `gorm.io/gorm` 透传依赖（10 个模块）。
4. **退场 `mw.RouteGroup` 与空 `mw.Registry`**：
   - 将 `pkg/platform`、`internal/routers` 及全部 31 个引用文件中的 `mw.RouteGroup` 直接替换为 `*web.Router`；
   - 删除 `pkg/middleware/routes.go` 中的空壳 `Registry` 与 `RouteGroup`。

---

### T65-E｜全仓其余 36 个模块按 `product` 样板分批迁移与过渡层清零

1. **第一批重灾区模块**（优先收敛 Handle 数、Service 碎片与绕开校验的 `ParseForm`）：
   - `order`（10 Handle → 1–2 Handle，22 处手写 `ParseForm`）
   - `mail`（5 Handle → 1 Handle，36 Service 文件收敛，39 处手写 `ParseForm`）
   - `ai`（7 Handle → 1–2 Handle，13 HTTP 文件收敛，14 处手写 `ParseForm`）
   - `seo`（6 Handle → 1 Handle，21 Service 文件收敛，18 处手写 `ParseForm`）
   - `inventory`（5 Handle → 1 Handle，20 处手写 `ParseForm`）
   - `purchase`（4 Handle → 1 Handle，18 处手写 `ParseForm`）
   - `page`（23 Service 文件收敛，14 处手写 `ParseForm`）& `presentation`（20 Service 文件收敛）
2. **第二批其余模块**：
   - `project`（5 Handle → 1 Handle）、`content` / `user`（3 Handle → 1 Handle）、`workbench`（5 个 `<50` 行 HTTP 碎片 + 3 个 `<50` 行 Service 碎片）、`admin`、`l10n`、`navigation`、`contenttemplate`、`block`、`publication` 及剩余轻量模块；
   - 全部合并 `*PageHandle`、切换为 `func(*web.Ctx) (web.Result, error)`、清理 27 个 `<35` 行超微碎片文件、消除 13 个模块 55+ 处 Go 侧硬编码 `CancelHref`/`BasePath`/`Action`（改走模板 `route(...)`）。
3. **过渡层彻底退场（达成零双轨）**：
   - 移除 `pkg/view/write_action.go`（`SceneAction` / `OnScene`）；
   - 移除 `pkg/view/failure.go` 中的伪中间件 `HTMLPage` / `HTMLFragment` 及每请求 `c.Set(ctxFailureWriter, ...)`；
   - 精简 `pkg/web/compat.go`（移除 `web.H` 与多余的 `AbortWithStatus*` 兼容方法）。

---

### T65-F｜规范文档、脚手架、架构门禁锁定与终态验收

1. **同步文档与脚手架**：
   - 更新 `AGENTS.md`（响应协议、分层判据、基础设施 `pkg/web` / `pkg/binding` / `pkg/view` 条目）；
   - 更新 `cmd/make-module/main.go` 脚手架模板，使新建模块默认生成单 `Handle` + `func(*web.Ctx) (web.Result, error)` + `c.Assign`/`c.View` + 链式路由声明；
   - 更新 `.agents/skills/writing-gowp-modules/SKILL.md`、`.agents/skills/binding-and-write-actions/SKILL.md`、`docs/guide/modules.md`。
2. **新增防回潮架构门禁（`public/test/architecture/`）**：
   - 禁止新增 `NewL10n*(... *model.Model)` 等直接接收 `*model.Model` 的跨包导出构造；
   - 禁止同一模块同时定义 `*Handle` 与 `*PageHandle` 双控制器；
   - 禁止 `internal/module/*/inbound/http` 直接 `import` 本模块 `model`、`gorm.io/gorm` 或 `pkg/casbin`；
   - 禁止在 `internal/module/*/inbound/http` 再次引入 `pageview.OnScene`、`pageview.Objects`、`mw.RouteGroup` 与 Go 侧硬编码 `CancelHref: "/admin/..."`。

---

## 四、验收命令与提交规范

### 阶段验收命令（每段 `T65-A` ~ `T65-F` 独立过绿后提交）

```bash
# 1. T65-A 底座验收
go test -race -count=1 ./pkg/web/... ./pkg/binding/... ./pkg/view/... ./pkg/middleware/...
go test -count=1 ./public/test/architecture/...

# 2. T65-B / T65-C 商品样板验收
go test -race -count=1 ./internal/module/product/... ./public/test/product/... ./public/test/cart/...

# 3. 终态全量验收（T65-F）
go build ./...
go vet ./...
go test -race ./...
go run ./cmd/jetcheck -url-only
bash scripts/check-all.sh

# 4. 终态残留核验（全部应为 0）
rg "mw\.RouteGroup|pageview\.OnScene|pageview\.Objects|pageview\.HTMLFragment" internal/module/
rg "type .*PageHandle struct" internal/module/
rg "func New[A-Za-z0-9_]+\([^)]*model\.[A-Za-z0-9_]+" internal/module/*/service/
rg '(/model"|pkg/casbin|gorm\.io/gorm)' internal/module/*/inbound/http/
rg 'CancelHref:\s*"/admin/|Action:\s*"/admin/' internal/module/*/inbound/http/
```

### 建议提交粒度（严禁 `git add -A`）
- `T65-A`：`feat(web): 统一 web.Result/error 控制器模型、请求期 Assign 视图赋值与链式路由协议并同步门禁（T65-A）`
- `T65-B`：`refactor(product): 合并商品七套控制器为单 ProductHandle 并迁至 web.Result 新底座（T65-B）`
- `T65-C`：`refactor(product): 商品 Service 51 文件按子域收敛至 19 文件并清除多余 Model 构造（T65-C）`
- `T65-D`：`refactor(router): 清理其余模块多余 L10n 构造并退场 mw.RouteGroup 壳子（T65-D）`
- `T65-E`：`refactor(modules): 全仓模块迁入 web.Result 统一控制器并移除 OnScene/compat 过渡层（T65-E）`
- `T65-F`：`docs(arch): 同步 AGENTS.md、脚手架与防回潮门禁完成 T65 收官（T65-F）`
