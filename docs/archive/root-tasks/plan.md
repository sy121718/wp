# 组件视觉与操作精修计划

## 目标

以真实编辑器操作为验收主线，逐组件检查并修复 go_wp 的视觉、内容编辑、响应式、键盘/触摸、保存重开和发布一致性。当前提交 66ff49138 是本轮继续工作的保存点；后续每个逻辑批次单独验证、审查、提交。

## 不变量

- 不回滚、不覆盖其他会话改动；直接在 main 上工作。
- 一个组件由一个代理负责，最多四个并行代理；共享逻辑只允许一个属主修改。
- 先红色行为测试，再最小实现，再真实浏览器验收，再生成资产。
- 真实组件页面必须验证 DOM、Computed Style、操作后状态、保存重开和发布产物。
- 不恢复 CSS class/id 双轨；不新增组件级几何双权威；媒体统一走媒体库入口。
- 当前用户 dirty 页面只读观察，所有破坏性操作使用隔离 fixture 或新建测试文档。

## 阶段顺序

### 阶段 1：媒体与轮播

- [x] image：灯箱关闭、fill、clickAction=none、三端 source/fit/lazy。
- [x] imagecarousel：step 位移、非整除尾页、隐藏页焦点、focusout 语义。
- [x] slider：多卡末页、双向 loop、focus/autoplay、触摸与键盘。
- [x] infoboxcarousel：共享 slider 行为、四种卡片模式、内容和发布回归。
- [x] gallery：灯箱 dialog/焦点闭环、多选排序/删除/撤销。

### 阶段 2：内容与文章

- [x] articlepicker：已选标题回填代次、搜索乱序、连续增删排序和重开。
- [x] articlelist：ShowExcerpt、分类字符长度、四种呈现与三端静态发布。
- [ ] articlelist：非默认发布 URL 与超过 5000 条手选的跨模块契约，待确认（属跨模块契约，需产品口径）。
- [x] table：画布编辑、首次撤销、表头位置、边框/渐变、列内容可读性、窄屏滚动和发布隔离。
- [x] countdown：UTC 秒/毫秒输入、到期、正常父级窄屏换行和无 JS 降级；重复初始化仅为未证实可达的候选。
- [ ] article category：保存、清空、长分类、集合过滤和重建（分类数据来自内容模块 contract，需先确认空分类与多分类的取舍）。

### 阶段 3：流程与结构

- [x] workflow：请求级 HTMX 成功关联、默认所属节点定位、面板编辑/历史/保存重开与静态发布；提交 4cb3b7a17。
- [ ] workflow 后续：正式可达的 afterSwap 新规则重挂载专项（需要真实点击新增规则后确认增强脚本重新识别新 DOM；当前平台约定由 `WBUI.scan` + `MutationObserver` 承担，缺一条端到端证据）。
- [x] tabs/accordion：原生键盘和焦点、嵌套样式隔离、窄容器可读性及保存发布；提交 4cb3b7a17。
- [x] globalref/layoutSlot：模板导航、多槽位消息、降级点击区、重建与多实例隔离；提交 4cb3b7a17。
- [x] container/card/form/faq：Chromium 三端真实交互、历史、保存重开和静态发布；提交 bf642a45e。container 未发现确证生产缺陷，仅补专属回归。
- [x] languages：双语言真实产物 GET 200、当前态、三端与保存发布；提交 6bffa49fe，生产零修改。

### 阶段 4：公共能力与剩余组件

- [x] radius：三端 + 部分空角契约落地（`ResponsiveRadius`，空角补 0）；提交 `5607419b7`。
- [x] heading/button/icon/divider/spacer/shapedivider/counter/progress/rating/loader/marquee/socialbuttons/video：三视口视觉/操作矩阵；提交 `f5aec8f73`、`5aec999f9`、`a166bd444`、`f34683954`、`9ea94d990`、`ed41a5828`、`88e6d1de9`、`d15a867e8`。
- [x] text/list：长内容、编辑、键盘、链接和三端；提交 b39b4e0d1、470d4b2dc。
- [x] quote/badge/breadcrumb：长内容、编辑、键盘、链接和三端；提交 `2bd418f52`、`0c6a506ab`、`9ea94d990`。
- [x] 独立 infobox：内容、图标/媒体、整卡与正文链接、长文本、三端及 static 包含块；提交 d38bbd76f。
- [ ] 业务扩展 nav/cardstack/product/productCard/productList/productSelector/addToCart/cartIcon/checkoutForm/orderList/userForms/searchResults：逐组件核验真实上下文、内容与交互、保存重开及静态发布；既有共享消费者测试只作回归证据。
- [ ] 全局媒体单一来源、工具条/选中框、边界、资产和发布收口。

## 每个组件的验收

1. 1440、768、375 三视口。
2. 鼠标；适用时滚轮/触摸；键盘焦点与快捷键。
3. 编辑态 DOM、Computed Style、网络请求和错误状态。
4. 保存、刷新/重开、撤销/重做。
5. 发布 HTML/资源/实际链接与编辑态一致。
6. 组件定向测试、go build ./...、相关资产检查、git diff --check。

## 当前批次

阶段 1 至 4 已完成。第五批按域提交：列表 470d4b2dc、语言 6bffa49fe、信息框 d38bbd76f、正文与共享富文本 b39b4e0d1。第五批已验收 Chromium 1440/768/375 的内容边界、原生交互、编辑历史、隔离保存重开和正式静态产物回读；语言组件生产零修改。下一批只读审计 heading、button、quote、breadcrumb，先建立真实编译与浏览器证据，再按确证缺陷规划实施。文章发布链接、超量手选、Radius 和空 override/reset 口径仍待确认。

层归属：articlepicker 归前端检查器；articlelist 的构建属性与数据投影归构建组件，Jet/CSS/增强脚本归前端；table/countdown 的视图、交互及展示样式归组件前端。业务查询与发布 URL 的来源沿现有 contract，跨模块改动先报告真实契约与最小范围。

## 第三批层归属与验收

- workflow：运行时归前端增强器；write-base 仅扩展成功事件的原始 owner 与请求 ctx，保留既有 detail/派发策略及 accepted、非迟到判据。请求级关联取代全局单槽；双表单乱序、同表单多规则、once、失败/取消/非法响应不得误执行。面板先按现状验收，新增缺陷先报告。
- tabs：仅组件 CSS 归属收紧，限定当前实例 nav、label、radio 和 panel；保留零 JS 原生 radio。真实嵌套 AST 编译，横竖父子组合、颜色/对齐隔离、键盘/焦点、三端操作与保存发布。
- accordion：仅组件 CSS 归属收紧，限定直系 item/head/body/chevron/hover/borderless；保留原生 details。父开子关箭头、父子独立样式、混合 borderless、OneOpen、键盘/触摸与保存发布。
- globalref/layoutSlot：宿主解码结构模板引用导航；桥接点击/右键携带降级事实，错误槽位保留引用类型。正常/空/失效块及模板三端面板、真实模板导航、双实例覆盖隔离。空 override/reset 语义不改。
- 每域只改独占文件及专属测试；共享 bundle、generated assets 与 golden 由主代理统一生成或核对。禁止覆盖并行工作，不触 8080 dirty 页，不重做已完成几何。

## 窄容器与移动面板补充验收

- tabs：组件实际可用宽度不足时自动横排，宽度足够时保留作者的 vertical；正常单层 375px 不变。仅组件 CSS 与专属测试修改，保留原生 radio、键盘行为和父子样式隔离。先用真实编译嵌套用例复现正文过窄，再验证单层/嵌套与三视口的导航、正文、输入框可读性、保存和静态发布。
- 画布工具条：可见属性面板实际覆盖 iframe 且剩余区域不足完整工具条时隐藏唯一工具条并取消进行中的手势；面板关闭后恢复。只改前端几何 chrome 与专属测试，不改 iframe 尺寸、文档或几何事务。先记录真实 DOM rect、交叠和控件命中红测，再验证 375/768/1440 面板开关、工具条恢复、控件点击与 iframe 尺寸不变。
- 两域由原属主独占实施，SOURCE/TEST 冻结后由主代理统一生成资产、独审和定向验收；不重复已完成的历史几何批次。

## 第四批实施与验收

已批准预算 100–140 分钟；四个原属主独占各自组件，主代理规划、统一生成资产、独立验收和精确提交。基线 45c60dcd0；不操作 8080 未保存页面，不运行全量测试。原组件范围不修改共享几何；后续获批的保存校验恢复仅按下文追加契约执行，不改变移动、缩放算法与边界阈值。

### 层归属与改动范围

