# 前端任务书（Frontend Task Book）

> 执行指令。本文件自包含：每条任务的现状证据、改动点、边界、验收都写在同一条目内，不依赖其他文档即可开工。
> 背景论证见 `frontend-unification.md`（方案为什么这样选）与 `frontend-audit.md`（缺陷台账）；两份文档若与本文件冲突，以本文件为准。

---

## 0. 完成定义

一个任务算完成，必须同时满足：

1. 该任务「验收」表里的**每一条命令都跑过**，输出与期望一致（贴进提交说明或 PR 描述）
2. 该任务「边界」列出的禁区**一条都没碰**
3. 相关门禁脚本绿（按任务表指定，不跑全量）
4. 改动落在 `main`，一个任务一个提交，提交信息写明改了什么文件、为什么

不满足第 1 条就是没做完。**「应该可以」「逻辑上没问题」不算验收。**

---

## 1. 不变量（任何任务都不得偏离）

| 编号 | 不变量 | 违反示例 |
|---|---|---|
| I1 | 技术栈不变：Jet v6 + htmx 4 + HTML-over-the-wire | 引入 Vue/React/Alpine/Datatstar；把 htmx 换成 Turbo |
| I2 | 分层不变：Jet 定义界面，Go 不写界面 | 在 Go 里拼 HTML 片段、拼属性串、返回 DOM 选择器 |
| I3 | 协议不变：成功导航只由发起模板决定 | 后端发 302 / `HX-Redirect` / `HX-Location` / `HX-Refresh` |
| I4 | 面分离：前台页面公开可访问，后台页面登录可访问 | 给前台页面加鉴权，或让后台页面走静态发布 |
| I5 | 渐进增强：特效与动画不承载核心功能 | 用 View Transitions 实现"必须动画完成才能继续"的流程 |
| I6 | 不引 polyfill 打包链，不判 UA | `if (isSafari) ...`；为 @scope 引 postcss 插件 |
| I7 | 门禁与测试预算按仓库 AGENTS.md | 随手跑 `go test ./...`；为跑通改旧断言 |

I1 是用户明确要求的路线（"只要我的项目最终不偏移 htmx、jet、html 只出的路线"）。任何任务如果会破坏其中一条，**停下来汇报，不要自行放宽**。

---

## 2. 任务总览

| ID | 任务 | 档 | 预计 | 依赖 | 改动面 |
|---|---|---|---|---|---|
| T1 | 服务端 defaulting | **P0** | 半天 | — | `pkg/builder/core` |
| T2 | 5 个组件错误语义 | **P0** | 2 小时 | — | 5 个组件 `validateExtra` |
| T3 | 节点级渲染隔离 | **P0** | 半天 | T1、T2 | 组件模板 + `jetview.go` |
| T11 | 统一失败出口接线 | **P0** | 1 天 | — | 301 处 `response.Error*` 调用 |
| T4 | 发布前全量问题清单 | P1 | 1 天 | T2 | `core` + page service |
| T5 | 模板字段契约测试 | P1 | 半天 | — | `pkg/builder` 测试 |
| T6 | `icons.js` 按需加载 | P1 | 半天 | — | `internal/templates` |
| T7 | 取词去前缀 | P1 | 1 天 | — | 153 页 + 15 片段 |
| T8 | 片段目录归一 | **不执行** | — | — | 二次核验推翻原判断，见 T8 详述 |
| T9 | 组件契约化（Top 5） | P2 | 1–2 天 | — | `pkg/view/ui` + 131 调用点 |
| T10 | JS 收尾（写基座/抽屉/加载态） | P2 | 2 天 | T9 | `pkg/view/ui/assets/js` |

**P0 四项（T1、T2、T3、T11）必须先做完**：T1+T2+T3 治「编辑器里少填一点就整链崩」（用户痛点的直接解法，三者合成一个提交：T1 补默认值、T2 改错误语义、T3 兜渲染失败）；T11 治「失败响应各走各路」，单独一个提交。

T4–T7 可按任意顺序，T9–T10 放最后。**T8 不执行**（见其详述）。

---

## 3. 任务详述

> **命名说明**：本文件中出现的 `TestEmptyPropsMatrix` / `TestRenderIsolation` / `TestDiagnosePage` / `TestComponentTemplateFieldContract` 都是**需新增的测试**，文件名与函数名可按实际调整，但断言内容不得删减——它们就是"结果验证"本身。

### T1 服务端 defaulting（P0，半天）

**问题**：同一个组件的默认值在前后端有两份真相。编辑器插入节点时补默认值，服务端校验与渲染时按零值判断，于是"用户清空一个字段"就等于"整页编译失败"。

**现状证据**（实测，46 个类型全覆盖，逐类型互斥计数）：

| 结果 | 数量 | 名单 |
|---|---|---|
| 空 `props={}` 直接通过 | **25** | — |
| 返回 `ErrIncompleteNode`（可容错） | **3** | `image slider text` |
| 返回普通 error（整页失败） | **18** | `accordion badge button container countdown faq form gallery globalref heading layoutSlot marquee product productCard productList quote tabs video` |

25 + 3 + 18 = 46。

把 `PaletteMeta.DefaultProps` 序列化后当作 props 再校验：

| 结果 | 数量 | 名单 |
|---|---|---|
| 由不通过转为通过 | **15** | `badge button container countdown faq form gallery heading image product productCard productList quote text video` |
| 仍返回普通 error | **4** | `accordion marquee slider tabs` |
| 无 DefaultProps（未参与） | **3** | `breadcrumb globalref layoutSlot` |

其中 `image` / `text` 原本就可容错，真正从「普通 error」转正的是 **13** 个；`slider` 补了默认值仍缺媒体引用，回落为 `ErrIncompleteNode`。

**由此推出 T1 完成后的确定预期**：通过 **40**（25 + 15）、普通错误 **5**（`accordion marquee tabs` 缺子节点 + `globalref layoutSlot` 无默认值且缺引用）、容错 **1**（`slider`）。三者相加仍是 46。

**根因**：`PaletteMeta.DefaultProps`（`pkg/builder/core/palette.go:18`）只被注册期校验与 `core.PaletteOf` 读取。服务端解码有 5 类各自独立的入口，全都没有默认值注入：

- `pkg/builder/core/atom.go:57`（校验期）
- `pkg/builder/core/viewbuild.go:51 / 83 / 117`（渲染期）
- `pkg/builder/jetview.go:174 DecodeProps[P]`（包装层，被 `:232 / :298 / :431 / :473` 使用）
- `internal/builder/extensions/*` 直接调 `core.DecodeProps`
- `pkg/builder/components/infobox/infobox.go:107`、`articlelist/articlelist.go:90`

