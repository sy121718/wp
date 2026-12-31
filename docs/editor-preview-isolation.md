# 编辑器预览 iframe 隔离与画布消息契约

## 边界

- 编辑器画布 iframe（`#wb-canvas`）承载预览文档（页面、区块、内容模板、呈现实例），
  与后台同源且文档含组件增强脚本与作者内容。它固定带 `sandbox="allow-scripts"`，
  **不授予 `allow-same-origin`**：文档运行在不透明源（opaque origin）中。
- 父页（后台编辑器）**永不**读取画布 iframe 的 `contentDocument` / `contentWindow.document`，
  也不在画布文档上注册事件；所有读取、滚动、落点判断与几何编辑都经 `postMessage` 交给画布内桥脚本。
- 预览文档的 CSP 继续使用 `pkg/csp.VisitorPolicy`（发布产物共用同一份 `document.html` 与内联
  增强脚本，改策略会改变产物字节）。隔离由 iframe `sandbox` 承担，不依赖预览文档的内联脚本策略。
- 服务端在编辑预览文档末尾注入外链脚本 `/static/js/workbench/editor_bridge.js` 和辅助样式
  `/static/css/canvas-chrome.css`。文案经非执行的
  `<script type="application/json" id="wb-bridge-i18n">` 数据块传入。

## 协议信封

```ts
interface WbBridgeMessage {
  wb: 'editor-bridge';   // 协议标识，固定
  v: 1;                  // 协议版本；不匹配即丢弃
  token: string;         // 父页为每个画布帧生成的随机会话令牌
  type: string;          // 消息类型
  // 其余字段随 type 定义
}
```

- **握手**：父页在 iframe `load` 后生成 16 字节随机 token（`crypto.getRandomValues`），以
  `wb-bridge-init` 发送（`targetOrigin="*"`）；桥脚本收到 `event.source === window.parent`
  的 init 后保存 token 并回 `wb-bridge-ready`。init 之前桥脚本只发 `wb-bridge-hello`（无 token）。
- **targetOrigin**：父→子与子→父统一使用 `"*"`。实测说明（Chrome，sandbox=`allow-scripts`）：
  不透明源 iframe 不匹配任何 origin 字符串，父页用 `location.origin` 作为 targetOrigin 的消息
  **不会送达**；子页用 `location.origin` 能送达父页（targetOrigin 只和接收方源比较），但
  `event.origin` 恒为 `"null"`，不能作为身份判据。
- **身份判定**：父页校验 `event.source === canvas.contentWindow`；桥脚本校验
  `event.source === window.parent`。不依赖 `event.origin` 字符串。
- **形状校验**：两侧都校验 `data.wb === 'editor-bridge'`、`data.v === 1`、`typeof data.type === 'string'`、
  以及 `data.token` 与已协商 token 相等；未知 type 忽略。

## 消息类型

### 父页 → 画布

| type | 字段 | 含义 |
|---|---|---|
| `wb-bridge-init` | `token` | 下发会话令牌，之后所有消息必须携带 |
| `wb-editor-state` | `nodes, selectedId, selectedIds, preview, device, doc, docRev, immersive, busy, layoutLabels, canPasteStyle` | 同步编辑模型状态（节点表、选择、预览态、当前端与完整文档模型供几何层使用） |
| `wb-tool-palette` | `ink, surface, muted, divider, hover, action, contrast, line, guide` | 仅更新辅助层的工具配色 |
| `wb-mark-selected` | `id, selectedIds` | 选中描边与浮标定位 |
| `wb-patch` | `id, revision, styles, html?, css?, removed?, fullStyles?, model?` | 节点级局部回写 |
| `wb-replay-anim` | `scope, action, progress?` | 范围为 `node` 或 `page`，支持 `play / pause / resume / seek / reset / status`，拖动进度为 0 到 1 |
| `wb-catalog-result` | `reqId, data` | 只向发起请求的原画布会话返回商品目录，失败时数据为空 |
| `wb-query` | `reqId, op, args` | 画布 DOM 查询/滚动（见下） |
| `wb-geometry-command` | `op, id, value` | 右键菜单/标尺下发的几何工具命令（`ruler-toggle` / `ruler-step` / `geometry-*` 等） |
| `wb-geometry-cancel` / `wb-geometry-refresh` | — | 父页请求取消当前几何手势 / 刷新几何叠层 |
| `wb-present-geometry` | `html, model` | 几何提交后的局部呈现：父页拉取新编译 HTML 与模型，交桥内 `applyGeometryPreview` 做节点级 DOM 替换 |

