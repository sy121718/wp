# 前端审计：问题、风险与修复

审计对象：后台 Jet 模板、建站组件、htmx 接线、前端脚本。所有结论均经实测，行号为实测值。

> **证据台账说明**：本文记录当时的事实与修复建议，行号、计数和服务端方案可能已随代码与任务书推进而变化。**实施以 [frontend-taskbook.md](frontend-taskbook.md) 为准**；复现前先核对当前源码。下面已标注被后续核验推翻的具体条目。

## 摘要

| 类别 | 结论 |
|---|---|
| 注入安全 | **未发现可利用点**，输入侧防线完整（见第一节） |
| 容错 | 机制在，但 18/46 类型在校验期返回普通 error：13 个因服务端缺 defaulting，5 个语义用错 |
| 校验时机 | 保存宽容、发布严格，问题暴露太晚 |
| 性能 | 图标表 749 KB 全站同步加载 |
| 结构 | 弹层开关在 13 处重复实现 |

---

## 一、注入安全核验（实测，未发现可利用点）

审计初始怀疑三处 HTML 拼接会形成存储型 XSS，逐一实测后**全部被服务端校验拦住**。记录结论以免后续误判。

### 1.1 自定义属性键：有白名单

`pkg/builder/components/container/jet.go:37` 的 `attrs.WriteString(kv.Key)` 看起来未转义，但保存前已被 `container.go:779-785` 拦住。

```go
for _, kv := range p.StyleEx.Attributes {
    if !attrKeyRe.MatchString(kv.Key) {
        return fmt.Errorf("无效的自定义属性 key: %q（仅 data-*/aria-*/role/title/tabindex）", kv.Key)
    }
    if !attrValueSafe(kv.Value) { ... }
}
```

**实测**：提交 `{"key": "onclick", "value": "alert(1)"}` → `Compile` 返回“无效的自定义属性 key”。

### 1.2 标签名：有枚举校验

`pkg/builder/components/heading/jet.go:27` 的 `tag := p.Tag` 无白名单，但 `core.ValidateSpec`（`pkg/builder/core/controls.go:242`）按 `ct:"select,..."` 校验枚举。

**实测**：提交 `tag: "img src=x onerror=alert(1)"` → 返回“字段 tag 值不在选项内（有效值: h1/h2/h3/h4/h5/h6/div/span）”。

### 1.3 抽屉方向：同样走枚举校验

`container/jet.go:47` 的 `DrawerSide` 未转义，但 `ct:"select,left=...,right=...,bottom=..."` 由 `ValidateSpec` 覆盖。

### 1.4 结论

输入侧防线是**服务端枚举校验 + 白名单正则**，而不是输出转义。这有效，但依赖“每个危险字段都被 ct 标注或被 validateExtra 覆盖”。

**约束（新增字段时）**：任何进入 HTML 结构位置（标签名、属性名）的字段，必须在 `ct:` 里声明枚举，或在组件的 `validateExtra` 里显式白名单。仅靠输出转义不作为防线。

---

## 二、稳定性

### 2.1 渲染期无降级

`pkg/builder/jetview.go:760 renderView` 的模板执行错误直接上返，主渲染路径 `pkg/builder/builder.go:484` 直接 `return nil, verr`。任一节点渲染失败等于整页失败。

后续核验补充：顶层 root 走 Go 循环，子节点走父模板 include，两条路径都没有隔离；只给父模板加 try 会漏掉顶层与扩展集合分支。现行方案见任务书 T3。

### 2.2 错误语义用错，18/46 组件在编辑期就整页失败（用户痛点根源）

容错机制本身设计正确：`pkg/builder/core/component.go:123 validateNode` 只对 `ErrIncompleteNode` 记入 `incompleteIDs` 并降级为占位符。

**实测口径**（对 `core.Types()` 全部 46 个类型构造 `props={}`，逐个走 `ValidatePageTolerant`）：

| 结果 | 数量 | 说明 |
|---|---|---|
| 空 props 直接通过 | 25 | 纯装饰类，或必填项都有默认值 |
| 返回普通 error（整页失败） | 18 | 见下 |
| 返回 `ErrIncompleteNode` | 3 | `image slider text`（其余 43 个不含此语义） |

25 + 3 + 18 = 46。

18 个：`accordion badge button container countdown faq form gallery globalref heading layoutSlot marquee product productCard productList quote tabs video`

以 `heading` 为例（`pkg/builder/components/heading/heading.go:135-140`）：

