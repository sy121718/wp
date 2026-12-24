# 可视化组件、静态发布与动态字段

判据见 [AGENTS.md](../../AGENTS.md)「架构不变量 1/2/4/5」「前端层与入口」。实现位置：
`pkg/builder/core`、`pkg/builder/components/*`、`internal/builder/extensions/*`、`pkg/publish`、`cmd/make-component`、`cmd/gen-components`。

可直接运行[最小提示组件](../adding-a-component.md)，再按[契约与构建指南](../frontend-typescript.md)核验生成声明和浏览器交互。

## 组件规范 `core.AtomSpec[P]`

```go
// pkg/builder/components/button/button.go
var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        "core.button",
		DisplayName:     "按钮",
		Hint:            "基础按钮",
		PaletteCategory: "基础组件",
		DefaultProps:    map[string]any{"text": "按钮"},
		ContentKeys:     []string{"text"},
		Translatable:    []string{"text"},
		ValidateExtra:   func(p *Props, nodeID string) error { return nil },
	},
}

func init() {
	core.Register(Widget, nodeViewOf)          // 原子组件 + 视图函数
	core.RegisterTemplate("button", buttonTemplate) // Jet 模板（//go:embed）
}
```

`AtomSpec[P]` 字段：`TypeName`、`ValidateExtra`、`CollectionProp`、`Translatable`、`DisplayName`、`Hint`、
`PaletteCategory`、`DefaultProps`、`ContentKeys`、`PaletteEntityContext`。

- `Props` 是编辑器/文档里的结构化事实；`Validate` 校验节点 id、props 与高级样式。
- 组件模板只做结构/样式；取词走 `t(key, 兜底)`，文案 key 需登记 `sys_i18n`。
- `jet.go` 暴露 `CompileCSS` / `BuildView` 等编译期视图；不要在模板里做业务计算。

## 新建组件

```bash
go run ./cmd/make-component [-display "显示名"] [-hint "提示"] [-interactive] <name>
```

生成：`<name>.go`、`jet.go`、`<name>.jet`、`<name>.css`、`<name>_test.go`；
`-interactive` 额外生成 `enhance.ts` 与 `assets/enhance.js`。

生成后必须刷新注册与资产：

```bash
go run ./cmd/gen-components                       # builtins.go / extensions.go
go generate ./pkg/builder/... ./internal/builder/...  # 等价的生成入口
go run ./cmd/assetbuild                           # TS/CSS → 静态资产（go:embed 依赖）
```

- 组件名规则：小写字母开头、仅小写字母/数字，2–31 字符。
- 组件目录不手改 `builtins.go`；它由 `cmd/gen-components` 生成。
- 门禁：`scripts/check-components-generated.sh`、`scripts/check-frontend-naming.sh`、
  `scripts/check-component-colors.sh`、`pkg/builder/component_template_contract_test.go`。

## 动态字段（节点绑定）

文档节点用 `Bindings map[string]PropBinding` 把 props 键绑到实体字段：

```go
// pkg/builder/core/component.go
type PropBinding struct {
	Field         string `json:"field"`
	EntityType    string `json:"entityType,omitempty"`
	EntityID      string `json:"entityId,omitempty"`
	Before        string `json:"before,omitempty"`
	After         string `json:"after,omitempty"`
	Fallback      string `json:"fallback,omitempty"`
	HideWhenEmpty bool   `json:"hideWhenEmpty,omitzero"`
}
```

- 绑定只存白名单 `FieldBinding` / `CollectionSource` / `MediaBinding`；**不是 Query DSL**（不变量 4）。
- 绑定在构建期按 ContentTemplate 参与解析；蓝图用完即弃（不变量 3）。
- 缺数据时按 `Fallback`/`HideWhenEmpty` 的显式语义处理，不在模板里猜。

## 商品规格联动

绑定商品价格/划线价/SKU/主图的通用组件（标题、文本、徽章、图片…）在买家切换 `core.productSelector` 规格时原地更新，
不必为「价格随规格变」单独造组件：

