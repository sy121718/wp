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
- [ ] articlelist：非默认发布 URL 与超过 5000 条手选的跨模块契约，待确认。
- [x] table：画布编辑、首次撤销、表头位置、边框/渐变、列内容可读性、窄屏滚动和发布隔离。
- [x] countdown：UTC 秒/毫秒输入、到期、正常父级窄屏换行和无 JS 降级；重复初始化仅为未证实可达的候选。
- [ ] article category：保存、清空、长分类、集合过滤和重建。

### 阶段 3：流程与结构

- [x] workflow：请求级 HTMX 成功关联、默认所属节点定位、面板编辑/历史/保存重开与静态发布；提交 4cb3b7a17。
- [ ] workflow 后续：正式可达的 afterSwap 新规则重挂载专项。
- [x] tabs/accordion：原生键盘和焦点、嵌套样式隔离、窄容器可读性及保存发布；提交 4cb3b7a17。
- [x] globalref/layoutSlot：模板导航、多槽位消息、降级点击区、重建与多实例隔离；提交 4cb3b7a17。
- [ ] container/card/form/faq/languages：真实交互和响应式闭环。

### 阶段 4：公共能力与剩余组件

- [ ] radius：先确定三端和部分空角契约，再实现响应式圆角。
- [ ] heading/button/icon/divider/spacer/shapedivider/counter/progress/rating/loader/marquee/socialbuttons/video：公共 Advanced smoke + 三视口视觉/操作矩阵。
- [ ] text/list/quote/badge/breadcrumb：长内容、编辑、键盘、链接和三端。
- [ ] 独立 infobox：内容、图标/媒体、链接、长文本与三端；不以 infoboxcarousel 共享链验收替代。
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

阶段 1、2、3 分别提交为 616f43a94、f0414fa45、4cb3b7a17。第三批已验收 workflow 请求关联与默认所属节点、tabs/accordion 嵌套样式、layoutSlot 导航降级、窄容器 tabs 和面板遮挡工具条；证据来自隔离 Chromium 的三视口操作、历史、保存重开与静态发布，不代表 Firefox/WebKit 已验收。下一批先对 container、card、form、faq 四组件只读审计，依据真实编译、DOM/样式、鼠标/键盘/适用触摸与截图确定缺陷及最小修复范围，再安排实施。文章发布链接、超量手选、Radius 和空 override/reset 口径仍待确认。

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

## 暂缓决策

- articlelist 真实发布 URL：先建立非默认 URLPath 的隔离数据，依据实际 GET 决定契约。
- articlelist 超过 5000 条手选：先确定按 ID 定向读取的业务口径。
- Radius：先写契约测试，明确空角继承/补齐语义后再改模型。