### 画布 → 父页

| type | 字段 | 含义 |
|---|---|---|
| `wb-bridge-hello` | — | 桥脚本已加载、等待 init |
| `wb-bridge-ready` | `token` | 已接受令牌 |
| `wb-ruler-state` | 滚动位置、视口、步长、显隐 | 父页据此绘制画布外侧标尺 |
| `wb-motion-state` | `scope?, status, progress` | 播放、暂停、结束、空闲、无动画或减少动态。预演副本只存在于沙箱，撤下时保留原 CSS 时间线 |
| `wb-catalog-read` | `reqId, query` | 仅传筛选、排序、搜索、分页与语言，由宿主指定当前工程并只读查询工作台商品目录 |
| `wb-select` | `id, shiftKey, ctrlKey, metaKey` | 点击选中 |
| `wb-slot-select` / `wb-slot-edit` / `wb-slot-configure` | 见桥脚本 | 结构槽位交互 |
| `wb-insert-here` | `id` | 「+ 插入组件」浮标 |
| `wb-canvas-drop` | `nodeID, targetID, placement, inMiddle` | 画布内节点拖动重排 |
| `wb-drop-component` | `type, presetID, targetID, placement, inMiddle` | 组件库/预设拖入画布 |
| `wb-edit-text` / `wb-edit-field` / `wb-open-text-panel` | 见桥脚本 | 画布就地编辑 |
| `wb-ctx` | `id, op, value` | 画布右键/快捷条 |
| `wb-patch-miss` | `id` | 局部回写目标缺失，或首次引入需要补齐资源的控件时，通知父页重新调度预览 |
| `wb-query-result` | `reqId, ok, value` 或 `reqId, ok:false, error` | 查询应答 |
| `wb-editor-op` | `op, ...` | 画布桥内几何层请求父页执行模型操作：`snapshot` / `backup-doc`（含 `editor.guides`）/ `render-ui` / `render-tree` / `sync-inspector` / `select` / `select-many` / `duplicate` / `delete-selected` / `show-edit-panel` / `show-edit` / `refresh-canvas` / `patch-canvas` / `flush-canvas` / `invalidate-inspector` / `notice` / `tab` / `save-state` / `keydown` |
| `wb-geometry-commit` | `kind: "commit-edit"` + `id, changes`；或 `kind: "commit-geometry"` + `commit` | 几何手势/输入结束：请求父页做测量校验、日志与落地（父页 `commitGeometryEdit` / `submitGeometryCommit`） |
| `wb-batch-op` | `op: align/distribute/toggle-hidden/toggle-locked/group` | 画布内批量工具条的按钮请求父页执行对应批量操作 |

### `wb-query` 操作（画布内执行）

| op | args | 结果 `value` |
|---|---|---|
| `exists` | `{id}` | `boolean`（`.sky-c-<id>` 存在） |
| `node-rect` | `{id}` | `{rect,viewport,scroll,position}` |
| `visual-order` | `{ids}` | 按 `(top,left)` 排序的 id 数组 |
| `scroll-to-node` | `{id}` | `{scrolled:boolean}`（画布内计算并 `scrollTo`） |
| `heading-targets` | `{}` | `[{id, title}]`（画布可见标题） |
| `computed-color` | `{id, path}` | 生效颜色字符串（无则空串） |
| `preview-states` | `{}` | 支持的模拟预览态数组 |
| `ready-state` | `{}` | `document.readyState` |
| `has-id` | `{id}` | `boolean`（`document.getElementById(id)` 是否存在，供锚点查重） |
| `batch-measure` | `{ids, parentId}` | 批量对齐/分布的测量：`{items:[{id,rect}], origin, parentStatic}`（rect 含滚动偏移，origin 为父容器盒原点） |

## 代码落点

[桥接入口](../internal/module/workbench/http/scripts/editor_bridge.ts) 安装查询并启动握手。构建工具将入口和 [bridge 目录](../internal/module/workbench/http/scripts/bridge/) 打包为单个脚本，由 [编辑预览片段](../internal/templates/fragments/workbench_editor_bridge.html) 加载。

