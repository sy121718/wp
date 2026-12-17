# T62｜架构边界清理、`pkg/` 同领域收拢与对标 Laravel 的命名路由 URL 体系

> 前置已完成：`T56`（全仓去 Gin 切回 `pkg/web`）、`T60`（全量回归 24 红包清零）、`T61`（新引擎性能优化 + 生命周期/多具名插槽/`classList`/`isLast` 全仓落地）。

## 一、总目标与架构红线

分三段（**上篇 `internal/` 顶层清理 → 中篇 `pkg/` 同领域碎片收拢 → 下篇对标 Laravel `route()` 命名路由与 URL 体系**），彻底解决仓库目录过碎、过渡包装残留与模板手拼 URL 啰嗦三大痛点：

1. **`internal/` 顶层从 8 个收敛为 5 个清晰目录**：彻底移除 `internal/siteurl`、`internal/appcore`、`internal/pipeline`，仅保留 `builder / middleware / module / routers / templates`。
2. **`pkg/` 顶级目录从 59 个收敛为 ~43 个清晰领域包**：把 15+ 个只有 1 个文件、20–90 行的同领域微型碎片包收拢到核心域下，零循环依赖。
3. **建立对标 Laravel `route()` 的命名路由与极简 URL 体系**：在自有 `pkg/web` + `pkg/view/engine` 上实现单一事实源的命名路由反向生成，彻底告别手拼路径与 `safeURL((queryURL(...)))` 双层套娃，并由 `cmd/jetcheck` 静态校对路由名。

### 总红线（遵守 [AGENTS.md](../../../AGENTS.md)）

1. **开发阶段不做兼容**：禁止保留旧目录、空壳转发包、旧类型别名或双轨实现；所有调用方、脚手架、测试与文档同步更新。
2. **严守单向依赖与零 import cycle**：
   - `pkg/*` 严禁 import `internal/*`；
   - `pkg/publish` 严禁反向 import `pkg/builder`（已有 `pkg/builder → pkg/publish`）；
   - **异步家族不合并**：`task`、`queue`、`schedule`、`workflow`、`event`、`notify` 保持顶级独立（`workflow → queue → database → task`，合并 `task` 与 `queue` 会立即触发循环依赖）；
   - **高频叶子包保持独立**：`jsonx`、`facing`、`rls`、`binding`、`response`、`pagination`、`clock`、`logger`、`cache`、`i18n`、`l10n`、`auth`、`casbin`、`middleware`、`view`、`builder`、`publish`、`seo`、`mcp` 保持顶级独立；
   - `contract` 严禁反向 import `service` / `model` / `builder/core`，也不引入泛型接口。
3. **禁止绕过或弱化门禁**：不得注释或放宽 `public/test/architecture/*` 与 `scripts/check-*.sh`。
4. **禁止在 Go 侧硬编码界面文案**：`siteurl` 迁移后的校验错误与表单标签必须走词条与 Jet 模板，不得把中文错误句或中文 `Label` 搬到新位置。

---

## 二、上篇：`internal/` 顶层清理与职责归位（T62-A / B / C）

### T62-A｜移除 `internal/siteurl`，收编站点路径模式规则
1. **纯路径模式处理一步归位至 `pkg/web/pathkit`**（与原 `pkg/pathkit` 合并，避免先迁顶级 `pkg/pathkit` 再二次搬迁）：
   - 迁入占位符常量（`{slug}`、`{id}`）、路径模式渲染函数与 `ValidatePattern`；
   - `ValidatePattern` 去掉硬编码中文 `fmt.Errorf`，改为返回可判定的哨兵错误或错误码，由上层映射为标准业务错误键。
2. **工程级 URL 规则收编至 `internal/module/project/contract`**：
   - 收编 `Kind*`、`DefaultURLPatterns`、`KnownURLKinds`、`URLPatternOf`、`URLPatternsOf`、`DetailPathForProject`；
   - 直接复用 `projectcontract.ProjectReader`，删除重复接口 `ProjectDetailReader`；
   - `KnownURLKinds` **移除中文 `Label` 字段**；后台站点设置页展示名回到对应 Jet 模板按 `Kind` 用全局 `t` 取词，补齐 `public/lang/{zh-CN,en-US}/project.json`（遵守 1–15 字符扁平 key 规范）。
