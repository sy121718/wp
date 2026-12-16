# T54：自研现代 Jet 引擎（Go 侧）与 HTMX 组件体系（前端侧）分层演进

- **优先级**：P1（**严格拆分为底层内化 A1、性能与现代演化 A2、语法糖与静态检查 A3、前端 UI 与协议层 B 四个独立验收阶段**）
- **状态**：待执行（契约已审核修订）
- **实物前置条件**（开跑前按实物核验，缺项立即报告停止）：
  - `A1`：确认本地 `$GOMODCACHE` 存在 `github.com/CloudyKit/jet/v6@v6.3.3` 完整源码、测试与 `testData/` 夹具；
  - `A2`：依赖 `A1` 通过与 `T46`（`cache.LocalCache`）；
  - `A3`：依赖 `A2` 通过；
  - `B`：依赖 `A3` 通过（或若未启用 `ExecuteBlockContext` 时，纯前端 `wp-htmx`/控件项可独立验收）。
- **核心架构红线（物理与逻辑解耦）**：
  - `pkg/view/engine` 是**纯 Go 通用模板引擎**，绝不包含任何 HTMX、浏览器 DOM、业务表单或前端交互语义；
  - `pkg/view/ui` 是**纯前端组件与交互层**（Jet `.html` 部件 + CSS + 轻 TS），严格遵守 `check-controls-no-htmx.sh`（控件层零 HTMX 依赖）；
  - **严格遵守 `AGENTS.md` 响应协议**：
    - **成功导航只由发起模板显式决定**（`data-write-next` / `data-write-reload` / `data-write-close` / 发起宿主显式声明的导航契约），**响应片段自身绝不能擅自决定导航跳转**；
    - **普通表单维持原生 `application/x-www-form-urlencoded` 编码**，复杂结构化行数组采集仅用于明确声明 JSON 契约的特定端点（与 `write-object-providers` 对账门禁边界清晰，严禁把普通表单也强改 JSON）。

---

## 一、Part A：Go 侧 —— 内化并现代演化 `pkg/view/engine`（纯 Go 引擎）

### 阶段 A1：完整内化与零回归切入
1. 按完整清单迁入 `CloudyKit/jet/v6@v6.3.3`：全部核心 `.go` 文件、全部 `*_test.go`、全部 `testData/` 夹具、原 `LICENSE`（Apache-2.0），并在 `pkg/view/engine/UPSTREAM.md` 记录基线 `v6.3.3`；
2. 全仓将 `github.com/CloudyKit/jet/v6` 替换为 `go_wp/pkg/view/engine`，从 `go.mod` 移除外部 `CloudyKit/jet/v6`；
3. **必测验收**：上游全部测试与 `testData` 夹具原样跑绿 + 全仓 347 个模板测试 + `go test -race ./pkg/view/... ./internal/templates/...` 零回归。

### 阶段 A2：先核对上游实现、再以基准驱动 Go 1.27 现代化演化（去除重复建设）
1. **先核对上游已有实现，再用基准确定剩余热点**：
   - 动手前先核查上游 `eval.go` / `ranger.go` 已有的 `sync.Pool` 与缓存机制，先跑出基线 benchmark（`go test -bench=. -benchmem ./pkg/view/engine ./pkg/view/jet`）；
   - 仅针对实测热点实施优化（如 struct 字段索引缓存、`jet_render.go` `*bytes.Buffer` 池化），并贴出优化前后对比基准，证明结果 100% 等价且有实测收益。
2. **请求 `context.Context` 使用独立命名（严禁破坏既有 `Runtime.Context()` 语义！）**：
   - 上游 `Runtime.Context()` 返回的是**模板当前点 `.` 上下文（`reflect.Value`）**，必须原样保留；
   - 请求级 Go `context.Context` 统一使用独立命名：**`ExecuteContext(ctx, w, vars, data)`** 与 **`r.RequestContext() context.Context`**，避免任何语义混淆或回归。
3. **Go 1.23–1.27 现代升级与安全隔离**：
   - `ranger.go` 原生支持 `iter.Seq` / `iter.Seq2`；清理 `io/ioutil`、`interface{}`，一等公民支持 `io/fs.FS`；模板缓存支持 `cache.LocalCache` 适配器；
   - 导出结构化 `*TemplateError{Template, Line, Column, ScopeKeys, Err}`；
   - Release 模式禁用 `dump` 且严禁泄漏路径与源码；Dev 模式（`isDev=true`）提供高亮前后 5 行源码与可用变量表的错误页。