| 绑定字段 | 联动字段 | 元素属性 |
|---|---|---|
| `product.priceRange` | 价格 | `data-sky-variant-field="price"` |
| `product.comparePrice` | 划线价 | `data-sky-variant-field="comparePrice"` |
| `product.sku` | SKU | `data-sky-variant-field="sku"` |
| `product.defaultImage` | 主图 | `data-sky-variant-field="image"` |

- 字段映射由 `internal/builder/extensions/productselector` 的 `init()` 用 `core.RegisterVariantFields` 登记，
  引擎只认联动字段名，不认识具体业务实体。
- 详情页绑定当前实体时可以只写 `field`（不带 `entityType`/`entityId`）：字段前缀就是实体类型。
- **集合项内（`core.ItemScope`）的绑定不打标记**：详情页同屏的相关商品卡片不能跟着当前规格一起换价。
- 标记由渲染期写进元素，编译端按最终 HTML 补 `data-sky-variant-field` 特征，`site-variant.js` 才会随产物注入。
- 换值时优先用原始数值（`data-variant-price-raw` / `data-variant-compare-raw`）配绑定面板的 `before`/`after`，
  规格行的显示串已带币种，直接装饰会重复。
- 值为空且 `hideWhenEmpty` 的节点带 `sky-hidden-empty` 类（`display:none !important`），
  选中有值的规格后由前端撤销该类。
- 真实验收：`GOWP_PRODUCT_BROWSER=1 go test ./public/test/product/feature/ -run TestProductVariantBrowserSyncsGenericComponents`
  （静态产物 + 本机 Chromium，验证价格、划线价、SKU、主图同步与复原）。

## 集合循环 `core.collectionLoop`

商品/文章列表、关联推荐、图册都用它：一个组件把「取哪个集合」与「每项长什么样」分开，
子节点在每项上下文里渲染。它只依赖 `core.CollectionRegistry` 与 `core.RenderContext`，不认识业务模块。

| 属性 | 取值 |
|---|---|
| `source` | 已注册的集合源：`content:product` / `content:article` / `content:category` … |
| `field` | 数组字段路径（如 `product.images`）；此时 `source` 留空，数组元素逐项成条目 |
| `limit` / `columns` | 最多几项 / 网格列数 |
| `filterKey` + `filterValue` / `filter` | 等值过滤；`filter` 里的值写 `current` 表示当前实体 id —— `{"relatedTo": "current"}` 即「本商品的关联商品」，并自动排除当前项 |
| `emptyMode` / `emptyText` | 空集合：`text` 给提示句，`hide` 整块省略 |

- 每项上下文是 `core.ItemScope`，字段写 `item.` 前缀：`item.name`、`item.url`、`item.price`。
- 集合项的 `url` 在发布期按工程的 URL 模式与当前语言生成（`PublishedEntityPaths` + `DetailPathForProject`），
  模板不再拼 `/articles/<slug>` 这类写死路径。
- 默认产品/文章模板已全部改用「通用组件 + 绑定 + 原子交互件 + collectionLoop」，
  `core.product`、`core.productSummary`、`core.productTabsSection`、`core.articleHeader`、
  `core.authorBox`、`core.productCard` 已下线，不留别名。

## 云模板与默认模板绑定

- **云模板**就是 `ContentTemplate`，按 `entityType` + `templateRole`（`detail` / `archive`）归类；
  新增业务只要传自己的 `entityType`，就用上同一套绑定 UI 与发布链路。
- 默认模板在商品设置页与文章设置页勾选（公共部件 `admin/partials/template_binding.html`），
  写端点调 `ContentTemplateService.Activate`；勾选即生效，已发布实体按需重新发布。
- 单条详情页可以切换模板（`ReapplyPreset`，`templateId` 空 = 跟随默认），
  也可以在编辑器里保存为独立文档：`detach` 时前端同时传 `freezeBindings`，
  后端 `FreezeNodeBindings` 把当前绑定值写进 `props`，之后再改文案不会回读实体字段。
