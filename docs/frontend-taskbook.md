# 前端任务书（Frontend Task Book）

> 本文件是前端归一的实施清单。背景论证见 `frontend-unification.md`，历史缺陷证据见 `frontend-audit.md`；实施方案、范围与验收以本文件为准。架构判据与工程流程的唯一来源仍是根目录 `AGENTS.md`，本文件不得覆盖它。
> 本轮修订只更新任务定义，不代表实现已完成。已有测试结果、历史探针和下文基线数字不能冒充新实现的验收结果。

## 0. 第一准则与完成定义

**项目处于开发阶段：不考虑旧实现兼容，不以重构周期、人工耗损或迁移成本否决有实际收益的改进。** 技术路线、职责边界、数据语义与验证要求仍须遵守；不能为追求扫描归零而丢失真实行为。

**第二准则：以业务代码为主体。** 测试断言只用于验证当前业务行为；旧断言在不描述真实行为时更新或删除，不能为了迁就旧测试而弯曲实现，也不能削弱真实行为覆盖。

一个批次完成，必须同时满足：

1. 本批验收项目全部运行，退出码与行为断言符合预期，保留完整输出。
2. 不越过任务边界；依赖任务已完成，不存在未说明的跳过项。
3. `go build ./...` 与本批相关测试、门禁通过。日常不跑全量测试或全量门禁。
4. 按 `AGENTS.md` 在 `main` 上形成该批独立提交，精确暂存；任务书明确组合的任务按批提交，不要求每个 T 各一个提交。
5. 进度文件记录改动、验收结果、提交与剩余问题。中止、推迟与完成分别记录。

文档修订与实施代码分开提交。新增的正式回归测试必须保留；临时探针不能替代正式验收。不存在的测试按任务要求新增，禁止利用 `go test -run` 未匹配任何测试仍退出 0 的行为通过验收。

## 1. 不变量与层归属

| 编号 | 不变量 |
|---|---|
| I1 | 保持 Jet v6 + htmx 4 + HTML-over-the-wire；不引入第二套前端框架或模板语言。 |
| I2 | Jet 定义结构、样式、文案、界面 URL 与交换目标；Go 不拼 HTML、成品属性串、DOM 选择器或导航配置。 |
| I3 | 成功导航由发起模板声明；后端不发 302、`HX-Redirect`、`HX-Location`、`HX-Refresh`。 |
| I4 | 访客完整页面走静态发布；后台页面与构建预览按各自明确协议处理。鉴权与访客业务端点遵守 `AGENTS.md`，不把所有前台入口笼统视为免鉴权。 |
| I5 | 特效与动画按能力检测渐进增强，不承载核心功能；不判 UA、不引 polyfill 打包链。 |
| I6 | 普通错误、非法配置保持严格；未完成内容允许预览占位，但阻断发布。内部错误原文只进日志。 |
| I7 | 校验、诊断与编译不修改调用方持有的文档、props、actions 或解析器缓存。默认值只进入工作副本。 |
| I8 | 保留真实状态码、错误事实、批量拒绝明细和语言隔离；不能只靠命名或计数认定协议正确。 |

这里的“输入不变”指操作前后原对象及其序列化结果一致，**不是**保证 `Marshal(ParsePage(raw)) == raw`。现有解析再序列化会改变 JSON 的空白、字段顺序及省略形态；任务不新增原始字节保真序列化机制。

| 改动 | 层归属与允许职责 |
|---|---|
| 节点 props 默认值、节点局部校验 | `pkg/builder/core`：中立节点与校验规则，不反向 import `pkg/builder` 或 `internal`。 |
| 整页工作副本、编译与诊断遍历 | `pkg/builder`：组合 core 能力，持有 `Page`，处理编译模式与渲染错误定位。 |
| 渲染包装与占位 HTML | Jet 模板资产；Go 只装配、登记模板及传入错误处理回调。 |
| 统一失败出口 | `pkg/view` 负责协议分发，handler 交错误事实；JSON 实现仍归 `pkg/response`。 |
| 公共片段、图标加载、抽屉与加载态 | 公共 UI 资产与前端模板；业务页面只做业务编排。 |
| 测试 | 按被测职责放入包内或模块 feature；不借本任务放宽架构判据。 |

## 2. 本轮范围与顺序

| ID | 任务 | 优先级 | 依赖 | 主要范围 |
|---|---|---|---|---|
| T1 | 服务端默认值与工作副本 | P0 | — | core 节点处理、builder 编译与展开入口 |
| T2 | 六个组件错误语义拆分 | P0 | T1 的默认值语义 | accordion、marquee、tabs、globalref、layoutSlot、heading |
| T3 | 节点级渲染隔离 | P0 | T1、T2 | 通用/扩展模板、视图构造、全部组件渲染入口 |
| T11 | 统一失败出口接线 | P0 | —，执行排在批 1 后 | handler 与 routers 的失败响应 |
| T5 | 模板字段契约测试 | P1 | T3 的正式模板接线 | builder 与扩展组件测试 |
| T6 | 图标库按需加载 | P1 | — | 公共加载入口、编辑器消费者、layout |
| T7 | 取词去前缀 | P1 | —，重新开启 | 应用与公共模板 |
| T8 | 片段目录归一 | 不执行 | — | 既有相对路径无已证实缺陷 |
| T9 | pagination、badge 契约化 | P2 | T5、T6 完成后执行 | 两个片段与真实调用方；只读请求目标继承另列验收 |
| T10 | 写基座、抽屉 URL、加载态 | P2 | T9 | 公共 UI 脚本与相关模板 |
| T4 | 全量诊断清单 | P1，收尾批次 | T1、T2 | core 局部校验、builder 诊断与日志消费者 |

