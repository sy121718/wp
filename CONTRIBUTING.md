# 贡献指南

面向第一次拿到这个仓库的人。读完这份能把项目跑起来、改一处代码、跑对门禁、把改动提出来。


## 1. 动代码前必读

| 文件 | 为什么先读 |
|---|---|
| [`AGENTS.md`](AGENTS.md) | 全仓通则、架构不变量、验证流程与任务技能索引 |
| [`internal/module/CLAUDE.md`](internal/module/CLAUDE.md) | 模块索引、层职责与契约入口。改动前阅读目标模块 README |
| [模板工作索引](internal/templates/CLAUDE.md) | Jet 部件、原生交互、表单、媒体、画布与多端验收入口 |
| [`public/test/CLAUDE.md`](public/test/CLAUDE.md) | 测试目录组织、命名约定、测试配置与执行边界 |

## 1.1 架构一句话

[响应协议](AGENTS.md#响应协议)由路由声明。页面和局部界面使用 HTML，仅需提示的写入使用 Action，数据接口使用 JSON。开发时参照[请求指南](docs/guide/http-and-writes.md)和[后台 Jet 技能](.agents/skills/admin-ui-jet-native/SKILL.md)。

## 2. 本地起步

### 2.1 依赖

- **Go**（按 [go.mod](go.mod) 的 go 指令准备工具链）
- **GNU Make**
- **PostgreSQL**（本机实例；本机开发不依赖 Docker）
- **Redis**（必需组件，不是可选缓存 —— 会话依赖它）
- **Node.js**（工作台与部分浏览器测试需要；不参与生产资产构建）

版本基线：**开发、CI、生产必须同一大版本**。测试大版本在[版本清单](public/test/support/versions.go)声明。[版本测试](public/test/support/versions_test.go)检查 CI 服务镜像和已声明的生产版本，实际部署环境另行核对。

改动数据库版本时三处同步：
1. `public/test/support/versions.go` 的 `TestPostgresMajor` / `TestRedisMajor`
2. `.github/workflows/go-test.yml` 的 `services.*.image`
3. [CI 工作流](.github/workflows/go-test.yml)中的 `GOWP_PRODUCTION_VERSIONS`，以及部署机的实际版本

`GOWP_PRODUCTION_VERSIONS` 是**生产版本的唯一声明处**（例如 `postgres=16,redis=7`）。它为空时
对账测试用 `t.Log` 记录未核对，需加 `-v` 查看。本地可不设，
CI 的 integration job 必须设。`go.mod` 不表达数据库版本，示例配置见 [`config.yaml.example`](config.yaml.example)。

### 2.2 配置

```bash
test -f config.yaml || cp config.yaml.example config.yaml
go mod download
go run ./cmd/assetbuild
go run ./cmd/wp check
```

按[配置示例](config.yaml.example)核对所需分组和环境变量。

- 数据库连接默认读 `database` 段；`GOWP_DATABASE_*` 环境变量会覆盖同名字段。
- 生产口令不要写进 YAML：`database.password` 推荐用 `GOWP_DATABASE_PASSWORD` 注入，`auth.session_secret` 走 `GOWP_AUTH_SESSION_SECRET`。

### 2.3 结构与系统数据

```bash
go run ./cmd -migrate-only
```

数据库结构的唯一来源是 [`public/schema/`](public/schema/)：一表一文件 `tables/<表>.sql`，外加 `base.sql`（扩展、schema、函数）、`defaults.sql`（启动期默认值）与 `order.txt`（系统数据装载顺序）。表文件按 `-- @phase pre|ddl|constr|idx|fk|comment|data` 分段，改结构、改系统初始数据都直接改对应段，不再追加逐版本迁移。

- `schema.Apply` 是唯一装载入口：空库一次事务内建完并写 `sys_baseline` 水位；已有同摘要水位直接返回；摘要不符**拒绝重放**（历史结构无法可靠回退）。
- `go run ./cmd -migrate-only` 走同一入口，并补齐月分区；完成后立即退出，不监听端口。它**不受 `database.run_migrations` 约束**，那个开关只管服务启动时是否自动载入。
- 已完成结构变更的现有库先用 `bash scripts/schema-adopt.sh --db <库>` 核验。已有水位时加 `--refresh`。确认差异、备份与授权后再加 `--apply`，刷新水位时还可能删除已退役空表。详见[接入脚本](scripts/schema-adopt.sh)。
- 系统资源、权限、字典和默认配置写到对应表。系统词条维护在 [public/lang](public/lang/)，业务数据不进 `public/schema`。
- 测试不跑迁移链：`support.NewMigratedPGTestDB` 克隆的模板库由 `public/schema` 建好；要加表或改约束就改表文件。

### 2.4 起服务

```bash
go run ./cmd/wp serve # 先生成模块接线，再运行主程序
# 已安装 air 且需要热重载时，改用 bash scripts/dev.sh
```

访问 `http://127.0.0.1:8080`。健康检查：`GET /livez`（存活）、`GET /readyz`（就绪）。

调整模块登记、构造签名或依赖时，先看[模块接入指南](docs/guide/modules.md)。运行 `go run ./cmd/wp wire` 刷新 `internal/routers/wiring_gen.go`，核对差异后与源码一同提交。[Air](.air.toml) 会在保存 Go 源文件后自动生成并重启。直接运行 `go build`、`go test` 或使用 IDE 默认的 Go 运行配置时，需要自行更新接线。

## 3. 门禁

日常按[测试通则](AGENTS.md#测试)选择相关用例和单项脚本。仅在用户明确要求整仓验收时执行全量命令。

| 命令 | 覆盖 | 是否依赖数据库 |
|---|---|---|
| `go run ./cmd/wp check` | 只读核验模块接线和清单 | 否 |
| `bash scripts/check-all.sh` | 无依赖组（`PLAIN_SCRIPTS`） | 否 |
| `bash scripts/check-all.sh --db-only` | 需要 PostgreSQL 的那组（`DB_SCRIPTS`，须先 `go run ./cmd -migrate-only`） | 是 |
| `bash scripts/check-all.sh --with-db` | 上两组全跑 | 是 |
| `gofmt -l internal/ pkg/ public/ cmd/ config/` + `go vet ./...` | 格式与静态检查 | 否 |
| `go test -race ./pkg/... ./internal/... -count=1 -timeout 20m` | CI 竞态检测 | 否 |
| `go test ./... -count=1` | 全量（feature + unit） | 部分用例 |
| `go test ./pkg/... ./internal/... ./cmd/... ./config/... ./public/schema/... -count=1` | 不依赖数据库的包 | 否 |

统一入口脚本是 [`scripts/check-all.sh`](scripts/check-all.sh)，模式为默认（无依赖组）/ `--db-only` / `--with-db`，末尾打印「✓ 全部门禁通过（模式，共 N 个脚本）」。
**具体脚本清单以 `scripts/check-all.sh` 的 `PLAIN_SCRIPTS` / `DB_SCRIPTS` 为准**，本文件不抄名单（会随增删过期）；脚本清单与用途见 [`scripts/README.md`](scripts/README.md)。

每个脚本拦什么、判据是什么、豁免怎么记账 → 见各脚本的说明与 `scripts/check-all.sh`。