| 模块 | 职责 |
|---|---|
| `channel.ts` | 握手、信封校验、消息分派和请求转发 |
| `nodes.ts` | 节点映射、定位、DOM 查询和批量测量 |
| `interaction.ts` | 点选、就地编辑、焦点释放和拖放 |
| `tools.ts` | 悬停提示、插入浮标、槽位工具条和工具配色 |
| `menu.ts` | 右键菜单、动作与布局选项 |
| `sync.ts` | 同步编辑状态、节点及样式补丁、动效预演和滚动位置 |

[编辑器模块](../pkg/builder/editor/src/js/editor/) 中的 `bridge-channel.ts` 管理父页会话令牌与请求应答，`methods/workspace.ts` 下发文档和选择状态，`methods/shortcuts.ts` 接收桥接事件。

- `canvas-chrome.ts` 在画布的 Light DOM 中复用 `[data-wb-chrome-root]`。工具条、右键菜单、落点线与几何浮层挂在该根下。[辅助样式](../pkg/builder/editor/assets/css/canvas-chrome.css) 重置继承并在沉浸预览时隐藏辅助根。工具色只写入该根，不改站点主题。
- `methods/canvas.ts` 调度刷新，`geometry-epoch.ts` 为节点补丁和几何呈现分配实例内单调递增的序号。`canvas-patch.ts` 按节点保留最新序号，允许不同节点并行。迟到的整页响应只可补当前仍有效节点的样式。整页提交、开始几何手势或新的几何呈现会使旧节点请求失效。该序号与桥接令牌、文档状态版本 `docRev` 分开使用。
- 几何层：`geometry-canvas.ts` / `geometry-present.ts` / `geometry-batch.ts` 同时被编辑器 bundle 与
  画布桥 bundle 引入；桥内由 `bridge-geometry.ts` 提供 EditorInstance 适配器与虚拟画布帧
  （`canvas-frame.ts` 注册，contentDocument=document、contentWindow=window、ownerDocument 为
  受限 outer）。几何提交/校验/日志留在父页（`geometry-inspector.ts` 的 `__wbRemoteCommit` 分支），
  画布内只做手势、测量与候选几何计算；`geometry-present.ts` 的节点级替换在桥内执行
  （`applyGeometryPreview`），`mountBatchToolbar` 与批量浮条在桥内挂载，批量计算在父页按
  `batch-measure` 查询结果完成。

## 资源加载与字体（实测）

- 不透明源 iframe 内同源外链 CSS/script、图片可正常加载（Chrome 实测：`script-src 'self'` 仍按文档 URL 源匹配，无 CSP 违规）。
- **`@font-face` 字体请求在 opaque origin 下按 CORS 模式处理**：无 `Access-Control-Allow-Origin` 时浏览器报
  `Access to font ... from origin 'null' has been blocked by CORS policy`，字体回退。
  处理：`/static` 与 `/storage` 对字体扩展名（`.woff`/`.woff2`/`.ttf`/`.otf`）加 `Access-Control-Allow-Origin: *`
  （`internal/routers/platform.go` 的 `fontCORSHeadersMiddleware`），实测带该头后 CSS `@font-face` 与 `FontFace` API 均 `loaded`。
  外部 https 字体若无 CORS 头仍会被拦，属外部资源限制。

## 几何层在画布内的行为差异（已知）

- 几何工具条、参考线和批量浮条挂在画布 iframe 文档内，靠近画布边缘时可能被 iframe 视口裁剪。标尺由父页绘制在画布外侧留白中，通过现有桥接通道同步画布滚动和尺寸，并转发拖出参考线的手势。
- 标尺开关/步长控件仍在父页工具栏，经 `wb-geometry-command`（`ruler-toggle` / `ruler-step`）改变桥内状态。`geometry-viewport.ts` 收到 `wb-ruler-state` 后在父页重绘刻度。
- 几何诊断数据集（`geometryDocument` / `geometryRejected`）由桥内虚拟帧 `dataset` 代理经 `canvas-dataset` 消息回写父页 `#wb-canvas.dataset`；
  `geometryValidating` 仍由父页校验期直接写。

## 验收

在仓库根目录运行[工作台浏览器专项](../scripts/README.md#工作台浏览器专项)。几何手势与三端回写另跑几何用例。

```bash
go run ./cmd/assetbuild
bash scripts/check-workbench.sh --browser
GOWP_EDITOR_BROWSER=1 go test -count=1 ./internal/module/workbench/http -run '^TestEditorGeometryBrowser$'
```