批次：**1 = T1+T2+T3，2 = T11，3 = T5+T6，4 = T7（重新开启），5 = T8（不执行），6 = T9，7 = T10，8 = T4**。批次是提交单位。T9 本轮只做两个片段；以后是否扩大以真实收益评估，不以兼容或人工成本否决。2026-11-18 用户要求完成整个任务书，T7 按第一准则重新开启；T8 仍按已核实的目录结论不执行，不因“完成整个任务书”做无收益迁移。

前置未完成不得开始依赖任务；互不依赖的任务可以分析，但不得把未验收结果合并为已完成批次。

## 3. 任务详述

### T1 服务端默认值与工作副本

**基线。** 历史实测共 46 类型，空 `props={}`：通过 25、普通错误 18、incomplete 3（image、slider、text）。按缺键语义补 `PaletteMeta.DefaultProps` 后：通过 40、普通错误 5（accordion、globalref、layoutSlot、marquee、tabs）、incomplete 1（slider）。开工先复测并记录注册集合，不无条件沿用历史数字。

**语义。** 缺键才补；两边都是对象才递归；显式 `null`、空字符串、0、false 与已有数组均保留。数组缺失时整体使用默认数组，不按下标合并。类型错误、非对象 props 和非法 JSON 不得被替换成合法默认值后静默通过。

**职责与入口。**

1. `pkg/builder/core/defaults.go` 提供节点 props 补全与节点树副本处理。未知组件、非法 props 的错误须保留给校验；辅助函数应返回错误或原始非法载荷，不得忽略解析错误后造一个空对象。
2. `ClonePageWithDefaults(p *Page)` 放在 **`pkg/builder` 包**：`Page` 定义在该包，不能把签名放进 core 或让 core import builder。复制 settings 的可变成员、root、children、props、actions 等，不与原对象共享可变数据。明确处理 nil 输入，保留现有空文档错误。
3. `ValidatePage`、`ValidatePageTolerant` 只校验规范化工作副本。`Compile` 在自己的工作副本上构建；编译内部复用已规范化副本与内部校验入口，避免反复复制整页。
4. **主页面复制不是全部入口。** 全局块、结构槽位、菜单悬浮面板经 resolver 后才得到节点；在取得这些新树后、进行视图构造前，同样复制并补默认值。共享统一节点处理函数，不修改 resolver 返回的缓存对象。
5. 逐一核查 `blockRefViewOf`、`panelRenderer`、结构槽位展开及扩展组件的集合子节点构造。外部直接调用 `NodeViewOf` 的入口若存在，也须经同一工作副本规则；不能假定“都在 Compile 之后”就已覆盖。

**边界。** 不改产品默认值、不写数据库、不改保存链的存储语义、不新增 JSON 库，不为旧形状建立兼容分支。JSON 统一经 `pkg/jsonx`。

**验收。**

```bash
go test ./pkg/builder/core/ -run 'TestMergeDefaults|TestNodeDefaults' -v
go test ./pkg/builder/ -run 'TestValidateDoesNotMutatePage|TestCompileDoesNotMutatePage|TestDefaultsIsolation|TestReferencedNodeDefaults|TestClearedFieldMatrix' -v
```

- **T1 与 T2 共用一条正式矩阵测试 `TestEmptyPropsMatrix`，它只断言最终状态。** T1 单独立项期间的 40 / 5 / 1 由临时探针观察并写进进度文件，不落成正式断言；batch 1 提交时 `TestEmptyPropsMatrix` 已是 T2 的 40 / 0 / 6。避免同一条测试在批内被要求先后成立两个互斥结果。若希望保留阶段证据，另设 `TestDefaultsMatrixBeforeErrorSemantics`，但不得与最终矩阵共用函数名。
- 对代表性文档比较 **`before := Marshal(p)` 与操作后的 `Marshal(p)`**；校验、诊断、预览与发布失败均不修改 p。保留原始 props 字节的直接断言。
- 工作副本应包含默认值；改变副本中的嵌套字段、actions 或 children 不得改变原对象和共享默认值源。
- 同一节点分别直接出现在页面、引用块、结构槽位、菜单面板中，默认值效果一致；resolver 复用同一树多次时其原始内容不变。
- 清空矩阵至少包括 `{"text":""}`、`{"text":null}`、`{"text":[]}`、部分嵌套对象、合法绑定、非法绑定。数组写入字符串字段属于类型错误，不是 incomplete。
- 同一输入与同一冻结依赖重复编译的 HTML/CSS 相同；已显式填齐默认值的代表文档不发生非预期渲染变化。

### T2 六个组件的错误语义拆分

| 组件 | incomplete | 必须保持普通错误 |
|---|---|---|
| accordion、marquee、tabs | 尚无内容子节点 | 非法配置、标签与子节点数量不匹配、非法枚举等 |
| globalref | 未选择 blockId | 引用格式非法；引用不存在沿现有严格发布与降级策略，不冒充未填写 |
| layoutSlot | slot 为空；slot 合法但 blockId 为空 | 非空未知 slot、非法格式 |
| heading | 无文本且无有效内容绑定 | 非法 binding.field、decoration、weight、样式等 |

