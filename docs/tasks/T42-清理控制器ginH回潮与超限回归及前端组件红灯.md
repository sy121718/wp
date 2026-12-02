# T42：清理控制器 gin.H 回潮、方法超限回归与前端组件红灯

- **优先级**：P1
- **前置依赖**：等待当前前端/组件/商品重构并发会话完成并提交工作区未提交改动后再开始，避免编辑冲突。
- **性质**：纯执行清红灯；**禁止**用白名单、豁免登记或 `@ts-ignore` / `as any` 消音。

## 背景与实测事实

并发功能迭代期间引入了以下几组门禁回归（均须直接整改回架构基线）：

1. **页面视图 `gin.H` 回潮（13 处，台账上限 0）**
   - `internal/module/inventory/inbound/http/inventory_sku_handle.go`：6 处
   - `internal/module/overview/inbound/http/overview_router.go`：2 处
   - `internal/module/product/inbound/http/product_settings_handle.go`：1 处
   - `internal/module/purchase/inbound/http/purchase_finance_handle.go`：4 处
2. **控制器请求 DTO / 语句数 / 方法行数回归 + 手写徽标回潮**
   - `internal/module/product/inbound/http/product_settings_handle.go`：`ProductSettingsForm`、`ProductTemplateBindForm` 声明在控制器内（应迁回 `dto`）
   - `internal/module/contenttemplate/inbound/http/contenttemplate_handle.go`：超限函数增至 2 个（`Delete=8`、`CreateTemplate=7`）
   - `internal/module/contenttemplate/inbound/http/contenttemplates_handle.go`：`contentTemplatesPage` 63 行（上限 60）
   - `internal/module/project/inbound/http/project_workbench_handle.go`：`SettingsPanel=9` 语句（上限 6），`settingsViewOf` 85 行（上限 60）
   - `internal/module/project/inbound/http/project_theme_settings_handle.go`：`SaveThemeSettings` 最大语句数从 18 涨到 20
   - `internal/module/product/inbound/http/product_handle.go`：`ProductEditPage=25` 语句 / 68 行（原上限 19 语句 / 60 行）、`ProductNewPage=11`、`ProductDetailPage=12`
   - 后台模板手写 `<span class="badge badge-` 从 77 处涨到 78 处（`TestBadgeMarkupStaysInPartial` 红灯）
3. **前端组件 / 编辑器契约 / TS / CSS / 词条红灯**
   - `internal/templates/src/js/ui/browser-contracts.generated.d.ts` 过期（`check-workbench.sh`）
   - TypeScript 4 条报错（`check-ts-typecheck.sh`）：
     - `pkg/builder/components/video/enhance.ts` 第 139、140、144 行：`'video' is possibly 'null'`
     - `pkg/view/ui/src/js/ui/select.ts` 第 148 行：`Type 'string | boolean' is not assignable to type 'boolean'`
   - 组件 CSS 7 处裸色值（`check-component-colors.sh`）：
     - `pkg/builder/components/pricingtoggle/pricingtoggle.css`：44、185 行
     - `pkg/builder/components/table/table.css`：210、215 行
     - `pkg/builder/components/video/video.css`：47、72、115 行
   - CSS `-webkit-` 前缀缺失（`TestComponentCSSHasWebkitPrefixPairs`）：
     - `pkg/builder/components/video/video.css:113` `backdrop-filter: blur(8px)` 缺 `-webkit-backdrop-filter`
   - 新增组件短 key 未录入词库（`check-i18n-keys-seeded.sh`）：
     - `nextslide`、`prevslide`、`timelinenav`（`pkg/builder/components/timeline/timeline.jet`）
     - `videoplay`、`videopause`（`pkg/builder/components/video/video.jet`）

## 铁律

- 新页面与局部视图统一使用强类型 `dto.*Resp` + `adminui.PageSlot` / `pageview.RenderPage` / `pageview.RenderFragment`；**严禁**改大 `check-page-view-dto.sh` 预算或把控制器函数加入 `pendingControllerStatements`/`pendingControllerMethods`。
- TS 报错必须用类型收窄（如 `if (!video) return;` 或三元转布尔），**严禁**使用 `as any`、`@ts-ignore`、`!` 非空断言敷衍。
- CSS 颜色必须写成 `var(--sky-c-<token>, <原色值>)`（保留兜底色），`backdrop-filter` 同规则块前置 `-webkit-backdrop-filter`。
- 每次改动 TS/CSS/模板资产后，必须执行 `go run ./cmd/assetbuild`。