- form：结构化检查器属于前端，修改 structured.ts 的 form 分支及专属测试，table 分支不动；form.css 统一 number/date/tel/url 的文本输入外观，保留原生类型功能，range/checkbox/radio 不套文本框规则。
- card：card.jet/card.css 属于组件前端；图片与内容列分组，内容列内标题、正文、按钮纵向排列。支持的 h2–h5 共享明确的标题样式；长词、按钮完整换行，横排各入口使用一致的媒体与内容边界，窄容器保持可读。
- faq：faq.css 属于组件前端，问题与答案完整换行且保留箭头；faq.go 的组件构建校验对纯空白问题按既有必填规则报错。富文本空答案口径暂缓，不改 accordion/共享布局/SEO。
- container：先正式编译验证父子 image/slides 背景、overlay、attachment、flex/grid 与 drawer。仅背景串层确证时允许 container.css 组件作用域修复及同包测试；没有证据不改生产，新增其它缺陷先报告。

### 表单选项契约

- options 始终为对象数组，每行独立编辑 value 与 label；只改标签不得改变提交值、默认值或条件引用。
- 修改提交值时，在同一笔提交内同步匹配的默认值及 showIfField 指向本字段、showIfValue 等于旧值的条件；拒绝重复提交值，不静默合并。
- 删除仍被默认值或条件引用的选项时提示并拒绝该笔删除，保留原文档；先显式调整引用再删除。至少保留一个选项。
- 连续操作读取当前文档；迟到面板事件不得修改新的文档或选择。每次用户操作一次撤销，无效操作不产生历史。

### 任务与验收

- [x] form：先复现对象损坏红测，再集中实现对象编辑与输入样式；验证标签修改、值修改、引用迁移、受引用删除拒绝、增删排序、连续操作与失效面板。
- [x] card：先复现 compact 375 内容裁切、长词裁切和语义标题样式红测；验证默认、宽容器、紧凑及显式横排、无图和长内容的边界与按钮命中。
- [x] faq：先复现合法长串溢出与纯空白问题红测；验证正常富文本、多开、50 条、原生 Tab/Enter/Space/鼠标与适用触摸。
- [x] container：先补真实编译与三端浏览器证据，再按确证结果最小修复；drawer 核验打开、关闭、Escape、遮罩、焦点恢复。
- [x] 四域分别完成 1440/768/375 的 DOM/ComputedStyle 与截图实读，隔离编辑器操作、撤销重做、保存重开及 CompileModePublish → ArtifactStore → PublicationStore → ActiveArtifact 静态回读，网络与控制台错误硬断言。
- [x] 原属主报告 SOURCE/TEST_FROZEN 后，主代理串行 assetbuild、相关 golden、定向包与浏览器验证、go build ./...、pnpm typecheck、资产和相关门禁；独审后按文件精确提交，文档另提交。

## 第四批追加：共享保存校验恢复

用户已批准完整修补范围，追加预算 60–90 分钟；不重做移动、缩放或边界系统。

### 层归属与契约

- host.fetchPreview 属于前端宿主请求出口：保留 HTTP status 与精确请求文档身份，不解析错误文案，不新增第二条请求包装链。
- geometry-journal 属于编辑器状态：逐笔 undo/redo 与可编译检查点分离。临时不可编译的历史保留，不直接标记为 valid；最新完整候选从最后可靠 anchor 执行现有完整三端校验。
- geometry-inspector 属于前端测量与校验：保留当前端拒绝、继承端规范化及作者显式值冲突规则；验证证明必须绑定 generation、文档与当前端，迟到结果不得放行保存。
- 普通单步 Boundary 保留既有拒绝与后继重放；跨临时无效区间无法定位责任的 Boundary 保留输入、阻止保存并明确提示。网络、5xx 及非内容错误不得当作内容无效略过，允许后续重试。
- 历史容量、undo/redo、rebase、rollback、规范化、并发 flush、文档替换、设备切换和保存/发布须保持一致；修改不得丢失输入或逐笔历史。

### 实施与验收

- [x] 共享属主先补失败回归，集中修改 journal、inspector、host 与专属测试；新增文件或共享端口改动先报告。
- [x] FAQ 原属主保留新增→填完整问题及富文本答案→逐笔 undo/redo→保存重开→静态发布的真实全链，不用删除条目绕过错误。
- [x] 覆盖多段无效/有效编辑、undo 回无效态阻止保存、redo 恢复、迟到 422/200、网络与 5xx 重试、并发 flush、rebase/rollback、普通及跨区间 Boundary。
- [x] 主代理统一资产生成，独立审查并跑定向 Node、宿主、类型、构建、资产与浏览器回归；保留明确未覆盖项后精确提交。

## 共享恢复自动回归与验收边界

- `GOWP_REQUIRE_NODE=1 go test ./pkg/builder/editor -count=1` 自动执行日志与检查器 30 项源码回归；CI 缺 Node 直接失败，本地缺 Node 明确跳过。
- `GOWP_FORM_OPTIONS_BROWSER=1 GOWP_REQUIRE_NODE=1 go test ./pkg/builder/editor -run '^TestFormOptionsRealBrowser$' -count=1 -v` 显式执行表单对象选项浏览器测试；可通过 `GOWP_PUPPETEER_MODULE` 与 `GOWP_CHROME` 指定依赖。CI 独立安装固定版本 Puppeteer 并解析 Chrome 路径，不依赖开发机路径。
- 共享恢复的 inspector 专属测试使用真实 TS/hooks/API，DOM 与编译响应为受控桩；FAQ 正式浏览器链另外验证新增完整答案、无效撤销阻保存、有效重做恢复、保存重开与三端 ActiveArtifact 静态回读。
- CI 依赖安装、Chrome 下载及云端 Actions 尚未实际运行；Firefox/WebKit、实体触屏、读屏与线上公开域名回读尚未覆盖。

## 第五批实施与验收

已批准完整方案及 150–220 分钟预算。四组件各由一个属主实施；主代理统一资产、独审、验收与精确提交。不操作 8080 未保存页面，不重做既有几何，不运行全量测试。

### 层归属与契约

- list：组件 CSS 与构建属性归组件层。图标与文字作为整体左、中、右对齐，彼此相邻；合法长串完整换行。非空链接配空白文本按不完整输入报错，不补示例文案；空列表仍合法。
- infobox：Jet/CSS 属组件前端。根结构不得产生嵌套链接；保留整卡导航能力和作者正文内链，各自鼠标、键盘、触摸可达，禁止删除正文链接掩盖问题。长标题、正文与按钮完整换行，不缩字号、不裁切。
- text：组件 CSS 与必要的本组件表格结构归前端。长 URL 与连续字符完整换行；长表局部横滚、短表无额外横滚，pre 保持已有局部滚动。双击与编辑文本命令打开并聚焦现有富文本内容面板，保留 HTML，不扩成 DIV 纯文本覆盖；桥接与宿主消息核验 origin/source、锁与文档归属，不创建第二套保存链。
- languages：先补真实双语言发布 GET 200、当前态、保存重开与三端操作证据。生产修复范围默认为零，新缺陷先报告；不使用假目标页代替正式产物。

### 任务与验证

- [x] list：长串、三种样式、整条对齐、空链接校验红绿；真实编辑增删、逐笔撤销重做、保存重开与静态发布。现有面板没有排序入口，未新增或宣称排序验收；提交 470d4b2dc。
- [x] infobox：嵌套链接结构与长内容红绿；整卡/独立按钮/正文链接正反对照、初始命中、焦点与完整保存发布链；提交 d38bbd76f。
- [x] text：长 URL、长短表与 pre 正反对照；双击/菜单入口聚焦富文本面板，保留链接、图片、表格与段落，编辑历史及保存发布一致；提交 b39b4e0d1。
- [x] languages：使用正式语言上下文、发布存储与目标产物；三端真实语言链接 GET 200、当前项不误导航、保存重开；提交 6bffa49fe。
- [x] 每域 1440/768/375，DOM/Range/ComputedStyle、键鼠及适用触摸、截图实读、网络与控制台硬断言；证据限 Chromium 与隔离夹具。
- [x] 源码与测试冻结后主代理串行 assetbuild、相关 golden、定向测试、构建、类型、资产门禁和独审；代码按逻辑批次提交，文档另提交。

## 第五批追加：复杂正文可视化编辑

用户已选择表格内部可视化编辑与结构保真，追加预计 80–130 分钟，沿用 polish-text 原属主。复用现有 SRE/Trix 附件、原生 dialog 和工作台保存链，不新增源码模式或第二套编辑器。

