# 框架开发手册（分主题）

本目录是 `go_wp` 的**落地开发手册**：给二开开发者与新会话 AI 使用，按主题给出真实签名、最小可复制模板与验收命令。

全仓通则与任务技能见 [AGENTS.md](../../AGENTS.md)。业务改动从[模块索引](../../internal/module/CLAUDE.md)与目标模块 README 开始，手册提供用法和示例。
后台模板写法见 [后台 UI 部件手册](../ui-components.md)；首次上手见 [二开快速上手](../quickstart.md)；按调用链查 [框架入口索引](../framework-contracts.md)。

## 适用角色

- 新增业务模块 / 新页面 / 新写端点的后端开发者与 AI。
- 需要改数据库结构、RLS、事务与分页的开发者。
- 需要扩展可视化组件或发布链路的开发者。
- 需要排查架构门禁失败的维护者。

## 主题索引

| 手册 | 内容 |
|---|---|
| [modules.md](modules.md) | 模块接线、契约与 DTO 的复用条件、清单和套件、任务与缓存 |
| [database.md](database.md) | `public/schema` 分段、模块词条分片、model 无列型 tag、`rls` 与泛型事务、`pagination.Result[T]` |
| [http-and-writes.md](http-and-writes.md) | `pkg/binding` 三种绑定入口、控制器直接返回服务结果、视图绑定、操作回执与错误出口、`cmd/write-contracts` |
| [auth-and-site-face.md](auth-and-site-face.md) | 后台 Casbin 数据库策略、`/api/site/**` 访客面、`guard.json` 访问守卫 |
| [builder-and-publishing.md](builder-and-publishing.md) | `core.AtomSpec[P]`、`make-component`、`assetbuild`、动态字段、静态发布管线 |
| [testing-and-gates.md](testing-and-gates.md) | 单测/feature 分层、常用验收命令、高频门禁报错定位 |

## 配套资源

- [docs/ui-components.md](../ui-components.md)：后台列表壳、表单壳、字段、抽屉、原生交互与区域更新。
- [docs/quickstart.md](../quickstart.md)：组件、跨模块依赖、后台页面与已有库受控升级。
- [internal/module/CLAUDE.md](../../internal/module/CLAUDE.md)：模块目录的真实局部约定。
- [internal/templates/CLAUDE.md](../../internal/templates/CLAUDE.md)：模板侧落地契约。
- [pkg/CLAUDE.md](../../pkg/CLAUDE.md)、[public/CLAUDE.md](../../public/CLAUDE.md)、[public/test/CLAUDE.md](../../public/test/CLAUDE.md)：对应目录细则。

## 通用工作流

先读 [AGENTS.md](../../AGENTS.md) 的「流程」「测试」，再按改动寻找真实入口和对应的用例。首次准备前端资产见 [快速开始](../../README.md)。比如核对表单输入来源时，可单独运行以下已登记的用例。

```bash
go test ./pkg/binding -run '^TestFormDoesNotMergeQueryString$' -count=1 -v
```

检查目标是否实际执行。涉及数据库时，另选对应模块的真实 PG 业务用例。

## 按角色阅读路径

| 角色 | 建议顺序 |
|---|---|
| 新后端开发者 | modules → database → http-and-writes → testing-and-gates |
| 后台页面开发 | modules → [UI 部件手册](../ui-components.md) → http-and-writes |
| 组件/发布开发 | builder-and-publishing → database → testing-and-gates |
| 权限/访客面 | auth-and-site-face → http-and-writes → testing-and-gates |
| 新会话 AI | 先读全仓通则，再按任务查技能、目录说明和对应主题；写代码前对照真实源码签名 |

## 目录速查

```text
internal/module/<mod>/   模块（contract/dto/enums/model/service/http，按需增设 tasks、outbound）
internal/routers/        组合根，modules.go 登记，wiring_gen.go 为生成的接线
pkg/web/                 请求底座与 Result 出口（Ctx.View/Fragment/Block、web.OK/SuccessMessage/Err）
pkg/view/                视图装配（InstallOnRouter）与 Jet 失败出口
pkg/view/engine/         内化 Jet 引擎
pkg/view/jet/            应用渲染适配与请求作用域
pkg/view/ui/             公共后台模板、控件与资产
pkg/builder/             可视化组件与构建期编译
pkg/publish/             发布存储、产物、访问守卫元数据
internal/templates/      Jet 模板、应用资产与共享渲染适配
public/schema/           数据库结构唯一来源（一表一文件）
public/test/             feature 链路与 architecture 门禁
```

## 常用命令速查

```bash
go run ./cmd/make-module <name>  # 新业务模块骨架（六件套 + 模板 + schema/词条）
go run ./cmd/make-component <n>  # 新可视化组件骨架
bash scripts/dev.sh              # 使用 Air，保存 Go 源码后自动更新接线并重启
go run ./cmd/wp wire             # 单独更新接线，直接用 go build 或 IDE 运行前执行
go run ./cmd/wp check            # 只读校验接线与清单
go run ./cmd/wp serve            # 生成接线并启动
go run ./cmd/wp build -o app     # 生成接线并构建主程序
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

- 本目录只写「怎么用」：真实签名、最小示例、验收命令；通则链接到根文档，专项约定链接到对应技能。
- 新增/改名源码符号后同步本目录示例；示例必须能在当前仓库编译或直接粘贴使用。
- 新增主题文档时先在 README 索引登记，再在 quickstart/README 挂入口；不引用不存在的 `docs/*.md`（门禁 `TestNoDanglingDocsPointers`）。
