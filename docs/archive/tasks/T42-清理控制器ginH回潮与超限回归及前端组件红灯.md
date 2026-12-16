# T42：子资源拆分压回控制器超限回归与清理前端组件红灯

- **优先级**：P1
- **前置依赖**：等待当前前端/组件/编辑器并发会话提交工作区改动后再开始，避免编辑冲突。
- **性质**：纯执行清红灯；**禁止**用白名单、豁免登记或 `@ts-ignore` / `as any` 消音。

## 背景与最新实测事实（基于 `main` 最新基线校准）

1. **控制器语句数与方法行数回归（2 个模块 3 个文件）**
   - `internal/module/contenttemplate/inbound/http/contenttemplate_handle.go`：超限函数从 1 个涨到 2 个（`Delete=8`、`CreateTemplate=7`）
   - `internal/module/contenttemplate/inbound/http/contenttemplates_handle.go`：`contentTemplatesPage` 63 行（上限 60）
   - `internal/module/project/inbound/http/project_workbench_handle.go`：`SettingsPanel=9` 语句（上限 6），`settingsViewOf` 85 行（上限 60）
   - `internal/module/project/inbound/http/project_theme_settings_handle.go`：`SaveThemeSettings` 最大语句数从 18 涨到 20
2. **前端组件 / 编辑器契约 / TS / CSS / 词条红灯**
   - `internal/templates/src/js/ui/browser-contracts.generated.d.ts` 过期（`check-workbench.sh`）
   - TypeScript 4 条报错（`check-ts-typecheck.sh`）：
     - `pkg/builder/components/video/enhance.ts`：`'video' is possibly 'null'`（3 处）
     - `pkg/view/ui/src/js/ui/select.ts`：`Type 'string | boolean' is not assignable to type 'boolean'`（1 处）
   - 组件 CSS 裸色值（`check-component-colors.sh`）：
     - `pkg/builder/components/pricingtoggle/pricingtoggle.css`（44、185 行）
     - `pkg/builder/components/table/table.css`（210、215 行）
     - `pkg/builder/components/video/video.css`（47、72、115 行）
   - CSS `-webkit-` 前缀缺失（`TestComponentCSSHasWebkitPrefixPairs`）：
     - `pkg/builder/components/video/video.css:113` `backdrop-filter: blur(8px)` 缺 `-webkit-backdrop-filter`
   - 新增组件短 key 未录入词库（`check-i18n-keys-seeded.sh`）：
     - `nextslide`、`prevslide`、`timelinenav`（`pkg/builder/components/timeline/timeline.jet`）
     - `videoplay`、`videopause`（`pkg/builder/components/video/video.jet`）

## 铁律（吸收 `laravel/go` 精华设计）

- **子资源控制器拆法（对标 `laravel/go` Sub-Resource Handlers）**：控制器文件按资源职责保持精干——主 `<mod>_handle.go` 聚焦核心 CRUD；遇到主题设置、工作台设置面板、发布/归档等独立动作，拆成聚焦的 `<subresource>_handle.go`，并把多步取数、默认值合并与视图拼装下沉回 `service/`（控制器只留「`binding`/`OnScene` → 调 `service` → 渲染/成功出口」，≤6 语句、方法 ≤60 行）。
- **DTO 校验优先使用 `pkg/validate.Check`**：涉及新增或重整 DTO `Validate()` 时，优先使用已落地的字段指针校验器 `validate.Check(validate.RequireString(&r.Field, err), ...)`，编译期防字段名拼写错误。
- **严禁**把超限函数登记进 `pendingControllerStatements` / `pendingControllerMethods`；**严禁**用 `as any`、`@ts-ignore` 消音 TS 错误。
- CSS 颜色统一写成 `var(--sky-c-<token>, <原色值>)`；每次改动 TS/CSS/模板后必须跑 `go run ./cmd/assetbuild`。

## 执行清单

### 组 A：压回 `contenttemplate` 与 `project` 控制器超限
1. `contenttemplate_handle.go`（`Delete`、`CreateTemplate`）：改走 `pkg/view.OnScene` 标准泛型写入口或将前置参数拼装下沉至 `service`，使每个 handler ≤6 条语句；`contenttemplates_handle.go` 的 `contentTemplatesPage` 把列表/引用组装下沉到 `service`，方法体压到 ≤60 行。
2. `project_workbench_handle.go`（`SettingsPanel`、`settingsViewOf`）与 `project_theme_settings_handle.go`（`SaveThemeSettings`）：把设置读取、表单合并和视图结构构造下沉到 `project/service`，控制器只保留绑定、单次 service 调用和 `RenderFragment`/`OnScene` 出口。
3. **验证**：`go test -v ./public/test/architecture -run "TestControllerHandlersStayOrchestrationOnly|TestControllerHandlerStatementCeilingDrops|TestControllerMethodSize"` → 全 PASS。

### 组 B：修复前端组件 / 编辑器契约 / TS / CSS / 词条
1. `pkg/builder/components/video/enhance.ts`：对 `video` 增加显式空值守卫（`if (!video) return;`）。
2. `pkg/view/ui/src/js/ui/select.ts`：把 `string | boolean` 显式收窄为严格 `boolean`。
3. 运行 `go run ./cmd/workbench-contracts` 刷新 `browser-contracts.generated.d.ts`。
4. 将 `pricingtoggle.css`、`table.css`、`video.css` 的 7 处裸色值改为 `var(--sky-c-<语义令牌>, <原色值>)`，并在 `video.css:113` 同一规则块补齐 `-webkit-backdrop-filter: blur(8px);`。
5. 在 `public/schema/tables/sys_i18n/builder.sql` 补齐 `nextslide`、`prevslide`、`timelinenav`、`videoplay`、`videopause` 的 `zh-CN` / `en-US` 成对词条。
6. 运行 `go run ./cmd/assetbuild`。

## 最终验收命令

```bash
go run ./cmd/assetbuild
go build ./...
bash scripts/check-workbench.sh
bash scripts/check-ts-typecheck.sh
bash scripts/check-component-colors.sh
bash scripts/check-i18n-keys-seeded.sh
go test -v ./public/test/architecture/...
bash scripts/check-all.sh
```

要求：`check-all.sh` 无库门禁全绿（退出码 0）。

## 提交规范

- 按后端控制器组（组 A）与前端组件组（组 B）拆成 1–2 个独立提交，禁止 `git add -A`。
- 提交信息示例：`fix(http,ui): 子资源控制器瘦身与前端组件门禁清零（T42）`