- 层归属：SRE 的 table.ts/index.ts/image.ts/dialog.ts 与 globals.d.ts 归共享前端富文本；workbench/layout.html 只加载同一入口；controls/text.ts 只接 hydrate/serialize 与现有 snapshot/set/refresh。static/css/rich-editor.css 是现有富文本样式源，仅增加表格对话框三端布局与焦点样式。
- 表格以受控真实 table HTML 为唯一模型，不再按纯字符串 rows 重建；保留 caption、thead/tbody/tfoot、th/td、单元格内链接和图片属性。可视化修改单元格及行列时保留未修改结构；不保留旧 payload 双轨，原调用方与测试同步更新。
- 通过同一 hydrate/documentHTML API 接入工作台与普通表单；初始化不写 AST 或历史，作者修改才经现有提交链。图片 src/alt/width/height 保真，媒体选择沿用媒体库唯一入口；不得扩大共享净化器或引入任意 HTML 执行。
- 写范围：internal/templates/src/js/rich-editor/{table,index,image,dialog}.ts、internal/templates/src/js/globals.d.ts、internal/templates/workbench/layout.html、internal/templates/static/css/rich-editor.css、pkg/builder/editor/src/js/editor/methods/controls/text.ts，以及原正文专属 Go/CJS 与新增 SRE 专属测试。live-preview.ts 不改。其它新增范围先报告。
- 验收：仅打开面板原 HTML 逐字不变且 history 为零；修改旁段与单元格后 caption/表头/链接/图片 alt/pre 保留；取消不写、每笔撤销重做、迟到面板不写、保存重开、三端静态发布 GET 编译增量为零。共享 SRE 普通表单装载/提交也须回归，网络与控制台错误保持硬断言。
- 手机菜单测试必须等待布局稳定并验证真实命中，不用旧坐标点击被侧栏覆盖区域；不得通过放宽焦点或网络断言掩盖失败。
- [x] 先真实红测，再集中实现；源码冻结后由主代理统一生成资产、独审和定向验收。普通表单完整三端与最新工作台完整三端均通过；提交 b39b4e0d1。

## 第五批追加：信息框 static 包含块

用户已批准最小共享修复，追加预计 20–35 分钟，由 polish-infobox 原属主集中实施。

- 层归属：core/css_whitelist.go 与 component_css.go 只扩展组件样式声明契约；登记 contain，统一声明校验仅接受精确值 layout，保留原有结构注入检查。拒绝 size、inline-size、paint、strict、content、组合值、var() 与 !important；不新增作者控件，不改 geometry 或 transform。
- whole 信息框以低特异度规则设置 contain: layout；保留作者 position/z-index 和根 padding，建立 overlay 包含块。不启用 size/paint containment，不用裁切掩盖越界。明确其建立 stacking context 和 absolute/fixed 后代包含块的语义。
- 验收：共享声明 layout 正例与非目标值/注入反例；1440/768/375 的 default/static/absolute/fixed/sticky 作者定位保持，static 主链接贴合根 padding box，卡内 padding 可点、卡外不命中；对照 auto 尺寸、长文本、正文链接/summary、焦点环。普通 block 与 flex/grid item 分别验证邻接遮挡顺序，不以 computed z-index 代替实际层叠证明。
- 写范围：pkg/builder/core/css_whitelist.go、component_css.go、component_css_guard_test.go，以及原信息框组件与专属浏览器测试范围；其它共享范围先报告。源码冻结后由主代理统一资产、独审、定向验收和精确提交。

## 第五批验收边界

- 正文普通表单复用正式 partial、Trix 与 SRE；验证三端取消和未编辑提交逐字保留、旁文与单元格编辑、行列操作、caption/thead/tbody/tfoot、合法链接、图片尺寸和代码语言往返。
- 最新工作台完整三端验证初始化历史为零、内容面板入口、逐笔历史、保存重开及 ArtifactStore → PublicationStore → ActiveArtifact；静态 GET 不重新编译。普通表单与工作台网络、控制台错误集合为空。
- 保存数据使用隔离内存夹具；未覆盖生产 PG 持久化、Firefox/WebKit、读屏、物理触屏、系统剪贴板和真实外部资源服务。装载重试耗尽专项为真实 TS 加可控定时器 VM，不等同真实网络故障验证。

## 第六批只读范围

- heading、button、quote、breadcrumb 各由一个属主审计；不改生产、已有测试或资产，只保留专属 tmp 证据。
- 使用正式 ParsePage → Compile → RenderDocument，覆盖 Preview/Publish 与 1440/768/375；核对长内容、语义标签、链接、焦点、适用鼠标/键盘/触摸及实际截图。
- 仅报告有输入、DOM/ComputedStyle/Range 与源码因果的确证问题；未运行的编辑保存或发布存储链明确标为未验。主代理汇总最小范围与估时后再批准实施。

## 第六批完整实施

已批准范围：heading 三项、button 两项、quote 与 breadcrumb 各一项，共 2 项 P1、5 项 P2。四个原属主并行，完整预算 3–5 小时；主代理只规划、验收、串行生成资产、独审与精确提交。

### 层归属与写范围

- heading：前端组件 heading.css 修九宫格选择器、节点可变样式作用域及普通/副标题/动画长词边界；配套 heading_css_test.go、组件专属 browser 测试与 workbench heading_polish_browser_test.go、fixtures/heading_polish_browser.cjs。不改共享编译器和几何。
- button：前端 button.css 修根与文本 flex 子项长词边界；共享构建期 jetview.go 修 Node.Hidden 跨断点最终可见性，hidden_node_test.go 补真实级联对照；配套组件测试及 workbench button_polish_browser_test.go、fixtures/button_polish_browser.cjs。不改 CSSBuckets 通用顺序或动作语义。
- quote：前端 quote.css 修正文、作者长词完整断行，保留 pre/table 独立语义；组件测试与 workbench quote_polish_browser_test.go、fixtures/quote_polish_browser.cjs。Source 无 Author 的语义保持。
- breadcrumb：前端 breadcrumb.css 修 item/link/text 固有宽度与长词断行；组件测试与 workbench breadcrumb_polish_browser_test.go、fixtures/breadcrumb_polish_browser.cjs。当前项导航与 JSON-LD 语义保持。
- 四域互不覆盖；主代理独占 tasks 文档、生成资产与受影响 golden。额外生产文件先报告并确认范围。

### 实施与验收

- [x] 各域先将只读复现改为可重复红测，集中完成生产修改后统一补齐测试；保留红测失败原因与最终通过证据。
- [x] heading：九位置短/长主副标题不重叠；同页不同配置互不污染；正常/高亮/words 动画长词完整可读；显式 lineClamp 仍裁切。
- [x] button：hidden 与 desktop/tablet/mobile 满宽组合均隐藏、零 rect、不命中、不进 Tab；visible 对照仍正常。普通中文、图标及200字符长词在父内容区完整可读。
- [x] quote/breadcrumb：合法上限长词在1440/768/375内完整换行，无页面横滚；正常中文、链接焦点、query/hash 与富文本原生操作保持。不用 overflow:hidden 掩盖。
- [x] 四域均使用正式 ParsePage → Compile Preview/Publish → RenderDocument；三端 DOM/Range/ComputedStyle、原生键鼠及适用合成触摸、实际截图读取，网络与控制台错误硬断言。
- [x] 正式工作台字段编辑、一次操作一次历史、undo/redo、save-reopen；ArtifactStore → PublicationStore → ActiveArtifact 静态 GET 回读且零重新编译。沿用隔离夹具，明确非生产 PG、非其它浏览器或物理触屏证据。
- [x] 源码测试冻结后主代理统一 assetbuild、受影响 golden、go build ./...、类型检查、相关包/定向 browser、资产一致性、diff 检查、独立审查与图谱更新；四域分别提交，文档单独提交。

### 不扩展范围

不改旧几何系统，不操作8080未保存页面，不重跑全量；不新增出处产品语义、共享SEO策略、标题默认字号或 Radius 契约。新增确证缺陷先报告，避免顺手扩大。

### 结果

- 提交：heading `f5aec8f73`、button `5aec999f9`、quote `2bd418f52`、breadcrumb `0c6a506ab`；文档单独提交。
- 生产改动：heading.css 九宫格后代选择器 + 节点作用域变量 + 长词边界；button.css 长词/图标 + jetview.go `Node.Hidden` 输出 `display:none !important`；quote.css 与 breadcrumb.css 长词边界，均未用 overflow:hidden 掩盖。
- 真实设备验收：heading PASS 37.55s、button 47.87s、quote 17.67s、breadcrumb 9.84s；四域 device 实宽 1096/768/375、外壳 1440；每端字段编辑 history+1、undo/redo、save-reopen、ArtifactStore→PublicationStore→ActiveArtifact 静态 GET `X-Compile-Delta: 0`、console/network 空。
- 门禁：`go build ./...`、`pnpm typecheck`、四组件 + builder 定向测试、资产 253 一致、`git diff --check` 全部通过；`code-review-graph update` 0 files。
- 未覆盖：生产 PG 与真实业务 service 持久化、其它浏览器、物理触屏、暗色/200% 缩放；breadcrumb 的 JSON-LD 差异仍待定。

## 暂缓决策

- articlelist 真实发布 URL：先建立非默认 URLPath 的隔离数据，依据实际 GET 决定契约。
- articlelist 超过 5000 条手选：先确定按 ID 定向读取的业务口径。
- Radius：先写契约测试，明确空角继承/补齐语义后再改模型。

## 阶段 4 批 0/1：三端圆角契约与计数/跑马灯

批准范围：批 0（共享 Radius 三端契约 + container 回归）与批 1（counter、marquee）。

### 层归属