编辑器侧有：`pkg/builder/editor/assets/js/editor/catalog.js:57`（插入时 `deepClone(meta.defaultProps)`）、`:168`（`mergeMissing(props, defaultPropsOf(type))`）。但 `mergeMissing` 只在 `buildInsertNode` 执行一次。

**方案**：不在 5 类 decode 入口各改一遍，而在**编译入口做一次 props 规范化** —— 把 `DefaultProps` 深合并进 `node.Props`（内存态），下游所有 decode 自动受益。

**改动点**：

1. 新增 `pkg/builder/core/defaults.go`：

```go
// NormalizeNodeProps 就地补全节点 props 中缺失的默认值（递归处理 children）。
// 幂等：已在 props 里显式给出的值（含 null）一律不覆盖。
func NormalizeNodeProps(node *Node)

// mergeDefaults 深合并：顶层缺键才补；两边都是对象时递归；raw 为 null 视为显式清除。
func mergeDefaults(defaults map[string]any, raw json.RawMessage) json.RawMessage
```

2. 调用点（三处，都要）：

- `pkg/builder/builder.go` `ValidatePage`（:287）与 `ValidatePageTolerant`（:291）入口，遍历 `p.Root`
- `pkg/builder/jetview.go` `NodeViewOf`（:69）入口，规范化当前节点及其子树
- 若两处重复调用，靠幂等性保证安全

**边界（不得越过的线）**：

| 不做 | 理由 |
|---|---|
| 不改任何组件的 `DefaultProps` 取值 | 改默认值属于产品决策，不在本任务范围 |
| 不回写数据库、不改 `ParsePage` / `Marshal` 的对外字节 | 规范化只发生在内存；已存文档的字节不得变化 |
| 不把 `null` 当成"缺值"来补 | `null` 是用户主动清除，补回去会让"删掉默认 padding"做不到 |
| 不合并数组（`tabs` / `faq` 的条目数组） | 数组合并语义模糊；数组缺失时整体用默认值，存在时原样保留 |
| 不在 `DecodeProps` 内部做 | 15+ 调用点会重复合并，且泛型 `P` 拿不到 `DefaultProps` |
| 不引新的 JSON 库 | 仓规：唯一 JSON 入口 `pkg/jsonx` |
| 不顺手改组件校验逻辑 | 那是 T2 的事，混在一起无法判断哪一处消掉了哪个错误 |

**实施步骤**：

1. 写 `mergeDefaults` + 单测：深合并 / `null` 保留 / 数组不合并 / 幂等（跑两次结果相同）
2. 挂到 `ValidatePageTolerant`，跑「46 类型空 props」探针 → 期望：通过 25 → **40**，普通 error 18 → **5**（剩 `accordion marquee tabs globalref layoutSlot`），容错 0 → **1**（`slider`）
3. 挂到 `NodeViewOf`，对同一页面分别用「规范化后」与「手工补全 props」渲染，断言 HTML 一致
4. 跑 `pkg/builder` 全包测试，确认无渲染字节回归

**验收**：

```bash
# ① 空 props 探针：期望 通过=40 / 普通错误=5 / 容错=1（合计 46）
go test ./pkg/builder/ -run TestEmptyPropsMatrix -v

# ② 组件与渲染不回归
go test ./pkg/builder/ 2>&1 | tail -3

# ③ 模板与视图契约
go test ./internal/templates/ 2>&1 | tail -3

# ④ 门禁
bash scripts/check-all.sh
```

断言：① 输出必须是 `通过=40 / 普通错误=5 / 容错=1`，且普通错误名单精确等于 `accordion marquee tabs globalref layoutSlot`、容错名单精确等于 `slider`；②③ 全绿；④ 绿。

> 探针写法（三个必踩的坑，照抄即可）：`settings` 必须给 `{"layout":{"mode":"full"}}`，否则全部 46 个都报「无效的版心模式」；用 `json.Unmarshal` 构造 `Page` 而不是手搓 `core.Node`，保证走真实解码路径；三个桶（通过 / 容错 / 普通 error）必须互斥，`ValidatePageTolerant` 返回 `inc` 非空且 `err == nil` 才是容错。

**回滚**：新增一个文件 + 两处调用，`git revert` 单提交即可，无数据迁移。

---

### T2 5 个组件改用 `ErrIncompleteNode`（P0，2 小时）

**问题**：T1 之后仍失败的 5 个组件，语义本来就是"用户还没填"，却返回普通 error，容错分支进不去。

| 组件 | 当前错误文案 | 位置 |
|---|---|---|
| `core.accordion` | 手风琴至少需要一个折叠项（把组件拖入内部） | `components/accordion/accordion.go` |
| `core.marquee` | 跑马灯至少需要一个内容（把组件拖入内部） | `components/marquee/marquee.go` |
| `core.tabs` | 页签至少需要一个面板（把组件拖入内部） | `components/tabs/tabs.go` |
| `core.globalref` | blockId 不能为空 | `components/globalref/globalref.go` |
| `core.layoutSlot` | 未知槽位 "" | `components/layoutslot/layoutslot.go` |

**改动点**：把 5 处 `fmt.Errorf("...")` 改成 `fmt.Errorf("%w: ...", core.ErrIncompleteNode)`。

```go
// 改前
return fmt.Errorf("页签至少需要一个面板（把组件拖入内部）")
// 改后
return fmt.Errorf("%w: 页签至少需要一个面板", core.ErrIncompleteNode)
```

**边界**：

- 只动这 5 处。**不顺手改其它组件的错误文案**——文案是用户在编辑器里看到的，改动需单独评估
- 不改错误里的中文说明（除 "（把组件拖入内部）" 这类操作提示可保留）
- 不把"越界 / 格式错误 / 引用不存在"也改成 incomplete（那会让真错误被静默降级）
- 不改 `incomplete.jet` 占位模板的内容

**验收**：

```bash
go test ./pkg/builder/ -run TestEmptyPropsMatrix -v   # 期望：容错=5，普通错误=0
go test ./pkg/builder/ 2>&1 | tail -3
```

附加断言：构造 `{"id":"t1","type":"core.tabs","props":{"tabs":[]}}` 在**预览模式**下 `Compile` 成功（返回占位而非 error），在**发布模式**下失败且错误信息含节点 ID。

---

### T3 节点级渲染隔离（P0，半天）

**问题**：T1/T2 之后，校验期能过，但**渲染期**仍无隔离。`pkg/builder/builder.go:484` 的 `renderView(cfg.set, rv.view, &htmlBuf)` 一旦失败就 `:485 return nil, verr`，整页丢弃。而且子节点是在父模板里递归 include 的，不经过 Go 的 `renderView`——**整页 buffer 已有（不会输出半截），缺的是单节点降级**。