**处理顺序是契约的一部分。** 先检查 ID、类型、格式、非法枚举与样式等，再判“缺内容”。将原来较早的 `return` 包成 incomplete 而不调整顺序，会让 `{"text":"","weight":"bad"}` 等同时含缺失与非法配置的输入被降级。六个组件均须补“未填 + 非法配置同时出现”的反例，普通错误优先；复合节点未完成时仍检查现有子节点与 actions。

layoutSlot 拆为：空槽位 incomplete；非空未知槽位普通错误；合法槽位缺 blockId incomplete。heading 的 `""` 与 null 可预览为占位，缺键由 T1 补默认值。不得把 `text:[]` 等类型错误降级。

```bash
go test ./pkg/builder/ -run 'TestEmptyPropsMatrix|TestClearedFieldMatrix|TestIncompleteInvalidPrecedence' -v
go test ./pkg/builder/components/layoutslot/ -v
```

最终空 props 矩阵：**通过 40 / 普通错误 0 / incomplete 6**。incomplete 名单精确为 accordion、globalref、layoutSlot、marquee、slider、tabs；heading 空 props 已补默认值，在通过桶。清空 heading、空 tabs 的预览成功且显示对应节点占位，发布失败并含真实节点 ID。正式回归测试保留最终矩阵；T1 中间结果只作为阶段证据记录。

### T3 节点级渲染隔离

**目标。** 普通组件无论位于根、子树、扩展集合、引用块还是菜单面板，模板执行失败在预览中只替换失败节点；发布必须失败并定位最内层实际失败节点。校验期占位保持既有语义。文档壳、head/body、页面级布局与其他骨架构建失败仍整页失败；编辑文档里的普通 container 不因处于 root 就被当成文档骨架。

**固定实现路径：所有组件渲染统一经过根级包装模板。**

1. 在既有组件模板资产源 `internal/templates/components/` 新增 `_nodewrap.jet` 与 `_node_render_failure.jet`，使用现有嵌入与组件 Set 加载入口。逻辑键在根级，与 `heading.jet` 同级。若通用组件所属的实际装配路径需要登记同份资产，在既有装配处复用，开发与嵌入 Set 均须测试；不得复制第二份模板内容。
2. 不新增 `components/nodewrap/` 伪组件目录，不改变组件类型数，也不靠放宽 manifest 断言解决目录数变化。HTML 源码存 `.jet`，不写 Go 常量。
3. 通用与扩展模板中的 `include child.Template child`、`include n.Template n` 等全部改成 `include "_nodewrap" ...`。Go 的根节点与菜单面板 `renderView` 也加载 `_nodewrap`，而不是直接执行实际组件模板；这样不存在绕过包装的第二条根渲染路径。
4. `core.NodeView` 暴露最小渲染错误回调 `OnRenderFailure func(any) string`。它只负责错误控制与诊断，不输出 HTML 或用户文案。catch 值可能是 error 或其他 panic 值，桥接层须转成可包装的 error。
5. 在 `NodeViewOf` 的统一返回边界接入回调，覆盖普通分发、注册扩展、`ViewBuilder` 的提前返回和副本转换。每次绑定准确的 NodeID、Type、Template 与当前 `RenderContext.AllowIncomplete`；不能只改一两个构造函数。
6. 预览回调通过 `logger.Scene("build").With(...)` 记录 `node_id`、`type`、`template`，使用真实签名 `Error(err, msg)`，然后只返回空串。严格模式回调抛出包含当前节点身份及原始错误的异常，让 Jet 返回执行错误。该异常只用于 Jet 模板错误桥接，不在 HTTP handler 中增加 panic 控制流。
7. **嵌套节点身份必须逐层透传。** 内层 catch 的严格异常会被外层 catch 再次捕获；外层回调若用自身 NodeID 重新包装，错误会变成“外层节点 + 内层节点”的叠加，定位失真。回调在包装前先识别“已经携带节点身份的渲染失败”，识别到就**原样重新抛出**，不再附加当前节点。预览模式下识别到该值也同样原样上抛（或按约定记录后继续），不能用占位吞掉严格错误。已用 Jet 内存 Set 实测：朴素双层包装得到 `节点 outer-1 渲染失败: 节点 inner-42 …`，透传规则得到 `节点 inner-42 渲染失败: …`。

包装模板的控制形态：

```jet
{{ try }}{{ include .Template . }}{{ catch e }}{{ .OnRenderFailure(e) }}{{ include "_node_render_failure" . }}{{ end }}
```

严格模式在回调处中止，不执行占位；预览才会进入占位。回调未接线视为装配错误，不允许静默吞错。catch 本身失败不再被当前 try 捕获，沿 Jet 既有错误出口处理。

**本次明确调整：预览与发布共用 try/catch，均付出节点缓冲成本。** 宽容与严格由错误处理语义区分，不再同时要求“捕获并补齐嵌套节点身份”和“发布完全不缓冲”。先保证完整性与定位正确，不因缓冲成本另建一条行为不同的发布渲染链。

`_node_render_failure.jet` 负责安全占位，保留编辑器识别所需的节点 ID、类及标记，并与校验期占位可区分。**组件 Set 执行时 `tpl.Execute(w, nil, root)` 的变量表是 nil，组件模板里没有请求级 `t`**，所以占位文案不能像后台页面那样直接写 `{{t(...)}}`。与现有 `incompleteViewOf` 一致：由 `RenderContext.Text` 在构建期按当前语言取词，作为 `NodeView` 上的占位文本字段传入模板，模板只负责结构与默认转义。内部 err、路径、SQL 或堆栈不得写入 HTML/data 属性。不得调用不存在的 `incompletePlaceholder` 后在 Go 中拼标签。