```go
func validateExtra(p *Props, nodeID string) (err error) {
    hasText := p.Text != ""
    hasBinding := p.Binding != nil && p.Binding.Field != ""
    if !hasText && !hasBinding {
        return fmt.Errorf("必须提供静态文本或 CMS 绑定")   // ← 应为 ErrIncompleteNode
    }
```

**实测**（构造 `{"id":"p1","type":"core.heading","props":{}}` 分别编译）：

```
发布模式（严格）拒绝: 顶级节点 0: 节点 p1: 必须提供静态文本或 CMS 绑定
预览模式也拒绝:     顶级节点 0: 节点 p1: 必须提供静态文本或 CMS 绑定
```

预览模式带了 `AllowIncomplete: true` 仍被拒绝 —— 错误不是 `ErrIncompleteNode`，容错分支进不去。

**根因分两层，必须分开修**：

**第一层：服务端缺 defaulting（18 个里 13 个由此产生）**

`PaletteMeta.DefaultProps`（如 `container` 的 `tag=section` + `layout.flex` + `box.padding`）只被注册期校验与 `core.PaletteOf` 读取。服务端解码 `pkg/builder/core/props_legacy.go:94 DecodeProps` 做的是 unmarshal → `LegacyNormalizer` → `normalizeMediaProps`，**没有默认值注入**。

编辑器侧有：`pkg/builder/editor/assets/js/editor/catalog.js:57` 插入时 `props: deepClone(meta.defaultProps)`，`:168` 再 `mergeMissing(props, defaultPropsOf(type))` 补缺。但 `mergeMissing` 只在 `buildInsertNode` 执行一次。此后用户清空字段、API 直接提交、导入旧文档、复制粘贴子树，都不会再补。

把 `DefaultProps` 序列化后当作 props 再校验一次，结果：

| 组件 | 空 props | 套 DefaultProps 后 |
|---|---|---|
| `badge button container countdown faq form gallery heading product productCard productList quote video`（13 个） | 普通 error | **通过** |
| `image text` | `ErrIncompleteNode` | **通过** |
| `accordion marquee tabs` | 普通 error | 普通 error（缺子节点，不是默认值） |
| `slider` | `ErrIncompleteNode` | 仍 `ErrIncompleteNode`（缺媒体引用） |
| `globalref layoutSlot` | 普通 error | 普通 error（无 DefaultProps，缺引用目标） |

**这 13 个的“少填就崩”只要服务端补 defaulting 就能消除，组件代码零改动。**

**第二层：组件的语义用错（后续核验补为 6 个）**

`accordion` / `marquee` / `tabs`（子节点为空）、`globalref` / `layoutSlot`（目标未选）即使套上默认值也不完整，应返回 `ErrIncompleteNode`：

```go
return fmt.Errorf("%w: 页签至少需要一个面板", core.ErrIncompleteNode)
```

判据：**空值、未选择、未上传 → 先由 defaulting 补齐；补齐后仍缺 → `ErrIncompleteNode`；格式错误、越界、引用不存在 → 普通 error**。

后续核验补充：① `heading` 在用户主动清空文本时同样属于“未完成”，原先因空 props 恰好有默认值而未被列出；② `layoutSlot` 须区分“空槽位 / 合法槽位缺块”（incomplete）与“未知槽位值”（普通错误）；③ 同时存在未填与非法配置时普通错误优先，不能因先碰到 incomplete 就跳过非法检查。详见任务书 T2。

### 2.3 保存宽容、发布严格，错误暴露太晚

| 阶段 | 入口 | 校验 | 结果 |
|---|---|---|---|
| 保存草稿 | `internal/module/page/service/page_document.go:317 validateDraft` | `ValidatePageTolerant` | 半成品可入库 |
| 发布构建 | 同文件 `:596 assembleCompile` | `ValidatePage`（严格） | 第一个错误即中止 |

宽容保存是对的，问题在于编辑期没把“这个节点发布不了”告诉用户，且 `ValidatePage` 遇到第一个非法节点就返回，不列出全部。

**修复方向**：保存后返回每个节点的完成度（复用 `incompleteIDs`），编辑器在画布上标黄；发布前全量扫描并列出所有问题节点。

### 2.4 模板字段契约无测试覆盖

`pkg/builder/components_manifest_test.go` 只校验“注册数 = 目录数”和“模板文件已注册”，**不校验模板引用的 `.V.Xxx` 字段是否存在于 View 结构**。改 View 字段名忘记改模板时，错误只在渲染期暴露。