- `pkg/builder/core/base.go`：构建期共享样式契约（RadiusProps/ResponsiveRadius、CompileAdvanced 落桶），不含业务语义。
- `pkg/builder/core/component_css.go`：编译期 CSS 守卫，校验 @property descriptor 形态。
- `pkg/builder/components/{container,counter,marquee}`：组件自身样式、模板与 props。
- `pkg/builder/editor`（inspector.go + src 检查器控件）：编辑器接线与提交路径，不承载业务规则。
- `internal/module/workbench/inbound/{http,fixtures}`：验收夹具，不参与生产。

### 结果

- 提交 `5607419b7`（三端圆角契约 + 检查器提交路径）、`a166bd444`（counter + marquee）。
- 圆角形状：`ResponsiveRadius{Desktop,Tablet,Mobile}`，空端不出声明、空角补 0；迁移核查 pages / page_revisions 的 advanced.radius 0 条，故不做一次性迁移。
- counter：@property 三条 descriptor 补分号并在编译期拦截同类错误；去掉 `animation-timeline: view()`（duration 不掌控进度）；标签移入根元素；整数模式非整数入参改为可行动校验错误；根 flex-wrap。
- marquee：单份内容轨道的位移改为 -100%，循环点不再跳半屏。
- 同批修掉两处历史语义缺陷：同值提交不再压空历史；按设备隐藏先压快照再改文档。
- 验收：counter 三端真实鼠标（每笔 history+1、undo/redo、save-reopen、发布 `X-Compile-Delta: 0`、插值 0/600/1200/1800/2400、duration 3000ms 且非 ViewTimeline、手机隐藏后根与标签同时零盒）；radius 三端四角与发布 computed 差异；marquee 接缝；前端控件 46 文件 266 用例；资产 253 项一致。
- 已知红（非本批引入，HEAD 上同样红）：`TestComponentTokenFallbackConsistency`、`TestComponentI18nDeclarations`、`TestPerfQuantScopedCSSGrowth`、`TestPerfQuantNoResidualMergeableRules`，来自第批 table/text，留待收口。
  - 后续已收口：table/text 两条由 `b89fa4377` 转绿（滚动区 aria-label 走 `tablelabel` 词条、主色兜底统一 `#2563eb`）；`TestPerfQuantNoResidualMergeableRules` 由 `a82d6aa72` 转绿；只剩 `TestPerfQuantScopedCSSGrowth`（16 实例多 900 字节 vs 阈值 400）。
## 阶段 4 批 2：基础组件第二批

批准范围：video、divider + badge、socialbuttons、progress / loader / rating / icon 四域并行；主代理只规划、串行生成资产与 golden、独审与逐域提交。

### 层归属

- `pkg/builder/components/{video,divider,badge,socialbuttons,progress,loader,rating,icon}`：组件自身样式、props、模板与就地校验，不含业务聚合。
- `pkg/builder/testdata/golden/*`：构建期产物字节基线，只由主代理在源码冻结后统一重生成。
- `public/schema/tables/sys_i18n.sql`：词条终态快照；新增 key 由主代理统一落，组件属主只报 key 与译文。
- `internal/module/workbench/inbound/{http,fixtures}`：真实浏览器验收夹具，不参与生产。

### 结果

- 提交：video `f34683954`、divider+badge `9ea94d990`、socialbuttons `ed41a5828`、progress/loader/rating/icon `88e6d1de9`、词条 `e1a2597ac`、门禁台账 `22784080c`。
- video：根改 grid 容器、frame 自建包含块（作者选正常流时 `position:static` 不再把定位基准甩到外层祖先）；删私有 Radius，圆角只由 Advanced 输出；`core.IsSafeURL` 拦 `javascript:`/`data:`；shorts/live/embed/youtu.be 与 vimeo 常见路径归一到播放器地址；`Controls` 改 `*bool` 缺省 true；iframe 补 `referrerpolicy` 与 sandbox（不含 `allow-forms`/`allow-top-navigation`）；取词改短 key `videoembed`。
- divider：对齐用双类提升特异度且只占自动边，作者外边距在任意断点都吃不掉 `margin-left:auto`；宽度为空且非居中时兜底 50%；嵌入区 `min-width:0` + `anywhere`；`Inset` 补 `ct:"group"` —— 嵌套字段此前被 `ParseControls` 整块跳过，编辑器嵌入功能不可达、Translatable 拿不到 maxlen。
- badge：去 `nowrap`，改 `max-width:100%` + `anywhere`；移除 `role="status"`，静态文案不再触发读屏 live region。
- socialbuttons：平台白名单改 23 个品牌色集合（此前 14 个平台构建期 422）；无图标平台用官方大小写首字母兜底；品牌色钩子从 `aria-label` 改 `[data-platform]`；空 URL 出 `span role="img"` 而不是 `href=""`；根 `flex-wrap`；圆角接 `--sky-radius-md`；删 `sky-social-{{ .V.Color }}` 死类。
- progress/loader/rating/icon：轨道改 `var(--sky-c-surface-alt, rgba(0,0,0,0.05))` + 轨道 `min-width:40%`；rating 半星阈值 `frac >= 0.5`；loader size 百分比按 32px 基准换算并夹 8–512px；loader aria 走 `loaderlabel` 构建期取词；icon 删 `& svg` 后代死规则。
- 词条：新增 `videoembed`（Video/视频）与 `loaderlabel`（Loading/加载中），退役 `site.component.video.title`（source_file 指向已不存在的模板）。

### 验收

- 浏览器（真实工作台 → 真实键鼠 → 1096/768/375 → 保存重开 → 发布静态回读 `X-Compile-Delta: 0`）：video `PASS 9.52s`、divider+badge `PASS 16.88s`、progress 4.23s / loader 4.88s / rating 4.47s / icon 4.40s，均由主代理在冻结树上独立复跑。
- 关键断言：video 三端 frame 与根同宽（1440/768/375）、单角 8px 其余为 0、4 次 422 命中危险协议与非媒体链接；divider 平板作者 44px 外边距下 `ml=345.61`、右缘 768；badge 50 字文案 375 端封顶容器宽并折行；progress 长标签下轨道占比 40%；rating 4.2 输出 4 满 + 1 空；loader `50%→16px`；icon 尺寸只剩一条根规则。
- 门禁：`go build ./...`、`pnpm typecheck`、八组件定向测试、`go test ./pkg/builder`（除存量红外全绿）、`scripts/check-assets-fresh.sh` 253 项一致、`check-i18n-keys-seeded.sh` 0 未 seed、`check-write-attributes.sh`、`check-shell-migration.sh`、`check-no-internal-error-leak.sh`、`check-controller-i18n-literals.sh`、`git diff --check`。
- golden 重生成只影响 divider.css、socialbuttons.{css,html}、video.{css,html} 五个文件，与源码改动一一对应。

### 已知红（均非本批引入）

- `pkg/builder`：`TestComponentTokenFallbackConsistency`、`TestComponentI18nDeclarations`（table/text）、`TestPerfQuantScopedCSSGrowth`、`TestPerfQuantNoResidualMergeableRules`。
- `public/test/architecture`：`TestControllerHandlersStayOrchestrationOnly`（article_search_handle.go 8 条语句）、`TestControllerHandlerStatementCeilingDrops`（canvas_handle.go 23→28）、`TestDTOFileNamesAreReqOrResp`（mail/dto/mail_template_views.go）、`TestJSONImportBoundary`（14 处，均已存在于 HEAD）。本批把社交校验测试改用 `pkg/jsonx`，把该门禁从 15 处降到 14 处。

### 待实施

- `--sky-c-surface-alt` 有 6 个组件消费者、全仓无产出方：progress 等只能吃兜底值。补产出方需要真实暗色调色板（当前文档模型只有单一配色，站点产物也没有暗色主题块），不在本批加半成品。
- `pkg/builder/jetview.go:156` 以 `tpl.Execute(w, nil, root)` 渲染组件模板，VarMap 为空：组件模板拿不到 `t`，构建期取词只能走 `ApplyI18n` + 模板中文兜底。要让组件模板直接用 `t`，需改共享渲染入口。
- video 的 `Controls` 为 `*bool`：历史文档无该字段时构建侧默认开控件，而检查器复选框读不到值会显示未勾选；改动该字段后即自愈，未另加迁移。

## 阶段 4 公共收口：作用域 CSS 合并（PERF-016）

### 层归属

- `pkg/builder/core/scope_merge.go`：构建期共享编译步骤，只做同族规则合并，不引入新语义。
- `pkg/builder/testdata/golden/*`：由主代理在源码冻结后统一重生成。

### 结果

