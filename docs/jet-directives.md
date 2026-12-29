# Jet 指令逐项审查

本轮核对了编辑器列出的 42 个名称，包含模板控制语法、权限指令和 UI 组件。同名字段的不同宿主只计一次。以下示例和参数见[部件手册](ui-components.md)。

## 退役的 4 个指令

| 原指令 | 原生写法 | 迁移时保留 |
|---|---|---|
| `x-badge` | `<span class="badge badge-success">` | 提示用 title，隐藏用 hidden，配色由 CSS 提供。动态状态由模板选择已有类名。 |
| `x-empty` | `<div class="empty-state" role="status">` | 保留状态语义和子元素。表格跨列仍由表格组件负责。 |
| `x-data-list` | `<dl class="kv">` | 按需加 kv--compact、kv--bordered，保留内部 dt、dd 关联。 |
| `x-bulk-btn` | `<button type="submit" class="btn btn-sm">` | 文字放正文，确认用 t:data-confirm 和 data-confirm-danger。显式声明按钮样式、表单归属和改投地址。 |

## 保留的 38 个指令

| 名称 | 原生单标签无法独立完成的职责 |
|---|---|
| `x-if` | 在服务端决定是否输出整个元素及其内容。 |
| `x-for` | 按数据集重复渲染元素并提供循环变量。 |
| `x-switch` | 对分支表达式求值一次并限定分支范围。 |
| `x-case` | 匹配静态候选值，编译时检查所在分支。 |
| `x-default` | 声明未命中分支，限定在最后。 |
| `x-slot` | 将具名内容交付给外层组件并检查插槽归属。 |
| `x-can` | 在服务端按请求方法和资源检查入口权限。 |
| `x-resource` | 按资源授权输出链接及资源名称和图标。 |
| `x-csrf` | 在嵌套片段和独立表单读取请求令牌并生成隐藏域。 |
| `x-write` | 组合写表单、字段区、提交权限和反馈区。 |
| `x-action` | 组合 POST 授权、确认、失败提示和成功动作。 |
| `x-drawer` | 为抽屉组织表单主体、操作区、关闭和写入状态。 |
| `x-drawer-trigger` | 按 GET 资源授权并关联远程地址、标题和打开行为。 |
| `x-form-actions` | 联动取消链接授权、保存资格、快捷键和外部表单。 |
| `x-field` | 关联标签、提示、错误和控件，支持筛选与复选字段。 |
| `x-date-range` | 关联两个日期输入、快捷日期和本地化反馈。 |
| `x-search` | 组合搜索输入、清空按钮、快捷键和延迟查询。 |
| `x-segmented` | 将选项转换为具有同组选择语义的单选控件。 |
| `x-multiselect` | 提供可搜索的复选列表及多值提交。 |
| `x-filter-links` | 生成选项链接、查询参数和当前项的 aria-current。 |
| `x-filter-reset` | 同时提供重置链接和无脚本提交入口。 |
| `x-list-filter` | 复用筛选卡和内部筛选栏两层结构，容纳不同表单。 |
| `x-list-card` | 组合标题、工具栏、列设置、视图切换、刷新和插槽。 |
| `x-table` | 协调表头、选择列、操作列、固定列和实际列数。 |
| `x-row-check` | 关联行标识、提交表单、勾选资格和禁用状态。 |
| `x-row-actions` | 按表级操作列开关输出单元格并沿用表头标签。 |
| `x-empty-row` | 输出完整空行并按实际列数跨列。 |
| `x-empty-cell` | 为自定义空态正文提供正确的跨列单元格。 |
| `x-bulk-bar` | 关联选中数量、动态播报和操作栏显隐。 |
| `x-pagination` | 复用分页事实、筛选参数、前后页和页码窗口的导航结构。 |
| `x-data-item` | 成对生成 dt 和 dd，支持纯文本或富内容。 |
| `x-alert` | 组合标题、正文、操作插槽及不同播报角色。 |
| `x-stat` | 组合指标、趋势、注释、插槽及按权限显示的链接。 |
| `x-tabs` | 提供组内初始选中项和状态持久化配置。 |
| `x-tab-list` | 统一标签栏角色、可访问名称与浏览器定位活动标签的宿主。 |
| `x-tab` | 生成按钮 ID、面板关联、选中状态和键盘焦点。 |
| `x-tab-panel` | 与按钮双向关联并同步初始可见性和延迟加载。 |
| `x-widget` | 声明局部读取、触发时机、加载和失败状态。 |

变更后运行 `go run ./cmd/jet-html-data`，再运行 `bash scripts/check-jetcheck.sh` 和 `go test ./public/test/architecture/templates -run TestJetDirectiveInventory`。门禁按名称双向核对清单和生成物，指令的实际行为由渲染及浏览器测试验证。