**现状证据**：实测 Jet v6.3.3 的三种失败模式：

| 写法 | 缺数据时 | 后果 |
|---|---|---|
| `.["t"]` 键缺失 | 输出空串 | 不报错 |
| `.Missing.Deep` 点号缺键 | `there is no field or method 'Missing'` | 整页失败 |
| struct 缺字段 | `can't use Title as field name in struct type` | 整页失败 |
| 值是 nil | 渲染成 `<nil>` | 页面上真的出现 `<nil>` |

**方案**：用 Jet 原生 `try/catch` 包住子节点渲染。

官方语义（Jet 源码包的 `syntax.md:431-465`，本机 v6.3.3 核过）：

> All render output generated inside the `try` block is buffered and only included in the surrounding output after execution of the entire block completed successfully. Any runtime error means no content from inside `try` is kept.
> Errors occuring inside the `catch` block are not caught and will cause execution to abort.
> You can also have the error assigned to a variable inside the `catch` block... Since it's a Go error value, you have to call `.Error()` on it.

实测：`HEAD{{try}}PART{{include 失败组件}}TAIL{{catch}}[F]{{end}}END` → `HEAD[F]END`，`err=nil`，Go 侧 panic（nil map 赋值）同样被捕获。

**改动点**：

1. 新增片段 `pkg/builder/components/views/node.jet`（或 `pkg/view/ui/templates/ui/node.jet`，跟随 T8 的最终目录）：

```jet
{{ if .Tolerant }}{{ try }}{{ include .Template . }}{{ catch e }}<div class="sky-node-incomplete" data-node="{{ .NodeID }}">{{ e.Error() }}</div>{{ end }}{{ else }}{{ include .Template . }}{{ end }}
```

2. 在 `core.NodeView` 上暴露 `Tolerant bool`（由 `RenderContext.AllowIncomplete` 赋值）
3. 把所有 `{{ include child.Template child }}` 换成 `{{ include "views/node" child }}`。当前分布：`accordion` / `container` / `globalref` / `layoutslot` / `marquee` / `slider` 等含 children 的组件模板，逐一替换，**不得遗漏**（用 grep 计数对比前后）

**边界**：

| 不做 | 理由 |
|---|---|
| 骨架组件（页面根、布局层）不包 try | 骨架失败就应该是整页失败，包了会得到"半残骨架" |
| 发布模式（`Tolerant=false`）必须直出，不做缓冲 | 发布要严格，失败要报节点 ID |
| 不吞掉错误 | catch 里必须把 `e.Error()` 渲染进占位（或写入 data 属性），并记录日志 |
| 不改 `incomplete.jet` 的既有语义 | 那是"校验期已知不完整"的占位，本任务是"渲染期才失败"的兜底，两者视觉可区分 |
| 不在 `try` 里包页面级内容 | 按组件粒度包，不要按 span 粒度包 |
| 不改 `renderView` 的签名 | 它是 Go 侧入口，与模板层隔离是两件事 |

**实施步骤**：

1. 先只改 1 个组件（`container`），人为造一个坏模板，验证：预览模式出占位、发布模式报错
2. 确认 `child.NodeID` 在 `catch` 内可访问（Jet 的 catch 与 try 同 scope）
3. 全量替换，grep 计数对齐
4. 用真实的"节点缺字段"页面做端到端验证

**验收**：

```bash
# ① include 形态收敛：替换后 child.Template 直接 include 应为 0
grep -rn 'include child.Template child' pkg/builder/components/ | wc -l   # 期望 0
grep -rn 'include "views/node"' pkg/builder/components/ | wc -l           # 期望 = 替换前计数

# ② 隔离行为（新增测试）
go test ./pkg/builder/ -run TestRenderIsolation -v
#   预览模式：坏节点 -> 占位 HTML，其余节点完整
#   发布模式：坏节点 -> Compile 返回 error，且 error 含节点 ID

# ③ 不回归
go test ./pkg/builder/ ./internal/templates/ 2>&1 | tail -3
```

**回滚**：片段新增 + 模板机械替换，`git revert` 单提交。

---
### T11 统一失败出口接线（P0，1 天）

**问题**：失败出口早就统一了，但没人走完。`pkg/view/failure.go` 定义了唯一入口 `FailStatus`，`internal/middleware/middleware.go:28` 已经装好 `FailureMiddleware(view.RenderFailure)`，路由也声明了 178 处 `HTMLPage` / `HTMLFragment`——**设计完整，接线只做了 204 处，还有 301 处绕过它直接调 `response.Error*`**。

**现状证据**

| 项 | 数量 | 说明 |
|---|---|---|
| 已走 `FailStatus` | 204 | 正确路径 |
| 路由已声明 HTML 协议 | 178 | `pageview.HTMLPage` / `HTMLFragment` |
| 绕过：`response.ErrorStatusAuto` | **182** | 分布在 33 个文件 |
| 绕过：`response.ErrorAuto` | **119** | — |
| 绕过：`response.ErrorWithMessage` | 139 | 其中部分传已取词文案 |
| 绕过：`response.ErrorStatus` / `ErrorInternal` / `ErrorMsg` | 15 | — |
| **声明了 HTML 却返回 JSON 的 handler** | **6** | `AdminMenuList`、`RoleUserList`、`Create`、`Delete`、`Get`、`SaveVariantList` |

统一的机制（已存在，不用新建）：

```go
// pkg/view/failure.go
func FailStatus(c *gin.Context, status int, scene string, err error) {
    if raw, ok := c.Get(ctxFailureWriter); ok {   // 路由声明了 HTMLPage/HTMLFragment
        write(c, status, scene, err)               // → view.RenderFailure → Jet 渲染错误片段
        return
    }
    response.ErrorAuto(c, status, scene, err)      // 未声明 HTML → 统一 JSON
}
```

协议判定靠 `FailureMiddleware` 扫 `c.HandlerNames()` 找标记函数，**不读 Accept、不读 HX-Request**。

**目标**：`internal/module/*/inbound/http/**`、`internal/routers/**` 里 **`response.Error` 直接调用归零**，全部经 `pageview.Fail*`。

**新增 API（唯一需要写的代码）**

```go
// pkg/view/failure.go 追加
// Fail 自动推导状态码后交给统一失败出口；与 FailStatus 只差状态码来源。
func Fail(c *gin.Context, scene string, err error) {
	FailStatus(c, response.ErrorStatus(err), scene, err)
}
```

**替换映射（严格一一对应，行为等价）**