- `b89fa4377`：table/text 滚动区 aria-label 走 `tablelabel` 词条，`--sky-c-primary` 兜底统一 `#2563eb`；两条存量红转绿。
- `a82d6aa72`：`mergeScopeSiblings` 由「只合并相邻」改为「并进首次出现的那条」。16 个同配置实例的按钮 CSS 由 11713 字节降到 2578 字节，作用域规则 54→9，`TestPerfQuantNoResidualMergeableRules` 转绿。
- `d1233032e`：修掉合并组的丢规则缺陷 —— 同族规则后面再次出现且不安全时，旧代码用新组覆盖旧组，最终只按新组重写规则文本，先前并入的选择器整条从 CSS 消失。信息框标题回落成 `h3` 的 1.17em（18.72px vs 18.4px）、整卡主链接真实坐标命中失败，都是这一个根因。改为「组只建一次，被挡回的候选原样输出」，并新增「组内选择器不丢失」与映射守恒两处用例。
- 安全判据收敛为：跨过的规则与本条共享节点作用域、或是一条不含节点作用域的全局规则时不合并。按特异度/属性交集推断的启发式全部删除（`:where()` 记 0 特异度这类边界靠推断容易错，直接不做判断更稳）。

### 验收

- `go build ./...`、`go test ./pkg/builder/core`、`go test ./pkg/builder`（除 `TestPerfQuantScopedCSSGrowth`）、`scripts/check-assets-fresh.sh` 253 项、`git diff --check` 全绿。
- 真实浏览器复跑：信息框 `ok 52.95s`、标签页 + 卡片 + 计数器 `ok 84.13s`（`:has` 面板切换、三端键鼠触摸、保存重开、发布回读 `X-Compile-Delta: 0`）。信息框夹具是这次缺陷的现场，修复前稳定失败、修复后稳定通过。

### 待实施

- `TestPerfQuantScopedCSSGrowth` 当时仍红（现已由「阶段 4 公共收口：PERF-016 共享类」解决，见下）。

## 阶段 4 批 3：形变分隔线与间隔

### 层归属

- `pkg/builder/components/{shapedivider,spacer}`：组件样式、props、模板与就地校验。
- `internal/module/workbench/inbound/{http,fixtures}`：真实浏览器验收夹具，不参与生产。
- `pkg/builder/core/shapes.go` 只读取证，未改；`editor/**`、`public/schema/**`、golden 未动。

### 结果（d15a867e8）

- shapedivider 漂移接缝：`core/shapes.go:59-63` 的 drift pad 只在左侧外扩 720（路径 x=-720..1440），关键帧却向 -60 位移，动画走到负端时背景层右缘退到 1380，露出 60 宽静态竖带。关键帧改 `translateX(60px)`，三端实测右缘 1500/800/391，不再有缝。
- spacer 空高度不可选中：桌面高度为空时根元素 0×0，`editor_bridge.ts:309-313` 的 click 走 `closest('[data-sky-id]')` 点不中，基线里点击落到相邻 divider。改为按端输出画布专属命中区 `&:where([data-sky-id]){min-height:28px}`，该端有高度时复位 `min-height:0`；`:where()` 把特异性压到与几何规则同级，作者 `Advanced.MinHeight` 仍后写覆盖。发布产物没有 `data-sky-id`，空高度仍是 0。
- 死代码：`shapedivider.go:27-31` 与 `spacer.go:11-15` 的 `Height` 结构未被 `Props` 引用、全仓零消费者（schema 与检查器由 `Props` 反射生成），两处删除。
- 取证为非缺陷：flip 作用在 `& svg`、drift 作用在 `path.sd-l2/.sd-l3`，不互相覆盖；reduced-motion 由主题全局 CSS 停；`layers=1` 时 `ColorBack` 只被 `i>0` 读取，不产生多余元素；viewBox/拉伸/横溢与 375 继承均符合现有设计。

### 验收

- 主代理在冻结树上独立复跑：`PASS 23.45s`。三端（1440/768/375）高度与继承、空高度命中 28px、drift 接缝、`paths=1 fill-opacity=0`、flip 与 drift 共存、每笔字段编辑 `undoStack+1`、保存重开逐字一致、发布三端 `X-Compile-Delta=0` 且 `data-sky-id=0`、reduced-motion 生效、console/network 空。
- 门禁：`go build ./...`、`go test ./pkg/builder/components/...`、`pnpm typecheck`、资产 253 项一致、`git diff --check`；`pkg/builder` 只剩 `TestPerfQuantScopedCSSGrowth`。

### 待实施

- 响应式写入器的空值语义（`pkg/builder/editor/src/js/editor/methods/controls/responsive.ts:35-43`）：清空某端会删键，编译期 `MergePropsDefaults` 再补回该端默认值，因此「清空」等于「恢复该端默认」，不是「继承上一个断点」。夹具实测 divider 桌面写 140 后平板渲染 90（默认值）。当前检查器对尺寸字段没有「继承自何处」的提示，用户看不出这个差别。改它会波及全部响应式字段（间距、圆角、宽高、位置），需要先定产品语义，未动。
- `height:0px` / `auto` / `min-content` 这类显式零高度仍是 0×0、画布不可命中，本批只处理了空串。
- 形变分隔线的 curve/slope/tilt/triangle/round 与 `ColorBack` 为空时的透明度分支只有单测覆盖，未做三端浏览器断言。

## 阶段 4 公共收口：PERF-016 共享类（27aa49b9f）

### 层归属

- `pkg/builder/core/shared_classes.go`：构建期 CSS/HTML 后处理，属共享渲染基础设施；不碰组件、检查器与运行时文档渲染。
- `pkg/builder/builder.go`：编译出口接线（组装完 CSS 后、`verifyAnimationRefs` 前）。
- `pkg/builder/reveal_test.go` 与 golden：验证与夹具，不参与生产。

### 结果

- `core.ShareScopeRuleLists(css, html)`：扫描括号深度找出所有普通样式规则，只对「已经是选择器列表、每项以 `.sky-c-<id>` 开头、整体只出现一次作用域、后缀完全一致」的规则折叠成 `.sky-s-<hash>`（FNV-1a 64 位内容哈希，冲突按黄金比例递推），并在对应节点根的 class 上补该类。多作用域选择器（嵌套组件）、单选择器规则、at-rule 外壳（`@layer`/`@media`/`@keyframes`/`@property`）一律跳过。
- 折叠发生在 `mergeScopeSiblings` 之后：成员本来就共用同一份声明与同一个位置，换成一个类不改变声明先后；特异性仍是一个类。选择器区间两端的空白（换行、缩进）原样保留，golden 排版不变。
- 共享类前缀 `sky-s-` 与节点作用域 `sky-c-` 分离：编辑器里 `classList.find(c => c.startsWith("sky-c-"))`（`geometry-inspector.ts:109`、`geometry-canvas.ts:1553` 等）不会把共享类误认成节点 id。
- `reveal_test.go` 的覆盖断言改为「共享类出现在两个节点根上」，实例数量不再等于规则条数。

### 验收

- PERF-016 夹具：16 个同配置按钮 CSS 2578 → 1681 字节，1→16 实例的增量从 900 字节降到 3 字节；`TestPerfQuantScopedCSSGrowth`、`TestPerfQuantNoResidualMergeableRules`（残留可合并组 0）、`TestPerfQuantMultiComponentScenarios`（四种场景可合并组 0）全绿。
- `go test ./pkg/builder/core ./pkg/builder ./pkg/builder/components/...` 全绿；golden 重生成 24 个文件（tabs/divider/card/infobox/list/text/video/gallery/slider/socialbuttons/accordion/marquee），`TestJetViewByteEquivalent` 通过。
- 真实浏览器回归（`EXIT=0`）：容器、标签页、卡片、计数器、信息框、形变分隔线与间隔、媒体组、圆角、分隔线与徽章，覆盖三端键鼠触摸、逐笔历史、保存重开、发布回读。
- `go build ./...`、资产 253 项一致、`git diff --check` 全绿。

### 待实施

- 折叠只处理「同族规则列表」。同一节点内互不相同的声明仍各占一条规则；用共享类进一步压重复需要按「声明集」聚类，收益取决于页面重复度，未做。
- 共享类名进 golden，改名或改声明排序都会让类名变化：这是内容寻址的预期行为，不是不稳定。


## 阶段 4 语义收口：三端缺失 = 继承（62c5758ad）

### 结论

- 三端值（{desktop,tablet,mobile}）的**缺失端表示继承上一档**，编译期不再用组件默认值回填；默认值只在**整块缺失**时注入（设计预设）。
- 由此两种状态彻底分开：从未设置 → 组件设计预设（如形变分隔线 120/90/64）；显式覆盖某端 → 该端声明；清空该端 → 回到继承。
- 修复前检查器显示的是继承值（`buildSizeField` 用 `effective()` 在客户端算），画布却按默认值渲染，两者互相矛盾（桌面 140、平板界面显示 140、画布 90）。

### 层归属

- `pkg/builder/core/defaults.go`：默认值合并属构建期共享逻辑；只加「三端对象不回填缺失端」一条判据，其余深合并行为不变。
- 测试与夹具：`pkg/builder/core/defaults_test.go`、`internal/module/workbench/inbound/{http,fixtures}`，不参与生产。

### 实现

- `mergeMissingKeys` 命中三端对象时，只对**已写出的端**继续递归补内部缺键（如 `padding.desktop` 缺 right/bottom），不再新增缺失端；判据是「对象键全部落在 desktop/tablet/mobile 内」。
- 编辑器无需改动：`writeResponsive` 清空即删键，与新语义一致（该文件里的注释原本就是这么写的，只是编译期在回填）。

