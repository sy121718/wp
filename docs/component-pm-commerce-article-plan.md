# 商品与文章全系组件专项重构规划（对标 WoodMart `[XTemos]` / `wd_*` 并超越其短板）

> **状态：历史规划（T63 之前）。** 文档中「新增/升级」的 `core.product`、`core.productSummary`、`core.productTabsSection`、`core.articleHeader`、`core.authorBox`、`core.productCard` 已在 T63 下线，现行组件口径与云模板绑定见 [docs/ui-components.md](ui-components.md) 第九节与 [docs/guide/builder-and-publishing.md](guide/builder-and-publishing.md)。
> **关联规则源**：架构边界、静态发布不变量与分层判据唯一遵循 [AGENTS.md](../AGENTS.md)。
> **关联总纲**：通用布局底座、自由集合引擎与 86 组件全量裁决见 [docs/component-pm-master-plan.md](component-pm-master-plan.md)。
> **取证来源**：对本地参考站 `/home/sky/project/php/wordpress/nzvape/` 中 WoodMart（`[XTemos]` / `wd_*`）全部 **156 个集成组件源码**（`themes/woodmart/inc/integrations/elementor/elements/` 与 `inc/modules/layouts/elementor/`）的逐行拆解、在 `127.0.0.1:8094` Elementor 编辑器与 `WoodMart -> Layouts` 中的 **146 步真机建页实操**，以及对 `go_wp` 数据库 Schema 与 `product` / `content` / `comment` 模块源码的全面对账。

---

## 一、WoodMart (`[XTemos]` / `wd_*`) 做对了什么？为什么实战远强于裸 Elementor？

实操与源码拆解证明，WoodMart 之所以在电商与内容站体验出色，是因为它围绕 **「促单转化」** 与 **「杂志感排版」** 提供了完整的业务组件矩阵：

### 1. 商品域核心优势
1. **超级单件 `wd_products`（Products Grid or Carousel）**：
   - **12 种业务查询源**：全部、精选 `featured`、促销特价 `sale`、新品 `new`、热销榜 `bestselling`、高分榜 `top_rated`、手选 ID 列表 `ids`、最近浏览 `recently_viewed`、以及详情页上下文感知的关联推荐 `related` / `upsells` / `cross-sells`，叠加分类/品牌/标签/规格属性联合筛选与隐藏缺货开关；
   - **三合一布局引擎**：`Grid`（响应式 1–6 列 + 瀑布流 + 指定位置 2 倍宽大卡高亮）、`List`（左图右文详情横卡）、`Carousel`（支持 `1.5 / 2.5 / 4.5` 半露下一张卡片、居中模式、双轮播联动、顶部右上角并排箭头与底部进度条）；
   - **DTC 卡片促单细节**：卡片内直接切换多张商品附图（`grid_gallery` 悬停分区切图/移动端手势滑图）、卡片内规格色块直选（Swatch）、卡片内促销倒计时（`sale_countdown`）、已售/剩余库存进度条（`stock_progress_bar`）、卡片内数量步进加购（`product_quantity`）以及 12+ 套预设卡片 Hover 皮肤。
2. **首页转化王牌复合组件**：
   - **`wd_products_tabs`（AJAX Products Tabs）**：单个组件内用 Repeater 配多个 Tab（如「新品首发 | 热销爆款 | 限时特惠」），每个 Tab 独立查询源与图标，提供居中下划线、胶囊、左标题右标签组、**左竖排导航海报栏 + 右商品网格（`aside`）** 4 种头部结构；
   - **`wd_product_categories`（分类宫格/导航）**：支持 Bento 首卡放大、商品数量角标，特别是 **`mask-subcat`（鼠标悬停分类卡直接在遮罩上展开二级子分类链接）**；
   - **`wd_image_hotspot`（场景图热点购 Shop the Look）**：在场景大图/视频上打百分比坐标点，点击/悬停弹出迷你商品卡一键加购；
   - **`wd_product_filters` & `wd_products_brands`**：单行紧凑横向筛选条与灰阶悬停变彩的品牌墙。
