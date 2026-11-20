# 前端 TypeScript 全量迁移与 Go 契约联动任务书

交给执行者：**一次性交付全站第一方浏览器逻辑的 TypeScript 源码、Go ↔ TS 数据契约、构建链和回归测试。** 不做 `checkJs`/JSDoc 过渡，不把共享控件或后台页面留到以后，不保留手写 JS 回退。下面是同一次交付内部的依赖顺序，不是可以单独宣布完成的批次。

完成后的开发体验：改前端行为只改 `.ts`；改 Go 对外字段只改它的 Go 定义，再生成并检查，遗漏的 TS 调用点会报错。浏览器只加载 JS，Go 服务不运行 TS、Node 或编译器。Jet 继续定义界面，htmx 继续执行普通表单提交，访客整页继续由静态发布产物提供。不迁 Vue，不重写 CSS，不引入插件体系，不借迁移改 HTTP 协议。Go 侧可改对外契约、生成器、资产接线及测试，不把服务端业务搬到 TS。分层以 [AGENTS.md](../AGENTS.md)、[模板规则](../internal/templates/CLAUDE.md) 和 [pkg 规则](../pkg/CLAUDE.md) 为准。

**取舍：全量迁源码，不全量重做功能。** 不以迁移的人工成本为取舍依据，也不以行数减少为验收标准。长期开发收益体现在变更时能通过类型检查定位受影响的调用点、模块职责清楚、跨端契约不用两边手写。Jet 和 `hx-*` 已能表达的列表、分页、表单和局部更新保持原方式，不另写 TS；确实需要脚本的浏览器行为，才统一用 TS 实现。

**历史核验（`d8985512`，不是迁移起点）：** 已有 `assetbuild -check` 和 `workbench-contracts -check`。用 TypeScript 7.0.2 对 38 个非压缩编辑器 JS 文件做 strict 预检时，设置 `rootDirs` 消除了 11 条模块解析诊断；其余诊断混合了缺注解、DOM 收窄、方法集合的 `this` 和真实缺陷，不是业务缺陷计数。实施时另行固定实际迁移起点，不要求先给旧 JS 补注解。

## 一、必须迁哪些代码