### 验收

- 单测：整块缺失补三端默认；只写桌面端不回填窄端；已写端内部仍补缺角；显式空串同样算已写端。
- 真实浏览器（`TestEditorResponsiveInheritBrowser`，PASS 6.01s）：未写 height 时 120/90/64（且不落盘）→ 桌面写 140 → 平板/手机渲染 140 → 平板显式 60 → 清空回 140 → undo 回 60 / redo 回 140 → 保存重开逐字一致 → 发布三端均为 140，静态 GET `X-Compile-Delta: 0`，产物中无 `height: 90px`/`height: 64px` 回填。
- 回归：`go build ./...`、`pkg/builder`（golden 未变）、`pkg/builder/components/...`、资产 253 项、`git diff --check`；workbench 全部浏览器夹具见下一节的统一验收。

### 待实施

- 已完成：检查器继承提示说出「从哪一端继承」，见本文档「检查器继承提示写出来源端」节。
- 数值字段（列数等）没有空串哨兵，清空同样是删键 → 继承；已由同一判据覆盖，但检查器的数字控件还没有继承态视觉。

## 阶段 4 语义收口：共享类折叠正确性与夹具稳定性（46eb34226、de3dd1696、1252759db）

### 结论

- 共享类折叠必须按**作用域集合**分族，不能只按「后缀 + 声明」：同一份声明在不同断点覆盖的成员可能不同，按声明合并会把窄端的类共享给集合外的节点，后写规则覆盖先写规则。
- 共享类挂到节点根后，选择器里的作用域退化成「任意后代」。同一后缀出现在祖先与后代两个节点上时，两者的规则会互相命中对方子树，折叠又会打乱文档顺序决定的先后；因此同后缀节点互为祖先时不折叠。
- 容器图层的显隐规则只作用于自己的直接子元素（`& > .sky-bg-layer-*`）：容器可嵌套，后代选择器会让父容器「该端继承桌面」把子容器显式的「无背景」顶成显示。
- 「网络空闲」不是画布的稳定性判据：编辑器有长连接与轮询，`waitForNetworkIdle` 在空闲页面上也可能等不到。等待只能以几何闸门与 `__wb` 状态为准，网络空闲最多做几秒的顺手等待。

### 层归属

- `pkg/builder/core/shared_classes.go`：构建期 CSS/HTML 后处理，与上一节同一文件，本次只加正确性判据（分族键、祖先闸门）。
- `pkg/builder/components/container/container.css`：组件自身样式；图层是容器根的直接子元素，属容器契约。
- `internal/module/workbench/inbound/fixtures/*.cjs`：验收资产，不参与生产。

### 实现

- 分族键：`suffix \x00 声明体 \x00 成员 id 有序集合`。
- 祖先闸门：`nodeParents` 栈扫描标签（跳过注释、忽略 void 元素），HTML 结构异常即整体放弃折叠；`descendantSuffix` 只认「以空格起头且首字符不是 `> + ~`」的后缀，空后缀/子代/复合/伪类只命中节点根自身，不受祖先链限制（滚动显现的折叠保留）。
- 回归用例：跨断点成员集合泄漏、祖先-后代泄漏各一条。
- 夹具：24 个夹具的 `waitForNetworkIdle` 统一改成最多 3s 并吞掉超时；`breadcrumb`/`languages` 的 launch 改用 `GOWP_CHROME` 或 `/usr/bin/google-chrome`（`puppeteer-core` 没有 `executablePath()`）；`heading` 的设备切换按目标状态有界重试。

### 验收

- 容器夹具：768 端 `reverseinner` 显式「无背景」不再被继承的桌面层顶成显示；375 端 `outer` 不再两层同时 `display:block`。
- `go test ./pkg/builder/core ./pkg/builder ./pkg/builder/components/...` 全绿；golden 24 个文件只有 `sky-s-*` 类名变化（内容寻址），`TestJetViewByteEquivalent` 通过。
- 全量 workbench 浏览器回归 `GOWP_EDITOR_BROWSER=1 go test ./internal/module/workbench/inbound/http -count=1 -timeout 30m`：**0 失败，909.296s**（此前 888s / 3 红）。
- `go build ./...`、`pnpm typecheck`、资产 253 项一致、`git diff --check` 全绿。

### 待实施

- 夹具里的 puppeteer 解析仍各写一份默认路径；要收敛成一个 `fixtures/puppeteer.cjs` 解析器，一次改完所有夹具。
- 折叠仍只处理「同一节点内共用同一份声明」的重复，同节点内互不相同的声明各占一条规则（见上节待实施）。

## 组件取词走模板 t 与次级表面令牌

### 结论

- 组件模板能拿到请求级 `t`：`pkg/builder/jetview.go:150` 的 `renderView` 以 `vars.Set("t", ctx.Text)` 执行 `_nodewrap`，覆盖根节点、集合项与菜单面板三条渲染路径，没有第二条绕过取词的执行点。缺词、无取词器、`ctx` 为 nil 三种情况都由 `RenderContext.Text` 统一退回兜底文案。
- 组件文案只写 `t("key", "中文兜底")`，Go 侧不再持有界面成品句。loader / table / text / video 已迁完，`View` 上的 `AriaText`、`AriaLabel`、`Title` 与对应 `ApplyI18n` 已删。
- 次级表面令牌不再缺失：`--sky-c-surface-muted` 与 `--sky-c-surface-alt` 由表面色掺入文字色派生（96/4、94/6）。只在两端都是 `#hex`（含三位短写）时产出；其他写法不产出，让组件自带的 `var(--x, 兜底)` 接手——不把浏览器支持不明的表达式写进产物。
- 判据三条：组件模板里除 `t()` 兜底文案外不得出现中文、key 必须是 ≤15 字符 ASCII（`TestComponentTextGoesThroughTemplateT`）；注入点唯一（`TestRenderViewInjectsTemplateText`）；译文真的进产物（`TestCompileComponentTextUsesI18nKey` 断言 `loaderlabel` 被请求且出现在产物）。

### 层归属

- `pkg/builder/jetview.go`、`pkg/builder/builder.go`：构建期渲染基础设施，负责注入请求级取词函数。
- `pkg/builder/components/{loader,table,text,video}/*.jet`：界面文案归模板；同目录 Go 只交业务事实。
- `pkg/builder/theme_settings.go`：主题令牌产出，纯派生计算。
- `public/schema/tables/sys_i18n.sql`：词条来源标注（`remark` 列指向真实取词位置）。

### 实现

- `renderView(set, ctx, root, w)`：签名加 `ctx`，两处调用点（`panelRenderer`、`Compile`）随之传入。
- 模板改写：`aria-label="{{ t("loaderlabel", "加载中") }}"`；table 无标题时 `{{ else }}{{ t("tablelabel", "表格") }}{{ end }}`；video `title="{{ t("videoembed", "视频") }}"`；text 富文本表格共用 `tablelabel`。
- `themeVars` 增加 `surfaceShade(surface, text, pct)` 与 `parseHexColor`（只认 `#rgb`/`#rrggbb`），整数截断是确定行为。
- 词条 `remark`：loaderlabel/tablelabel 从 `*.go` 改指 `*.jet`，schema 与开发库同步。

### 验收

- `go build ./...` 干净；`go test ./pkg/builder ./pkg/builder/core ./pkg/builder/components/...` 全绿（组件 37 包）。
- golden `TestJetViewByteEquivalent` 字节未变：测试里取词器为空，兜底文案与原字符串一致。
- `bash scripts/check-i18n-keys-seeded.sh`：被引用但未 seed 的 key 0 条；`bash scripts/check-assets-fresh.sh`：253 个资产一致。

### 待实施

- 已完成：扩展侧界面文案迁到模板 `t`，详见下节「站内扩展取词迁到模板 t」；仍余 carticon 的 12 条 `site.fragment.*` 点分 key。

## 站内扩展取词迁到模板 t（addtocart / carticon / checkoutform）

### 结论

- 三个站内扩展的界面文案全部改走模板 `t("短key", "中文兜底")`：加购按钮、数量框无障碍名、规格提示、无脚本提示、不可购买提示；购物车图标文字、加载态、降级提示、无脚本提示；结算表单返回、优惠码、提交、降级、无脚本与三个分组标题。
- Go 侧不再持有这些界面成品句：`addtocart` 与 `checkoutform` 的 `ApplyI18n` 整体删除；`carticon` 只保留 12 条 `site.fragment.cart.*` / `site.fragment.stock.*`——它们与运行期购物车片段、订单/用户模块共用同一批词条，改名属独立批次。
- 作者可覆盖的文字语义不变：`label` / `submitLabel` 在 Go 侧只交作者填的值（可能为空），为空时模板落词条兜底；作者文本仍由内容翻译链路（`Translatable`）负责，不走界面词条。
- 词库一次到位：4 个点分 key 改名（`qtyaria` / `addcartunavail` / `cartloading` / `cartnotice`），3 个无消费者 key 退役（`addToCart.notice.noProject`、`notice.noVariant`、`cartIcon.viewCart`），新增 13 个短 key；`remark` 从 `internal/builder/components/*` 改指 `internal/builder/extensions/*`，与真实取词位置一致。