3. **单品详情页 `WoodMart -> Layouts` 的 31 个精细原子组件**：
   - **`wd_single_product_gallery`**：内置 **9 种桌面相册布局**（左竖排缩略图、下横排缩略图、纯轮播、单列大图流、双列对称网格、**`bottom_combined` 1 大 + 2 小杂志感混排**），手机端一键自动折叠为滑动轮播；
   - **`wd_single_product_add_to_cart`**：多维色块 Swatch + 数量步进 + **「加入购物车 + 立即购买（Buy Now）」双按钮**；
   - **`wd_single_product_tabs`**：支持水平 Tabs、手风琴、全展开分段、右侧抽屉 4 种形态，以及极实用的 **`accordion_on_mobile`（桌面水平标签、手机端自动变手风琴折叠）**；
   - **`wd_single_product_additional_info_table`**：独立提取非变体技术规格参数（支持筛选核心参数排成首屏卖点图标小宫格或斑马纹参数表）；
   - **空数据可视占位条**：当预览商品暂无动态折扣、捆绑购或库存条数据时，编辑器画布渲染带图标的浅灰提示条而非 0 高度隐形块，防止选不中。

### 2. 文章域核心优势
1. **`wd_blog` 的 9 套杂志级卡片皮肤**：除常规网格外，原生提供 **`chess`（奇偶行左图右文/右图左文交错大片）**、**`small-images`（紧凑左图右文列表）**、`mask`（全图暗色渐变叠字）、`masonry` 瀑布流，自带左上角日历块、彩色分类胶囊、作者头像、评论气泡与阅读更多开关。
2. **`wd_portfolio` 的顶部即时分类胶囊筛选栏** + `single-post/` 下拆解清晰的标题、元信息、作者专栏名片卡（`Author Bio`）、带缩略图的上下篇导航与评论组件。

---

## 二、真机实操揪出的 WoodMart 5 大痛点（`go_wp` 重点超越方向）

在 `127.0.0.1:8094` 亲手搭测试页与单品 Layout 时，WoodMart 暴露了非常明显的历史包袱，这正是 `go_wp` 可以做得比它更好用的地方：

1. **痛点 1：「脑裂式配置」—— 一半在编辑器面板，另一半高频开关被锁死在后台全局 `Theme Settings`！**
   - 实操确认：**悬停换第 2 张商品图（`Hover image`）**、**卡片展示哪个规格色块（`Grid swatch attribute`，全站只能绑死唯一 1 个属性！）**、**商品标题截断行数**、**卡片是否显示品牌/分类/SKU/空星评分**、**博客摘要字数与卡片圆角阴影**，在 Elementor 组件面板里**完全找不到开关**，必须退出编辑器去后台 `WoodMart -> Theme Settings` 改全局配置！导致心流断裂，且同一个网站无法做到「首页大卡显示色块和 2 行标题，侧栏推荐小卡隐藏色块只显示 1 行标题」。
   - **`go_wp` 超越方案**：**100% 组件自包含面板（Self-Contained Inspector）**。全局主题只给美观默认值，所有卡片内容开关、色块属性选择、图片悬停模式、排版配色全部在当前组件面板内一键独立覆盖。
2. **痛点 2：Content / Style 页签职责混乱，大量单品原子点开是「无选项空壳」**：
   - `wd_products` 把 `Layout (Grid/List/Carousel)`、`Columns`、`Pagination` 全塞进了 `Style` 页签；单品组件中 `Product gallery`、`Add to cart`、`Reviews`、`Dynamic discounts` 甚至没有 `Content` 页签，`Stock progress bar` 点开直接显示 `"Note: This element have not options"`，缺局部色彩字号微调能力。
   - **`go_wp` 超越方案**：严格统一四页签语义（**内容**管数据源与元素显隐、**布局**管模式/三端列数/间距/对齐、**样式**管色彩/字体/圆角/边框/阴影、**动效**管悬停与入场），每个原子组件均具备完整精细控制。
3. **痛点 3：预设皮肤 DOM 焊死 vs 自定义 Loop 跳出断层**：
   - 在 WoodMart 14 套预设间切换时，元素显隐与按钮位置被整包写死；想微调顺序就必须放弃预设跳出去新建 `Loop item` 外部模板。另外 `wd_blog` 甚至漏掉了最基础的 SEO 标准数字页码分页（只给了 Load More / Infinite / Arrows）。
   - **`go_wp` 超越方案**：「精选高转化卡片预设 + 面板内子元素显隐与顺序微调 + 标准静态页码/Load More 双支持」。