按**是否为产品在浏览器执行的第一方代码**划范围，而不是按扩展名或一个静态目录划范围。实施前固定迁移基线的 Git SHA 和发布版产物，列出每个入口的属主、原 JS 来源、逻辑键、加载方式（ESM、经典脚本、内联）、消费者和现有验证；交付时同一份清单必须能反查到 TS 输入或明确的非源码类别。不拿历史文件数或同目录测试文件数当覆盖率。例如，[应用侧的商品目录测试](../internal/templates/static/js/ui/site-catalog.test.cjs#L5-L17)直接执行共享 UI 脚本，验收按实际消费链查覆盖。

| 属主 / 当前入口 | 本次必须交付 |
|---|---|
| [共享 UI](../pkg/view/ui/assets/js/ui/) | 表单写基座、控件、弹层、日期/颜色/选择器、htmx 桥、访客交互等第一方代码全部转 TS。共享包不引用应用宿主。不能只迁应用目录下的 `js/ui`。 |
| [通用编辑器](../pkg/builder/editor/assets/js/editor/) | 状态、画布、结构树、检查器、控件、预览、快捷键等全部转 TS；编辑器可被独立宿主使用，不认识应用端点或业务 DTO。 |
| [应用脚本](../internal/templates/static/js/) | `editor-app`、应用专用 `ui`、`rich-editor`、`automation`、`template`，以及后台、媒体、商品、跟踪等根级脚本全部转 TS。保留现有懒加载和脚本注册时序。 |
| 不在上述三棵 JS 目录里的生产脚本 | 包括[组件增强脚本](../pkg/builder/components/gallery/)、应用组件增强、[工作台画布桥](../internal/module/workbench/inbound/http/scripts/editor_bridge.js)，以及 Jet/Go 字符串、事件属性中实际执行的第一方逻辑。沿模板引用、`go:embed` 和构建期内联入口查漏；编译回原消费方式，不给静态页面平白增加外链请求。 |

**边界：** Trix、htmx、Idiomorph 等原样引入的第三方库不重写，保留许可证；自己写的适配层要迁。[图标目录](../internal/templates/static/js/icons.js)里的 SVG、标签等是数据，不逐条重写；其中第一方查询、过滤、全局 API 等可执行代码由 TS 编写或从 TS 生成，保持 `WPIcons` 和首次使用才加载。Go 生成的数据、Jet 的 `application/json` 数据岛、`hx-*` 的普通声明、站点用户自行配置的脚本，不是本仓手写浏览器程序。测试夹具、Node/CI 工具无需改语言，但要跟随新真源或测试实际 JS 产物；发布目录、备份和用户上传物不参与迁移。

## 二、Go 和 TS 怎样真正联动

**协议由数据的拥有方定义，类型生成是单向的，验证是双向的。** 不维护两份 DTO，不从表结构生成前端模型，也不把所有 Go 包导出给浏览器。

| 边界 | 唯一来源与执行要求 |
|---|---|
| Go → 浏览器 | 对 TS 实际读取的 JSON 响应、工作台 `wb-bootstrap` / `wb-meta` / `wb-schemas` 等数据岛，按**真实序列化输出**生成类型。普通对外 DTO 用锁定版本的 `tygo`；遇到自定义序列化要显式映射并用 Go 输出样本验证。动态 map 里若实际是固定协议，就在拥有方明确该协议，不为整页 Jet 数据造通用 ViewModel。 |
| 浏览器 → Go | 按真实 `METHOD + PATH` 和 binder，把 TS 组装的 JSON 请求体与 Go **请求** DTO 连起来。复用 [write-contracts](../cmd/write-contracts/main.go) 的端点、编码、字段和分支信息；它不是响应类型生成器，也不能只靠字段名推断值类型。原生 form、multipart、query、JSON 分开；即便输入 JSON，输出也可能是 HTML。不要生成万能 fetch 客户端、通用表单 schema 或第二套校验/权限逻辑。 |
| 页面节点 `type → props` | [Go Node](../pkg/builder/core/component.go) 的 `Props` 是 `json.RawMessage`，单跑 tygo 得不到判别联合。用[完整应用注册表](../cmd/workbench-contracts/extensions.go)的组件类型名关联其 Go `PropsSpec()` / 实际 JSON 结构，生成 `NodeOf<K>` 或等价的判别联合，覆盖内建和应用扩展；递归 `children`、可选字段和编辑中未填完的草稿都按实际契约。通用编辑器接受类型参数或窄端口，具体业务组件映射在应用层组装；不能让 `pkg` 反向导入 `internal`。 |
| 运行时数据与纯类型 | 扩展既有 [workbench-contracts](../cmd/workbench-contracts/main.go)，从同一来源输出编译期声明和确实需要的运行时常量。[`paletteSpec` 和 `alignedRepeaters`](../pkg/builder/editor_contract.go) 是浏览器要读取的**值**：生成带值的 TS 模块，由资产工具产出原逻辑键的 JS，不可只换成 `.d.ts`。每个产物只有一个写入者。 |
| 纯前端接口 | `EditorHost`、编辑器状态/方法、控件事件和 DOM 交互由对应 TS 模块定义；`Window` 扩展、第三方 globals 只声明实际存在的 API。此类类型不属于 Go，无需反向生成 Go struct。 |

**先定编辑器的实例类型，再迁方法。** 以[通用实例工厂](../pkg/builder/editor/assets/js/editor/index.js#L26-L79)实际装配的状态和方法为准定义 `EditorInstance`；[应用注入的方法](../internal/templates/static/js/editor-app/index.js#L123-L124)按宿主边界另行约束，不让通用编辑器反向依赖应用。用 `ThisType` 或显式 `this` 参数给各方法组提供一致的类型上下文，并检查 `Object.assign` 的实际装配结果符合实例类型。不靠循环推导、万能索引签名或断言补出并不存在的方法，也不为类型检查改写装配顺序。写错方法名、删掉一个必需方法的装配，两种负例都要被编译器拦住。

**三个容易生成错的地方：**

- [CanvasPageResp](../internal/module/workbench/dto/canvas_resp.go) 的 `Document`、`Meta`、`Schemas` 是供 Jet 嵌入数据岛的字符串；浏览器读取后得到文档、元数据、控件表三个**对象**，不是三个 `string` 字段。类型要取自各自编码前的结构。四种宿主按[实际的 `EditTarget` / `SaveBody`](../internal/module/workbench/inbound/http/canvas_handle.go#L305-L342) 组装，不假定都带版本字段。页面请求用 `draftDocument`，区块请求用 `document`；把这两个字段写反须在类型检查时失败，而不是等浏览器提交后才发现。
- 检查器的 [控件 schema](../pkg/builder/core/controls.go) 只枚举带 `ct` 声明的字段，并非完整 JSON Schema。实测 `core.button` 的控件表没有 `binding`，但 [button.Props](../pkg/builder/components/button/button.go) 确实会编码 `binding.field`。它必须是合法 TS 字段；类型与 props 不匹配必须编译失败。不要把未出现在检查器里的字段一律删掉。
- 区分缺键、`null`、`false`、`0`、空集合以及 PATCH 的“不改”和“清除”。例如 [utils.JSONTime](../pkg/utils/time.go) 输出 Unix **毫秒数字**或 `null`，并非 RFC3339 字符串或 JS `Date`；UUID 等字符串 ID 不转 `Number`，也不凭字段名擅改现有数字协议。`JSON.parse`、`response.json()`、`postMessage` 等外部输入先视为 `unknown`，在消费边界收窄或校验；不能用 `as SomeDTO` 冒充运行时验证。Go 端现有绑定、鉴权和业务校验不因前端类型而删除。

## 三、源码、构建与分发

1. **源码在 embed 目录外，产物留在原位置。** 三个静态属主分别使用 `pkg/view/ui/src/js`、`pkg/builder/editor/src/js`、`internal/templates/src/js` 放 TS；输出回该属主当前的 `assets/js` 或 `static/js`。独立组件、桥接和内联脚本遵循同一规则，保持自己的属主、嵌入键、运行顺序以及取词/配置注入。Jet 负责注入已正确编码的数据，不把业务 JS 改写成 Go 拼串。生成 JS 和发布需要的资源随仓提交，禁止人工编辑。没有第二个 `public/static` 源目录。
2. **类型检查面向真实模块图。** 根 `tsconfig.json` 只纳入所有第一方 TS 输入、生成声明及类型测试，`strict: true`、`noEmit: true`、`allowJs: false`、`exactOptionalPropertyTypes: true`；目标 ES2022，浏览器 ESM 使用 `ESNext`、`moduleResolution: Bundler`。按[复合 FS](../internal/templates/static_embed.go)的逻辑布局配置 `rootDirs`，使 `editor-app` 对 `../editor/core.js` 的导入找到另一个属主的 `.ts`。保留浏览器可解析的 `.js` 导入后缀；`rootDirs` 不会改写输出。用 `tsc --listFilesOnly` 核对覆盖，不把 bundle、vendor 或 `.test.cjs` 当输入。不用 `@ts-nocheck`、`any`（包括 `as any`）、双重断言或空壳声明绕过检查；预期失败的类型测试才用 `@ts-expect-error`。
3. **扩展 [已有的 cmd/assetbuild](../cmd/assetbuild/main.go)，不另起工具。** esbuild 的 Go API 负责转译，官方 `tsc` 负责检查。开发态 `/static/js/editor-app/index.js` 仍是逐模块调试入口，但读的是本次 TS 生成的 JS；release 仍只加载既有 `bundle.min.js` 作为编辑器 ESM 入口。其他脚本保持各自的经典脚本/IIFE、ESM 或内联形态，不把全站塞进编辑器 bundle。[面板请求注册](../internal/templates/workbench/layout.html)仍先于编辑器启动。两种入口是同一份 TS 的两种产物，不是兼容层。esbuild 当前发布目标 ES2020，本次与 TS 一起对齐 ES2022，不引入旧浏览器 polyfill。
4. **一次生成必须完成全链。** Go 契约 → 声明/带值 TS → 模块 JS、独立脚本和 release bundle → 对本次最终字节生成确定性 `.gz`。打包、内联及预压缩不能从工作树读到上次生成的 JS。`-check` 重算但不写，缺失、过期、已删源留下的自有生成物都要报错；不删除非本工具所有的文件。`StaticJSVersion()` 仍取[最终复合 FS 的逻辑键和实际字节](../pkg/builder/editor/version.go)：同样输入可重复构建；仅改类型且 JS 字节不变，不要求缓存失效。不要断言“不开 minify 就逐字节透传源码”。
5. **转译和类型检查不依赖 Node。** 固定 TypeScript、tygo 及 Go 工具版本。开发与 CI 直接调用锁定版本、对应平台的原生 `tsc -p tsconfig.json --noEmit`，固定平台包的校验值，不依赖全局 `tsc`。例如已核验的 Linux x64 版 TypeScript 7.0.2，入口是平台包 `@typescript/typescript-linux-x64` 的 `lib/tsc`，不是依赖 Node 的 npm 启动脚本。验收须在无 Node/npm 的环境中完成一次资产生成和类型检查；[现有浏览器夹具](../internal/module/workbench/inbound/http/editor_host_browser_test.go#L154-L164)和 Node 门禁仍按各自依赖单独运行。干净检出可直接 `go build ./...`，服务启动及 HTTP 请求均不生成、不转译。保留本地 sourcemap 调试；发布包不得嵌入或提供 `.ts`、`.d.ts`、调试 map 或其内联 `sourcesContent`。`.gitignore` 不能作为 embed 隔离措施。
6. **共享 UI 保持经典脚本，不改成 ESM。** 按 [WBUI 基座](../pkg/view/ui/assets/js/ui/_util.js#L9-L49)的实际实现定义一份共享类型声明，区分基座初始化和控件按需注册的能力，不为通过类型检查虚构已加载的全局方法。保持原执行作用域和注册顺序，不对所有入口一律追加 IIFE 或运行时模块包装。[访客发布](../pkg/builder/ui_script.go#L192-L242)仍按页面功能选取并拼接脚本；验收实际内联产物的脚本边界、执行顺序和控件行为，同时覆盖后台局部更新后的控件初始化。

## 四、执行顺序与验收（全部满足才完成）

### 先贯通，再按属主迁移

1. **先跑一个真实跨属主切片，再批量迁。** 可用[媒体 URL 模块](../pkg/builder/editor/assets/js/editor/media-url.js#L1-L28)和[应用入口对它的导入](../internal/templates/static/js/editor-app/index.js#L6-L10)：原生 `tsc` 经 `rootDirs` 找到实际 TS 源，Go esbuild 转译，产物经 `go:embed` 和 `/static` 交给真浏览器。用一个可观察的 TS 改动验证：未重新生成时新鲜度检查失败，生成后开发态分立 ESM 和 release bundle 均体现该变化；试验改动不进入交付。可以隔离做最小验证，不用临时声明伪造跨属主解析，也不留下演示入口或手写 JS 回退。贯通失败先修构建设计，不批量改文件。
2. **按属主收齐再进入下一组。** 推荐顺序：通用编辑器（先定实例类型）→ 应用编辑器和 Go 契约生成 → 共享 UI → 其余应用脚本 → 树外组件增强、画布桥及 Jet/Go 内联脚本。相关入口有直接依赖时一起验，不按固定文件数结算。每组切换后，已迁范围 strict 零诊断、产物对照无未解释差异、该组定向回归通过。分组只是同一次交付的内部顺序，**不交付部分迁移，不维护 JS 与 TS 两份手写实现**。

### 逐文件对照迁前和迁后的产物

- **同选项对拍。** 从固定 Git 基线读取旧 JS，按入口清单配对新 TS。对可独立转译的文件，用同一锁版 esbuild 的 `Transform` 重算，统一目标、输出形态、压缩选项和逻辑 `Sourcefile`，对照时关闭 sourcemap，只按源语言使用相应 loader。比较生成 JS 的实际字节，不比源码后缀，也不把历史 JS 复制回仓库。
- **相同与不同分别判定。** 字节相同证明该输出没变，不证明依赖解析、加载顺序、内联拼接或完整 bundle 没变。字节不同先审 diff，记录属于构建输出差异还是可观察行为变化；不得把差异一律当成预期修复。涉及行为变化，或仅凭 diff 无法确认等价时，先补针对真实消费路径的回归：应等价的用同一输入对照结果；有意修正的写明理由并证明旧版失败、新版通过。保留有副作用的运行时导入，不把它误改成 `import type`。
- **不能一对一也必须有证据。** 内联脚本抽离、文件拆并、产物组装等在对应的最终产物和实际入口验证。报告按逻辑键列出字节相同项、已归因差异和替代验证；缺少映射、仍未解释或无验证的差异不能通过。迁完后的常规门禁检查 TS 与当前产物，不需要长期取旧提交作比较。

### 最终验收

检查作者代码的门禁改读 TS（如实际字段来源的检查），检查发布行为的门禁继续测 JS/HTTP；两者都不能删。不为旧字符串断言而改写业务。`node --check` 只用于 JS 产物；让[写对象检查器](../scripts/write-object-keys.js)及其测试明确读取哪种输入，证明改错字段仍会被拦，不能因扫描器跳过 `.ts` 而变绿。

| 验收项 | 必须提供的证据 |
|---|---|
| 完整性与严格检查 | 生产第一方可执行代码均有 TS 来源；新加一份手写生产 JS 或在 Jet/Go 中重新引入业务脚本，覆盖门禁要失败。所有范围内 TS 在一次 strict 检查下为零诊断。新增字段拼错、组件 `type/props` 配错、JSON 请求体用错宿主的负例应被拦截；不得靠宽类型“全绿”。 |
| 跨端双向验证 | **Go → TS**：用实际 DTO 经 `pkg/jsonx` 编码的样本验证 TS 消费端（至少含工作台数据岛、组件 `binding`、可选与空值）。**TS → Go**：让真实 TS 构造函数产出的请求经过实际 binder/DTO，断言具体字段和值，不能只断言 200。覆盖页面、区块、内容模板、实例四种保存形态；非编辑器用[访客商品目录](../pkg/view/ui/assets/js/ui/site-catalog.js)验证一条完整链：TS 组装筛选 query，Go 实际解码并按公开 DTO 输出，TS 保留商品 ID 原值、按现有金额单位显示零价。抽改一个 Go 对外字段，未生成时契约检查必须红；重新生成后，旧 TS 调用点或契约测试仍须红，直到消费者同步。 |
| 构建、缓存与环境 | 干净检出一次生成即能通过两类 `-check`，再生成零差异。故意改 TS **可观察行为**但不生成、删一个产物、留下废弃产物，各自令门禁失败；gzip 解压的内容必须等于同次原资产。分别验证开发 ESM 的真实导入和 release 单 bundle、经典脚本全局注册顺序、按需内联以及发布不泄露源码。 |
| 运行性能 | TS 类型在构建时擦除，迁移本身不承诺提速，也不能据此认定无回归。以迁移前已打包的发布版为基线，在相同页面、浏览器、网络及缓存条件下比较首开请求数、gzip 传输字节（含带内联脚本的 HTML）和工作台就绪耗时；不得增加无关脚本加载或产生可复现的首开退化。另行纳入的交互优化须单独对比该操作前后的请求数和耗时，并验证行为无回归。 |
| 编辑器与全站行为 | 真 Chrome 验证四种宿主、桌面/平板/手机；分别显式跑开发入口与 release 入口，不能只测模板默认回退。预设拖放、撤销、保存/冲突、预览不写、渲染整页与局部错误按实际路径验证。迁移前已能重现[预设识别](../pkg/builder/editor/assets/js/editor/methods/canvas.js)调用时报 `ReferenceError`：补回归并接对现有宿主，禁止用虚假的全局声明盖住。还要覆盖共享控件、富文本/媒体、邮件与自动化编辑器、后台普通表单/上传，以及访客静态页组件增强；不能只凭工作台夹具宣告全站完成。 |

例如，浏览器已持有完整草稿时，[工作台结构树](../internal/module/workbench/inbound/http/inspector_handle.go#L55-L73)的选中和过滤可以评估在本地完成，减少往返。这属于改变交互请求路径的优化，不是本次 TS 迁移的必做项，也不据此删除现有端点。

**交接命令**（仓库根目录；`NATIVE_TSC` 指向按第三节配置的已校验原生可执行文件）：

```sh
"$NATIVE_TSC" -p tsconfig.json --noEmit
go run ./cmd/workbench-contracts -check
go run ./cmd/write-contracts -check
bash scripts/check-assets-fresh.sh
go build ./...
go test ./internal/templates -run '^TestWorkbenchEditorEntrySupportsDevAndRelease$' -count=1
go test ./pkg/middleware -run '^TestPrecompressedStatic' -count=1
GOWP_EDITOR_BROWSER=1 go test ./internal/module/workbench/inbound/http -run '^TestEditorHostBrowserFixture$' -count=1 -v
```

把新增检查接入[已有 CI](../.github/workflows/go-test.yml)和[检查入口](../scripts/check-all.sh)。当前浏览器夹具使用真实 Chrome 和宿主桩：四宿主 × 三视口已能通过，但模板未给 `editorEntry` 时只测默认 bundle。本次须让夹具显式覆盖两种入口，报告各入口的 `EDITOR-BROWSER-OK` 和实际加载 URL；真实 binder/DTO 联动另外测试，不能用宿主桩代替。CI 显式提供 Chrome 和浏览器驱动（支持 `GOWP_CHROME`、`GOWP_PUPPETEER_MODULE`），不依赖某台开发机的绝对路径。缺工具、数据服务或出现 `SKIP` 不算该项通过。按受影响域补跑现有定向行为测试及表单门禁，不以全仓扫描代替跨端测试。交接只报同一份完整结果：迁移基线与范围、逐文件产物对照及例外验证、契约和资产来源、负例如何失败、两种构建及浏览器结果、仍未验证的项；有阻断就明确报阻断。
