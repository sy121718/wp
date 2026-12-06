# 框架开发手册（分主题）

本目录是 `go_wp` 的**落地开发手册**：给二开开发者与新会话 AI 使用，按主题给出真实签名、最小可复制模板与验收命令。

**规则源只有一份**：[AGENTS.md](../../AGENTS.md)。本目录只回答「怎么正确写」，不复制、不派生架构判据；判据冲突时以 AGENTS.md 为准。
后端模板写法见 [后台 UI 部件手册](../ui-components.md)；首次上手见 [二开快速上手](../quickstart.md)；框架契约摘要见 [framework-contracts.md](../framework-contracts.md)。

## 适用角色

- 新增业务模块 / 新页面 / 新写端点的后端开发者与 AI。
- 需要改数据库结构、RLS、事务与分页的开发者。
- 需要扩展可视化组件或发布链路的开发者。
- 需要排查架构门禁失败的维护者。

## 主题索引

| 手册 | 内容 |
|---|---|
| [modules.md](modules.md) | 模块目录、单一 `Deps`、`New`/`Link`/`Setup`/`Tasks`、contract = dto 别名、组合根接线、5k–20k 黄金粒度 |
| [database.md](database.md) | `public/schema` 分段、模块词条分片、model 无列型 tag、`rls` 与泛型事务、`pagination.Result[T]` |
| [http-and-writes.md](http-and-writes.md) | `pkg/binding` 三对绑定入口、控制器 `(web.Result, error)` 出口、成功/失败与协议声明、`cmd/write-contracts` |
| [auth-and-site-face.md](auth-and-site-face.md) | 后台 Casbin 数据库策略、`/api/site/**` 访客面、`guard.json` 访问守卫 |
| [builder-and-publishing.md](builder-and-publishing.md) | `core.AtomSpec[P]`、`make-component`、`assetbuild`、动态字段、静态发布管线 |
| [testing-and-gates.md](testing-and-gates.md) | 单测/feature 分层、常用验收命令、高频门禁报错定位 |

## 配套资源

- [docs/ui-components.md](../ui-components.md)：后台列表壳、表单壳、字段、抽屉、短标签与 HTMX 标准配对。
- [docs/quickstart.md](../quickstart.md)：三个高频配方（组件、跨模块依赖、后台页面）。
- [internal/module/CLAUDE.md](../../internal/module/CLAUDE.md)：模块目录的真实局部约定。
- [internal/templates/CLAUDE.md](../../internal/templates/CLAUDE.md)：模板侧落地契约。
- [pkg/CLAUDE.md](../../pkg/CLAUDE.md)、[public/CLAUDE.md](../../public/CLAUDE.md)、[public/test/CLAUDE.md](../../public/test/CLAUDE.md)：对应目录细则。

## 通用工作流

```bash
# 1) 首次克隆 / 改动 TS/CSS 源后先生成前端资产（go:embed 依赖）
go run ./cmd/assetbuild

# 2) 每次改动后：定向测试 → 本次相关门禁 → 收尾
go build ./...
go test ./internal/module/<mod>/... ./public/test/<mod>/...
bash scripts/check-write-attributes.sh
bash scripts/check-i18n-keys-seeded.sh
```

- 日常只为本次改动跑定向用例；**不要**随手 `go test ./...`（全量只在明确要求时执行）。
- 真实 PG feature 测试很贵：开发期用 `-run` 指到具体用例，整包每模块收尾跑一次。
- 门禁是「会变红的判据」：先修根因，不放宽判据、不加兼容层。

## 按角色阅读路径

| 角色 | 建议顺序 |
|---|---|
| 新后端开发者 | modules → database → http-and-writes → testing-and-gates |
| 后台页面开发 | modules → [UI 部件手册](../ui-components.md) → http-and-writes |
| 组件/发布开发 | builder-and-publishing → database → testing-and-gates |
| 权限/访客面 | auth-and-site-face → http-and-writes → testing-and-gates |
| 新会话 AI | 先读 AGENTS.md 的分层表与红线，再按任务读对应主题；写代码前对照真实源码签名 |

## 目录速查

```text
internal/module/<mod>/   模块（contract/dto/enums/model/service/inbound[/outbound]）
internal/routers/        组合根：显式 New/Link/Setup、路由与 MCP 注册
pkg/web/                 请求底座与 Result 出口（Ctx.View/Fragment/Block、OK/Success/Err）
pkg/view/                视图装配（InstallOnRouter）与 Jet 失败出口
pkg/view/ui/             公共后台模板、控件与资产（唯一 UI 实现）
pkg/builder/             可视化组件与构建期编译
pkg/publish/             发布存储、产物、访问守卫元数据
internal/templates/      Jet 模板与静态资产（前端层）
public/schema/           数据库结构唯一来源（一表一文件）
public/test/             feature 链路与 architecture 门禁
```

## 常用命令速查

```bash
go run ./cmd/make-module <name>  # 新业务模块骨架（六件套 + 模板 + schema/词条）
go run ./cmd/make-component <n>  # 新可视化组件骨架
go run ./cmd/module-info         # 模块声明；-suite commerce 看套件裁剪清单
go run ./cmd/assetbuild          # 前端资产（go:embed 依赖）
go run ./cmd/gen-components      # 组件注册表
go run ./cmd/write-contracts     # 写端点契约（字段门禁数据源）
go build ./...                   # 编译
go test ./internal/module/<mod>/...                  # 模块单测
go test ./public/test/<mod>/feature -run <Case>      # 真实 PG 定向
go test ./public/test/architecture -run <Gate>       # 架构门禁
bash scripts/check-all.sh        # 全量门禁（明确要求时）
```

## 文档维护约定

- 本目录只写「怎么用」：真实签名、最小示例、验收命令；判据只引用 AGENTS.md。
- 新增/改名源码符号后同步本目录示例；示例必须能在当前仓库编译或直接粘贴使用。
- 新增主题文档时先在 README 索引登记，再在 quickstart/README 挂入口；不引用不存在的 `docs/*.md`（门禁 `TestNoDanglingDocsPointers`）。