4. **痛点 4：单品组件锁死模板类型 + 新站空库时编辑器画布显示报错白屏**：
   - WoodMart 的 `single-product/*` 原子禁止拖进普通营销落地页；站内没录商品/文章时画布直接渲染 `"Nothing Found"` 搜索框。
   - **`go_wp` 超越方案**：所有商品/文章组件统一支持 **`sourceMode: current（当前模板实体）| specific（指定某件爆品/文章，普通落地页直接可用！）| static（手工录入）`**；且当工程库内暂无数据时，**编辑器画布自动渲染高颜值内置演示商品/文章供所见即所得调样式**，真实发布产物仍按实际数据渲染。
5. **痛点 5：缺少智能文章目录（TOC）与运行时 AJAX 性能损耗**：
   - WoodMart 原生没有 `Table of Contents` 目录组件；且多标签商品切换依赖运行时 PHP AJAX 查询。
   - **`go_wp` 超越方案**：原生内置构建期确定性提取 `H2–H4` 的 **`core.articleToc`（粘性吸顶 + 滚动实时高亮章节 Scroll-Spy）**；`productTabs` 在构建期预编译全部 Tab 的静态商品 HTML，访客点击 **0ms 瞬切且 100% 被搜索引擎收录**（完全契合 `AGENTS.md` 架构不变量 1 & 5），仅实时库存、变体切价、购物车与评论走 `/api/site/**` 业务接口。

---

## 三、`go_wp` 后端现有宝藏数据与断链清查（已核实源码）

在设计前端组件前，核查 `internal/module/{product,content,comment}` 发现：**后端数据库其实已经有非常丰富的数据，但被构建器数据源适配层截留或写出了断链 Bug**：