| 原形态 | 新形态 | 数量 | 自动化 |
|---|---|---|---|
| `response.ErrorStatusAuto(c, scene, err)` | `pageview.Fail(c, scene, err)` | 182 | 纯文本替换 |
| `response.ErrorAuto(c, status, scene, err)` | `pageview.FailStatus(c, status, scene, err)` | 119 | 纯文本替换 |
| `response.ErrorWithMessage(c, s, response.MessageOf(c, sc, err))` | `pageview.FailStatus(c, s, sc, err)` | 多数 | 正则替换 |
| `response.ErrorWithMessage(c, s, <key 常量>)` | `pageview.FailStatus(c, s, scene, facing.New(<key>))` | 少数 | 逐条判断 |
| `response.ErrorWithMessage(c, s, <已取词文案>)` | 改成 key 后走上一行 | 少数 | 逐条判断 |

**等价性证明**（执行者必须理解，否则会怀疑替换改变行为）：

- `ErrorStatusAuto(c, scene, err)` ≡ `ErrorAuto(c, ErrorStatus(err), scene, err)`
- `Fail(c, scene, err)` ≡ `FailStatus(c, ErrorStatus(err), scene, err)`
- `FailStatus` 在没有 HTML writer 时，内部就是调 `response.ErrorAuto(c, status, scene, err)`

所以对**未声明 HTML 的数据路由**，替换前后字节相同；对**声明了 HTML 的界面路由**，替换后从 JSON 变成 Jet 错误片段——这正是要修的。

**执行步骤**

1. **加 `Fail` 函数**（上面那段），`go build ./pkg/view/` 通过

2. **按文件确认别名**（仓内有两种写法：148 个文件用 `pageview`、6 个用 `view`）：

```bash
cd /home/sky/project/go/wp
# 对每个待改文件，确定该文件里 pkg/view 的别名
for f in $(grep -rl 'response\.Error' internal/module/*/inbound/http/ internal/routers/ --include='*.go' | grep -v '_test.go'); do
  if grep -q 'pageview "go_wp/pkg/view"' "$f"; then echo "pageview $f"
  elif grep -q 'view "go_wp/pkg/view"' "$f"; then echo "view $f"
  else echo "MISSING $f"
  fi
done | sort | uniq -c -w8
```

   标 `MISSING` 的文件没有 import `pkg/view`，替换后需在 import 块加 `pageview "go_wp/pkg/view"`。

3. **第一批：两个纯文本替换**（182 + 119 = 301 处，零判断）

```bash
# 用 pageview 别名的文件
grep -rl 'pageview "go_wp/pkg/view"' internal/module/*/inbound/http/ internal/routers/ --include='*.go' \
  | xargs sed -i 's/response\.ErrorStatusAuto(/pageview.Fail(/g; s/response\.ErrorAuto(/pageview.FailStatus(/g'

# 用 view 别名的文件
grep -rl 'view "go_wp/pkg/view"' internal/module/*/inbound/http/ internal/routers/ --include='*.go' \
  | xargs sed -i 's/response\.ErrorStatusAuto(/view.Fail(/g; s/response\.ErrorAuto(/view.FailStatus(/g'
```

4. **`go build ./...`**，按报错逐个补 import（`undefined: pageview` → 加 `pageview "go_wp/pkg/view"`）。这一步会暴露哪些文件没 import，逐条修到编译通过，不跳过。

5. **第二批：`ErrorWithMessage` 三类分别处理**

   - 参数是 `response.MessageOf(c, scene, err)` → 直接换成 `FailStatus(c, status, scene, err)`
   - 参数是 key 常量（形如 `xxxenums.ErrXxx`）→ `FailStatus(c, status, scene, facing.New(key))`
   - 参数是已取词文案（`response.InternalText(c)` 或字面量中文）→ 先找到它本来的语义 key，再按上一行处理；**找不到 key 的，保留原样并在提交说明里列出**，不许自己编 key

6. **补路由声明**：对仍返回 HTML 但路由没声明 `HTMLPage`/`HTMLFragment` 的 handler，按真实协议补标记（这是第 6 个真 bug 的同类问题）。判定标准：handler 里调用了 `pageview.RenderPage`/`RenderFragment` 就是 HTML 路由。

7. **收尾**：`grep -rn 'response\.Error' internal/module/*/inbound/http/ internal/routers/ | grep -v '_test.go'` 必须为 0。

**边界（自动执行时不得越过）**

| 不做 | 理由 |
|---|---|
| 不改 `pkg/response` 包内部 | 它本身就是 JSON 出口的实现，改它等于拆底座 |
| 不改任何错误 key、文案、状态码 | 文案与状态语义不属本任务 |
| 不改 `FailureMiddleware` 的判定逻辑 | 它已符合「不猜协议」的正确设计 |
| 不给数据路由强行加 `HTMLFragment` | 数据消费者要 JSON；`FailStatus` 会自动回落，不需要标记 |
| 不在替换时顺手改业务逻辑 | 一个提交只做一件事 |
| 不删 `response.Error*` 函数本身 | 其它包（MCP、初始化）仍在用；只清 handler 层 |

**验收（全自动可跑）**

```bash
cd /home/sky/project/go/wp

# ① handler 层不再直接调 response.Error*
n=$(grep -rn 'response\.Error' internal/module/*/inbound/http/ internal/routers/ --include='*.go' | grep -v '_test.go' | wc -l)
echo "剩余 $n 处"; test "$n" -eq 0 || echo FAIL

# ② 编译
go build ./... || echo FAIL

# ③ 声明 HTML 却返 JSON 的 handler 归零
grep -rh -A1 'HTMLFragment\|HTMLPage' --include='*.go' internal/module/*/inbound/http/ \
  | grep -oE 'h\.[A-Z][A-Za-z0-9_]+' | sed 's/^h\.//' | sort -u > /tmp/hh.txt
awk '/^func \([^)]*\) [A-Z][A-Za-z0-9_]*\(/{match($0,/\*?\) [A-Z][A-Za-z0-9_]*\(/);s=substr($0,RSTART,RLENGTH);gsub(/[)*] |\(/,"",s);fn=s;next}
     /response\.Error/ && fn!=""{print fn}' internal/module/*/inbound/http/*_handle.go | sort -u > /tmp/jh.txt
comm -12 /tmp/hh.txt /tmp/jh.txt | wc -l   # 期望 0

# ④ 门禁
bash scripts/check-no-internal-error-leak.sh
go test ./public/test/architecture/ 2>&1 | tail -3
```

**回滚**：`git revert` 本批提交。替换是纯函数名，反向替换即可复原。

**失败处理**：编译错按报错修；替换导致某 handler 行为变化（例如原本靠 JSON 分支区分）时，**记录到进度文件并跳过该文件**，不要就地改业务逻辑。

---

### T4 发布前全量问题清单（P1，1 天）