3. **删除整个 `internal/siteurl` 与旧 `pkg/pathkit` 目录**，同步更新全部调用方（`project_settings_handle.go`、`site_settings_req.go`、`article_publish_handle.go`、`product_detail_template_*.go`、`siteurl_kinds_contract_test.go`、`AGENTS.md` 等）。

### T62-B｜移除 `internal/appcore`，恢复模块 `Deps` 显式依赖
1. **删除整个 `internal/appcore` 目录**。
2. **所有模块入口显式声明依赖**：
   - 遍历 `internal/module/*/inbound/http/*_router.go`：将 `Core *appcore.Core` 替换为 `Platform *platform.Platform`；
   - **按需声明 `Projects`**：仅实际调用工程读口的模块显式声明 `Projects projectcontract.ProjectReader`。
3. **组合根同步接线**：`internal/routers/routes.go`、`internal/routers/install_wiring.go` 不再构造 `appcore.Core`，直接分发 `Platform` 并按需传入 `Projects`。
4. **门禁、脚手架与文档同步**：
   - 改造 `public/test/architecture/appcore_core_test.go`（重命名为 `module_deps_contract_test.go`）：删去对 `internal/appcore` 的解析，保留对所有 `*_router.go` 单一 `*Deps`、禁 `*Config`/`*SetupDeps`、禁单独声明 `DB` 的校验；
   - 检查并同步 `scripts/check-page-endpoint-authz.py` 对 `m.platform.API` / `p.API` 的匹配规则；
   - 更新 `cmd/make-module/main.go`、引用 `internal/appcore` 的测试及 `AGENTS.md`（不变量 8）/`writing-gowp-modules` 技能/`docs/guide/modules.md`。

### T62-C｜拆解并移除 `internal/pipeline`
1. **按真实依赖层级分流（零循环依赖）**：
   | 原文件 | 新落点 | 依据 |
   |---|---|---|
   | `internal/pipeline/artifact_audit.go` | `pkg/publish` | 零内部依赖，纯产物审计工具 |
   | `internal/pipeline/guard.go`、`action_dependencies.go`、`structure_template.go` | `pkg/builder`（或随下组归入 `internal/builder/publish`） | 仅依赖 `pkg/builder` 与 `pkg/publish`（严禁进 `pkg/publish`） |
   | `internal/pipeline/site_lang.go` 中纯读站点设置的 `DefaultLocale` 等函数 | `internal/module/project/contract` | 仅依赖 `ProjectReader` 与站点设置；解除 `product_catalog.go` 对发布层的反向依赖 |
   | 其余应用侧发布编译编排（`publisher.go`、`compile_*.go`、`theme_merge.go`、`navigation_*.go`、`reference_snapshot.go`、`route_entries.go`、`site_lang.go` 编译路由部分） | **`internal/builder/publish`** | 应用侧装配层 |
2. **收口 3 处 `*/dto` 直连为只依赖 `contract`**（`compile_site.go` → `project/contract`、`navigation_adapter.go` → `navigation/contract`、`route_entries.go` → `publication/contract`）。
3. `internal/module/product/service/product_catalog.go` 改为调用 `projectcontract.DefaultLocale`，彻底断开 `product` 对发布编译包的依赖。
4. 迁移 `internal/pipeline/*_test.go` 至目标包，删除整个 `internal/pipeline` 目录，同步更新 `AGENTS.md`。

---

## 三、中篇：`pkg/` 同领域碎片包收拢（T62-D / E / F）

### T62-D｜HTTP 请求与站点路径微包收归 `pkg/web`（净减 8 个顶级包）
- `pkg/actor`（30 行）→ `pkg/web/actor`
- `pkg/reqscope`（245 行）→ `pkg/web/reqscope`
- `pkg/reqparams`（67 行）→ `pkg/web/reqparams`
- `pkg/backpath`（79 行）+ `pkg/safepath`（33 行）→ **合二为一**为 `pkg/web/safepath`
- `pkg/bulkids`（56 行）→ `pkg/web/bulkids`
- `pkg/sitehttps`（34 行）→ `pkg/web/sitehttps`
- `pkg/readyz`（72 行）→ `pkg/web/readyz`
- 同步更新全仓 import、`presentation_owner_test.go` 的 `allowedPkgDirs` 与 `AGENTS.md`。

