# 前端契约、构建与实测

分层和响应约定见 [AGENTS.md](../AGENTS.md)。[网页优化方案](web-delivery-and-contracts.md)记录了访客资产实测与商品、文章搜索的类型化试点。下列操作从仓库根目录执行。

## 从真实请求定位声明

1. 普通 Jet 页面先查渲染结果和原生表单。只要操作回执时，对照 [Action 响应](../pkg/response/action.go)、[请求校验](../pkg/view/ui/src/js/ui/request.ts) 和 [原生提交](../pkg/view/ui/src/js/ui/native-form.ts)。片段交换、独立 JSON、下载和 SSE 各自验证实际协议。
2. 结构化数据先找浏览器调用点和对应的 Go 方法。在[浏览器端点清单](../internal/tools/writecontracts/browser.go)核对实际请求编码、输入和结果。查看[生成逻辑](../cmd/workbench-contracts/endpoints.go)区分 JSON、查询串和 multipart。查询和普通表单字段按字符串传输，文件为 File。不要把 Go 内存类型直接当成网络表示。
3. 例如区块复制可以用以下类型索引检查调用。响应先从 unknown 核对信封与实际使用字段，单独处理空数据。新增声明不新增运行时路由表或契约下载。

```ts
type Clone = WPBrowserEndpoints['POST /api/block/clone']
type CloneRequest = Clone['input']
type CloneData = Clone['data']
```

4. 从[生成命令](../cmd/workbench-contracts/main.go)核对输出。公共 UI 使用 action.generated.d.ts，应用数据使用 application-json.generated.d.ts 和 browser-contracts.generated.d.ts，画布和宿主分别使用 contracts.generated.d.ts、generated-contracts.d.ts。运行时使用的组件目录数据与纯声明分开。检查可选字段、空集合、指针空值与自定义序列化时，同时看真实编码和负向用例。
5. [新增组件](adding-a-component.md)从 Go 字段、实际文档值与编译结果入手。调试重型控件可在启用 interactionDebug 后查看 `window.interactionDebug.records()`，对照[按需加载入口](../pkg/view/ui/src/js/ui/lazy-controls.ts)复测首次使用、失败重试与移除后重挂。

## 生成和定向检查

```bash
go run ./cmd/assetbuild                   # 首次检出先补齐 go:embed 输入
go run ./cmd/workbench-contracts
go run ./cmd/assetbuild                   # 结合最新目录数据构建
go run ./cmd/workbench-contracts -check
go run ./cmd/assetbuild -check
bash scripts/check-ts-typecheck.sh
bash scripts/tests/test_ts_declarations.sh
go test ./cmd/workbench-contracts -count=1
```

写路由或绑定变化时另按[写契约工具](../cmd/write-contracts/main.go)的应用装配准备隔离环境，运行 `go run ./cmd/write-contracts`，再用 `go run ./cmd/write-contracts -check` 验证。仅查看当前差异时直接用各命令的 `-check`。

[声明工程](../tsconfig.declarations.json)独立检查 pkg 和 internal 下的声明文件，包含没有被源码导入的文件。[主工程](../tsconfig.json)对三个源码根严格检查，tsgo 不输出 JS。构建与类型检查使用 [Go 模块](../go.mod)锁定的工具，无需 Node。浏览器夹具另需 Node、Puppeteer 和 Chrome。

[资产构建器](../cmd/assetbuild/main.go)中普通 TS 转译为 ES2022 模块，桥接与内联脚本包使用 ES2022 IIFE，编辑器应用包目标为 ES2020 ESM。升级时逐项核对输出格式和实际加载入口。tsconfig 的 ES2022 只说明检查环境。

## 隔离试切与回退

先配置 GOWP_PUPPETEER_MODULE 指向 puppeteer-core，GOWP_CHROME 指向浏览器可执行文件。以下命令显式联网解析候选版本，常规检查不探测最新版。

```bash
bash scripts/check-ts-typecheck.sh --trial esbuild latest HEAD
# 试切 tsgo 时单独执行下一行
bash scripts/check-ts-typecheck.sh --trial tsgo latest HEAD
```

[试切脚本](../scripts/trial-ts-tool.sh)只导出指定提交，不包含本地未提交修改。临时目录中先按原锁定版本生成资产与声明，再切换单个工具，最后恢复原锁并重跑。查看日志中的版本、类型诊断、声明和资产摘要差异、两个包的原始与 gzip 字节、局部读取浏览器测试。恢复后逐文件核验锁、声明、JS、CSS 和压缩副本。候选与原版本相同返回 3，旧版试切只验证流程。生成后的对比不能替代原始检出上的漂移检查。

## 浏览器对照

```bash
python3 scripts/browser-perf/run.py --out /tmp/gowp-perf-run --samples 3 9b91aed19 HEAD
```

使用新目录，提交按参数顺序对应 0、1 等文件前缀。[采集器](../scripts/browser-perf/run.py)在独立快照中复用同一夹具。[场景](../scripts/browser-perf/measure.cjs)包括仓库列表、表单抽屉、大文档画布、编辑到预览、纯展示页和重复图集。每次冷测新建浏览器上下文，暖测复用其缓存。使用固定数据和真实 HTTP，未计入生产数据库与公网开销。

按提交保留 .json 原始样本、.summary.json 中位数与 .log 执行记录。请求数按非缓存传输统计，压缩正文包含 HTML 内联内容，不含响应头。canvas 的 previewStarts 按 GET 发起次数计，previewAborts 只统计浏览器报告 ERR_ABORTED 的预览 GET。预览即使已正常完成，也可能因移动 iframe 被再次加载。交互耗时含自动化操作与等待绘制，长任务只观察主窗口。反复打开抽屉后查看回收前后 DOM 与监听器变化。构建和类型检查使用预热后的 Go 缓存，各自计时。小样本对比先看原始值和重复性，不给尾延迟结论。
