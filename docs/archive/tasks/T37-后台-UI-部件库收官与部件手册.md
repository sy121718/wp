# T37 · 后台 UI 部件库收官与《后台 UI 部件手册》

## 背景与现状证据（2026-12-02 实测）

全仓共有 **267 个** `internal/templates/admin/**/*.html` 模板文件，`pkg/view/ui` 已完成约 65% 的公共 UI 底座，但仍停留在「列表有壳、表单与抽屉无壳、零散控件无人用、缺少统一部件字典」的半成品状态（见 [internal/templates/CLAUDE.md](../../../internal/templates/CLAUDE.md) 末尾「待实施」）：

| 部件 / 能力 | 所在位置 | 全仓后台采用次数 | 现状诊断 |
|---|---|---|---|
| 整页布局继承 `layout.html` | `internal/templates/admin/layout.html` | 160 | 已普及 |
| 列表页骨架 `list_shell.html` | `pkg/view/ui/templates/admin/partials/list_shell.html` | 51 | 半普及，缺配套文档 |
| 页面标题 `page_title.html` | `pkg/view/ui/templates/admin/partials/page_title.html` | 58 | 半普及 |
| 表单底栏 `form_actions.html` | `pkg/view/ui/templates/admin/partials/form_actions.html` | 46 | 仅有按钮条，缺外层表单壳 |
| 分页条 `pagination.html` | `pkg/view/ui/templates/admin/partials/pagination.html` | 39 | 仍需手写相对路径 `include` |
| 批量操作条 `bulk_bar.html` | `pkg/view/ui/templates/admin/partials/bulk_bar.html` | 30 | 半普及 |
| 状态徽标短标签 `badge` / `taskBadge` / `aiJobBadge` / `severityBadge` | `pkg/view/jet/partial_funcs.go` | 全量 | 零路径心智负担，体验最佳 |
| 基础表单控件 `ui/{checkbox,select,textarea}.jet` | `pkg/view/ui/templates/ui/` | 0 / 1 / 1 | 未封装 `label + 必填 + 提示`，几乎无人使用 |
| 标准表单壳 `form_shell` + 错误回显槽 | **缺失** | 0 | 各编辑页重复手写 `<form>`、`hx-*` 与错误区 |
| 标准抽屉壳 `drawer_shell` | **缺失** | 0 | 各 `*_drawer.html` 重复手写外层结构 |
| 《后台 UI 部件手册》 | **缺失** | — | 人与 AI 新写模块时无字典可查，只能照抄旧页 |

## 目标

在不引入 Vue/React SPA、不增加额外包装链的前提下，补齐后台管理系统最后 30% 的标准 UI 积木（列表、编辑表单、抽屉、错误回显、高频短标签），沉淀 1 个黄金样板模块与 1 份复制即用的部件字典，对齐 Laravel Blade / Filament 级后台开发效率。

## 实施步骤（建议分 4 个独立提交）

### 批 1：补齐三大缺失骨架（`form_shell` / `form_field` / `drawer_shell`）
1. 在 `pkg/view/ui/templates/admin/partials/` 新增：
   - `form_shell.html`：与 `list_shell.html` 对齐，采用 `import + yield` 成对块封装编辑页卡片头、标准 HTMX 写表单头（`data-write`、唯一写方法、`hx-target`、`hx-swap`、`hx-sync="this:drop"`、`hx-disable="findAll button:not(:disabled)"`）、顶部固定局部错误回显槽，以及底部 `form_actions`。
   - `form_field.html`：封装标准表单项（`label`、必填 `*` 标识、控件内容槽、底部 `help` 说明文案），评估收敛或替换无人使用的 `pkg/view/ui/templates/ui/{checkbox,select,textarea}.jet`。
   - `drawer_shell.html`：封装后台抽屉片段标准结构（标题栏、关闭按钮、抽屉内独立错误回显区、内容区与底栏动作区）。
2. 在 `internal/templates/` 补齐挂载测试与 `scripts/check-write-attributes.sh` 合规校验。

### 批 2：高频无状态部件全局短标签化（消除 `../../` 相对路径）
1. 盘点仍需频繁数相对路径 `include` 的纯展示单向部件（如 `emptyState`、`csrfField`、`pagerBar` 等）。
2. 在 `pkg/view/jet/partial_funcs.go` 与 `funcs.go` 注册全局渲染短标签（遵循 `badgeGlobal` 模式：Go 只委托固定 Jet 片段并透传请求级 `t` / `lang`，**严禁在 Go 代码中拼接 HTML**）。
3. 补齐 `pkg/view/jet/` 单元测试与 `props_contract_test.go` 覆盖。

### 批 3：打造 1 个「黄金样板模块」
1. 选择结构最干净的轻量模块（优先 `masterdata`），将其列表页（含筛选栏、批量条、空态、分页）、新建/编辑页（`form_shell` + `form_field` + 错误区）与抽屉片段全部切换为标准部件写法。
2. 确保渲染字节语义、写属性门禁与功能测试全部通过，确立全仓唯一标准参考样板。

### 批 4：编写《后台 UI 部件手册》并更新入口索引
1. 在 `docs/` 目录下新建 `ui-components.md`：按「整页与列表壳 / 表单与字段 / 抽屉与局部反馈 / 徽标与短标签 / HTMX 写操作标准配对」分节，每个部件给出：
   - 适用场景与职责边界
   - 参数列表
   - 10–15 行复制即用的 Jet 模板代码
   - 配套 Controller `pageview.RenderPage` / `RenderFragment` / `FailScene` 写法
2. 在 [docs/quickstart.md](../../quickstart.md)「配方 3：新增一个后台管理页面」挂载该 `ui-components.md` 手册链接。
3. 同步更新 [internal/templates/CLAUDE.md](../../../internal/templates/CLAUDE.md) 末尾「待实施」章节为已落地契约。

## 验收命令

```bash
go run ./cmd/assetbuild
go test ./pkg/view/... ./internal/templates/... ./public/test/viewtest/...
go test ./public/test/architecture -run "TestNoDanglingDocsPointers|TestBadge|TestTemplate"
bash scripts/check-write-attributes.sh
bash scripts/check-htmx-api.sh
bash scripts/check-i18n-keys-seeded.sh
```

## 约束与注意事项

- 严格遵守 [AGENTS.md](../../../AGENTS.md)：「Jet 定义界面，Go 不写界面」，任何新短标签底层必须是真实 Jet 模板执行，不得在 Go 里拼 HTML 字符串或 DOM 选择器。
- 不做全仓存量 200+ 页面一次性大爆炸重写：先立好部件库、黄金样板与手册，新模块一律按手册写，存量页面按业务迭代分批迁移。