**验收。**

```bash
go test ./pkg/builder/ -run 'TestRenderIsolation|TestComponentRegistryComplete|TestComponentAssetsConsistent' -v
go test ./internal/templates/ -run 'TestComponentWrapper|TestJetRenderFailureDoesNotCommitPartialSuccess' -v
go test ./public/test/architecture -run TestInternalErrorLeakGate
```

- 实际运行根级坏 heading、container 内坏 heading、cardstack 普通与集合分支、引用块和菜单面板内坏节点；预览占位保留节点身份，兄弟内容完整，不留下失败节点的半截输出。
- 发布同一输入均返回错误，错误包含**实际坏节点 ID**；仅含根 ID、父节点 ID 或模板名不算通过。再测一层嵌套（container 内 cardstack 内坏 heading），断言错误只含最内层坏节点，不叠加外层节点。
- 注入日志收集器，断言被模板 catch 捕获的子节点失败也有正确结构化日志；不能只测试 Go 外层能看到的错误。
- 文档骨架失败仍整页失败；占位不含内部错误原文。
- 在开发与嵌入 Set 上测试正常组件通过包装后仍正常渲染；包装内动态 include 不错误解析到子目录。
- 扫描两套组件资产中的动态递归 include，覆盖变量名和多次同一行出现的情况；验证所有实际递归入口已接包装，而不是只统计固定字符串行数。
- 字段契约测试直接执行实际组件模板，不能经预览包装吞掉错误。

### T11 统一失败出口接线

**基线与口径。** 本轮复核 handler/routers 的直接失败写入集合共 742 次；集合为 `ErrorAuto|ErrorStatusAuto|ErrorWithMessage|ErrorWithData|ErrorInternal|ErrorMsg|ParamError|NotFound`，排除纯读取 `ErrorStatus`。开工重新扫描，记录基线 commit、路径与函数，不把历史数当固定验收线。

本任务归零的是上述**失败响应写入**，不包括合法 JSON 成功出口。数据路由仍返回 JSON；HTML 路由按已有明确标记返回 Jet 错误片段。不得依据 Accept、HX-Request、路径前缀或相邻行猜协议。

`pkg/view/render.go` 已有 `Fail(c, err)` 与 `FailScene(c, scene, err)`，`failure.go` 已有 `FailStatus`。不新增重名函数，优先复用已有能力。

| 原形态 | 处理 |
|---|---|
| `ErrorStatusAuto(c, scene, err)` | `FailScene(c, scene, err)`。 |
| `ErrorAuto(c, status, scene, err)` | `FailStatus(c, status, scene, err)`；核对原始实际状态，而不只看传入参数。 |
| `ErrorWithMessage(c, status, MessageOf(...))` | 传原始错误事实给统一出口；比较状态、文案和是否新增/丢失明细。 |
| `ParamError` / `NotFound` | 找到原有业务 key 与实际状态，以错误事实交 `FailStatus`；无参数形态复用已有默认 key。 |
| `ErrorInternal` | 保持实际 500、归口文案和内部日志，不把内部错误变成对外业务文案。 |
| `ErrorMsg` | 追溯 Msg 的原始错误来源，保留 key、fallback、位置/具名参数；禁止只留 Key 而丢弃其余字段。 |
| `ErrorWithData` | 保留结构化拒绝事实与 data；禁止换成不携带明细的普通错误。 |
| `ErrorStatus(err)` | 纯读取，不改、不计入归零。 |

**实施规则。**

1. 按实际 import 确认 `pageview` / `view` 别名，缺少的逐文件补齐。
2. 文案 key、参数、fallback、状态码和错误数据逐类核对。找不到来源或当前事实契约承载不了时，登记具体阻塞并解决本任务范围内的错误事实传递；不得编造 key、丢字段，也不得留下旧出口后宣布归零完成。若解决需要越过已定边界，中止并说明原因。
3. 原调用传入的是成品中文句（如 `NotFound(c, "请求的资源不存在")`）时，优先登记正式 key；确无 key 才交 `facing.NewText`。禁止把中文直句传给 `facing.New`：它会被当成 key，缺词后统一出口退成归口文案。模块骨架 `pkg/scaffold` 与生成物同步改造。
4. 不在模板/handler 预先取词，不改 `pkg/response` 的既有实现，不为数据路由强加 HTML 标记，不新增兼容双轨。
4. 建立 `METHOD + PATH + 包 + 接收者类型 + 方法` 的路由清单，跟踪路由组、别名、多行注册、包装函数和提前拒绝中间件。文本扫描仅用于候选发现；禁止再把“只看同一行的 h.Method”当作准确路由解析。
5. 只对明确返回界面的路由检查或补齐 HTML 协议标记，数据端点继续明确 JSON。路由声明在鉴权、CSRF、限流等提前拒绝前可识别。

**等价性范围。** 两个 Auto 形态在普通未写出 JSON 请求上可复用已有回落机制；不能由此推导所有 `ErrorWithMessage` / `ErrorMsg` / `ErrorWithData` 都字节等价。先固定状态、文案与 data 契约，再逐类验证。HTML 端点修复 JSON 失败出口是预期协议变化，不作为“行为变化就跳过”的理由。