### T62-E｜数据库与出站安全微包收拢（净减 2 个顶级包）
- `pkg/sqlsplit`（96 行，2 处引用）→ `pkg/database/sqlsplit`
- `pkg/ssrf`（82 行，9 处引用）→ `pkg/httpclient/ssrf`（只依赖标准库，不反向依赖 `httpclient`）

### T62-F｜存储域统一与超小工具归位（净减 ~5 个顶级包）
- `pkg/storage` + `pkg/upload` → 统一存储域（`pkg/storage` 为根磁盘与契约，`pkg/storage/upload` 承载上传策略）；
- `pkg/tree`（135 行）、`pkg/money`（22 行）、`pkg/sitetz`（77 行）、`pkg/staticasset`（131 行）→ 按真实职责分别收进 `pkg/utils` / `pkg/publish` / `pkg/web` 子包（合并前用 `go list -f '{{.Imports}}'` 校验零循环依赖）；
- 同步清理 `allowedPkgDirs` 与 `AGENTS.md`，使 `pkg/` 顶级目录收敛至 ~43 个清晰领域包。

---

## 四、下篇：对标 Laravel `route()` 的命名路由与 URL 体系（T62-G / H / I）

### T62-G｜`pkg/web` 命名路由注册与反向 URL 生成器
- 路由注册支持链式 `.Name("admin.product.edit")`（返回 `*RouteHandle`，全局唯一，重名启动期直接 panic 暴露冲突）；
- `*web.Router` 提供只读反向生成：
  ```go
  url, err := router.URL("admin.product.edit", "project", projectID, "product", productID)
  // 匹配 {id} 的参数自动 PathEscape 填进路径段（安全处理中文、空格、?、#、% 等任意名称），
  // 其余参数按键名排序 QueryEscape 拼查询串（跳过空值，保证确定性），缺必填路径参数返回明确错误。
  ```
- 提供 `Router.RouteNames() []string` 供静态检查与诊断页消费；补齐 `pkg/web/named_route_test.go`（含 `-race` 并发读、中文/特殊字符路径编码、重名 panic、缺必填参数报错）。

### T62-H｜Jet 模板 `route()` 全局函数 + 消除 `safeURL((queryURL(...)))` 套娃
- `pkg/view/jet` 新增只读路由反查端口（启动期由 `internal/routers` 注入 `router.URL`，无全局可变状态）；
- 注册模板全局函数 `route(name, kv...)`（内部自动走 `safeURL` 白名单，缺失路由名在开发期报错、生产期记告警并安全降级 `#`）；
- 升级 `cmd/jetcheck`：
  - `-url-only` 安全白名单放行内部已强制过 `safeURL` 的 `queryURL` / `pageBase` / `route`；
  - 新增 `route("...")` 路由名静态校验，拼错路由名门禁期直接报红；
- 清理全仓模板冗余的 `safeURL((queryURL(...)))` / `safeURL((pageBase(...)))` 双层套娃。

### T62-I｜核心后台路由命名与模板迁移
- 为 `product`、`content`、`order`、`page`、`admin`、`sysconfig`、`inventory` 等核心后台路由补齐规范 `.Name("admin.<mod>.<action>")`；
- 将对应后台模板与 `createdLink(...)` 中的手写路径替换为 `route(...)`；
- 更新 [docs/ui-components.md](file:///home/sky/project/go/wp/docs/ui-components.md) 与 [docs/guide/modules.md](file:///home/sky/project/go/wp/docs/guide/modules.md)。

---

## 五、终态总验收清单（每段独立 commit、独立过门禁）

```bash
# 1. 确认已删除目录无残留引用（均应无输出）
ls internal/siteurl internal/appcore internal/pipeline 2>&1 || true
rg "go_wp/internal/(siteurl|appcore|pipeline)" internal/ pkg/ cmd/ public/test/
rg 'internal/module/[^"]+/dto"' internal/builder/publish/
rg "go_wp/internal/builder/publish" internal/module/product/

# 2. 编译、静态检查与核心并发测试
go build ./...
go vet ./...
go test -race -count=1 ./pkg/web/... ./pkg/view/... ./pkg/database/... ./pkg/httpclient/... ./pkg/storage/... ./cmd/jetcheck/... ./public/test/viewtest/...

# 3. 门禁全集与 URL 独立检查
go run ./cmd/jetcheck -url-only
bash scripts/check-all.sh
```
