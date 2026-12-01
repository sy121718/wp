# go_wp 模板层与节点级动态字段总体规划

> 演进路线：`组件（81+ 已补齐） → 模板层与节点级动态字段 → 页面 → 主题`

## 一、产品边界与设计原则

1. **不做 ACF 自定义字段系统**：
   - 保持 [goal-and-requirements.md](../goal-and-requirements.md) 中「不做自定义内容 Schema / 通用 Query DSL」的约束。
   - 商品本体（标题、副标题、图集、规格变体、展示属性 `product_attributes`、富文本、关联商品、评分评论、分类/品牌/标签）与文章本体（正文、摘要、封面、分类、标签、作者、上下篇、评论）已具备高信息密度；其余差异化营销展示统一由可视化画布静态组件 + 动态关联组件拼装完成。
2. **节点级统一动态字段 `Node.Bindings`（借鉴 Elementor Dynamic Tags）**：
   - 取消各组件手写双套绑定属性的模式，在 `core.Node` 统一挂接 `Bindings map[string]PropBinding`。
   - 任意常规组件（`core.card`、`core.infobox`、`core.heading`、`core.image`、`core.button`、`core.badge` 等）在属性面板均可通过行内 **⚡ 按钮** 从「自由输入」切到「商品/文章白名单动态字段」，支持「当前详情页/列表项上下文」或「显式指定某一件商品/文章」，并支持前后缀、兜底文案与空值自动隐藏。
3. **砍掉页眉/页脚双轨**：
   - 统一收口 `themes` 槽位与 `StructureBindings` 至 `content_templates` 结构模板，消除 `HeaderBlockID`/`HeaderTemplateID` 并存的历史包袱。
   - `blocks`（配合 `core.globalref`）专职画布内可复用的局部共享片段及单品可选附加可视化区块。
4. **邮件模板「入口归一、引擎分治」**：
   - 后台信息架构纳入模板体系入口，渲染引擎继续保留独立的 600px table 安全块树编译器与四栏编辑器。

---

## 二、统一模板体系分工

| 分类 | 实体 / 角色 | 职责与生效方式 |
|---|---|---|
| 站点外壳 | `header` / `footer` / `announcement` / `popup` | 挂载于主题外壳槽位或全站弹窗触发规则；修改触发全站受影响页面标脏重建 |
| 商品全家桶 | `product/detail`、`product/archive`、`commerce/cart`、`commerce/checkout`、`commerce/orders` | 电商完整骨架；支持单品覆盖、按分类/品牌/标签条件分发、默认模板优先级匹配 |
| 文章全家桶 | `article/detail`、`article/archive` | 内容站完整骨架；支持按分类/标签条件分发 |
| 系统功能页 | `system/404`、`system/search`、`system/account` | 全站兜底与功能页骨架 |
| 全局区块 (`blocks`) | 局部共享区块、单品附加可视化区块 | 画布内 `core.globalref` 引用或 `core.entityExtraSlot` 挂载 |
| 蓝图 (`blueprints`) | 起稿样板 | 新建页面时复制一次即脱钩（用完即弃） |
| 邮件模板 (`mail_templates`) | 账号邮件 + 下单确认/发货/售后/弃购 | 独立安全邮件 HTML + 纯文本双输出 |

---

## 三、分批交付计划（Batch 1 – Batch 5）

- **Batch 1 — 节点级统一动态字段 `Node.Bindings`**：`core.Node.Bindings`、`jetview.go` 编译期中央预处理、指定实体解析缓存与发布依赖收集、`HideWhenEmpty` 空值隐匿、工作台检查器行内 ⚡ 动态切换面板与商品搜索接口。
- **Batch 2 — 双轨收口 + 统一模板中心**：收口 `HeaderBlockID`/`FooterBlockID` 旧双轨、扩展 `content_templates` 品类与默认唯一索引、重做后台统一「模板中心」。
- **Batch 3 — 条件分发 + 单品附加区块 + 工作台实体预览切换**：`content_templates.conditions/priority` 条件匹配、`products.extra_block_id` 与 `core.entityExtraSlot`、`productList`/`articleList` 的 `current` 上下文关联、工作台顶部真实商品/文章预览切换器。
- **Batch 4 — 全站弹窗模板 + 生产级默认模板套装**：`popup` 模板编译与声明式触发/频控注入、重写 `public/schema/defaults.sql` 默认高质量模板套装。
- **Batch 5 — 电商邮件模板体系与全量收口验收**：补齐 `order_confirmed` / `order_shipped` / `order_refunded` / `cart_abandoned` 可视化邮件模板，完成全仓测试与门禁脚本验收。