```bash
go test ./pkg/view/ -run 'TestFailureProtocol|TestDataRouteCannotBecomeHTML|TestFailureWriter' -v
go test ./pkg/response/ -run 'TestErrorAuto|TestBadRequestForPage' -v
go test ./public/test/architecture/ -run TestHandlersUseUnifiedFailureExit -v
go test ./public/test/architecture -run TestInternalErrorLeakGate
```

以上验证共享机制。**实际路由接线另行验收**：在受影响模块的包内路由测试或对应 feature 中测试生产注册链，记录明确测试名与命令；需要真实 PG 时按用例限定，不放入纯扫描的 architecture 包。

- 每个被改动的 HTML 路由必须有路由身份与出口核对记录；每种不同注册链及替换形态均有实际请求覆盖，不能用一条虚构路由代替全部 742 处接线。
- HTML 与数据路由分别覆盖参数错、业务错、401、403，并补内部 500、413 与带拒绝明细的代表性用例。业务状态按该错误真实语义，不强制一律 422。
- 断言状态码、Content-Type、HTML 的 `data-ui-error` 或 JSON 结构、词库文案、参数与 data；HTML 不含内部原文、登录页壳或重定向。失败保留输入，不触发成功动作。
- 静态失败写入集合最终为零，排除 `_test.go` 与纯读取；构建通过。未清零即本任务未完成。

### T4 全量诊断清单

**固定职责。** `core.ValidateNode` 现有实现会递归；复合组件的 `ValidateSelf` 才是当前节点校验。不得逐节点再调用递归入口，不采用“父节点先记一条、子节点再记一条、最后按字符串去重”的方案。

1. 在 core 提供明确的**仅当前节点校验入口** `ValidateNodeSelf(node, ids)`，统一组件查找、局部配置与 actions 检查，不递归 children。复合组件调用其 `ValidateSelf`，叶子组件调用既有叶子校验。现有严格/宽容遍历复用该局部入口，继续保持原有首次错误返回与 incomplete 分类语义。
2. `DiagnosePage(p *Page) []NodeIssue` 放 builder。先取 T1 的规范化副本，按文档深度优先顺序只遍历一次。**整页共用 ID/自定义 ID 检查状态**，同时覆盖不同 root、跨子树的冲突；不能每个节点新建空 map。
3. 每条 issue 定位实际当前节点与 path，结构为 NodeID、NodeType、Path、Severity、Message。不把子节点错误记到合法父节点；先避免重复执行，不依赖错误文案去重。
4. 父配置失败时仍检查可解析的 children；nil 节点、未知类型、settings 与深度上限也要有可定位问题。页面级错误用空 NodeID/NodeType 及 `settings` 等明确 path；达到深度上限记录后停止该越界分支，保证遍历终止。
5. 普通非法配置优先于 incomplete；全量指收集全部问题节点，不承诺穷举单个节点每个独立字段错误。不自动修复，不改变严格发布出口；incomplete 同样阻断发布。

**本轮消费者明确只进日志。** 在 page service 的预览校验与发布编译校验失败路径记录诊断清单，结构化字段包含 node_id、node_type、path、severity、message。不得把内部诊断原文写进 HTTP 响应。本轮不新增“检查”端点、按钮或权限数据；编辑器可点击清单另行任务化，不能把仅有函数写成编辑器已接通。

```bash
go test ./pkg/builder/ -run 'TestDiagnosePage|TestValidateNodeSelf|TestDiagnosticsDoNotMutatePage' -v
go test ./pkg/builder/core/ -run 'TestValidateNodeSelf|TestActionDeclarationsRejectInvalidAfterIncomplete' -v
go test ./internal/module/page/service/ -run TestDiagnosticLogConsumer -v
```

测试必须覆盖：1 incomplete + 2 invalid 得 3 条且顺序稳定；合法 container 内坏 heading 只定位 heading 一条；两个 root 同 ID、不同子树同 ID、自定义 ID 冲突均拒绝；父子同时非法分别定位；nil、未知类型、settings、越界深度；缺省 props 不产生误报；原对象不变；真实消费者产生结构化日志。新测试若实际放入其他合法测试包，在进度中更新准确命令，不运行不存在的测试名充数。

### T5 模板字段契约测试

用**真实 View 类型、实际组件模板、分支夹具**验证字段访问。`core.Lookup` 只保证取得 Component，不保证提供统一 View 构造函数；测试应复用实际视图构造入口，并为所需内容解析器、集合数据、子节点提供明确测试夹具。

- 按模板条件建立覆盖表：每个互斥分支至少一例、每个 range 至少一例非空、嵌套条件覆盖真实可达组合。不能只用“全真”与“全空”。
- 例如 heading 至少覆盖 Highlight 开启、Highlight 关闭且 Segments 非空、两者关闭，以及 Subtitle/CustomID；image 覆盖 lightbox/link/普通图片三个分支。
- 直接执行组件模板，不经 T3 的预览容错包装。任何非预期执行错误都失败，不能只搜一种错误文案后忽略其他错误。
- 不承诺 Go 编译器检查 Jet 字段。不能构造的分支列入明确缺陷台账，不作为完整覆盖通过；不新增豁免使已知失败变绿。

```bash
go test ./pkg/builder/ -run TestComponentTemplateFieldContract -v
```

反向验证优先使用内存 loader：复制代表模板到内存并将**普通分支和互斥分支各一个字段**改成不存在的名字，断言均失败且指向字段。再执行原模板通过。不得为此修改用户正在编辑的源模板；正式测试保留分支覆盖表与反向样例。

