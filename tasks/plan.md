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

- [ ] workflow：并发 HTMX、afterSwap 重挂载、面板增删/校验/重开。
- [ ] tabs/accordion：原生键盘、焦点、ARIA、嵌套结构和保存发布。
- [ ] globalref/layoutSlot：多槽位消息、错误/空态、重建和多实例隔离。
- [ ] container/card/form/faq/languages：真实交互和响应式闭环。

### 阶段 4：公共能力与剩余组件

- [ ] radius：先确定三端和部分空角契约，再实现响应式圆角。
- [ ] heading/button/icon/divider/spacer/shapedivider/counter/progress/rating/loader/marquee/socialbuttons/video：公共 Advanced smoke + 三视口视觉/操作矩阵。
- [ ] text/list/quote/badge/breadcrumb：长内容、编辑、键盘、链接和三端。
- [ ] 全局媒体单一来源、工具条/选中框、边界、资产和发布收口。

## 每个组件的验收

1. 1440、768、375 三视口。
2. 鼠标；适用时滚轮/触摸；键盘焦点与快捷键。
3. 编辑态 DOM、Computed Style、网络请求和错误状态。
4. 保存、刷新/重开、撤销/重做。
5. 发布 HTML/资源/实际链接与编辑态一致。
6. 组件定向测试、go build ./...、相关资产检查、git diff --check。

## 当前批次

阶段 1 已提交为 616f43a94；阶段 2 四域已通过三端编辑、保存重开和静态发布验收并提交为 f0414fa45，文章发布链接与超量手选契约仍待确认。当前先分别只读核实 workflow、tabs、accordion、globalref 的运行时交互与验收缺口，再由各组件唯一属主按证据实施；共享资产仍由主代理串行生成。

层归属：articlepicker 归前端检查器；articlelist 的构建属性与数据投影归构建组件，Jet/CSS/增强脚本归前端；table/countdown 的视图、交互及展示样式归组件前端。业务查询与发布 URL 的来源沿现有 contract，跨模块改动先报告真实契约与最小范围。

## 暂缓决策

- articlelist 真实发布 URL：先建立非默认 URLPath 的隔离数据，依据实际 GET 决定契约。
- articlelist 超过 5000 条手选：先确定按 ID 定向读取的业务口径。
- Radius：先写契约测试，明确空角继承/补齐语义后再改模型。