**问题**：`ValidatePage` 遇到第一个非法节点就返回，用户改一处、再撞下一处。

**现状**：`pkg/builder/builder.go:287 ValidatePage` 与 `:291 ValidatePageTolerant`。后者只收集 `incompleteIDs`（`map[string]bool`），不收集错误文本；前者压根不收。

**改动点**：

```go
// pkg/builder/diagnose.go
type NodeIssue struct {
    NodeID   string
    NodeType string
    Path     string // 形如 "root[0].children[2]"
    Severity string // "incomplete" | "invalid"
    Message  string
}
func DiagnosePage(p *Page) []NodeIssue
```

遍历整棵树，对每个节点跑一次 `Validate`，按 `errors.Is(err, core.ErrIncompleteNode)` 分两档，全部收集后返回。

**边界**：

- **不改** `ValidatePage` 的严格语义（第一个错误即返回）—— 发布链依赖它
- **不自动修复**任何节点
- 不改发布接口的响应形状；清单先只给编辑器与日志用
- `incomplete` 不算"发布阻断"，它与 `invalid` 处置不同

**验收**：

```bash
go test ./pkg/builder/ -run TestDiagnosePage -v
# 造 3 处问题的页面（1 incomplete + 2 invalid）
# 期望 len(issues)==3、顺序按文档顺序、Severity 正确
```

---

### T5 模板字段契约测试（P1，半天）

**问题**：`pkg/builder/components_manifest_test.go` 只校验"注册数 = 目录数"与"模板已注册"，**不校验模板引用的 `.V.Xxx` 字段是否存在于 View**。改 View 字段名忘改模板时，错误只在渲染期暴露。

**改动点**：增加一条测试：对每个组件用零值 `NodeView` 执行模板，断言不出现 `can't use .* as field name in struct type`。

**边界**：

- 只断言"字段解析失败"这一类，不断言渲染结果是否正确
- 需要非零值才能渲染的组件允许跳过，但必须**登记到显式白名单**，增删写进提交说明
- 不引入新测试框架

**验收**：

```bash
go test ./pkg/builder/ -run TestComponentTemplateFieldContract -v
```

**反向验证（必须做）**：把任一模板里的 `.V.Title` 改成 `.V.NoSuchField`，该测试必须变红；改回必须变绿。没做反向验证不算完成。

---

### T6 `icons.js` 按需加载（P1，半天）

**问题**：`internal/templates/static/js/icons.js` 749 KB，在 `internal/templates/workbench/layout.html:200` 同步引入，全站加载，实际只服务图标选择器。

**改动点**：从 layout 移除同步 `<script>`；图标选择器首次打开时按需加载（`import()` 或注入 script），加载中显示占位。

**边界**：

- 不改图标数据内容，不重新生成
- 不把 749 KB 拆成大量小请求
- 不改变图标选择器的 DOM 结构与既有事件契约
- 若 `icons.js` 依赖全局加载顺序，先确认再动

**验收**：

```bash
grep -n 'icons.js' internal/templates/workbench/layout.html   # 期望 0 条同步引用
# Network 面板：打开工作台首页 icons.js 请求数=0；点开图标选择器后 =1
go test ./internal/templates/ -run 'Workbench|Icon' -v
```

---

### T7 取词去前缀（P1，1 天）

**问题**：3052 处 `{{ .["t"]("k","中文") }}`，与 `{{ t(...) }}` 两套写法并存。

**前提已具备**：`pkg/view/jet/render_scope.go:35 VarMap()` 已把 `t` / `tf` / `tn` / `lang` 放进执行期变量表（每 `Execute` 一份，按请求语言）。实测两种写法输出一致：

```
bare.jet  -> "bare=[译文(k.bare)] lang=[zh-CN]"
dot.jet   -> "dot=[译文(k.dot)]"
```

**改动点**：机械替换 `.["t"](` → `t(`、`.["tf"](` → `tf(`、`.["tn"](` → `tn(`；删除页面头部 `{{tr := .["t"]}}` 样板。

**边界**：

| 不做 | 理由 |
|---|---|
| 不按语言预构建 Jet Set | 0.42ms/模板 × 153 页 × 8 语言 ≈ 0.5s 启动 + 每语言一份 AST；取词实测 895ns/次，非瓶颈 |
| 不改 `pkg/i18n` 的取词实现与回落 | 本任务只改模板写法 |
| 不新增/删除词条 | 词库变更走独立 seed 流程 |
| 不动 Go 侧 `request_text.go` 的 `t` 注入 | data 里的 `t` 键可能仍被使用，只改模板 |

**验收**：

```bash
grep -rn '\["t"\]\|\["tf"\]\|\["tn"\]' internal/templates pkg/view/ui/templates | wc -l   # 期望 0
go build ./...
go test ./internal/templates/ ./public/test/architecture/ 2>&1 | tail -3
```

**渲染字节一致性**（关键）：改造前后各渲染同一批页面（列表、表单、编辑器、include 深度 > 3 的页面各取几个），`diff` HTML 必须为空。

---
### T8 片段目录归一（P2）—— 二次核验后判定：**不执行**

**结论：不做。** 保留编号是为了不让后续批次错位，本条只有结论，没有实施步骤。

**原判断（被推翻）**：17 个片段散在 4 个物理目录，`../partials/xxx.html` 使「路径深度随文件位置变化」，需要归一到单一目录。

**实测推翻的三条**：

1. **4 个物理目录在运行期只对应 2 个逻辑目录。** `internal/templates/ui_mount.go` 的 `compositeFS` 把三层模板源按**逻辑键**叠起来（`pkg/view/ui` → `pkg/builder/editor` → `app`），`checkConflicts` 在装配期对同名键直接报错：

```go
c := &compositeFS{layers: []layer{
    {name: "pkg/view/ui", fsys: ui.TemplatesFS()},
    {name: "pkg/builder/editor", fsys: editor.TemplatesFS()},
    {name: "app", fsys: app},
}}
```

   所以 `pkg/view/ui/templates/admin/partials/badge.html` 与 `internal/templates/admin/partials/locale_rows.html` 在逻辑上是**同一个目录** `admin/partials/` 的两个文件，不是两个目录各管一批。

2. **`../partials/` 是对的，不是 bug。** `internal/templates/admin/product/list.html` 的逻辑键是 `admin/product/list.html`，`../partials/badge.html` 解析成 `admin/partials/badge.html` —— 正好命中 pkg 层那份。深度与目录结构本来就是一一对应的。