### T6 图标库按需加载

`icons.js` 历史体积约 749 KB。消费者包括通用 iconfield 的列表和表单、编辑器组件库按钮、图标控件、workspace 初始化；现有部分读取有 `if (window.WPIcons)` 守卫，缺库主要会静默缺图，不应笼统描述为必然启动异常。

**固定加载契约。**

1. 在公共 UI 的轻量资产中提供独立于重文件存在的 `ensureIcons()`（或同等单一入口）。首次真实需求才注入脚本，所有并发消费者共享一个加载 Promise。不得写成“未加载 WPIcons 时调用 WPIcons.ready()”。
2. 复用并收口 iconfield 现有按需加载能力；通用 UI 与编辑器不能各维护一份重文件请求状态机。
3. 逐一盘点消费者，将初始化、首次打开时缓存 names 的控件、后续重扫都接入 ready 之后；等待期间有占位，失败可见，重试策略明确。拒绝重复请求、重复监听和迟到回调更新已销毁控件。
4. 从 layout 删除无条件同步或 async 的重文件标签。`<script async src="icons.js">` 仍立即请求，不能用于满足首屏零请求。

**场景化验收。**

```bash
go test ./internal/templates/ -run 'Workbench|Icon' -v
```

浏览器验证：不含图标消费者的后台首页重文件请求为 0；编辑器启动若实际要绘制图标，可在该真实需求处请求，不强求编辑器首屏为 0。首次需求只请求一次，并发打开、重复重扫和再次打开不重复请求；已有图标和选择器目录完整；断网有反馈，约定重试成功可恢复；控件销毁后加载完成不回写旧 DOM。保留加载状态与消费者清单，不改图标数据、选择器结构或既有事件契约。

### T7 取词去前缀（重新开启）

将 `. ["t"]` 一类 data 取词调用收敛为执行期 `t`。模板只保留一个取词入口：无参数 `t(key, fallback)`，位置参数 `t(key, fallback, []string{…})`，具名参数 `t(key, fallback, map[string]any{…})`；`tf` / `tn` 一并退役，不再作为独立全局。实施时精确识别模板表达式，不误改 JS 或业务数据。

原有 `tr` / `tf` / `tn` 声明与使用点必须同次迁移，顺序为改使用点再删声明。扫描应用模板、公共模板和真实模板属主，包含公共 pagination/bulk_bar；覆盖嵌套表达式内的调用，不能只搜行首。不改词条、语言回落或请求级注入。

验收：无旧 data 取词形态及已退役 `tr` / `tf` / `tn` 别名引用；真实页面、struct include、深层 include 与多语言并发测试通过；与改造前渲染的代表页面 HTML 逐字节相同（这里明确用渲染产物比较，不是输入 JSON）。复用现有语言隔离用例。实施前先盘点真实形态与全部扫描器，先取前后渲染基线，再机械替换；同步更新只认旧形态的门禁到新形态，保持判据覆盖，不借机放宽。`T8` 仍不执行。

### T8 片段目录归一（不执行）

复合 FS 已按逻辑键合并公共 UI、编辑器与应用模板；同名逻辑键装配报错。`admin/product/list.html` 的 `../partials/badge.html` 可正确命中公共片段，物理目录分散不是已证实缺陷。

不为目录数量搬文件；也不以“190 处改动太多”否决其他有收益方案。业务专用片段不因“归一”机械移入通用 pkg。若将来发现明确复用或属主问题，按职责另定范围，不混进本轮。

### T9 pagination、badge 契约化

本轮只做两个片段：定义明确 props 与模板可调用的构造入口，提供真实 struct 的执行测试。分页窗口与链接、徽标档位和界面文案仍归前端展示，handler/service 不生产 DOM 目标或页面成品句。沿现有模板逻辑键调用，不引 T8 已取消的目录迁移。

**目标继承的范围单列。** 写 form 按现行判据保留自身非空 target/swap；只对确有共同目标的只读查询子树采用 `hx-target:inherited`，不为降低计数机械改所有请求。若无合适只读调用，不制造用例凑计数，在核对记录里说明真实结论。任何扩大到写 form 的判据修改另行说明，不静默放宽门禁。

```bash
go test ./internal/templates/ -run 'Pagination|Badge|ComponentProps|InheritedTarget' -v
bash scripts/check-htmx-api.sh
bash scripts/check-write-attributes.sh
```

验收必须核对**两个片段全部真实调用点**，不只扫描 pagination 的 map 调用；规定的显式 props 形态无遗漏，未引入第二套片段。视觉和结构不变；主动改 HTMX 属性时不要求 HTML 字节一致，而在真实交互中断言请求参数、目标、交换方式与成功/失败行为等价。分页边界、空集、已有筛选查询参数与徽标档位均覆盖。

### T10 写基座、抽屉 URL 与加载态

