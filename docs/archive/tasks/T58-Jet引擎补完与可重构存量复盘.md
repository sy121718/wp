# T58：Jet 引擎补完（`?[` 下标安全、控制器 DTO 静态对齐、URL 协议校验）与可重构存量复盘

- **优先级**：P1（`58A` 可独立验收；`58B`/`58C` 按消费者逐包点亮）
- **状态**：待执行（排在 T56、T57 之后）
- **实物前置条件**（开跑前按实物核验，缺项立即报告停止）：
  - `58B`/`58C` 依赖 **T56** 落地：`pkg/web` 薄底座接管路由与渲染，控制器渲染调用点统计以 T56 完成后的形态为准（当前 365 处 / 148 文件，其中 `view.RenderPage` 200、`view.RenderFragment` 93、`c.HTML` 46、`view.RenderBare` 26）；
  - `58B` 的取词一致性检查依赖 **T57-A**（`pkg/i18n` 倒排快照与 `Translator` 值对象）；
  - `58C` 的模板侧改造依赖 T54-A2 的 `RequestContext` 直通（已落地）。
- **主体基线**：`pkg/view/engine` 内化自 `CloudyKit/jet/v6@v6.3.3`（Apache-2.0），`UPSTREAM.md` 内化约定第 3 条：「后续演化（`T54-A2`/`A3`）在本目录内进行，并在提交信息中标注与上游基线的差异点；差异只在必要处出现，不做与基准无关的重写」——本任务全部改动都在该授权范围内。
- **层归属与首期排除项**：
  - `pkg/view/engine`：语法与求值层，**只依赖标准库与 `fastprinter`**，不新增第三方依赖；
  - `pkg/view/jet`：模板函数与全局注入层；
  - `cmd/jetcheck`：静态检查器（`run` / `checkReferences` / `checkShortTags` / `checkTranslations` 现有结构）；
  - **首期排除项**：不重写引擎（不换 templ、不改字节码 VM）、不动 `attrs except`（`merge` 已满足透传）、不改既有语法语义。

---

## 一、铁律与红线

1. **纯增量**：`58A` 只新增 `?[` 语法，既有 `[`、`.field`、`?.field` 语义零变化；`pkg/view/engine` 上游测试原样保留且必须全绿。
2. **判据先于实现**：`58B`/`58C` 先落检查规则让现状变红（列出存量），再逐包修到绿；规则要指向修复方向，不能只报「违规」。
3. **不猜协议**：`58C` 的 `safeURL` 只放行 `http`/`https`/`mailto`/`tel` 与站内相对路径（`/` 开头、`?`/`#` 开头），拦 `javascript:`/`data:`/`vbscript:`/`file:`；**不做白名单站点配置**，不做 URL 重写。
4. **零新增第三方依赖**（`58B` 二期若要上 `golang.org/x/tools/go/packages` 必须单独请示）；严禁 `git add -A`。
5. **提交信息标注上游差异**：凡改 `pkg/view/engine/`，提交正文写明「与 v6.3.3 基线的差异点」。

---

## 二、分阶段实施清单

### 阶段 58A：`?[` 下标安全（`pkg/view/engine/`，约 30 行 + 3 用例）

**目标**：`{{ .Order?.Items[0].Title }}` 在 `Items` 为 nil 时整链短路返回 nil，与 `?.` 语义对齐。

**现状**：`ChainNode.Safe []bool`（`pkg/view/engine/node.go:263-290`）只按 `Field` 对齐，覆盖 `.a?.b`；下标节点 `IndexExprNode`（`node.go:693`、构造 `constructors.go:27 newIndexExpr`、调用点 `parse.go:860`、求值 `eval.go:748` 与 `eval.go:818`）无任何 `Safe` 标记，`Items` 为 nil 时 `[0]` 照样报错。