## 执行清单

### 组 A：消除 13 处 `gin.H` 页面视图 + 2 个控制器内 DTO
1. 为 4 个文件涉及的页面/片段在各自模块 `dto/` 下定义强类型响应结构体，替换所有 `gin.H` 视图入参（对应 Jet 模板如原本读小写 key 而改用导出字段或 struct tag，同步模板取字段，保持 HTML 输出不变）：
   - `internal/module/inventory/inbound/http/inventory_sku_handle.go`（6 处）
   - `internal/module/overview/inbound/http/overview_router.go`（2 处）
   - `internal/module/product/inbound/http/product_settings_handle.go`（1 处）
   - `internal/module/purchase/inbound/http/purchase_finance_handle.go`（4 处）
2. 将 `product_settings_handle.go` 内的 `ProductSettingsForm` 与 `ProductTemplateBindForm` 迁入 `internal/module/product/dto/`（补齐 `form` tag 与 `Validate()`，改走 `pkg/view.OnScene`）。
3. **验证**：`bash scripts/check-page-view-dto.sh && go test -v ./public/test/architecture -run "TestControllerBusinessStructsLiveInDTO"` → 全通过。

### 组 B：压回控制器超限回归 + 清掉新增手写徽标
1. 下沉装配/取数/表单映射逻辑到对应 `service/`（控制器只留绑定 → 调 service → 出口，≤6 语句、方法 ≤60 行）：
   - `internal/module/contenttemplate/inbound/http/contenttemplate_handle.go`（`Delete`、`CreateTemplate`）
   - `internal/module/contenttemplate/inbound/http/contenttemplates_handle.go`（`contentTemplatesPage`）
   - `internal/module/project/inbound/http/project_workbench_handle.go`（`SettingsPanel`、`settingsViewOf`）
   - `internal/module/project/inbound/http/project_theme_settings_handle.go`（`SaveThemeSettings` 回落到 ≤18）
   - `internal/module/product/inbound/http/product_handle.go`（`ProductNewPage`、`ProductEditPage`、`ProductDetailPage` 压回预算内；同时检查本批产品模板里多出的 1 处手写 `<span class="badge badge-...">` 并改用 `{{badge(...)}}`）
2. **验证**：`go test -v ./public/test/architecture -run "TestControllerHandlersStayOrchestrationOnly|TestControllerHandlerStatementCeilingDrops|TestControllerMethodSize|TestBadgeMarkupStaysInPartial"` → 全 PASS。

### 组 C：修复前端组件 / 编辑器契约 / TS / CSS / 词条
1. `pkg/builder/components/video/enhance.ts`：在 139–144 行前对 `video` 做空值守卫（`if (!video) return;`）。
2. `pkg/view/ui/src/js/ui/select.ts`：第 148 行把 `string | boolean` 显式转为严格 `boolean`（如 `Boolean(...)` 或比较判断）。
3. 运行 `go run ./cmd/workbench-contracts`，刷新 `internal/templates/src/js/ui/browser-contracts.generated.d.ts`。
4. 修改 3 个组件 CSS 的 7 处裸色值为 `var(--sky-c-<对应语义令牌>, <原色值>)`（参考同目录已有组件的 `--sky-c-*` 命名），并在 `pkg/builder/components/video/video.css:113` 同一规则块前补 `-webkit-backdrop-filter: blur(8px);`。
5. 在 `public/schema/tables/sys_i18n/builder.sql` 补齐 `timeline.jet` 与 `video.jet` 的 5 个短 key（`nextslide`、`prevslide`、`timelinenav`、`videoplay`、`videopause`）成对 `zh-CN` / `en-US` 记录。
6. 运行 `go run ./cmd/assetbuild`。

## 最终验收命令

```bash
go run ./cmd/assetbuild
go build ./...
bash scripts/check-workbench.sh
bash scripts/check-ts-typecheck.sh
bash scripts/check-component-colors.sh
bash scripts/check-page-view-dto.sh
bash scripts/check-i18n-keys-seeded.sh
go test -v ./public/test/architecture/...
bash scripts/check-all.sh
```

要求：`check-all.sh` 41 项无库门禁全绿（退出码 0）。

## 提交规范

- 按 Go 后端组（组 A+B）与前端组件组（组 C）拆成 1–2 个清晰提交，禁止 `git add -A`。
- 提交信息示例：`fix(ui,http): 清零控制器 gin.H 回潮与前端组件门禁红灯（T42）`