1. **写基座认领。** 按真实表单盘点 CSRF、响应校验、失败区、迟到响应和成功动作需求；需要者接入 data-write。历史“只有 10 处”不能当事实，开工统计真实标记与消费者。hx-post 是执行属性，不要求归零。
2. **抽屉 URL。** 覆盖本地与远程两类，URL 带足身份与参数；首次访问自动恢复、后退关闭、前进重开、连续切换不串内容。区分“本页打开时 push 的条目”与“直接访问已有抽屉 URL”：前者主动关闭可回退自建条目，后者使用 replaceState 清除抽屉状态，不能盲目 history.back() 离开页面。失效记录有明确提示并恢复列表，迟到远程响应不得重开旧抽屉。
3. **加载态。** 统一一个请求生命周期所有者，CSS 指示器与 aria-busy 是该生命周期的表现，不因名称不同强行删成一个属性。正常、失败、超时、取消、并发和控件移除均正确收尾；明确哪些旧 JS 状态实现被删除，不能只保留四套逻辑改名称。本轮的边界：admin 壳的全局进度条只覆盖加载 `admin.js` 的壳；被认领写请求的 `aria-busy` 由 `write-base` 统一负责。不为了跨壳统一进度条而迁移 `admin.js`/CSS，也不新增第二套进度条。

不改 `WBUI.register(init, dispose)` 的生命周期契约，不引前端框架；现有符合 htmx 4 的事件、防重入与原禁用态保护按语义保留。

```bash
go test ./internal/templates/ -run 'Write|Drawer|Busy|Loading' -v
bash scripts/check-write-attributes.sh
bash scripts/check-htmx-api.sh
```

浏览器行为验收：复制 URL 新标签打开同一抽屉；三轮前进后退；直接 URL 打开后主动关闭不离站；远程参数恢复完整；记录失效；请求失败与迟到响应保留当前输入；全部 loading 状态解除。内存测试记录预热、50 次开关、垃圾回收后的 retained DOM/监听器与堆趋势，不能要求瞬时采样值每次都不上升；确认没有随次数持续增长的存活对象。

## 4. 全局边界与决策

- 不升级 vendored htmx/idiomorph，不改 schema、权限码、系统授权数据或已上线词条 key。
- 不修改 `AGENTS.md`、既有架构判据或 `scripts/check-*.sh` 来迁就实现。行为测试放合法包内或 feature；新增架构判据另行说明，不把本任务所需的 HTTP 行为测试塞进 architecture 纯扫描包。
- 不新增兼容层、旧执行器或双轨路径；不丢弃错误参数、fallback、明细来强行复用出口。
- 不提前取词、不在 Go 中写模板 HTML；不按请求 AddGlobal 导致语言串用。
- 不做组件结果缓存、跨文档动画、iframe 特效预览等额外项目。
- 发布 incomplete 阻断；预览只对未完成与组件渲染异常按约定降级，非法输入不静默通过。
- 保留现有 idiomorph 回调用途；本轮不因内置 morph 存在就删除真实消费者。
- 浏览器基线沿现行产品约定，具体新能力必须特性检测；不得从“Chrome 120+”推导其具备 moveBefore 等更晚出现的能力。
- 后台与组件 Set 目前独立，按职责和失败域保留；扩展名不同不构成“技术上不能共用”的证明，本轮也不据此发起 Set 合并。

这些是本轮确定的范围。遇到语义或边界冲突应记录明确阻塞；不因文档写了“无人值守”就自行放宽规则或假报完成。

## 5. 验证矩阵

| 任务 | 正式验收重点 |
|---|---|
| T1 | 原对象不变、副本隔离、缺键合并、非法类型保留；引用块/槽位/面板入口一致。阶段矩阵 40/5/1 只作为探针证据，正式断言由 T2 的 40/0/6 承担。 |
| T2 | 最终矩阵 40/0/6；清空可预览，非法配置优先；发布拒绝且定位节点。 |
| T3 | 根、子、扩展集合、引用与面板统一隔离；日志包含实际坏节点；发布错误定位与骨架严格。 |
| T11 | 直接失败写入零遗留；共享出口测试与受影响真实路由接线验证分开；状态、文案、明细与类型完整。 |
| T4 | 一次遍历、共享身份状态、节点准确归属、全局冲突不漏；原对象不变、日志消费者真实运行。 |
| T5 | 真实 View 与互斥分支覆盖，直接执行模板，反向字段错误必红。 |
| T6 | 无消费者页面零请求；真实需求一次加载、并发共享；完整渲染、失败反馈与销毁保护。 |
| T7 | 旧取词形态与 `tr` 别名归零；代表页面前后渲染字节一致；扫描门禁同步到新形态。 |
| T8 | 不执行，不能计为实现完成。 |
| T9 | 两个片段全部调用点收敛；类型执行测试与真实交互等价；写属性门禁通过。 |
| T10 | 表单认领、历史恢复、远程竞态、加载态收尾与长会话对象释放。 |

任务中的新增测试名是实现目标，不代表已存在。开工先查测试清单；调整测试所在包或名称时，在进度文件登记准确命令与同等断言。

## 6. 自动化执行协议

### 6.1 开工基线与工作区

1. 先读根规则与范围内局部规则。记录时间、HEAD、分支、完整 `git status --short` 及本次涉及文件的已有差异。
2. **实施代码批次必须在 main。** 若当前不是 main，先记录分支前置阻塞，不自动切分支、merge 或搬移工作区，也不以“原地执行”绕过根规则。文档审阅/修订不冒充代码批次已经开工。
3. 既有改动逐项查明属主，原样保留。不创建基线快照提交，不使用 `git add -A` / `git add .`。本次与既有修改重叠时，精确区分变更块；无法分开则不暂存整个文件冒充本批产物。
4. **不按名字认定文件可删。** 仓库存在正式受版本控制的 `zz_*_test.go`。只有本次创建且内容核实为临时探针的文件才可清理；不删除别人的测试、截图或脚本。探针优先放仓库外临时目录，不改 `.git/info/exclude` 隐藏未知文件。
5. 更新既有 `docs/frontend-taskbook-progress.md`，不覆盖已有记录。记录本批相关测试和门禁的执行前结果，保留完整输出。正常 build 可执行；不以全量 architecture 或全量门禁代替本批基线。