### 层归属

- `internal/builder/extensions/{addtocart,carticon,checkoutform}/*.jet`：界面文案与中文兜底。
- 同目录 `jet.go`：只交状态事实（`Unavailable` 布尔、`Groups`、`Rows`），不再取词、不再持有成品句。
- `public/schema/tables/sys_i18n.sql` 与开发库：词条终态（终端用户可见文案的唯一来源）。

### 实现

- carticon：`View.Notice string` → `Unavailable bool`，删 `LoadingText`；`cart_icon.jet` 三处标签写成 `{{ if .V.Label }}…{{ else }}{{ t("cartlabel", "购物车") }}{{ end }}`，降级提示走 `cartnotice`，`site_cart.jet` 的加载态与无脚本提示走 `cartloading` / `cartnoscript`；`effectiveLabel` 只回作者填的值。
- addtocart：`UnavailableText` → `Unavailable bool`，删 `QtyAria` / `VariantAria` 与整个 `ApplyI18n`；模板用 `addcartbtn` / `qtyaria` / `variantaria` / `cartnoscript` / `addcartunavail`。
- checkoutform：删 `BackLabel`、`Coupon` 结构与 `ApplyI18n`，`Notice` → `Unavailable bool`；`GroupView` 增 `TitleKey`（`grpcontact` / `grpshipping` / `grpbilling`），模板写 `{{ t(g.TitleKey, g.Title) }}`；`SubmitLabel` 为空时落 `checkoutsubmit`。
- 判据：`pkg/builder/components_i18n_test.go` 的台账从单态收紧为两种成立状态——模板还有未走 `t` 的中文，或 `ApplyI18n` 只剩 `site.fragment.*` 共享词条（`applyI18nSharedOnly` + `TestApplyI18nSharedOnlyRecognizesFragmentKeys` 守住这条口子，出现组件自有 key 即判双轨）。

### 验收

- `go build ./...` 干净；`go test ./internal/builder/extensions/... ./internal/builder/... ./pkg/builder` 全绿（builder 2.745s，含 checkoutform 端到端渲染）。
- 新增三份模板级测试（`carticon_text_test.go` / `addtocart_text_test.go` / `checkoutform_text_test.go`）：断言译文真的进 HTML、作者填了文字时不再取界面词条、无译文时落中文兜底。
- `checkoutnojs` 首次 16 字符被 key 形状门禁拦下后改短——判据按预期生效。
- `check-i18n-keys-seeded.sh` 未 seed 0 条；`check-assets-fresh.sh` 253 一致；`check-write-attributes.sh` 380 模板通过；`git diff --check` 干净；golden `TestJetViewByteEquivalent` 字节未变（兜底文案与原字符串一致，未重生成）。

### 待实施

- carticon 的 12 条 `site.fragment.cart.*` / `site.fragment.stock.*` 仍是点分 key，消费方包括 `internal/templates/fragments/site_cart_checkout.html`、`internal/module/order/enums`、`internal/builder/extensions/userforms/labels.go`（95 处）、`product/i18n.go`、`searchresults/i18n.go`；改名要连词库行与实际取词点一起迁，属独立批次。台账 `extensionsPendingI18n` 只剩 carticon 一条。
- 本批只改文案来源，未跑三端浏览器回归；改动等价于把兜底字符串从 Go 挪进模板，golden 与模板级测试共同证明输出字节不变。





## 检查器继承提示写出来源端

### 结论

- 三端尺寸字段显示继承值时，不再只说「继承值」：字段标题行直接标「继承自平板」，`title` 给「继承自平板：60px」，并写 `data-inherited-from` 供夹具与后续样式使用。作者能立刻知道该切回哪一端修改，而不是先在三个设备间试探。
- 语义与取值同源：`effective()` 拆成 `effectiveWithSource()`（返回值与来源端）+ `effective()` 薄包装，继承链仍是「本端 → 上一档 → 桌面」，没有第二套判定。

### 层归属

- `pkg/builder/editor/src/js/editor/geometry.ts`：三端继承取值与来源端（纯函数，可单测）。
- `pkg/builder/editor/src/js/editor/methods/controls/responsive.ts`：尺寸控件的提示渲染；标签文案复用既有 `DEVICE_LABEL`。
- `pkg/builder/editor/assets/css/editor.css`：`.wb-inherit-note` 弱色小字，靠 `margin-left:auto` 落在标签行右侧；`.wb-margin-side > input.is-inherited` 给继承角弱色斜体与占位符。
- `pkg/builder/editor/src/js/editor/methods/controls/corners.ts`：三端圆角逐角算来源端（`cornerSource`），空角占位符显示继承值、`title` 标来源端。间距控件复用 `buildSizeField`，已随之获得同一提示。
- 生成产物（`assets/js/**`、`bundle.min.js`）由 `go run ./cmd/assetbuild` 重新生成，源仍是 TS。

### 验收

- `node --test pkg/builder/editor/geometry.test.cjs`：新增「继承值带来源端」四例（手机继承平板、手机继承桌面、本端有值不算继承、空对象与字符串旧形状），8 例全过。
- `go run ./cmd/assetbuild` 重生成后 `-check` 253 一致；`pnpm typecheck` 干净。
- `GOWP_EDITOR_BROWSER=1 go test ./internal/module/workbench/inbound/http -run TestEditorResponsiveInheritBrowser` 通过（5.741s）：平板/手机都断言 `继承自桌面`、`data-inherited-from=desktop`、title 带来源端与 140px；平板显式写 60 后不再标继承；清空后重新标注来源端；三端渲染、历史、保存重开与发布断言不变。
- 夹具读 `data-wb-slot` 槽位的内层 `.wb-field` 取标记（槽位本身不挂继承字段），这条区分已写进夹具注释。

### 验收（圆角）

- `TestEditorRadiusPolish2Browser` PASS 20.417s：平板/手机空角的占位符逐角等于上一端写入的值（`12px/13px/14px/15px` → 平板，`8px/9px/10px/11px` → 手机），每角 `title` 标「继承自桌面 / 继承自平板」，四角都带 `is-inherited`；圆角三端实时预览、逐笔历史、保存重开与发布断言均未改动。

### 待实施

- 颜色行 `.wb-color-row.is-inherited` 的 `preview` 是「主题/组件默认值」，不是三端继承，语义不同；若要做「继承自某一端」需要先让颜色字段按端存储，属独立批次。


## 夹具 Puppeteer 解析收敛

### 结论

- 39 个浏览器夹具里曾有 34 份各自的 `require(process.env.GOWP_PUPPETEER_MODULE || '/home/sky/.dsh/...')` 与 `executablePath: process.env.GOWP_CHROME || '/usr/bin/google-chrome'`：同一台机器的家目录被写进仓库，换机器就要逐文件改。现在只有 `internal/module/workbench/inbound/fixtures/puppeteer.cjs` 一处解析。
- 夹具只写 `const { launch } = require('./puppeteer.cjs')` 与 `launch({...})`，覆盖项（`headless`、`args`、`defaultViewport`）仍按调用方给的值走。

### 实现

- 模块解析顺序：`GOWP_PUPPETEER_MODULE` → `puppeteer-core` → `puppeteer`；每个候选先按当前路径 `require`，失败再按 `{paths: [仓库根, ~/.dsh/profiles/desktop]}` 解析——本仓不装 puppeteer，它通常在这两处之一。
- Chrome 路径顺序：`GOWP_CHROME` → `/usr/bin/google-chrome` → `google-chrome-stable` → `chromium` → `chromium-browser`，都不存在时报错并说明可用 `GOWP_CHROME` 指定。
- 默认 `{headless: true, args: ['--no-sandbox','--disable-gpu']}`，`executablePath` 一律由共享模块决定，调用方传了也被覆盖，保证只有一处路径权威。

### 验收

- `node --check` 覆盖全部 39 个 `.cjs`；脚本化核对「调用 `launch(` 的文件必然引入共享模块」，34 个使用方与引入一一对应、无遗漏无多余。
- 共享模块直接冒烟启动并关闭 Chromium（`LAUNCH-OK`）。
- `GOWP_EDITOR_BROWSER=1 go test ./internal/module/workbench/inbound/http -run 'TestEditor(Icon|Rating)PolishBrowser|TestEditorResponsiveInheritBrowser'` PASS 18.484s：覆盖三种路径——共享的 `basic_polish_common.cjs` 会话、独立夹具、三端继承夹具。

### 待实施

- 其余夹具未逐个重跑；本次只改了启动入口，行为断言未动，但全量浏览器回归仍应按批在合并前跑一次。
- `editor_host_browser.cjs` 依赖 `GOWP_EDITOR_BASE_URL`，默认跳过，未纳入本次实跑。