3. **绝对键虽然可用，但不该推广。** 实测 `{{include "/partials/ui_scripts.html"}}` 能渲染（Jet 的 `getSiblingTemplate` 对 `path.IsAbs` 的路径跳过 `path.Join(siblingDir, ...)`，本仓 `FSLoader.normalize` 再 `path.Join("/", ...)` 后 `TrimPrefix`），但 `internal/templates/CLAUDE.md` 已定「引用路径相对当前文件」，改用绝对键只是换一种约定，收益是「移文件不必改引用」，代价是全仓 190 处改写 + 偏离既有规范。

**唯一还有价值的选项（未采纳）**：把 5 个业务专用片段（`locale_rows` `media_field` `media_gallery` `rich_editor` `stale_pages_drawer`）也移交 `pkg/view/ui`，让「公共控件」与「业务片段」的属主边界更硬。这属于归属重构，不解决任何实际缺陷，收益不足以进本任务书。

**对后续任务的影响**：T9 的验收命令原写 `include "ui/pagination"`（假设了本任务新建的 `ui/` 目录），已改为不限定路径的写法。

---

### T9 组件契约化（Top 5，P2，1–2 天）

**问题**：257 处 include 里 172 带 `map(...)`、59 处仅模板名（依赖上游作用域变量，是最难排查的隐式契约）；同时 239 处 `hx-target` 重复书写，而 `hx-target:inherited` 全仓 **0 处** —— 4.x 的显式继承能力完全没被使用。

**改动点**：

1. `pagination` / `bulk_bar` / `badge` / `empty_state` / `date_filter` 定义 Go struct props + 构造函数
2. `hx-target` 改为容器声明一次、子树继承

**关键事实（htmx 4 语义，已核本地产物）**：`implicitInheritance` 默认 false，"In htmx 4, inheritance is explicit by default"。父容器的 `hx-target` **不再自动下传**，必须写 `:inherited`：

```html
<!-- 正确 -->
<div hx-target:inherited="#result"> <button hx-get="/a">A</button> </div>
<!-- 错误：子元素不会继承 -->
<div hx-target="#result"> <button hx-get="/a">A</button> </div>
```

**边界**：

| 不做 | 理由 |
|---|---|
| 不把 `hx-target` / `hx-swap` 塞进每个组件内部 | 这是早期方案，已被 `:inherited` 推翻——塞进去等于把 `hx-target` 的重复从调用点搬进组件，重复数不变 |
| 不一次性改完 59 处无参 include | 按模块收敛，一次一个模块，每次单独验收 |
| 不改片段视觉与结构 | 只改 props 传递方式 |
| 不改 htmx 版本 | 已固定 4.0.0 |

**验收**：

```bash
# ① 5 个片段的 map(...) 调用归零
grep -rn 'include "[^"]*pagination[^"]*".*map(' internal/templates | wc -l   # 期望 0

# ② target 重复下降：改造前后各统计一次
grep -rho 'hx-target="[^"]*"' internal/templates | sort | uniq -c | sort -rn | head

# ③ 门禁
bash scripts/check-htmx-api.sh
go test ./internal/templates/ ./public/test/architecture/ 2>&1 | tail -3
```

渲染字节一致性同 T7：抽取 10 个代表页面 diff。

---

### T10 JS 收尾（P2，2 天）

**三件事**：

1. 写基座认领：`data-write` 目前只有 10 处，而 `hx-post` 有 222 处。**目标不是让 hx-post 归零**——`data-write` 的职责是 CSRF + 响应校验 + 错误区 + 生命周期 + 成功动作；缺这些能力的表单才加它。先盘点哪些表单需要错误区与成功动作，再决定认领范围
2. 抽屉 URL 化：`data-drawer-open` 打开时 `history.pushState`，`popstate` 关闭
3. 加载态统一：`hx-progress` / `hx-progress-slide` / `busy.js` / `aria-busy` 四套并成一套

**边界**：

- **不动** `WBUI.register(init, dispose)` 与 MutationObserver 重扫机制 —— 已优于 Unpoly 的 compiler 实现（批量合并、错误隔离、`wbui:error` 广播）
- **不动** `admin.js:327-333` 的 `htmx:response:error` / `htmx:error` 判定，它已是 4.x 语义
- 不改 `hx-sync="this:drop"`（182 处）与 `hx-disable="findAll ..."`（109 处），两者都符合 4.x
- 不引入前端框架

**验收**：

```bash
grep -rn 'data-write[ >]' internal/templates | wc -l   # 目标：需要的表单全部认领（先盘点，不是归零）
go test ./internal/templates/ -run 'Write|Drawer' -v
```

行为断言：抽屉打开后 URL 变化、浏览器后退可关闭、链接可分享；长会话内存曲线不上升。

---

## 4. 全局边界清单

### 4.1 任何任务都不得触碰

| 对象 | 原因 |
|---|---|
| `internal/templates/static/js/ui/htmx.min.js`、`vendor/idiomorph/` | 版本升级走独立流程与独立验收 |
| `public/schema` | 表结构是独立契约 |
| 权限码 / `sys_casbin_rule` | 权限由数据库数据决定，不随代码改 |
| `AGENTS.md` 判据、`public/test/architecture/`、`scripts/check-*.sh` | 判据先于实现；改判据要单独说明理由 |
| 已上线词条 key | 改名要同步真实消费者与词库 |

### 4.2 方案黑名单

| 方案 | 为什么不 |
|---|---|
| 迁移 templ / gomponents / html/template | 19903 行重写 + 第二套语法；gomponents 让视图进 `.go`，违反 I2 |
| 按语言预构建 Jet Set | 启动成本 × 语言数，模板改动要全量重建 |
| 引入 Alpine / Datastar / Vue / React | 违反 I1 |
| React 式全局 error boundary | Jet 没有这个概念；`try/catch` 是模板级、按组件包 |
| 用 `HX-Retarget` 做常规重定向通道 | 违反 I3；只作幂等兜底 |
| 引 polyfill 打包链 / 判 UA | 违反 I6 |
| 在 `DecodeProps` 里做 defaulting | 15+ 调用点重复合并，且泛型拿不到 `DefaultProps` |

### 4.3 已知问题，但不在本次范围

| 问题 | 为什么不做 |
|---|---|
| 编辑器 iframe 内无法实时预览容器特效 | 跨文档限制，`drawElementImage` 只能画同 document 元素；需要独立架构决策 |
| 前台页面的跨文档 View Transitions | Firefox 无实现；保持渐进增强 |
| 组件级结果缓存（partialCached 思路） | 等 T1–T3 稳定后再评估 |
| 取词 `strings.TrimSpace` 开销 | 实测 895ns/次，非瓶颈 |

---

## 5. 验证矩阵