**涉及文件**：
1. `pkg/view/engine/node.go`：`IndexExprNode` 增 `Safe bool`（注释写明与 `ChainNode.Safe` 同语义）；
2. `pkg/view/engine/constructors.go:27`：`newIndexExpr` 增 `safe bool` 形参；
3. `pkg/view/engine/parse.go`：在 `parse.go:860` 前识别 `?[`（`itemCoalesce` 后紧跟 `itemLeftSquare` 的组合，或独立 `itemSafeLeftSquare`；按 lexer 现有 token 结构选最小改动）；
4. `pkg/view/engine/eval.go:748,818`：`Safe && base 求值为 nil` 时返回 nil，不进入下标求值；
5. `pkg/view/engine/sugar_test.go`：增 `TestSafeIndexExpression`（nil 切片 `?.` + `?[` 组合）、`TestSafeIndexWithoutNil`（非 nil 正常取）、`TestSafeIndexOutOfRange`（越界仍报错，**不静默吞**）。

**验收**：
```bash
go test -count=1 ./pkg/view/engine/...            # 上游用例 + 新用例全绿
go test -count=1 ./pkg/view/jet/...
go build ./...
```

**风险**：`parse.go` 的 `[` 分支同时服务四种形态（`a[0]` 取下标、`[]` 空标签、`[...]` 切片、`{{ func(...) }}` 调用参数），改 lexer 前先读 `lex.go` 的 `itemLeftSquare` 上下文，**不新开 token 之外的分支**。

### 阶段 58B：jetcheck 控制器 DTO 字段对齐（T54-A3 未完成项）

**目标**：页面模板里访问的 `.Field` 必须有真实 DTO 字段；漏改 DTO 时在 CI 期报错，而不是运行期 `RenderError`（`pkg/view/jet/funcs_error.go`）。这是 T54-A3 第 4 项「控制器 DTO 字段对齐」的后半句。

**现状**：`cmd/jetcheck/dto.go:19` 的 `propRefPattern = \.V\.([A-Za-z_][A-Za-z0-9_]*)` 只抓组件 props（1427 处 `.V.*`），靠组件同目录 `type View struct` 推断；页面模板 8233 处 `.Field` 零校验。

**58B-1（一期，零新依赖）A1 注释契约**：
1. 约定模板头注释：`{* @data orderdto.OrderFulfilDrawerResp *}`（写全 import 路径后缀，jetcheck 用 `go/types` 解析本仓包）；
2. `cmd/jetcheck` 新增 `checkPageDTO`：对带 `@data` 的模板，抽取顶层 `.Field` 访问点（跳过 `range`/`if` 局部变量、跳过 `.V.*` 已覆盖的组件模板），与 DTO 字段集比对；字段缺失给出「模板第 N 行访问 `.X`，`pkg/.../dto.Y` 无此字段」的可定位报错；
3. 覆盖顺序（按修复收益）：抽屉/表单（`internal/templates/admin/*/drawers/`）→ 列表页 → 站点模板；每批点亮一个模块，模板头注释与检查同步加，**不改模板内容**；
4. 判据先落地：新检查器先以「仅 warn 不 fail」跑一轮，输出存量清单到 `docs/archive/tasks/T58-B-存量清单.md`，再逐模块切 fail。

**58B-2（二期，需请示依赖）A2 控制器反推**：
从 365 个渲染调用点 AST 拿 data 表达式类型，跨包解析需 `golang.org/x/tools/go/packages`；**只有在 58B-1 显示注释契约覆盖不足时才启动**，启动前单独请示。

**验收**：
```bash
go run ./cmd/jetcheck ./internal/templates/...      # 新规则可运行
go test -count=1 ./cmd/jetcheck/...
go build ./...
```

### 阶段 58C：`safeURL` 与 URL 属性协议校验（含 248 处存量）

**目标**：`href`/`src`/`action` 里的动态插值不得携带可执行协议。`attrs`（`pkg/view/jet/funcs_extra.go:69-138`）现在只做 HTML 实体转义（`:102 html.EscapeString`）与属性名白名单（`:164 validAttrName`），**协议层无人管**。

**现状**：动态 URL 插值 248 处 / 142 文件：
- `internal/templates/**` 82 文件 144 处；
- 可视化组件 `pkg/builder/components` + `internal/builder` 51 文件 91 处（组件 `url` 字段是作者在编辑器里配的**真实外部输入**，优先级最高）；
- 框架内置部件 `pkg/view/ui/templates/admin/partials` 9 文件 13 处（sidebar、pagination、drawer_shell、form_actions、nav-nodes、date_filter、empty_state、form_shell、created_link）。