### 1. 商品域现存数据截留与 Bug
| 位置 | 已查实的现状问题 | 修复与打通动作 |
|---|---|---|
| [productlist.go:382](file:///home/sky/project/go/wp/internal/builder/extensions/productlist/productlist.go#L382-L384) | **线上校验 Bug**：面板下拉提供 `priceAsc` / `priceDesc` / `ratingDesc`，`effectiveOrder` 也已实现，但 `validateExtra` 硬编码只允许 `"" \| newest \| oldest`，选价格或评分排序直接报错！ | 立即放行全部合法排序枚举并补单测。 |
| [product_source.go:741](file:///home/sky/project/go/wp/internal/module/product/service/product_source.go#L741) | **技术规格参数被 100% 丢弃**：`optionsJSON()` 写了 `if !a.IsVariation { continue }`，导致商品表里专门填材质、容量、尺寸、产地的非变体属性完全传不到构建器！ | 新增导出 `specs: [{name, slug, values}]` 专供规格参数表与卖点宫格消费。 |
| [product_source.go:674](file:///home/sky/project/go/wp/internal/module/product/service/product_source.go#L674) | **品牌 Logo 与简介被丢弃**：`product_brands` 表有 `logo` 与 `description`，构建器只导出了 `{slug, name}`。 | 完整导出 `brand: {slug, name, logo, description}`，并注册 `product_brand` 与 `product_category`（含分类图与商品计数）构建集合源。 |
| `product_source.go` & `CollectionFilter` | 未导出 `products.related_ids`（关联商品）、`products.weight`、`products.published_at`（新品判定）、主表 `sku_code`、变体 `image` 与规格色块元数据；集合筛选缺手选 `ids`、`onSaleOnly`、`inStockOnly`、`relatedToCurrent`。 | 在 `product_source.go` 与 `pkg/builder/source` 白名单契约中一次性补齐。 |
| [defaults.sql:16](file:///home/sky/project/go/wp/public/schema/defaults.sql#L16-L28) | 默认商品详情模板只放了 1 个不含购买能力的 `core.product`，连 `addToCart` 都没放。 | 升级为完整高转化双栏商品详情默认模板。 |

### 2. 文章与评论域现存断链与空白
| 位置 | 已查实的现状问题 | 修复与打通动作 |
|---|---|---|
| [content_source.go:47](file:///home/sky/project/go/wp/internal/module/content/service/content_source.go#L47-L63) | **文章日期、作者与真实链接断链**：只解包了 `data` JSONB，未注入表列 `create_time` / `update_time`，未通过 `publishedLocator` 注入真实发布 URL，且文章后台表单未开放 `tags`、`authorName/Avatar/Bio`、`publishedAt`——导致真实数据源下文章卡片的日期和作者永远为空！ | 补齐文章元数据字段，在 `content_source.go` 确定性注入时间、真实 URL、字数、`readingMinutes`（预计阅读分钟）、正文 `H2–H4` 目录树 `tocItems`（并为正文标题注入锚点 ID）及同分类相邻 `prevArticle` / `nextArticle`。 |
| [comment.go](file:///home/sky/project/go/wp/internal/module/comment/service/comment.go) | `comment` 模块后端已完整实现支持 `product` 与 `article` 的已审核评论树读取 `ListApproved` 与防刷提交 `Submit`，但未挂载 `/api/site/comments` 访客路由，前端也无评价/评论组件。 | 注册受控访客业务端点 `GET/POST /api/site/comments`（补齐 `sys_permission` / 访客面策略、CSRF 与限流），打通商品星级评价与文章评论。 |

---

## 四、`go_wp` 商品全系组件（14 个）与文章全系组件（8 个）完整规格

### （一）商品组件矩阵

#### 1. 列表、营销与导购组件（6 个）
| 组件 Type | 名称 | 核心产品能力（吸收 WoodMart 精华 + 100% 自包含优化） |
|---|---|---|
| `core.productList`（V2 重构） | 商品列表 / 轮播 | • **数据源**：`collection`（全部 / 手选 `ids` / 特价促销 `onSale` / 新品 `new` / 高分 `topRated` / 当前商品关联推荐 `related`，叠加分类/品牌/标签/现货/排序）+ `static` 静态录入双模；空库编辑态自动展示示例商品卡。<br>• **布局**：`grid`（三端 1–6 列 + 指定位置 2 倍宽主推大卡）↔ `list`（横排宽卡）↔ **真 `carousel` 轮播**（支持 `1.5/2.5/4.5` 露半边卡片、箭头/圆点/进度条）；分页支持静态页码 / Load More。<br>• **7 套自包含卡片皮肤**：`modern`（默认：悬停平滑切第 2 张附图 + 底部浮现快购）、`standard`（常驻通栏加购按钮 + 可选数量框）、`swatchHover`（悬停展开规格色块直选）、`minimal`、`tiled`（紧凑细框瓷砖）、`overlay`、`compactSide`（侧栏迷你小卡）。<br>• **全部开关在组件面板直调**：图片比例（`1:1` / `3:4` 服饰竖图 / `4:3`）、悬停换附图开关、卡片色块属性指定、`-XX%` 折扣标 / `New` 标 / 售罄标、品牌名 / 卖点摘要 / 五角星评分 / 库存条显隐、标题限行数、卡片圆角/框线/阴影与价格按钮全套配色。 |
| `core.productCard`（V2 重构） | 单品主推卡 | 支持 `specific`（任选一件单品做活动主推卡）/ `current` / `static`；独享 `heroSplit`（左大图 + 右卖点/价格/规格直选加购横卡），补齐 `-XX%` 折扣标与完整卡片样式面板。 |
| `core.productTabs`（新增★） | 多标签商品切换墙 | 对标 `wd_products_tabs`：2–8 个 Tab（每个 Tab 独立标题、图标与商品查询源，如「热销榜 / 新品 / 清仓」），4 种头部风格（下划线 / 胶囊 / 左标题右标签 / 左竖排海报导航+右商品区），构建期预渲染全部 Tab 静态卡片实现 0ms 瞬切。 |
| `core.productCategories`（新增★） | 商品分类宫格 / 树 | 对标 `wd_product_categories`：支持视觉分类卡片墙/轮播/Bento 首卡放大（含**悬停遮罩展开二级子分类链接**皮肤与商品数角标）与侧栏折叠分类树双形态。 |
| `core.productBrands`（新增） | 品牌墙 / 轮播 | 消费 `product_brand` 真实 Logo 与简介，支持宫格细框与无缝轮播，内置「常态灰阶半透明 → 悬停全彩」开关。 |
| `core.productHotspot`（新增★） | 场景图热点购 | 对标 `wd_image_hotspot`：在 Lookbook 场景图上可视化配置百分比坐标呼吸点，点击/悬停弹出自适应边界的商品迷你加购卡。 |

#### 2. 商品详情页原子组件群（7 个高内聚组件 + 商城探索器）
> 全部支持 `sourceMode: current | specific | static`（既可拼装商品详情模板，也能直接拖进普通单品推广落地页！）

| 组件 Type | 名称 | 核心产品能力 |
|---|---|---|
| `core.productGallery`（新增★） | 商品相册画廊 | 对标 `wd_single_product_gallery`：**6 种桌面相册布局**（左竖排缩略图、下横排缩略图、双列平铺网格、`1大+2小` 杂志混排、单列大图流、纯轮播）+ 手机端自动切手势轮播；内置悬停放大镜、灯箱放大、折扣角标，并**监听规格选择实时切换变体专属图 `variant.image`**！ |
| `core.productSummary`（新增★） | 商品标题与价格头 | 品牌 Logo/名称胶囊 + 主标题 + 卖点副标题 + 五角星评分（点击平滑滚至评价区）+ 现货状态徽标 + **现价 / 划线原价 / `立省 ¥XX (-20%)` 胶囊**（独立字号配色，随变体实时联动）。 |
| `core.productPurchase`（整合升级） | 规格色块与双按钮购买区 | 升级整合原 `productSelector` + `addToCart`：支持**文字胶囊 / 颜色圆点色块 / 变体缩略小图** 3 种 Swatch（缺货规格自动斜线置灰）+ 实时低库存进度条 + 数量步进器 + **「加入购物车 + 立即购买（Buy Now 直跳结算）」双按钮**及完整按钮样式。 |
| `core.productSpecs`（新增★） | 技术规格参数表 | 激活 `is_variation = false` 属性：支持 `全部 / 仅包含 / 排除` 挑选属性，提供**斑马纹参数表、极简双栏表、首屏核心卖点图标小宫格（Bento Specs）**三种形态。 |
| `core.productTabsSection`（新增★） | 详情多维标签/折叠区 | 对标 `wd_single_product_tabs`：支持**桌面水平 Tabs + 手机端自动变手风琴折叠**、纯手风琴、全展开分段、右侧抽屉 4 种形态，自由组合「富文本详情 / 技术参数表 / 买家星级评价 / 自定义发货与售后说明」。 |
| `core.productMeta`（新增） | 商品元数据与信任条 | 联动显示变体 SKU、分类、标签、重量，并内置一行可配图标的「正品保障 · 极速发货 · 无忧退换」信任徽章条。 |
| `core.productNav`（新增） | 商品面包屑与上下件 | 自动生成「首页 / 分类 / 商品名」面包屑 + 右侧 `< 上一件 / 下一件 >` 悬停缩略图快速切换。 |
| `core.catalogExplorer`（新增★） | 商城多维筛选目录 | 对标 `shop-archive/*`：一站式集成侧边常驻/手机抽屉/顶栏横向筛选器（分类、品牌、标签、价格滑块、仅看有货）+ **已选条件清除胶囊条（Active Filters）** + 结果计数 + 排序 + **2/3/4/列表视图列数切换器**。 |

---

### （二）文章全系组件矩阵（8 个）

| 组件 Type | 名称 | 核心产品能力 |
|---|---|---|
| `core.articleList`（V2 重构） | 文章列表 / 杂志墙 | 对标 `wd_blog` + `wd_portfolio`：<br>• **查询**：全部 / 多分类 / 标签 / 手选 `ids` / **当前文章底部同分类关联推荐 `related`** + 静态录入双模；<br>• **即时筛选**：内置可选 **`showCategoryFilter` 顶部全部分类胶囊即时筛选栏**；<br>• **7 套杂志皮肤**：`default`、`editorial`、`sideMedia`（左图右文）、**`chess`（奇偶行左右交错图文）**、`overlay`、**`featuredHero`（首篇左大主推 + 右紧凑列表）**、`minimal`；<br>• **完整元素与样式**：左上角日历块、彩色分类胶囊、作者头像、发布日期、**⏱ 预计阅读时长**、标准页码分页与 100% 自包含卡片配色/圆角/间距面板。 |
| `core.articleHeader`（新增★） | 文章标题与元信息头 | 3 种文章头部版式（标准左对齐 / 居中专栏风 / 全宽封面压字 Hero），内含可自由勾选排序的 `Post Meta` 横条（作者头像+名字 · 发布/更新日期 · 分类胶囊 · 预计阅读分钟 · 字数 · 评论数）。 |
| `core.articleToc`（新增★★） | 智能文章目录（TOC） | **超越 WoodMart 空白**：构建期扫描正文 `H2–H4` 生成多级锚点目录；支持**桌面侧栏粘性吸顶 + 滚动阅读实时高亮当前小节（Scroll-Spy）**，以及正文顶部可折叠卡片形态。 |
| `core.articleContent`（新增★） | 长文阅读精排容器 | 自动联动 TOC 标题锚点，提供正文舒适字号行高、各级标题左竖线/底线装饰、引用块样式、代码块/宽表横向滚动与正文插图点击灯箱放大。 |
| `core.articleTags`（新增） | 文章标签与分享栏 | 正文底部 `#标签` 胶囊组 + 纯静态零第三方追踪的社交分享与「一键复制本文链接」按钮。 |
| `core.authorBox`（新增） | 作者专栏名片卡 | 对标 `wd_post_author_bio`：展示作者头像、姓名、头衔与简介（支持文末横排大卡与侧栏竖排小卡）。 |
| `core.postNav`（新增） | 上一篇 / 下一篇导航 | 消费构建期预算的同分类/全站相邻文章，支持带封面缩略图的双栏切换卡。 |
| `core.entityComments`（新增★★） | 商品评价 / 文章评论 | 双栖互动组件（对接 `/api/site/comments`）：在商品页呈现**综合星级评分分布条 + 五角星买家秀评价列表**；在文章页呈现**嵌套回复评论列表 + 防刷评论提交表单**（局部错误提示保留已填内容）。 |

---

## 五、分批落地执行计划（承接阶段 1 之后）

1. **第一批（数据源打通 + 列表双雄 `productList` V2 & `articleList` V2 蜕变）**：
   - 修复 `productlist.go:382` 排序报错 Bug，补齐 `product_source.go`（`specs`、`brand.logo`、`related`、`onSale`、变体色块与图片）与 `content_source.go`（表时间列、真实发布 URL、阅读时长、`tocItems`、上下篇）；
   - 将 `core.productList`、`core.productCard`、`core.articleList` 全面升级为对标 WoodMart 且 100% 面板自包含的 V2 版本（真轮播、7 套皮肤、悬停切第 2 图、卡片色块、`-XX%` 折扣标、`chess` 奇偶交错文章卡、顶部分类筛选栏与完整卡片 Style 控件）。
2. **第二批（高转化商品详情页原子群 + 默认商品模板升级）**：
   - 落地 `productGallery`（6 种相册 + 变体切图）、`productSummary`、`productPurchase`（3 种 Swatch + 库存条 + 加购/立即购买双按钮）、`productSpecs`、`productTabsSection`（桌面 Tabs / 手机自动手风琴）、`productMeta`、`productNav`，并同步升级 `defaults.sql` 默认商品详情模板。
3. **第三批（深度阅读文章详情页原子群 + 双栖评价评论 `entityComments`）**：
   - 落地 `articleHeader`、`articleToc`（粘性吸顶 Scroll-Spy 目录）、`articleContent`、`articleTags`、`authorBox`、`postNav`；挂载访客端点 `/api/site/comments` 落地 `entityComments`，同步升级 `defaults.sql` 默认文章详情模板。
4. **第四批（首页促单复合王牌组件）**：
   - 落地 `productTabs`（0ms 静态预渲染多标签商品切换墙）、`productCategories`（含悬停展开二级子分类）、`productBrands`、`productHotspot`（场景图热点购）与 `catalogExplorer`（商城完整多维筛选器）。
