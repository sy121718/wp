# 可视化「主题设置」面板设计（工作台）

## 结论（用户已确认）

- 后台 `/admin/themes/settings` **保留现状**，不再做设置页 tab 化。
- 主题设置以后在**可视化编辑器（工作台）**里做：把可视化里能做的公共设置都收进「主题」面板，
  对标 Woodmart 主题设置（改设置、套预设模板等），且更自由。

## 现状

| 面 | 现状 |
| --- | --- |
| 数据 | `pkg/builder/theme_settings.go` 的 `ThemeSettings`：`colors`、`typography`、`button`、`surface`、`motion`、`images`、`mobileToolbar`、`themeId` |
| 后台页 | `/admin/themes/settings`（`internal/templates/admin/project/theme_settings.html`，417 行）全量面板，表单提交点分键（`colors.primary` 等）到 `POST /admin/themes/settings/save`（权限 `/api/theme/update`） |
| 工作台 | **已有全局面板**：`WorkbenchGlobalPanel`（`POST /workbench/global`，模板 `GlobalPanelFragmentTemplate`）按 `themeFieldGroups` 渲染 9 组字段（颜色 / 标题 / 正文 / 链接 / 按钮 / 表面 / 图片 / 动效 / 移动底栏），与后台面板字段基本一一对应；编辑器同时用 `meta.themeSettings` 在 `misc.ts` 的 `hydrateThemeInheritOptions` 做「默认（继承主题）」联动显示 |
| 工作台入口 | 画布元数据由 `internal/module/workbench/inbound/http/canvas_handle.go` 注入（`meta.ThemeSettings`） |

## 待做：在已有全局面板之上补的能力

- **预设模板（套模版）**：给主题设置加一组 preset（如 默认 / 极简 / 霓虹 / 商务），选一个即填入整组设计令牌，之后仍可逐项改（这是目前缺的最大一块）。
- 更自由：颜色允许任意值、字体允许自定义栈、下拉项补「自定义…」入口。
- 面板分组已与后台基本一致（9 组），不需要重做分组。
- 分组（对齐 `ThemeSettings` 现有字段 + Woodmart 的公共设置）：
  1. **颜色**：primary / secondary / accent 等色板（亮/暗两套）
  2. **字体**：heading / body / link 字体族、字号、行高
  3. **按钮**：圆角、内边距、主色/文字色、hover 动效
  4. **表面（surface）**：卡片/背景/边框/圆角/阴影
  5. **图片**：懒加载、骨架屏
  6. **动效（motion）**：滚动显现默认、减动效、页面过渡
  7. **移动底栏（mobileToolbar）**：启用、项目、自定义入口、显示标签、配色、自动隐藏
  8. **预设模板（套模版）**：一组 `ThemeSettings` 预设一键套用（如「默认 / 极简 / 霓虹 / 商务」），套用后可再微调
- 「更自由」的具体含义：
  - 每个 token 可手改（颜色支持任意 hex/变量，字体支持任意字体栈），不局限于固定下拉；
  - 组件属性面板里的「默认（继承主题）」「跟随主题主色」继续走现有 `hydrateThemeInheritOptions` 联动；
  - 预设只是起点，套用后所有值仍可改。

## 实现步骤（建议）

1. **接口**：复用现有主题设置保存（`SaveThemeSettings`，点分键）或在 workbench 下加一个 JSON 端点
   （`POST /workbench/theme`，入参 = `ThemeSettings` JSON，权限 `/api/theme/update`），返回最新 `ThemeSettings`；
   画布 `meta.themeSettings` 已存在，无需新增读口。
2. **面板骨架**：`pkg/builder/editor` 增加「主题」面板组件与 CSS（面板内 tab 分组），打开时用 `meta.themeSettings` 填值；
   保存后更新编辑器内的 `meta.themeSettings` 并触发画布刷新。
3. **分组实现**：先落 1–7 的现有字段表单；再做 8 预设（数据放 `pkg/builder/editor/src/js/editor/starter-presets.ts` 同侧）。
4. **测试**：编辑器纯逻辑单测 + 浏览器回归（面板打开、改值保存、预览生效、继承联动仍工作）。

## 未做 / 待后续

- 本文件只定方案；面板尚未实现。
- Woodmart 主题源码（`/home/sky/115open/资料备份/wp插件/主题/woodmart/woodmart.zip`）可作为分组/预设取名参考，不引入其代码。
