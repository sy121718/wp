# T64｜云模板动态绑定体验、301 SEO 加固与全组件化深度优化

> **前置依赖**：承接 `T63`（统一云模板、通用组件 `node.Bindings` 规格联动、`core.collectionLoop`、统一模板勾选绑定）。本任务书聚焦**体验精修、SEO/GSC 零告警加固、全内容类型通用组件化扩展与前后端交互边界收口**，不重复改动 `T63` 既有主干。
> **执行建议**：按 `T64-A → T64-F` 顺序连续推进，最后统一执行全量验证；严格遵守根目录 [AGENTS.md](../../../AGENTS.md) 架构不变量与开发红线。

---

## 一、优化目标与红线

1. **数据与呈现彻底分离**：**绝不废除数据库结构化业务字段**（`products`、`articles`、属性、变体、重量等仍由关系表干净存储，保障筛选、运费计算、库存、下单快照、多语言与批量换模板）；同时让前端展示层 100% 通用组件化、可自由魔改。
2. **二次可视化修改不丢动态能力**：单品/单文基于云模板开启二次可视化编辑时，默认保留动态绑定，确保后台改价/换图/改规格后仍自动同步且前端联动不坏。
3. **对标 WordPress 的 URL 随改体验与 GSC 零告警**：消灭 301 多跳链、消灭回改旧址自环、保证站内链接零经过 301、保证 `sitemap.xml` 零收录重定向路径。
4. **严守前后端交互边界**：不引入 Vue/React 等第二套前端框架；页内已知数据切换（切主图、切规格变价/换图/SKU、Tabs、灯箱）走本地原生轻量 JS（0 网络延迟、0 数据库压力）；跨全库查询或写库（商店多维筛选、排序、分页、搜索、加购、评论）走 HTMX 局部刷新或明确注册的访客 API。

---

## 二、分阶段优化清单（`T64-A` ~ `T64-F`）

### T64-A｜单品/单文二次可视化魔改：默认保留 `node.Bindings` 与局部解除机制

- **痛点**：若用户选了云模板后对某个爆款商品开启可视化二次修改（`RenderModeTemplate → RenderModeDocument`），若一刀切剥离所有 `node.Bindings`，后续后台改售价、换主图或增删规格时，该独立页将失去自动同步与前端规格切换联动。
- **优化内容**：
  1. **默认保留动态绑定**：在 `internal/module/presentation/service/presentation_instance.go`（转独立文档入口）及工作台画布初始化逻辑中，从云模板克隆生成单品/单文专属文档（`RenderModeDocument`）时，**默认原样保留 `node.Bindings`**；画布预览期自动注入当前实体真实数据供所见即所得排版，**不破坏原云模板及其他商品**。
  2. **按属性粒度局部解除绑定**：用户在画布双击或于检查器中**主动覆写某个已绑定字段**时，仅解除该单个属性的 `node.Bindings`（落静态值进 `props`），同一节点或同页的其他绑定（如价格、SKU、主图、推荐位 `*.url`）继续保持动态同步。
  3. **显式二级操作与防误删提示**：
     - 保留「全部固化为静态快照」作为显式二级操作（按需使用，非默认行为）；
     - 独立文档支持一键「恢复跟随云模板（切回 `RenderModeTemplate`）」及历史快照回滚，也支持「另存为新云模板」供全站复用；
     - 画布保存商品详情文档时，若检测到移除了 `core.addToCart` 或 `core.productSelector`，给出**温和提示（不强拦保存）**，兼顾展示型商品与防手滑误删。
- **验收要点**：
  - 某商品切为独立文档魔改布局后，后台修改商品价格并重编，前台展示的新价格与规格切换联动依然自动生效；原云模板及其他商品不受影响。

---

### T64-B｜结构化属性/参数全组件化（`core.table` / `core.list` 绑定 `kv[]`）与按字段一键生成模板骨架