### 6.2 按批实施与证据

1. 复测任务事实与登记的类型/路由集合，数字变化先定位原因，再按真实契约更新证据，不改宽松断言求绿。
2. 按层归属实施本批，统一更新对应正式测试，定向验证，相关包收尾只跑所需范围。
3. 所有验收项完成、`go build ./...` 干净且相关门禁绿后，精确暂存本批变更，检查暂存差异，按批提交。
4. 记录命令、退出码、完整日志位置、关键行为断言、提交 hash 和遗留问题。中文提交说明写清目的与文件；遵循当前环境提交署名要求。不 push、不 merge。
5. 不因回调、状态码、错误明细发生变化就“跳过文件”。先判断是否为本任务预期变化；非预期回归必须修正，未修正则批次未完成。

### 6.3 退出码与扫描规则

每个验收 shell 显式启用 `set -o pipefail`；保留完整输出，不仅保留 tail。需要截取展示时，退出码仍取实际命令。禁止 `命令 || echo FAIL` 掩盖失败。

**`go test -run` 未匹配到任何测试时退出码仍是 0。** 本任务书引用的多数测试目前并不存在，直接跑会得到“通过”的假象。任何验收用例在运行前先确认至少命中一个用例，例如：

```bash
go test ./pkg/builder/ -list 'TestEmptyPropsMatrix'
```

输出必须包含该测试名；否则该验收项记为**未通过（缺测试）**，先按断言实现测试。测试名调整时同步更新命令，不能靠放宽正则掩盖“一个都没跑”。

**零匹配是合法结果，但扫描错误不是。** `grep` / `rg` 返回 0 表示命中、1 表示无命中、其他值表示扫描失败。不得把“预期零命中”的 grep 管道在 pipefail 下直接当成功门禁；也不得使用无条件 `|| true` 吞掉真实错误。

静态失败调用归零可使用一个明确校验路径、读取错误和结果数量的 Python 检查，返回非零表示文件错误或仍有候选。例如：

```bash
python3 - <<'PY'
from pathlib import Path
import re

roots = [Path('internal/module'), Path('internal/routers')]
pattern = re.compile(r'\bresponse\.(?:ErrorAuto|ErrorStatusAuto|ErrorWithMessage|ErrorWithData|ErrorInternal|ErrorMsg|ParamError|NotFound)\s*\(')
remaining = []
for root in roots:
    if not root.is_dir():
        raise SystemExit(f'扫描根不存在：{root}')
    for path in sorted(root.rglob('*.go')):
        if path.name.endswith('_test.go'):
            continue
        if root.name == 'module' and '/inbound/http/' not in path.as_posix():
            continue
        text = path.read_text(encoding='utf-8')
        for match in pattern.finditer(text):
            line = text.count('\n', 0, match.start()) + 1
            remaining.append(f'{path}:{line}: {match.group(0)}')
print('\n'.join(remaining) if remaining else '直接失败写入候选为 0')
raise SystemExit(1 if remaining else 0)
PY
```

该扫描仍只是候选检查：import 别名、注释、间接包装、路由协议由真实代码与测试核对。更换扫描实现时须保留这些语义要求，不能把未扫描变成已通过。

### 6.4 失败、中止与收尾

| 情况 | 处理 |
|---|---|
| 本批编译/测试/门禁回归 | 定位并修复，不跳过文件或削弱断言。 |
| 执行前已红 | 以开工时同一工作区的定向基线为依据记录，不用全局 git stash 移走他人改动后猜归属。影响本批验收的既有失败未解决时，不宣称本批完成。 |
| 缺少基线而归属不明 | 检查精确差异，登记不确定项；不能靠破坏或隐藏既有工作区建立“干净基线”。 |
| 门禁判据与合法目标冲突 | 说明具体判据与目标，作为阻塞提出，不擅改门禁、不记录后继续算通过。 |
| 同一问题多次修复仍失败或需要越界 | 保存已做工作和证据，中止本批；不启动依赖任务。 |

只有全部本轮实施批次完成才报告任务书实施完成；T7 重新开启后必须完成，T8 不执行单独列出。`check-all.sh` 是全仓验收，**仅在用户明确要求该次全仓验收时**执行，不因“收尾”自动运行；未授权时如实记录未执行。不得自行运行 `go test ./...`。

## 7. 关联文档的解释边界

- 本文件写当前实施契约；`frontend-unification.md` 可保留调研推导，但被替代方案必须明确标为历史，不得同时当实施指令。
- `frontend-audit.md` 是历史证据台账，旧行号与计数需要开工复测，不把旧建议覆盖本文件的新方案。
- 本轮已验证的关键事实：原始 46 类型矩阵、JSON 解析再序列化不保留原字节、`ValidateNode` 递归而 `ValidateSelf` 不递归、独立 ids 会漏跨 root 冲突、引用树晚于主页面展开、Jet include 相对逻辑模板路径解析、单纯全真/全空夹具漏互斥分支。
- 技术事实发生变化时先修任务与验收，再改实现；不能将本文件的方案说明当作已经执行过的新证据。