- 反向也通：独立文档保存时清掉 override 就回到「跟随模板」（`ClearOverride` 内部即 `ReapplyPreset`）。
- 任意画布（自由页或某个实体的独立文档）可以「另存为云模板」：工作台顶栏按钮提交画布文档本体到
  `POST /api/contenttemplate/create`（`entityType` + `templateRole` + `name` + `projectId` + `draftDocument`），
  节点绑定与集合循环原样保留，之后全站都能勾选这套模板。
- 内置内容模板预设（`internal/builder/extensions/presets/*.v1.json`，元数据带 `kind=template` 与
  `entityType`/`templateRole`）：商品详情 `commerce-product-detail-classic|magazine|industrial`、
  文章详情 `content-article-detail-journal|docs`、列表卡片 `commerce-goods-card` / `content-post-card`。
  编辑器业务面板只插入 `kind=block` 的预设；template 类在设置页勾选后生效（面板遇到会提示去设置页）。

## 静态发布管线

```
Document / PageSettings
      │  Publish Compiler（解析绑定、组件、模板）
      ▼
ArtifactStore（内容寻址、确定性字节）
      ▼
PublicationStore（local provider，URL→文件）
```

- Page 与 PresentationInstance 共享同一管线（不变量 2）；访客整页只由 PublicationStore 定位静态产物（不变量 1）。
- 同一输入必须产生相同 Artifact 字节（不变量 5）：不写入构建时刻、随机数、map 遍历顺序。
- 预览与构建走控制面；访客请求不运行 Jet、不回读页面/区块 AST。
- 访问守卫产物（`guard.json` / `guard.html`）由 `internal/builder/publish/guard.go` 的 `BuildGuardEntries` 生成，细节见 [auth-and-site-face.md](auth-and-site-face.md)。

## 组件验收

```bash
go test ./pkg/builder/components/<name>/... ./pkg/builder/...
bash scripts/check-components-generated.sh
bash scripts/check-static-scans.sh
go run ./cmd/assetbuild
git status --short   # 生成物应无意外漂移
```

- 几何/动效改动要读到「值在变化」：无头环境先截图强制出帧再断言。
- 多端：1440 / 768 / 375 × 鼠标 / 滚轮 / 触摸 / 键盘各验收一次；hover 规则包在 `@media (hover: hover)`。

## 组件资产与 CSS 分层

- 组件 CSS 写 `<name>.css`；共用的控件样式在 `pkg/view/ui/assets/css`，组件只声明自身密度与变量。
- 交互脚本源 `enhance.ts`，`assetbuild` 生成 `assets/enhance.js`；浏览器只加载生成物。
- `core.CSSBuckets` 负责把组件 CSS 编进页面产物；不要在模板里内联随机样式。
- 组件颜色/命名受 `scripts/check-component-colors.sh`、`scripts/check-frontend-naming.sh` 约束。

## 发布与预览排错

| 现象 | 先查 |
|---|---|
| 预览页缺样式/脚本 | `go run ./cmd/assetbuild` 是否已跑、生成物是否最新 |
| 同一输入产物字节不同 | 是否写入时间/随机数/map 遍历顺序（不变量 5） |
| 访客页读不到新内容 | 是否走 Publish Compiler → ArtifactStore → PublicationStore，而非直接读文档 AST |
| 受保护页被缓存 | 响应是否 `private, no-store`；`SiteCacheMiddleware` 是否让开 |
| 守卫页 404 | `guard.json`/`guard.html` 是否随发布产物落盘 |

## 组件变更检查单

1. 组件 Props 变更是否同步编辑器控件与默认值。
2. 是否新增/改名文案 key 并补 seed。
3. 是否跑 `gen-components` 与 `assetbuild`，生成物无漂移。
4. 多端（1440/768/375）与 hover/触屏等价形态是否验收。