- **痛点**：目前商品属性、重量、尺寸、材质、规格参数表仍偏重依赖专用展示组件，自定义斑马纹、边框、双列卡片等样式受限；新增自定义业务实体时从零搭云模板也偏慢。
- **优化内容**：
  1. **通用 `core.table` 与 `core.list` 支持绑定 `kv[]`（键值对数组）**：
     - 扩展 `pkg/builder/node_binding.go` 与 `core.table` / `core.list` 的数据绑定解析，支持将 `product.specs`、`product.attributes` 等键值对数组直接渲染为表格行或键值列表（空数组时配合 `hideWhenEmpty: true` 自动隐身）。
     - 组件本体保持业务中立（只认 `[{"label":"...","value":"..."}]` 中立数组结构，遵守不变量 9）。
  2. **按实体字段数据类型一键生成初始云模板骨架**：
     - 建立中立的「字段类型 → 推荐通用组件」映射规则：
       - `string` → `core.heading` / `core.text` / `core.badge`
       - `richtext` → `core.richtext`
       - `image` → `core.image`
       - `image[]` → `core.gallery` / `core.arcgallery` / `core.imagecarousel`
       - `kv[]` → `core.table` / `core.list`
       - `url` → 任意卡片/按钮的链接属性
     - 在新建云模板或接入新实体类型时，支持按实体数据源字段清单一键生成标准初始画布骨架，非可视化表单填完结构化数据即可直接套用发布。
- **验收要点**：
  - 用通用 `core.table` 绑定 `product.specs` 渲染商品参数表并自由调整圆角/斑马纹样式；无参数商品勾选 `hideWhenEmpty` 后页面不留空表框。

---

### T64-C｜通用组件规格联动体验精修（DOM 精确落位与无闪烁更新）

- **痛点**：通用组件外层常包含语义标签（如 `div > h2`、`div > span.icon + span.text`、`picture > source + img`），粗暴改写外层 `textContent` 会冲毁内部标签、图标或渐变字样式。
- **优化内容**：
  1. **精确文本与图片落位**：
     - 优化 `T63-A` 的 `data-sky-variant-field` 公共增强脚本：更新 `price` / `comparePrice` / `sku` 时，精准定位最内层纯文本目标（或编译器在文本包装层打标 `data-sky-variant-text`），绝不覆盖破坏 `<h2>`、渐变样式类或前置图标；
     - 更新 `comparePrice` 时，若所选规格无划线价（空值或 ≤ 现价），自动切换对应节点的 `hidden` 状态（与编译期 `hideWhenEmpty` 语义一致）；
     - 更新 `image` 时，同步更新 `<img>` 的 `src`（必要时清理过期 `srcset` 或切到变体图 `srcset`）与 `alt`，避免图片尺寸跳动或闪烁。
  2. **零冗余校验**：
     - 复核 `featureScan` 树摇规则：普通文章页、官网首页、落地页不出现 `data-sky-variant-field` 时，静态产物 **0 字节**打包该规格联动脚本。
- **验收要点**：
  - 分别用 `core.heading`（带渐变字）、`core.badge`（带图标）、`core.image`（带 `<picture>`）绑定商品价格/划线价/主图，切换规格时样式标签完好、无闪烁、空划线价自动隐藏。

---

### T64-D｜自定义 URL 与 301 重定向 SEO/GSC 零告警加固（对标 WordPress）

- **痛点**：反复修改商品/文章自定义 URL 时，若留下 `A → B → C` 多跳链、回改旧路径产生 `A → B → A` 自环、或站内列表页仍链接旧 URL，会触发 Google Search Console（GSC）重定向链/死循环警告并浪费抓取预算。
- **优化内容**：
  1. **301 多跳链自动扁平化（一跳直达）**：
     - 在 `internal/module/presentation/service/presentation_instance.go`（`UpdateURL`）与 `internal/module/publication/service/publication_route.go` 重定向落库逻辑中，当同一实体从 `B` 改到 `C` 且开启 301 时，自动将本工程内历史上指向 `B`（或归属同一实体）的已有 `RouteRedirect` 一并改指向 `C`（实现 `A → C`、`B → C` 全部一跳直达）。
  2. **回改旧址自动破环**：
     - 若实体把 URL 改回历史上曾设为 301 的旧路径 `A`，自动清除/覆盖 `A` 上的旧 `RouteRedirect`，杜绝 `A → B → A` 死循环。
  3. **改 URL 自动触发引用列表页 `stale` 联动**：
     - 当某商品或文章的自定义 URL 修改并发布完成后，自动标记本工程内绑定了对应集合源（`content:product` / `content:article`）或显式引用该实体 `*.url` 的页面/归档实例为待重建（`stale`），确保重编后站内所有列表与推荐位直指新 URL，访客站内点击 **0 经过 301**。
  4. **草稿 vs 已上线默认勾选策略 & Sitemap 校验**：
     - 后台改 URL 表单区分“未上线过（默认不勾 301，避免开发期留垃圾规则）”与“已上线（默认勾选保留旧链接 301，平滑交接 SEO 权重）”；
     - 补充单测回归验证 `RefreshSiteFiles` 生成的 `sitemap.xml` 严格排除所有 `RouteRedirect` 路径、仅收录最终活 URL。
