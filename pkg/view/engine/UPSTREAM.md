# 上游基线

本目录内化自 `github.com/CloudyKit/jet/v6@v6.3.3`（Apache-2.0，见同目录 `LICENSE`）。

## 迁入范围

- 根包全部 `*.go` 与 `*_test.go`（包名由 `jet` 改为 `engine`）；
- `testData/` 上游夹具（上游测试按相对路径读取）；
- 子包 `jettest/`、`loaders/multi`（其测试依赖主包与夹具）。

未迁入：`docs/`、`examples/`、`profile.sh`、`stress.bash`、`appveyor.yml`、上游 `go.mod`/`go.sum`。

有意裁掉的上游目录（本仓无调用方，不再内化）：
- `utils/`（AST Visitor 工具，仅被自身测试引用）；
- `loaders/embedfs/`、`loaders/httpfs/`（嵌入与 http.FS 装载器，本仓模板装载走 `pkg/view/ui` / 应用侧复合 FS，仅 `loaders/multi` 被使用）。
上游模块自身的 `go.mod` 只服务于该模块发布，本仓以根 `go.mod` 统一管理依赖。

## 内化约定

1. **行为等价优先**：迁入时除包名与 import 路径外不改任何语义；上游 `Runtime.Context()` 仍返回模板点上下文，请求级 Go `context.Context` 在 `T54-A2` 用独立命名补充。
2. **上游测试原样保留**：`go test ./pkg/view/engine/...` 必须全绿，任何上游用例修改都要在提交信息里说明理由。
3. **后续演化**（`T54-A2`/`A3`）在本目录内进行，并在提交信息中标注与上游基线的差异点；差异只在必要处出现，不做与基准无关的重写。
4. **依赖方向**：本目录使用标准库、`github.com/CloudyKit/fastprinter` 和用于本地缓存适配的 `pkg/cache`，不依赖 `internal/**` 或 `pkg/view/jet`。

## 与上游 v6.3.3 的差异（T54-A2）