| 任务 | 命令 | 期望 | 失败常见原因 |
|---|---|---|---|
| T1 | `go test ./pkg/builder/ -run TestEmptyPropsMatrix` | 通过 40 / 普通错误 5 / 容错 1 | 深合并写成了浅合并；`null` 被当成缺值 |
| T2 | 同上 | 容错 5 / 普通错误 0 | 只改了文案没加 `%w` |
| T3 | `go test ./pkg/builder/ -run TestRenderIsolation` | 预览出占位、发布报错 | `Tolerant` 没接到 `NodeView`；骨架也被包了 try |
| T4 | `go test ./pkg/builder/ -run TestDiagnosePage` | 3 条 issue | 遍历时提前 return |
| T5 | `go test ./pkg/builder/ -run TestComponentTemplateFieldContract` + 反向验证 | 故意改错字段必须变红 | 只写了正向，没做反向 |
| T6 | Network 面板 + `grep icons.js layout.html` | 首屏 0 请求 | 惰性脚本被 layout 里别处引用 |
| T7 | `grep '\["t"\]' | wc -l` | 0 | 正则漏了 `['t']` 单引号形态 |
| T8 | —（不执行） | — | 二次核验推翻原判断：4 个物理目录在运行期合并成 2 个逻辑目录，`../partials/` 本来就是对的 |
| T9 | `bash scripts/check-htmx-api.sh` | 绿 | 用了 `hx-target` 而非 `:inherited` |
| T10 | `grep 'data-write[ >]'` + 行为断言 | 需要的表单全部认领 | 写基座没覆盖某种表单编码 |
| T11 | 第 3 步的 ①②③④ 四条 | 剩余 0 / 违规 0 / 门禁绿 | 替换时漏了 `view` 别名的 6 个文件 |

**统一前置**：任何任务开工前先跑一次基线，确认改动前是绿的：

```bash
cd /home/sky/project/go/wp
go build ./...
go test ./public/test/architecture/ 2>&1 | tail -3
```

---

## 6. 待用户决策（开工前需要回答）

| ID | 问题 | 选项 | 建议默认 |
|---|---|---|---|
| D1 | 浏览器基线是否按三档：后台 Chrome 110 / 编辑器 Chrome 120+ / 前台 Chrome 90 | 认可 / 调整 | 认可 |
| D2 | vendored `idiomorph` 与 htmx 4 内置 morph 双实现是否保留 | 保留 / 只留内置 | **保留**（工作台要 `beforeNodeMorphed` 回调保 `<details>` 折叠态，内置 morph 不暴露全局与回调） |
| D3 | T7 取词去前缀（1 天，纯整洁性）是否值得做 | 做 / 推迟 | 推迟到 T1–T3 之后 |
| D4 | 发布期遇到 `incomplete` 节点：阻断还是警告后发布 | 阻断 / 警告 | 阻断（发布要严格） |
| D5 | T9 会改 131 个调用点、跨 40+ 模板，是否接受 | 接受 / 缩小到 2 个组件 | 先做 2 个（pagination + badge） |
| D6 | 是否允许临时新增探针测试文件并在提交前删除 | 允许 / 禁止 | 允许（本次实测即此方式，提交里不含探针） |

---

## 7. 批次与提交顺序

| 批 | 内容 | 前置 | 验收要点 |
|---|---|---|---|
| 1 | **T1 + T2 + T3** | 无 | build / `./pkg/builder` `./internal/templates` / 探针矩阵 |
| 2 | **T11** | 批 1 | build / handler 层 `response.Error` 归零 / 6 个违规 handler 归零 |
| 3 | T5 + T6 | 批 1 | build / 反向验证 / Network 面板 |
| 4 | T7 | D3 默认**推迟**，本批跳过 | 渲染字节 diff |
| 5 | ~~T8~~ **跳过** | — | 不执行，见 T8 详述 |
| 6 | T9（缩到 2 个组件） | 批 5 | `check-htmx-api.sh` / 渲染 diff |
| 7 | T10 | 批 6 | build / 行为断言 |
| 8 | T4 | 批 3 | DiagnosePage 测试 |

**批 1 与批 2 是 P0**，其余按依赖顺序。每批一个提交，中文说明改了什么文件、为什么；不混入无关改动。

> 第 8.3 节是同一顺序的执行版（含跳过规则），两处不一致时以 8.3 为准。

---

## 8. 自动化执行协议（无人值守）

本章是给**执行代理**看的：没有人类在旁边看、没有中途确认、没有「问一下再决定」。所有判断点都已在此写定。

### 8.1 开工前（严格按顺序）

1. `cd /home/sky/project/go/wp`
2. 记录基线：`git rev-parse --abbrev-ref HEAD`、`git status --short > /tmp/taskbook-baseline.txt`
3. **工作区有未提交改动时**：
   - 先排除不应入库的东西：`*.log`、`*.tmp`、`zz_*_test.go`（探针）、`*.png`（临时截图）
   - 其余执行 `git add -A && git commit -m "chore: 任务书执行前基线快照"`
   - **不为这批改动写业务说明**，它就是基线
4. 不切换分支、不 merge、不 rebase
5. 新建 `docs/frontend-taskbook-progress.md`，首行：开始时间 + 基线 commit hash

### 8.2 每批执行循环

对每个任务 T：

1. 读该任务的「现状证据」→ 用命令**亲自复现一次**（数字对不上就停下核对，不要沿用文档里的旧数字）
2. 按「实施步骤」改
3. 跑该任务「验收」里**每一条**命令，输出追加到进度文件
4. 验收失败 → 修到通过。**不允许**把失败的验收项删掉或改成宽松断言
5. `go build ./...` 通过才能提交
6. `git add <本次改动的精确文件>`（**不用** `git add -A`）
7. `git commit -m "<T编号> <任务名>：<改动摘要>"`
8. 进度文件追加一行：批次 / commit hash / 验收结果 / 遗留问题

**验收里引用的测试若不存在**（`TestEmptyPropsMatrix`、`TestRenderIsolation`、`TestDiagnosePage`、`TestComponentTemplateFieldContract`）：按该任务写明的断言内容自己实现，文件名不限，但断言不得弱化。

### 8.3 执行顺序（依赖不可乱）

| 批 | 任务 | 说明 |
|---|---|---|
| 1 | T1 + T2 + T3 | 三者共享 props 规范化与容错语义，必须同一提交 |
| 2 | T11 | 失败出口接线，与批 1 无耦合，但必须在 T3 之后（模板改动别叠在一起） |
| 3 | T5 + T6 | 互相独立 |
| 4 | T7 | 若 D3 默认值 = 推迟，**跳过本批** |
| 5 | ~~T8~~ **跳过** | 二次核验推翻，直接进第 6 批 |
| 6 | T9 | 依赖 T8 的目录形态 |
| 7 | T10 | 依赖 T9 |
| 8 | T4 | 收尾 |