- **验收要点**：
  - 集成测试覆盖：`A → B → C` 连续改址后，访问 `A` 和 `B` 均**一跳 301 直达 `C`**；再改回 `A` 时访问 `A` 直接 `200 OK` 无循环；`sitemap.xml` 仅含最终活跃 URL；引用该实体的列表页被正确标记 `stale`。

---

### T64-E｜商店中心 / 资讯中心 HTMX 局部筛选与本地瞬时交互边界收口

- **痛点**：需要明确收口“本地瞬时切换”与“HTMX 局部刷新”的边界，避免给静态单页交互滥发网络请求，同时让商店中心/资讯中心的多条件筛选丝滑无整页闪烁。
- **优化内容**：
  1. **明确并核验交互边界**：
     - 图集点缩略图切主图、灯箱放大、详情页点规格切价格/SKU/主图、Tabs/手风琴：全部纯本地原生 JS 完成（0 网络请求、0 后端查库）；
     - 商店中心/资讯中心的分类筛选、属性规格多选、价格区间、排序、翻页，以及搜索、加购、评论：走明确注册的访客端点 + HTMX 局部替换（遵守 `AGENTS.md` 不变量 1 第 2 档）。
  2. **`core.collectionLoop` 外层筛选与 HTMX 无缝衔接**：
     - 为 `collectionLoop` 启用筛选/分页模式时，支持外层筛选条通过 HTMX 局部刷新列表内容区并同步更新浏览器地址栏查询参数（`hx-push-url="true"`，保证刷新页面与浏览器前进/后退均可精确还原当前筛选状态，同时保持首屏静态 HTML 完整可读利于 SEO）。
- **验收要点**：
  - 商店列表页勾选分类/属性/翻页时仅局部更新商品列表区且 URL query 同步，浏览器后退可恢复上一筛选态；详情页切换规格与缩略图在 Network 面板中 **0 额外 HTTP 请求**。

---

### T64-F｜端到端验收与全量门禁收官

- **测试矩阵**：
  1. 独立文档保留 `node.Bindings` + 局部解除 + 改价重编同步单测/集成测试；
  2. `core.table` 绑定 `kv[]` 与按字段生成骨架单测；
  3. 通用组件规格联动（含渐变 `heading`、带图标 `badge`、`<picture>` 换图、空 `comparePrice` 显隐）无头浏览器验证；
  4. `A → B → C → A` 301 扁平化/防自环 + `sitemap.xml` 排除重定向 + 引用列表页 `stale` 联动集成测试；
  5. 商店筛选 HTMX 局部刷新 & 详情页切图切规格 0 网络请求浏览器验证。
- **全仓统一验收命令**：
  ```bash
  go run ./cmd/assetbuild && go run ./cmd/assetbuild -check
  go build ./...
  go vet ./...
  go test -race -count=1 ./pkg/builder/... ./internal/builder/... ./internal/module/presentation/... ./internal/module/publication/... ./internal/module/contenttemplate/... ./internal/module/product/... ./internal/module/content/... ./internal/module/workbench/... ./public/test/...
  go run ./cmd/jetcheck -url-only
  bash scripts/check-all.sh
  ```

---

## 三、明确不做项（防架构跑偏）

1. **绝不废除数据库结构化业务字段**：所有商品/文章/扩展实体的核心业务字段仍由数据库结构化表管理，不退化为纯组件 JSON 存储。
2. **绝不引入 Vue / React**：坚持 `go_wp` 既定的 Go + Jet + HTMX + 轻量原生 TS 技术栈。
3. **绝不为图集切主图或详情页规格切换发 HTMX 网络请求**：保留纯静态高并发与 0 毫秒本地响应优势。