| 差异 | 说明 |
|---|---|
| `Template.ExecuteContext(ctx, w, vars, data)` / `Runtime.RequestContext()` | 请求级 Go `context.Context` 独立命名；`Runtime.Context()` 仍是模板点值，二者不混用。`Execute` 委托给 `ExecuteContext(context.Background(), ...)`。 |
| `*TemplateError{Template, Line, Column, ScopeKeys, Err}` | 解析期与执行期错误都结构化；`Error()` 文本与上游逐字一致（`template: <name>:<line>: <msg>` / `Jet Runtime Error ("<path>":<line>): <msg>`），仅执行期额外填 `ScopeKeys`。`NodeType` 增加 `String()`（上游 `%s` 会打印 `%!s(engine.NodeType=5)`）。 |
| 集合与请求取消 | [内置遍历](ranger.go)在本次调用内使用切片、数组、Map 或通道，不把输入放回对象池。渲染入口、循环和阻塞通道接收支持取消。第三方函数、Writer 及未交回控制权的生产者仍须主动响应取消。 |
| `iter.Seq` / `iter.Seq2` | [序列遍历](ranger_seq.go)在同一调用栈逐项执行模板，返回、异常或取消时向生产者返回 false，生产者需遵守迭代协议。 |
| 编译后语法树 | 解析结束清空前瞻词元，模板不再单独保存展开前的原文。输出动作、管道、首命令和一个命令指针槽合并分配，保留各节点的位置和调用信息。节点列表和静态标签的闲置槽至少 4 个且超过已用长度的四分之一时，复制已用部分以减少常驻扫描。 |
| 默认模板缓存 | 每个 Set 按首次加入顺序最多保留 2,048 个模板名。命中不更新顺序，淘汰后通过 Loader 重新解析。外部仍持有的模板及其引用可继续使用。自定义 `WithCache` 不受默认上限影响。 |
| 独立入口缓存 | 可选的 `WithEntryCache` 让 `GetTemplate` 新编译的入口单独存储，继承、导入和运行期 include 继续使用原缓存。两边都可读取同名模板。非开发模式的 [HTML 渲染器](../jet/jet_render.go) 用 SIEVE 保留至多 48 个入口名，淘汰后首次访问重新编译。 |
| 入口校验与首次编译 | `Set.InspectTemplate` 完整解析入口，供启动时核验路由和块。非开发模式下复用已缓存模板，新增缓存只保留继承和导入的依赖。未缓存的入口在第一次渲染时重新编译。`GetTemplate` 合并同名入口的并发加载，失败后可重试。开发模式仍逐次加载。 |
| `dump` 只在开发模式可见 | Release 语义下解析 `dump` 报 `identifier "dump" is only available in development mode`，避免打印作用域/内部路径；`dump_test.go` 因此改用 `InDevelopmentMode()` 自建 Set。 |
| `LocalCacheAdapter` | `NewLocalCacheAdapter(*cache.LocalCache[string,*Template])`，可接进 `WithCache`，共享容量/TTL/统计。 |
| `Diagnose(err)` / `SourceSnippet(path, line)` / `DevelopmentMode()` | 结构化诊断（模板、行、可见变量、前后 5 行源码）；只有开发模式填充 `Snippet`。HTML 渲染归前端层，引擎不拼 HTML。 |
| `(value, error)` 双返回值传播（T62-H） | `evalPipeCallExpression` 在第二个返回值为非 nil error 时让表达式失败，由 `node.error` 转成模板错误；上游 v6.3.3 只取第一个返回值、静默丢弃 error。模板全局 `route()` 的反查失败即依赖这条路径。 |
| 缺键安全的 `??` 空值合并 | `NodeCoalesceExpr` 对未定义标识符、`nil` 链及 `map` 缺键安全回落到右侧操作数（保留 `""`、`0`、`false` 非空语义，且强类型 `struct` 字段拼写错误仍报错）。 |
| 块级插槽捕获与选项归一化内置函数 | `slotOpen` / `slotClose` 通过独立的链式捕获帧与 `strings.Builder` 捕获块级 HTML 至 `pendingSlots`，写出时优先直接写字符串并报告短写（内部动态插值仍自动经 `escapee` HTML 转义）；`filterOpts` / `optMatch` 统一归一化字符串/数值/结构体选项切片并比对选中态。 |
| `ExpandSugar` 编译期标签与属性语法糖 | `Set.parse` 在词法分析前执行 1:1 保行号展开：支持原生元素上的组件指令、通用注册表的独立组件标签与 `<template x-slot="...">` 块插槽（自动按需注入 `/admin/partials/*.html` 的 `import`）、`:attr="expr"`（URL 属性自动包 `safeURL`、布尔属性条件输出）、`t="key"` / `t:attr="key|兜底"` 原生取词糖与 `x-if="cond"` 条件指令。 |
| `io/ioutil` 与 `interface{}` | 非测试文件改用 `io` 与 `any`；上游测试文件保持原样（除 `dump_test.go` 的 dev 模式适配）。 |
| 渲染缓冲池化（上游之外） | 收益在 `pkg/view/jet`：`BenchmarkJetInstanceRender` 4836→2755 ns/op、1837→1598 B/op、22→19 allocs/op（不同批次 5000 次 A/B：2929→2766 ns/op，分配数一致改善 3 次）。 |
| 组件签名发现和元素指令 | `DiscoverComponents` 读取显式导出的 Jet 块，推断参数与默认类型。`x-for`、`x-if` 和 `ElementDirective` 在编译期展开。应用的授权、资源显示和交互规则在引擎外注册。动态共享参数只求值一次，调用参数和透传属性取调用处作用域。 |
| 原生标签增强 | 注册表中声明 `Element` 的组件通过 HTML 布尔属性启用，非空元素要求显式闭合，检查固定属性、透传与插槽冲突。`WrapElements` 在原生元素外展开一对块。后台仅使用这两种声明，未标记的普通 HTML 无需注册。 |
