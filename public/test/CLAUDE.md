# public/test 约定

执行范围见[测试通则](../../AGENTS.md#测试)，选用例与门禁见[测试技能](../../.agents/skills/testing-and-arch-gates/SKILL.md)。

## 结构
- 业务接口链路优先放 `<mod>/feature/*_test.go`，跨模块链路放 `feature/`，基建放 `support/`。模块内测纯逻辑与装配，组件测试随组件包。
- 真实浏览器交互放 `ui/`（`//go:build uitest`，需要 debug 模式服务与本机 Chrome），基座是 `pkg/test/browser`；`scripts/ui-gate.sh` 是它的门禁入口。
- `architecture/` 是纯静态架构门禁（Controller 形状、分层边界、SQL/JSON/模板判据）；`viewtest/` 是真实 Jet 渲染作用域与失败出口的集成测试。
- 用例名说清「谁在什么条件下应当怎样」；一个函数一个断言主题。

## 测试夹具

- 真实业务表使用 [support.NewMigratedPGTestDB(t)](support/migrated_db.go) 克隆已载入 `public/schema` 的模板库。用例不手抄生产表、不用 AutoMigrate 替代，不跑迁移链或重放种子。
- 仅当验证空库初始化或旧结构本身时，用 [support.NewPGTestDB(t)](support/pgtest.go) 创建隔离空库并处理返回的 error。业务 feature 不走此路径。
- 假时钟、内存队列、缓存、存储和 HTTP 断言见 [test.New(t)](../../pkg/test/harness.go)。同时需要真实库时通过 `test.WithDB(db)` 注入克隆库。生产代码不得导入 `pkg/test`，见[测试边界](architecture/testkit_boundary_test.go)。

## 断言判据
- 断言**等式**而不是各自的值（两侧之和 == 总量；两种粒度展开后相等）。
- 错误响应：断言状态码 + 对外文案；断言**不含**内部原文（SQLSTATE / 表名 / 列名）。
- 页面渲染：断言真实 HTML 片段（含闭合标签），不要只断言状态 200。
- 计数类断言要写清口径（哪批行、哪个时间窗）。

## 执行
- 默认按包和 `-run` 选本次相关用例。真实 PG feature 每模块收尾整包一次。并发敏感功能加 `-race`。真实浏览器验收见[浏览器技能](../../.agents/skills/browser-e2e/SKILL.md)。
- 检查 PG、Redis 与浏览器前置条件。记录跳过原因，必需依赖缺失时不能把跳过算作通过。
- **模板 `route()` 的测试端口由 `public/test/support` 的 `init` 统一装配**（源码路径推出仓库根，解析全仓 `internal/module/*/inbound/http/*_router.go` 的命名路由），导入该包的页面测试不必逐包 `TestMain`。若端口安装失败，链接可能降级为 `#`，应断言实际目标。组合根装配（`routers.StartAssembly`）会把进程级端口改成装配出的 router（debug 下还是严格模式），`support.SetupTestBootstrap` 收尾恢复原端口，避免同包后续测试按残缺路由表求值。断言页面链接时按「渲染出的 HTML」或「模板源的 `route("名", ...)` 调用」写，不写手抄路径。