**涉及文件与顺序**：
1. `pkg/view/jet/funcs.go` 新增 `safeURL(string) string`：按铁律 3 判定，非法协议返回 `#`（不返回空、不返回原值），并在 dev 模式记一次 `log`；
2. `pkg/view/jet` 的 `injectGlobals` 注册 `safeURL`（与 `attrs` 同一批）；
3. **四个自己拼 href 的短标签必须接安全函数**：`createdLinkGlobal`（`pkg/view/jet/partial_funcs.go:110` 直接写 `data["href"]`）、`pagerBarGlobal`（`:84`）、`queryURL`（`pkg/view/jet/funcs.go:533`）、`pageBase`（`pkg/view/jet/funcs.go:537`）；
4. `cmd/jetcheck` 新增属性规则：`href`/`src`/`action` 出现 `{{` 插值且外层无 `safeURL` 时报警，指向修复写法；
5. 存量迁移分三批：**组件 91 处 → 内置部件 13 处 → 站点/页面模板 144 处**；每批一个提交，跑该批涉及的渲染用例。

**验收**：
```bash
go test -count=1 ./pkg/view/jet/... ./pkg/builder/... ./public/test/architecture/...
go run ./cmd/jetcheck ./internal/templates/...     # 属性规则零残留
go build ./...
```

### 阶段 58D：基于新能力的可重构存量复盘

**目标**（用户 2026-12-05 明确要求）：T58 三项能力落地后，回头盘点**哪些存量代码可以基于新能力重构**，产出可执行清单而不是感想。

**方法**：
1. **能力清单**（本次新增）：`?[` 下标安全、`@data` DTO 静态对齐、`safeURL` 协议校验、`attrs` 合并透传（T54-A3 已有）、`??`/`?.`（已有）、块直出（已有）、`once`/`push`/`stack`（已有）、`RequestContext` 直通（T54-A2）；
2. **存量对照扫描**（每项给命令与计数）：
   - 模板层手写防御：`{{if .X}}{{.X}}{{end}}` 空值兜底 → 可换 `??`/`?.`/`?[`；
   - 模板层重复 class 拼接（`class="card {{.Class}}"`）→ 可换 `attrs`；
   - Go 侧组件 `Render` 里手拼 `href` → 可换 `safeURL`；
   - 控制器侧 `Prepare*View` 里为渲染拼 map/临时 struct → 可换 `@data` 契约 + DTO 直传；
   - 导航空态/侧栏节点等手写片段 → 可换块直出或 `once`；
3. **产物**：`docs/archive/tasks/T58-D-可重构存量清单.md`，每条含「位置（文件:行）→ 现状 → 新写法 → 收益（行数/分支数）→ 风险」，按收益排序；
4. **收尾**：清单里收益最大的 3 条直接开成 T59 子任务，其余进 `TODO.md` 标注「待核实」。

**验收**：清单落盘 + 每条有文件:行证据 + 至少 1 条已实测（抽样改写 3 处并跑通用例）。

---

## 三、定向验收命令

```bash
# 58A 引擎层
go test -count=1 ./pkg/view/engine/... ./pkg/view/jet/...

# 58B 静态对齐
go run ./cmd/jetcheck ./internal/templates/... && go test -count=1 ./cmd/jetcheck/...

# 58C URL 协议
go test -count=1 ./pkg/view/jet/... ./pkg/builder/... ./public/test/architecture/...

# 收尾（本任务结束后，按批次相关门禁）
go build ./... && go vet ./...
bash scripts/check-all.sh
```

全量测试不在本任务内执行，除非用户明确要求。

## 四、提交规范
- `58A`：`feat(view): Jet 支持 ?[ 下标安全链并补齐越界报错用例（T58-A，与 v6.3.3 基线差异）`
- `58B`：`feat(view): jetcheck 增加页面 DTO 字段静态对齐（T58-B，@data 注释契约）`
- `58C`：`feat(view): 新增 safeURL 与 URL 属性协议校验，迁移 248 处动态插值（T58-C）`
- `58D`：`docs(tasks): 输出基于新能力的可重构存量清单（T58-D）`

## 五、待负责人决定
- `58B-2`（`go/packages` 二期）是否立项 —— 待 58B-1 覆盖度数据出来再问。
- `58C` 存量迁移是否接受「非法协议静默替换为 `#`」的降级行为 —— 默认按此执行，若有需要显式报错的场景另议。