## fragment 词条改名（A1–A4）

### 结论

- `site.fragment.*` 的点分 key 全部改成 15 字符内的扁平 key：208 个 key、416 行词条（zh/en 各一）。全仓仅剩 `order.status.*` 六个点分 key——它们属 AGENTS 豁免清单里的「业务状态」，改名会破坏 `'site.fragment.order.status.' + 状态` 的取值方式。
- 批次与提交：A1 cart/stock（12 键，`b452e57e1`）→ A2 order/checkout/return（43 键，`7ab25ff35`，`order.status.*` 保留）→ A3 user（93 键，`860631c09`）→ A4 comment/msg/err/membership/search/common/live_price/login_panel（60 键，`83c3b4faa`）。
- 命名方案：按域取前缀 + 语义缩写，同一域内一致——`cart`/`stock` 原词、order `ord*`、checkout `chk*`、return `ret*`、user account `uac*` / forgot `ufg*` / login `ulg*` / panel `upl*` / register `urg*` / reset `urs*`、comment `cmt*`、message `fmsg*`、error `ferr*`、membership `mbr*`、search `srch*`、live price `lpx*`、login panel `lpn*`。

### 实现

- 每个批次的做法一致：先枚举本域 key（`rg -o`），逐键定短名并机器校验「形状合法 / 无重复 / 词库无冲突」，再整仓替换引用（`internal/builder/extensions/*`、`internal/module/*/enums`、`internal/templates/**`、测试夹具），最后在同一个事务里 `UPDATE sys_i18n SET item_key`。
- A1 顺带删掉三个无消费者键（`cart.items_unit`、`cart.unavailable`、`stock.insufficient`），并补 `cartremove` 两行词条（此前只有模板兜底没有词库行），序列 `setval` 到 15466。
- A1 同时把 `carticon` 的 `ApplyI18n` 与 `CartLabels` 结构删掉，模板全量走 `t("key","中文兜底")`；门禁里对应删掉 `extensionsPendingI18n` 台账与 `applyI18nSharedOnly`，只保留「模板中文未走 t」与「模板已走 t 仍留 ApplyI18n」两条判据。
- 落库方式：每批一个事务，脚本同时输出「改了多少行」与「同域还有没有 leftover」，两处数字都核对后才提交。

### 验收

- 每批：`go build ./...` 干净；受影响包测试全绿（A2 order 各包、A3 userforms 与 user 各包、A4 extensions 全量 + order/user enums）。
- `check-i18n-keys-seeded.sh` 未 seed 0；`check-assets-fresh.sh` 254 一致；`git diff --check` 干净；`internal/templates` 仍是既有的四条红（`TestCSSClassesUsedButUndefined`、`TestCSSClassesDefinedButUnused`、`TestJSGeneratedControlsCarryBaseClass`、`TestWorkbenchSlotFrameSelectionFlow`），与本次改动无关。
- 词库终态：`select item_key` 只剩六个 `site.fragment.order.status.*`；其余 208 个键在 Go、模板、测试与 `sys_i18n.sql` 中已无点分残留。

### 待实施

- `order.status.*` 若将来要并入扁平 key，需要同时改 `internal/module/order/enums/order_enums.go` 的前缀拼接与六个状态值映射；按业务状态豁免，暂不处理。
- 词条 `remark` 仍指向旧模板路径的少量行未逐条校对；改名批次只保证 key 与消费者一致。


## 架构门禁四项转绿与画布默认值归一

### 结论

- `public/test/architecture` 的四条存量红全部转绿，且都是按层改形状，不是放宽判据或加白名单：
  - `TestJSONImportBoundary` 14 处归零：生产代码 `pkg/builder/components/image/image.go` 的 `Sources` 归一与 13 处测试辅助改用 `pkg/jsonx`，全仓不再直接 import `encoding/json`（`868e45934`）。
  - `TestControllerHandlersStayOrchestrationOnly`：文章搜索的条目映射下沉为 `service.ArticleSearchItems`，控制器回到 6 条语句（守 503 → 绑 request → 调服务 → 出口）。
  - `TestControllerHandlerStatementCeilingDrops`：页面画布的草稿序列化与 meta 装配抽成 `pageCanvasFacts`，`Workbench` 峰值 28 → 22，台账从 23 同步下调到 22。
  - `TestDTOFileNamesAreReqOrResp`：mail 三个渲染事实结构并入 `mail_template_resp.go`，删掉 `mail_template_views.go`；以上三项同一笔（`039ebb0e7`）。
- 画布默认值归一：历史文档缺 `controls` 这类「构建侧默认非零」的字段时，编译按默认值渲染、检查器只能看到缺失键，于是复选框显示未勾选。`canvasDocument` 在页面 / 全局块 / 模板 / 实例四个画布入口按注册默认值补键，编辑态与构建态重新一致；实际语义不变，作者改动一次即写回。

### 实现

- `canvasDocument`（`internal/module/workbench/inbound/http/canvas_handle.go`）先按 `map[string]jsonx.RawMessage` 读出 `root`，`core.ApplyNodeDefaultsDeep` 补默认 props，字节未变时原样返回（不改写空白与字段顺序），缺 `root` 或空载荷直接透传。
- 错误沿用各入口既有事实（`ErrDraftEncodeFailed` / `ErrBlockEncodeFailed` / `ErrTemplateEncodeFailed` / 实例侧的序列化事实），没有新增对外文案。

### 验收

- `go build ./...` 干净；`go test ./public/test/architecture` 全绿（56.2s）；`go test ./internal/module/workbench/... ./pkg/builder` 全绿（12.2s / 5.1s）。
- 新增 `canvas_document_test.go`：缺 `controls` 的历史 video 节点补 `"controls":true`；显式 `false` 保留；无 `root` 与 nil 载荷原样返回。
- `check-assets-fresh.sh` 254 一致；`git diff --check` 干净。

### 收尾证据

- 全量内部测试 `go test ./internal/... ./pkg/...` 在修正轮播夹具后 0 红（此前两轮各只剩 `TestCanvasEnhanceCarouselArrowInBrowser` 一条）。
- 该用例的两次失败都是**夹具**问题，不是产品回归：① 外链图片在并行跑时晚于断言加载完成，回排把 `scrollLeft` 打回 0；② 无头环境里图片解码可能晚于脚本初始化，幻灯片宽度算成 0 时点击落位与滚动同步会把页序号判回 0。修法：幻灯片改同源内联 SVG、给轨道固定 720px 宽度、翻页断言从固定 900ms 改成「轮询到变化或 3s 上限」，诊断信息带上完整载荷。
- 定向浏览器回归（画布载荷变更后）：`GOWP_EDITOR_BROWSER=1 go test ./internal/module/workbench/inbound/http -run 'TestEditor(Video|Container|Heading)PolishBrowser'` PASS 72.9s。全量浏览器套件在本机 CPU 配额下推进过慢（约 8 分钟才走到 f 开头的夹具），未作为本轮证据。

### 待实施

- 默认值只在画布下发时补齐，存量草稿本身未迁移；作者不打开该页面时数据库里仍是缺字段形态（构建输出正确，无需迁移）。
- 组件若将来新增「默认非零且为指针」的字段，需确认 `DefaultProps` 与之同步，否则会重现编辑态与构建态的显示差异。


## 门禁补强：错误状态契约与并行稳定性

### 结论

- `pkg/response` 的 `TestErrorAutoConsumersHaveStatusCodeAssertions` 此前是存量红：缺口 5 个模块，其中 blueprint / build / presentation 在基线里，knowledge / skill 两条没有状态断言。门禁明确要求补断言而不是往基线加名字。
- knowledge 与 skill 都走 `view.FailScene`，状态码来自 `enums.Err(key)` 声明。两个测试目录此前没有任何 HTTP 状态断言，业务错误被判成 500 时不会有测试变红；现各补一条契约测试，逐条断言声明值并守住「未登记 key 不带状态码」的兜底语义（`bb633fa17`）。
- Chromium DOM 用例 `TestCanvasEnhanceCarouselArrowInBrowser` 在全量并行跑时偶发起不来（单包串行两次稳定通过）；只对「执行失败」重试一次，断言失败不重试（`8041e7953`）。

### 实现

- `public/test/knowledge/feature/knowledge_status_contract_test.go`：invalid→400、missing→404、dependency→503，未知 key 无状态。
- `public/test/skill/feature/skill_status_contract_test.go`：invalid/params→400、missing→404、disabled→409、dependency→503，未知 key 无状态。
- 两条测试都只依赖枚举与 `facing.StatusOf`，不需要 PG 与模板渲染，跑一次 0.08s。

### 验收

- `go test ./public/test/knowledge/feature ./public/test/skill/feature -run 'Test(Knowledge|Skill)ErrorStatusDeclarations'` 全绿；`go test ./pkg/response` 转绿。
- `go test ./internal/module/workbench/inbound/http -run TestCanvasEnhance -count=2` 全绿。