### 8.4 待决策项按默认值执行，不阻塞

| ID | 默认 | 说明 |
|---|---|---|
| D1 | 认可三档基线 | 后台 Chrome 110 / 编辑器 120+ / 前台 90 |
| D2 | 保留 idiomorph 双实现 | 不删 vendored 版本 |
| D3 | **推迟** T7 | 跳过第 4 批 |
| D4 | 发布遇 `incomplete` **阻断** | 不降级为警告 |
| D5 | T9 只做 pagination + badge | 不做 131 个调用点 |
| D6 | 允许临时探针 | 提交前必须删除 |

遇到 D 项，按默认走，**不因为「无法确认」而停下来**。

### 8.5 失败与中止

| 情况 | 处理 |
|---|---|
| 编译失败 | 修到通过，不跳过 |
| 测试失败 | 先 `git stash` 后复跑同一用例判断归属；本批引入的必修；执行前就红的记录后跳过，**不顺带改** |
| 门禁失败 | 按门禁提示修；门禁本身有 bug 时记录并继续，**不改门禁脚本** |
| 同一错误连修 3 次不过 | 记录到进度文件，跳到下一批 |
| 替换后某 handler 行为变化 | 记录并**跳过该文件**，不就地改业务逻辑 |

**任何情况下不得**：改 `AGENTS.md` 判据、改 `scripts/check-*.sh`、删或跳过测试、引入新依赖、切换技术栈、revert 别人的改动、push 远程、merge 分支。

### 8.6 结束条件

全部批次跑完（或按 8.5 跳过）后：

1. 进度文件写总结：完成清单、未完成及原因、全部 commit hash
2. 跑一次 `bash scripts/check-all.sh`（这是唯一允许的全量门禁，且只在收尾跑一次）
3. `go build ./...` 必须干净
4. 向调用者报告：完成了哪些 T、哪些跳过、为什么

---

## 9. 附录：实测证据索引

| 结论 | 复现方式 | 输出摘要 |
|---|---|---|
| 空 props 校验结果矩阵 | 对 `core.Types()` 46 个类型构造 `props={}` 走 `ValidatePageTolerant`（settings 给 `{"layout":{"mode":"full"}}`，手搓 `core.Node` 会漏掉真实解码路径） | 通过 **25** / 普通错误 **18** / 容错 **3**（`image slider text`） |
| `DefaultProps` 能修复 13 个 | 同上，props 换成 `PaletteOf(type).DefaultProps` | `badge button container countdown faq form gallery heading product productCard productList quote video` 全部通过；`image text` 由容错转通过；`slider` 仍容错；`accordion marquee tabs globalref layoutSlot` 仍报错 |
| `heading` 预览也拒绝 | `{"id":"p1","type":"core.heading","props":{}}` 走 `Compile(WithCompileMode(CompileModePreview))` | `节点 p1: 必须提供静态文本或 CMS 绑定` |
| 裸标识符 `t()` 可用 | `pkg/view/jet` 内存 Set + `RenderScope.VarMap()` | `bare=[译文(k.bare)] lang=[zh-CN]` |
| `.["t"]` 缺键不报错 | Jet v6.3.3 探针 | 输出空串，`err=nil` |
| `.Missing.Deep` 报错 | 同上 | `there is no field or method 'Missing' in map[string]interface {}` |
| struct 缺字段报错 | 同上 | `can't use Title as field name in struct type` |
| `try/catch` 丢弃半截输出 | 同上 | `HEAD{{try}}...失败{{catch}}[F]{{end}}END` → `HEAD[F]END` |
| `try` 捕获 Go panic | 同上（nil map 赋值） | `A[CAUGHT:assignment to entry in nil map]B` |
| htmx 4 支持 `innerMorph` / `outerMorph` | `grep -o 'innerMorph\|outerMorph' pkg/view/ui/assets/js/ui/htmx.min.js` | 各 1 次 |
| htmx 4 `hx-status:` 语法 | 同上 `grep 'hx-status'` | `this.#E(t.sourceElement,"hx-status:"+r)`，值走 `e.merge(s,t)`，可含 `swap:none` |
| htmx 4 继承是显式的 | 同上 `grep implicitInheritance` | 4 次出现，默认 false，需 `:inherited` |
| 复合 FS 按逻辑键合并 | `sed -n '25,40p' internal/templates/ui_mount.go` | 三层 `pkg/view/ui` → `pkg/builder/editor` → `app`，`checkConflicts` 同名即装配期报错 |
| 绝对键 include 可用但不采纳 | 用 `set.Parse` + `Execute` 实测三形态 | `/partials/ui_scripts.html` / `../partials/...` / 从 `admin/` 深度用 `../`，三者都渲染成功（2177 字节）；不采纳因 `internal/templates/CLAUDE.md` 已定相对路径约定 |
| 统一失败出口已存在 | `sed -n '50,74p' pkg/view/failure.go` | `FailStatus` 按 `ctxFailureWriter` 分发；无 writer 回落 `response.ErrorAuto` |
| 中间件已装配 | `grep -rn FailureMiddleware internal/middleware` | `middleware.go:28 engine.Use(view.FailureMiddleware(view.RenderFailure))` |
| 协议声明靠路由标记 | `grep -c 'HTMLFragment\\|HTMLPage'` | 178 处；`FailureMiddleware` 扫 `c.HandlerNames()`，不读 Accept |
| 绕过出口的调用量 | `grep -rhoE 'response\\.(Error[A-Za-z]*)'` | ErrorStatusAuto 182 / ErrorWithMessage 139 / ErrorAuto 119 |
| 声明 HTML 却返 JSON 的 handler | 见 T11 第 3 步 ③ 命令 | 6 个：AdminMenuList / RoleUserList / Create / Delete / Get / SaveVariantList |
| htmx 默认不 swap 的状态码 | `grep -o 'noSwap:\\[[^]]*\\]' htmx.min.js` | `noSwap:[204,304]` —— 4xx/5xx **会** swap |
| Jet 官方 try/catch 语义 | `$GOMODCACHE/github.com/!cloudy!kit/jet/v6@v6.3.3` 下的 `syntax.md:431-465` | "All render output generated inside the try block is buffered…" |

---

## 10. 文档地位

| 文件 | 地位 |
|---|---|
| `docs/frontend-taskbook.md`（本文件） | **执行指令**，冲突以本文件为准 |
| `docs/frontend-unification.md` | 方案依据与业界对标，供理解"为什么" |
| `docs/frontend-audit.md` | 缺陷台账与证据，供追溯"哪来的" |

本文件与另两份的实测数据同源；若后续实测推翻本文件某条，**先改本文件再改代码**。