**建议**：对每个组件用零值 View 执行一次模板，字段解析失败即测试失败。成本约半天。

---

## 三、性能

### 3.1 `icons.js` 749 KB 同步加载（中）

`internal/templates/static/js/icons.js` 在 `internal/templates/workbench/layout.html:200` 以同步 `<script src>` 引入，是内置图标数据表（与 Go 侧 `core/icons.go` 同源），让工作台所有页面承担约 749 KB。

**后来核验推翻了“只服务检查器的图标选择器”**：组件库按钮、已有图标显示、workspace 初始化也依赖 `WPIcons`。现行方案与验收见任务书 T6。

**修复方向**：按需 `import()`／服务端只输出当前页用到的子集／SVG sprite + `<use>`。

### 3.2 取词每次 `TrimSpace`（低）

`pkg/i18n/translate.go:5-22` 对 key 和 lang 各做一次 `strings.TrimSpace`，3052 处调用，而 key 是编译期字面量。改为按语言预构建 `map[string]string` 快照可退化为一次 map 查找。

注：实测 200 次取词 + 200 字节输出约 895ns/次执行，**这不是瓶颈**，属整洁性整改，排最后。

### 3.3 `include` 用 map 传参（低）

257 处 `include` 中 172 处用 `map(...)`，每次执行分配 map 并反射取值。改 struct 传参后消失（见 `frontend-unification.md` 第 3 步）。

---

## 四、结构

### 4.1 弹层开关在 13 处重复实现（低）

`close` 在脚本里出现 13 次、`open` 9 次、`closeAll` 4 次，分散在 `drawer.js` / `modal.js` / `confirm.js` / `select.js` / `mediafield.js`。各模块自管焦点与 Esc。`<dialog>` 原生已提供焦点陷阱、Esc、backdrop、`closedby`。

---

## 五、值得保留的既有设计

改动时不要顺手推平：

| 位置 | 设计 | 为什么好 |
|---|---|---|
| `pkg/builder/core/controls.go:242 ValidateSpec` | ct tag 反射生成校验 | 组件不写代码即获得枚举/长度/URL 校验 |
| `pkg/builder/core/atom.go:44 Validate` | 泛型 Atom 统一校验流程 | 46 个类型共用一套骨架 |
| `pkg/builder/core/component.go` | `ErrIncompleteNode` + `incompleteIDs` | 设计正确，只是覆盖不全 |
| `write-base.js` `stale()` | generation 检查 | 迟到响应不覆盖新状态 |
| `write-base.js` `errorOf()` | 拒绝 script/form/hx-/on* | 错误响应不能当交互内容执行 |
| `_util.js` `WBUI.register(init, dispose)` | 双参契约 + 批量合并 + 错误隔离 | 优于 Unpoly 的 compiler |
| `admin.js:327-333` | 区分 `htmx:response:error` 与 `htmx:error` | 与 htmx 4 语义一致 |

---

## 六、修复优先级（历史排序，现行见任务书第 2 章）

| 序 | 历史建议 | 后续修正 |
|---|---|---|
| 1 | `DecodeProps` 深合并 `DefaultProps` | 改为 builder 层工作副本；只复制主页面会漏掉引用块等晚展开节点 |
| 2 | 5 个组件改用 `ErrIncompleteNode` | 实际为 6 个：补 heading 清空场景；layoutSlot 须拆分支；非法配置优先级不变 |
| 3 | 组件 include 外层 `try/catch` + `renderView` 整页 buffer | 改为统一根级 `_nodewrap`；所有组件入口经包装；预览与发布共用容错缓冲 |
| 4 | 发布前全量问题节点清单 | 保留；遍历与身份检查设计须按任务书 T4 重做 |
| 5 | `icons.js` 按需加载 | 保留；消费者盘点后改为轻量加载入口 + 首次需求触发 |
| 6 | 模板字段契约测试 | 零值方案不足；改为真实 View + 互斥分支覆盖 |
| 7 | 取词去前缀 | 保留；推迟执行，实施时须同步迁移 `tr` 别名 |

成本列不作为否决改进的理由：项目处于开发阶段，有实际收益即可考虑实施；上表的优先顺序按风险与依赖排列。

1 优先于 2：defaulting 是“补齐本来就该有的值”，比“把错误标成不完整”更接近用户期望。2 与 3 必须一起做 —— 只改语义不降级仍会漏掉模板执行异常；只降级不改语义，占位符会把“没填完”显示成“渲染失败”。