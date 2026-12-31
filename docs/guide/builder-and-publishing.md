# 可视化组件、静态发布与动态字段

发布边界见[架构不变量](../../AGENTS.md#架构不变量)，开发步骤见[构建器技能](../../.agents/skills/builder-components/SKILL.md)。
`pkg/builder/core`、`pkg/builder/components/*`、`internal/builder/extensions/*`、`pkg/publish`、`cmd/make-component`、`cmd/gen-components`。

可直接运行[最小提示组件](../adding-a-component.md)，再按[契约与构建指南](../frontend-typescript.md)核验生成声明和浏览器交互。

## 在画布上排版

- **先分栏**。右键单击容器，选「分栏」，点两栏、三栏、四栏或左右宽窄比例。原有内容会保留，空栏可以直接放组件。「布局」面板还能输入 1 到 12 栏。拖动栏间分隔线调整宽度，双击恢复等分。
- **边拖边排**。把组件拖到目标的左侧或右侧，看到并排提示后松开。第一次并排生成两栏，继续从侧边拖入第三个就排成一行，第四个默认换行。手动分栏后按指定栏数排列。首次在桌面分栏时，未设置过栏数的手机端默认单栏。只想把组件放进现有栏时，拖到栏内。
- **找属性**。内容、布局、外观、动效各有独立的搜索范围。点「已修改」只看当前页签已有值的项目。尺寸可选自动、填满、适应或自定。动效小样可悬停预览，点选后用「重播动画」检查画布效果。
- **改回原值**。按需切换桌面、平板和手机。字段旁的回转箭头清除这一项，组标题旁的「复位」只清除当前显示且可复位的设置。响应式属性只清除当前端的覆盖，手机优先继承平板，再继承桌面。误操作可撤销。
- **复用外观**。打开「外观 → 样式库」，输入名称保存。选中另一个组件，选样式并点「套用」，一次撤销即可还原。命名样式保存在当前浏览器，按工程隔离，工程内各页面可用。只带入匹配的字体、颜色、边框、圆角等外观值，不带入图片地址、间距、定位、内容或工作流。保存样式不会同步修改其他组件。「编辑主题」打开全局主题设置。

## 设置动效

选中元素，打开「动效」。先用入场、悬停或循环预设即可。入场提供 44 种效果和 8 种缓动，顶部小样只展示一部分。更细的设置可按下面的操作完成。

1. 展开「关键帧时间轴」，选预设并点「添加」。每层最多 24 条轨道、共 40 帧。拖动菱形或输入时间百分比，再调整不透明度、变换和滤镜。
2. 在「作用对象」选择组件整体或[可用部件](builder-motion-components.md)。例如给商品卡片设置整体淡入，再单独给价格加上浮。不显示价格时该轨道不影响标题。默认全部设备播放，可给每条轨道选桌面、平板或手机，分界点为 1024 和 767 像素。共用轨道与当前设备轨道一起播放。同一目标的同一属性以后面的轨道优先。
3. 在「整页动画编排」选择当前层、子层、同级或自选多个图层。可套用依次升起、父层淡入与子层聚焦、同步柔焦、滚动浮现、舞台远近景五种组合。套用和清除只改组合轨道，整批可一次撤销。拖动色条或按左右键调节起点，点击轨道名可精确设置时长与延迟。滚动轨道按进度展示。
4. 选择播放范围，点「从头播放」，可暂停、拖动进度和恢复预览。预演只操作画布内的动画副本，循环演示一个周期，自动时长的滚动轨道按一秒预演。勾选「停用本层动效轨道」保留编辑内容，入场和循环预设仍生效。系统开启减少动态时不强制重播。

- 列表逐项升起适用于商品列表、文章列表和集合循环。首项从零开始，列表自动累加的延迟最多 1.5 秒，作者设置的起始延迟另计。自定义卡片的子层也可以直接设置错峰。筛选后新生成的商品卡片重新计数。
- 同级交错升起按同一父节点下的文档顺序计算延迟，从零开始，未设置动画的兄弟也占位置。给想错开出现的多个元素分别选用该预设。嵌套层重新计数。
- 分层滚动需要在外层容器选择「分层滚动舞台」，留足滚动高度，例如 200vh。里面放一个内容容器，给其子元素分别添加「舞台前景上浮」和「舞台远景推进」。缺少舞台时独立时间轨道仍可播放。
- 按钮和其他组件共用指针效果。旧按钮的磁吸设置在读取时迁入公共字段。可选磁吸、倾斜、光影或倾斜加光影。用鼠标在预览或发布页查看。触屏和减少动态模式下不跟随指针。
- 在物理互动画板中选择「三维弹性波面」可通过点击或触摸激起波纹。关闭脚本、禁用 WebGL 或启用减少动态时保留静态图。离屏暂停，同一时间最多三个波面使用渲染上下文。

时间轴和入场编译为 CSS。发布时只选用页面需要的指针与波面代码，合并到同一个运行时文件，重复节点共用。纯触控环境不注册指针跟随监听。波面支持纵向滚动和双指缩放，离屏释放渲染上下文，单次输入最多绘制 144 帧。要取消增强，将指针效果设回无，或切换画板效果。保存后重新发布，已生成的静态页面才会更新。

## 商品与文章卡片

在工作台业务面板搜索「商品中心」，可插入「新品画册」「品牌货架」或「按价选购」。画册采用双列宽图，品牌货架采用居中卡片和左侧筛选，按价选购默认低价在前。选中已有商品列表，打开「样式 → 卡片皮肤」，点击缩略图可切换单张商品卡的排版，保留商品来源、列数与筛选配置。

- 想让图片占主导，可选极简纯排、海报叠字、悬浮纸签或侧签价格。海报叠字会在图片底部显示名称和价格，建议选底部留白的图片。
- 需要突出规格和卖点时，可选品牌居中排列、画册图下分栏、说明卡或悬浮摘要。说明卡和悬浮摘要读取商品副标题，静态录入则填写「商品摘要」。悬浮摘要在触屏上直接展示。
- 通栏快览自动启用快览按钮。现代浅底、精修描边卡和侧栏迷你横卡适用于常规商品陈列和侧栏推荐。
- 「显示首组规格标签」展示已启用变体的第一个属性组。规格选择在快览或商品详情中完成。筛选结果中没有同一商品的已发布卡片时，不显示目录接口未提供的品牌和规格。
- 已使用自定义卡片子组件的列表，图文布局由「编辑卡片」中的子组件决定。

开启「快速预览弹窗」后，悬停卡片或用键盘聚焦快览按钮时，图片上显示一个眼睛图标。轻触图片也能打开快览。若页面有搭配清单且已载入该商品，快览中可直接选择规格并加入清单。商品标题保留详情链接。

列表预设适合直接选择图片、标题和摘要等选项。要换顺序、增删字段或给价格单独调色，选中商品列表或文章列表，点「编辑卡片」。首次进入时会生成一份由容器、图片、标题、文本和按钮组成的模板。

在子组件的「动态字段」里选择当前条目的目标字段。例如把文本绑定到商品价格 `product.price`，或把图片绑定到文章封面 `article.featuredImage`。模板结构与外观会应用到该列表的每一张卡片，字段值按条目分别读取。点「返回列表」修改来源、筛选和分页。自定义卡片启用后，已由子组件处理的预设选项会隐藏。

## 开发时使用公共属性

页面与组件的 `.html` 模板仍由 Jet 编译，模板引用、嵌入和路由绑定都使用 `.html` 路径。访客读取发布后的静态产物。

组件通过 [AdvancedProps](../../pkg/builder/core/base.go) 共享尺寸、间距、排版、颜色、边框、圆角和动效。公共控件按字段路径读写，组件只补充自身需要的设置，例如容器的图片、渐变或视频背景。列表的自定义卡片存放在列表节点的 `children` 中，字段绑定保存在子节点的 `bindings` 中。

**旧文档不会自动迁移改名的字段。** 修改旧草稿前先备份，逐个核对 `root` 及各级 `children` 中的节点类型与 `props`。下表路径相对于 `props`，已有平板和手机值要分别保留。

| 原设置 | 现用路径 |
|---|---|
| 标题、文本、按钮的独立字号 | `advanced.fontSize.desktop`，按需填写 `tablet`、`mobile` |
| 容器 `visual.bgColor` | `advanced.backgroundColor.desktop` |
| 容器 `visual.borderWidth`、`visual.borderStyle`、`visual.borderColor` | `advanced.border.width`、`advanced.border.style`、`advanced.border.color` |
| 容器 `visual.radius` 或单独四角 | `advanced.radius.desktop` 下的 `topLeft`、`topRight`、`bottomRight`、`bottomLeft`。统一圆角要填满四项 |
| 容器 `visual.shadow` | `advanced.shadow`，自定义参数位于同级的 `shadowX`、`shadowY`、`shadowBlur`、`shadowSpread`、`shadowColor` |

核对时一并查看自建预设、区块和导入脚本生成的文档。保存后重新打开草稿，在桌面、平板、手机三端分别检查样式、换行和卡片链接，再发布。

## 组件规范 `core.AtomSpec[P]`

[按钮组件](../../pkg/builder/components/button/button.go)的声明如下。这里沿用同文件的 `Type`、`Props` 和 `validateExtra`。

```go
var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		DisplayName:     "按钮",
		Hint:            "行动按钮",
		PaletteCategory: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"text":   "了解更多",
			"action": "internal",
			"value":  "/",
		},
		TypeName:    Type,
		ContentKeys: []string{"text"},

		ValidateExtra: validateExtra,
	},
}
```

- [AtomSpec](../../pkg/builder/core/atom.go) 配置校验、集合属性、组件面板元数据、默认属性和缓存策略。`ContentKeys` 标记默认值中不能由服务端补入的用户内容。只有输出完全由属性、主题、语言和工程决定时才启用 `Cacheable`。
- 可翻译字段由 [TranslatableOf](../../pkg/builder/core/translatable.go) 读取 Props 的 `l10n` 标签派生。例如按钮的 `Text` 标记为 `l10n:"plain"`，目标地址 `Value` 标记为 `l10n:"-"`。`Atom.Translatable()` 返回派生结果。
- 按钮的 `init` 注册组件与 `nodeViewOf`、嵌入的 Jet 模板和按特征启用的交互脚本。视图与样式编译见 [jet.go](../../pkg/builder/components/button/jet.go)。
- `Props` 是编辑器/文档里的结构化事实；`Validate` 校验节点 id、props 与高级样式。
- 组件模板负责结构与显示，不补算业务结果。用 `t(key, 兜底)` 取词，默认译文维护在 `public/lang`。

## 新建组件

```bash
go run ./cmd/make-component [-display "显示名"] [-hint "提示"] [-interactive] [-ext] <name>
```

生成：`<name>.go`、`jet.go`、`<name>.html`、`<name>.css`、`<name>_test.go`；
`-interactive` 额外生成 `enhance.ts` 与 `assets/enhance.js`。

[生成器](../../cmd/make-component/main.go)默认写入通用组件目录，`-ext` 写入应用扩展目录，随后自动运行 `gen-components`。手工增删组件目录后用 `go run ./cmd/gen-components` 刷新注册。继续同步工作台契约和嵌入资产。

```bash
go run ./cmd/workbench-contracts
go run ./cmd/assetbuild
```

- 组件名规则：小写字母开头、仅小写字母/数字，2–31 字符。
- 组件目录不手改 `builtins.go`；它由 `cmd/gen-components` 生成。
- 门禁：`scripts/check-components-generated.sh`、`scripts/check-frontend-naming.sh`、
  `scripts/check-component-colors.sh`、`pkg/builder/component_template_contract_test.go`。

## 动态字段（节点绑定）

[Node.Bindings](../../pkg/builder/core/component.go) 按属性名保存 `PropBinding`。例如商品详情中将文本组件的 `text` 绑定到当前商品的名称，缺值时隐藏。

```json
{
  "bindings": {
    "text": {"field": "product.name", "hideWhenEmpty": true}
  }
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

除商品列表和文章列表外，关联推荐、图册等场景也可以使用集合循环。它把「取哪个集合」与「每项长什么样」分开，
子节点在每项上下文里渲染。它只依赖 `core.CollectionRegistry` 与 `core.RenderContext`，不认识业务模块。

| 属性 | 取值 |
|---|---|
| `source` | 已注册的集合源：`content:product` / `content:article` / `content:category` … |
| `field` | 数组字段路径（如 `product.images`）；此时 `source` 留空，数组元素逐项成条目 |
| `limit` / `columns` | 最多几项 / 网格列数 |
| `filterKey` + `filterValue` / `filter` | 等值过滤；`filter` 里的值写 `current` 表示当前实体 id —— `{"relatedTo": "current"}` 即「本商品的关联商品」，并自动排除当前项 |
| `emptyMode` / `emptyText` | `text` 显示提示句，`hide` 整块省略，`node` 使用[第二个子节点](../../pkg/builder/components/collectionloop/jet.go)展示空态 |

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
  `entityType`/`templateRole`）：商品详情包含经典双栏、杂志视觉流、参数工业风、双图画廊、三栏选购和折叠手册，
  对应文件名为 `commerce-product-detail-{classic,magazine,industrial,diptych,triptych,handbook}.v1.json`。
  其他预设包括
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
- 预览与构建走控制面。访客普通静态页面不运行 Jet、不回读页面或区块 AST。已注册的访客业务端点按不变量 1 单独处理。
- 访问守卫产物（`guard.json` / `guard.html`）由 `internal/builder/publish/guard.go` 的 `BuildGuardEntries` 生成，细节见 [auth-and-site-face.md](auth-and-site-face.md)。

## 组件验收

在已生成资产的环境中复测动效。默认用 SwiftShader。Linux 桌面有 X11 和可用显卡时，第二条命令通过有窗口的 Chrome 验证硬件路径，禁止软件回退。检查日志中的实际渲染器、绘制次数和静置计数。触控视口模拟不代表手机 GPU 或功耗实测。

```bash
GOWP_EDITOR_BROWSER=1 go test -tags=uitest -count=1 -v ./pkg/builder -run 'Test(BuilderComponentBrowser|PublishedMotionRuntimeSelection|PointerMotion|ButtonMotion|Motion|WaveglassPublication)'
GOWP_EDITOR_BROWSER=1 go test -count=1 ./internal/module/workbench/http -run 'TestEditorMotionBrowser|TestEditorBridgeNodePatchRealBrowser'
GOWP_EDITOR_BROWSER=1 GOWP_HARDWARE_GPU=1 go test -count=1 -v ./pkg/builder -run '^TestWaveglassPublication$'
```

其他组件可按实际路径替换下列示例。

```bash
go run ./cmd/assetbuild
go test ./pkg/builder/components/button ./pkg/builder -count=1  # 按实际组件替换 button 路径
go run ./cmd/workbench-contracts -check
bash scripts/check-components-generated.sh
git status --short   # 生成物应无意外漂移
```

- 几何/动效改动要读到「值在变化」：无头环境先截图强制出帧再断言。
- 多端：1440 / 768 / 375 × 鼠标 / 滚轮 / 触摸 / 键盘各验收一次；hover 规则包在 `@media (hover: hover)`。

## 组件资产与 CSS 分层

- 组件 CSS 写 `<name>.css`。共用控件样式源在 `pkg/view/ui/src/css`，由 `assetbuild` 生成资产和分片索引，组件只声明自身密度与变量。
- 正式发布按实际控件选择内联样式，增强脚本按入口裁剪后随运行时外链。预览保留内联，详见[网页优化方案](../web-delivery-and-contracts.md)。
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