### 阶段 A3：单文件块直出、组件语法糖与 `cmd/jetcheck` 静态检查
1. 引擎新增 `ExecuteBlockContext(ctx, w, blockName, vars, data)` 与 `ExecuteBlocksContext(...)`；
2. 升级 `internal/templates/admin_template_integrity_test.go` / `admin_template_yield_test.go` 识别 `{{ yield ... content }} ... {{ end }}`，支持 `/` 根路径导入（`/admin/partials/...`）；
3. 新增通用模板能力（均配上游回归 + 新单测）：具名多插槽、`attrs` 属性透传包（自动合并 `class` 与安全转义）、空值合并 `??` 与安全链式访问 `?.`、`once` 去重与 `push`/`stack`；
4. 开放只读 AST 并新增 `cmd/jetcheck` 静态检查器（结合 `go/types` 核对模板语法、引用路径、自定义短标签、控制器 DTO 字段对齐）。

---

## 二、Part B：前端侧 —— `wp-htmx` 协议层、微控件与现代 HTML 体验（`pkg/view/ui`）

1. **统一前端 HTMX 4 协议适配层（`wp-htmx`）**：
   - 收口 `htmx-bridge.ts`、`htmx-progress.ts`、`write-base.ts`，不改 HTMX 内核；
   - 统一接管 `htmx:response:error`（4xx/5xx 局部落槽保留输入）与 `htmx:error`（网络/超时恢复按钮状态）；
   - **明确导航与分支边界**：
     - 成功导航**必须由发起宿主模板显式声明**（`data-write-next` / `data-write-reload` / `data-write-close` 或发起模板显式 opt-in 消费响应内标准链接），**响应片段自身绝不能擅自触发页面跳转**；
     - 同页条件分支：Jet 按事实渲染下一阶段片段替换当前容器；
     - 同页跨区块联动：发起模板声明 `data-write-emit="domain:event"`，其他区块用 `hx-trigger="domain:event from:body"` 自刷新；
   - **明确普通表单 vs 复杂结构化采集边界**：
     - 普通单表表单一律维持原生 `form-urlencoded`；
     - 仅明确声明 JSON 契约的主从表/明细表使用 `data-write-json` + `data-write-rows` + `data-write-type`，并继续受 `write-object-providers` 对账门禁约束；
   - 浏览器前进/后退防串态：关闭残留弹窗/抽屉、触发 `WBUI.scan` 重增强，禁止敏感写表单进 history cache。
2. **吸收现代原生 HTML/CSS 与声明式微控件（零新增框架、零内联 JS）**：
   - 弹窗对齐 `<dialog>`、悬浮菜单对齐 Popover API、互斥折叠用 `<details name="...">`、切换用 View Transitions、等待态用 `.htmx-request` 骨架屏；
   - 补齐自研极薄声明式微控件（`WBUI.scan` 驱动）：`data-tabs`、`data-toggle-target`、`data-check-count`、`data-copy`、`data-dirty-guard`；
   - 一体化插槽后台部件（`cardShell`、`formShell`、`drawerShell`、`modalShell`、`tabsShell`、`emptyShell`）与 SSE 实时组件（`sseZone`/`sseProgress`）；Dev 模式提供 `/admin/dev/ui-kit`。

---

## 三、Part C：可选底层纯化

- **去 Gin**：已独立拆分为 [T56-去Gin切回Go标准库net_http底座.md](T56-去Gin切回Go标准库net_http底座.md)；
- **54C（可选）**：复杂多表聚合报表 SQL 引入 `sqlc` 与常规单表 `database.Query[T]` 互补。

---

## 四、定向验收命令

```bash
go test -race -count=1 -v ./pkg/view/... ./internal/templates/...
go test -bench=. -benchmem ./pkg/view/engine ./pkg/view/jet
go build ./... && go vet ./...
go test -count=1 ./public/test/architecture/...
# Part B 涉及前端资产时必跑
go run ./cmd/workbench-contracts && go run ./cmd/assetbuild
```

## 五、分阶段提交规范
- `A1`：`refactor(view): 完整内化 Jet v6.3.3 源码与夹具至 pkg/view/engine（T54-A1）`
- `A2`：`perf(view): 基于基准与 Go 1.27 现代演化 Jet 引擎并补齐 RequestContext（T54-A2）`
- `A3`：`feat(view): 扩展 Jet 单文件块直出、组件语法糖与 jetcheck 静态校验（T54-A3）`
- `B`：`feat(ui): 收口 wp-htmx 协议层、现代 HTML 微控件与一体化插槽部件（T54-B）`
