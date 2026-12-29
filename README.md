# go_wp

[中文贡献指南](CONTRIBUTING.md)

go_wp 是 CMS、可视化建站工具与静态发布引擎。后台编辑页面文档和内容，构建器把它们编译为不可变 HTML/CSS/JS，发布存储负责激活 URL。同一工程可管理多个前台站点。访客整页来自各站已激活的静态产物，购物车、会话等实时交互走对应业务入口。

项目处于开发阶段，协议和扩展接口仍在整理。上面这些能力的成熟度与接入范围各不相同，不能把「模块存在」等同于已具备完整的开源发行。

## 能力概览

下面这些是**已经跑通并带测试**的路径，不是规划清单：

- **可视化建站**：组件库 + Page Document 文档协议 + 工作台画布；组件自带模板、样式与增强资产，经 `go:embed` 打进二进制。
- **自动发布实例**：内容与展示模板组合成 PresentationInstance，与手工 Page 共用同一编译与发布管线。
- **静态发布引擎**：不可变 Artifact + 内容寻址资源 + URL 激活与回滚；发布前可预览，且预览字节 == 发布字节。
- **访客业务**涵盖商品筛选、实时可用量、站内搜索和交易操作。普通页面加载无需解释文档或查询控制面数据库。
- **CMS**：文章、媒体库、复用区块、分类与标签。
- **商品与库存**：商品 / 变体 / 属性 / 分类 / 品牌 / 标签 / 定价工具 / 捆绑配置；仓库、库存真源、流水、物料清单、货源、采购入库。
- **交易链路**：购物车（客户端签名 cookie）、结算、订单状态机、优惠码、退货入库、访客订单自助查询。
- **站点运营**：SEO 评分、sitemap、结构化数据、内链建议、多语言站、多主题、访问统计、邮件、访客账号。
- **治理**：Casbin 三层鉴权链、权限点与菜单 seed、主数据字段级审计（append-only）、构建任务队列。

架构判据见 [AGENTS.md](AGENTS.md)。按问题查 [框架入口索引](docs/framework-contracts.md)，旧做法的来龙去脉见 [架构演进与重构复盘](docs/architecture-evolution.md)。

## 架构

```text
CMS 内容 + Page / ContentTemplate
              ↓
DocumentSnapshot + BuildContext + Registry
              ↓
Publish Compiler → 不可变 Artifact
              ↓
ArtifactStore → PublicationStore 激活 → Static Server / CDN

实时交互 → 明确注册的访客业务端点 → 模块服务
```

Page 是手工页面；PresentationInstance 是由内容与展示模板生成的自动发布实例。两者共享编译与发布管线。Blueprint 只初始化页面，后续修改不传播。

技术栈包括 Go 1.27、仓内 HTTP 底座 `pkg/web`、内化 Jet 引擎、PostgreSQL、Redis 与 Casbin。后台采用 MVC + Service，Jet 输出原生 HTML，共享 TypeScript 处理局部交互。输入编码和响应形态分别见 [请求与响应指南](docs/guide/http-and-writes.md)。

## 快速开始

按 [go.mod](go.mod) 准备 Go 工具链，并安装本机 PostgreSQL 与 Redis。首次运行从 `config.yaml.example` 创建本地 `config.yaml`，配置连接和会话密钥，保留已有配置。以下以新的本地开发库为例。

```bash
go mod download
go run ./cmd/assetbuild
go run ./cmd/wp check         # 核对提交的模块接线和清单
go run ./cmd -migrate-only   # 载入结构、系统数据与月分区后退出
# 幂等初始化管理员账号（密码经环境变量传入，禁止命令行明文；重复执行不覆盖已有账号）
GOWP_INIT_ADMIN_PASSWORD='<强密码≥12位含字母与数字/符号>' \
  go run ./cmd -init-admin -init-admin-username opsadmin
go run ./cmd/wp serve        # 生成模块接线并启动 HTTP 服务
```

安装 Air 后可改用 `bash scripts/dev.sh`。保存模块或主路由的 Go 文件时，[Air](.air.toml)自动更新接线、重新编译并重启。启动后访问 `http://127.0.0.1:8080`。健康检查：`GET /livez`（存活）、`GET /readyz`（就绪）。

> **安全提示**：`public/schema/tables/sys_admin.sql` 仍包含历史默认 `admin` 种子行（后续 schema 专项需清理或分离）；生产部署请勿依赖默认种子或开发快登，初始化新管理员后务必禁用/轮换遗留默认账号。
>
> **工具边界**：`wp doctor -config <path>` 支持在脱离源码仓的纯发行目录中独立运行（无 `go.mod` 时回落当前目录并校验内嵌 schema/lang 摘要；其余 `wp` 子命令仍需源码仓）；`go run ./cmd/wp module:info -suite <name>` 输出的是**套件裁剪计划**，并非运行时插件开关（运行时按主路由清单挂载）；`go run ./cmd/wp openapi` 导出的是基于权限目录与平台入口的 **API 路径目录 JSON**（不含完整 DTO schema）；`make:event` 对应的 `pkg/event` 总线当前未在组合根全局装配。

完整的本地起步、门禁含义、测试约定与提交要求见 [CONTRIBUTING.md](CONTRIBUTING.md)。

数据库连接读配置里的 `GOWP_DATABASE_*`；服务启动时是否自动载入结构由 `database.run_migrations` 控制（`true` 自动执行，`false` 需要手动跑 `-migrate-only`）。

`scripts/` 下有两类脚本，用途不同：

- **当前入口**：`dev.sh`（本地起服务）、`check-*.sh`（CI 门禁，由 `scripts/check-all.sh` 统一调用）。
- **发行与部署辅助**：`build-release.sh`（通用单实例打包）、`deploy.sh` 与 `server-deploy.sh`（无硬编码默认值的参数化切版脚本；目标主机/路径/配置/进程管理须显式传入）。
首次构建及修改前端源码后的资产准备见上方快速开始。

## 目录

| 路径 | 职责 |
|---|---|
| `cmd/`、`config/` | 进程入口、配置与生命周期装配 |
| `pkg/builder/` | 文档协议、组件注册、受限样式编译、产物生成 |
| `pkg/builder/components/` | 通用组件实现及就近嵌入的模板、样式、增强资产 |
| `internal/builder/extensions/` | 业务组件、预设与数据适配，装配时注册接入 |
| `internal/module/` | CMS、页面、发布、后台及业务模块；跨模块经契约协作 |
| `internal/templates/` | 应用模板、专用资产及嵌入适配 |
| `pkg/view/ui/`、`pkg/builder/editor/` | 公共 UI 与编辑器资源 |
| `internal/routers/` | [主路由登记](internal/routers/modules.go)、生成的装配代码与生命周期 |
| `pkg/` | 基础设施能力 |
| `public/schema/` | 数据库结构与系统初始数据（一表一文件） |
| `public/lang/` | 系统词条默认值 |
| `public/test/` | 功能、集成测试与测试支撑 |

应用静态资源由 [资产入口](internal/templates/static_embed.go) 组合。配置、上传媒体与发布产物需要独立持久化和备份。`GO_WP_ARTIFACT_ROOT` 默认 `public/runtime/artifacts`，激活根为 `<root>/public/active`，下分站点发布空间，见 [发布根目录](pkg/publish/root.go)。

**从模块目录调整前的版本升级时**，词条备注里的源码路径已更新，内嵌词库摘要也随之变化。已有库启动前先[核验词库摘要与差异](docs/i18n-l10n-upgrade.md#模块目录迁移后的词库核验)。

## 接入业务模块

给现有模块加路由，只改模块的 `http/<模块名>_router.go` 和对应处理器。需要后台任务时，`tasks/` 和 `http/` 同级。

运行 `go run ./cmd/wp make:module -display 公告 notice` 建立模块。在[主路由](internal/routers/modules.go)导入 `noticehttp "go_wp/internal/module/notice/http"`，在 `ModuleManifests()` 中增加一项。

```go
noticehttp.Manifest(),
```

跨模块调用时，在本模块的 `Deps` 中声明需要的接口。生成器会找到类型匹配的唯一实现，并按依赖顺序生成构造代码。组合根只需上面的导入和登记。

使用 Air 开发时，保存后会自动重新生成。也可以用 `go run ./cmd/wp serve` 生成并启动。直接用 `go build`、`go test` 或 IDE 运行主程序时，请先执行 `go run ./cmd/wp wire`。提交前用 `go run ./cmd/wp check` 核验，把[生成的文件](internal/routers/wiring_gen.go)与源码一起提交。

用 `go run ./cmd/wp deps customer` 查看客户模块的依赖来源和源码行号，用 `go run ./cmd/wp deps order --used-by` 反查直接使用订单模块的地方。[查询命令](docs/guide/modules.md#查询模块依赖)只读分析源码，不启动服务或改写生成文件。

路由、清单和可选任务共用同一次登记。登记不会升级现有数据库或授予角色权限。建表、授权和积分模块调用订单服务的示例见[模块接入指南](docs/guide/modules.md)。

## 本地构建

生产构建在 Git 工作区先核验接线，再按包路径构建，保留 VCS 信息供组件变更识别。

```bash
go run ./cmd/wp check
go run ./cmd/wp build -o app
```

组件实现变化后，已发布 Artifact 不会自行改变；启动时可标记待重建页面，再经重建或发布流程更新。

## 生产部署检查清单

开发模式包含便捷登录和宽松的跨域回退。生产部署前核对实际生效的配置。

| 配置 | 生产取值 | 误配的表现 |
|---|---|---|
| `server.mode` | `release` | debug 实例注册 `/admin/dev-login`（无需凭据的登录入口）、未配白名单时反射任意 Origin |
| `server.cors_allowed_origins` | 显式列出后台域名 | release 下白名单为空会拒绝一切跨域（fail-closed，不会静默放开），需要跨域访问的运维台连不上 |
| `server.site_https` | `true` | 站点对外的协议真源。未显式配置时 release 默认 `true`；只有明确声明纯 HTTP 站点才写 `false`。错写 `false` 会让会话 cookie 丢掉 `Secure` |
| `server.debug_allow_public` | `false` | 为 `true` 时 debug/test 绑定全部网络接口（默认只绑 `127.0.0.1`），启动日志会有一条醒目警告 |
| `auth.session_secret` | ≥32 字符随机值 | release 下弱密钥直接拒绝启动 |

反向代理需传递正确的 Host，供站点解析使用。`server.trusted_proxies` 显式配置可信代理 CIDR，未配置时使用直连地址。客户端地址解析见 [ClientIP](pkg/web/context.go)，代理信任的装配见 [进程入口](cmd/main.go)。

## 验证与契约生成

按 [AGENTS.md](AGENTS.md)「测试」「流程」选择范围。以下命令按任务选用。

```bash
# 工作台完整检查：要求 Node，只用于开发验证，不参与生产打包
bash scripts/check-workbench.sh

# 修改组件的对齐重复项声明后生成；生成文件随源码提交
go run ./cmd/workbench-contracts
go run ./cmd/workbench-contracts -check
```

工作台契约测试会检查对应生成文件是否过期。模块接线单独用 `go run ./cmd/module-wire -check` 核验。没有 Node 时部分 JS 检查会跳过，完整工作台检查则明确失败。数据库测试应使用专用测试实例，可通过 `PGHOST`、`PGPORT`、`PGUSER`、`PGPASSWORD`、`PGDATABASE` 和 `TEST_REDIS_ADDR` 配置；部分测试支持容器回退。验收时须检查 skip 原因，不能只看退出码。

不依赖数据库的交互验证页是按需启动的**手工夹具**：起一个回环地址站点并常驻到 duration 结束，不会自己跑完，因此不进默认验收。两者在常驻前都会自检页面与静态资源，取不到就直接失败。

```bash
# 编辑器 repeater：真实面板、控件、撤销逻辑与编译器，文档只保存在内存
GOWP_REPEATER_BROWSER=1 GOWP_REPEATER_BROWSER_DURATION=10m \
  go test ./internal/module/workbench/http \
  -run TestRepeaterBrowserFixture -v -timeout 20m

# 后台分类 / 品牌 / 标签列表页
GOWP_ADMIN_UI_BROWSER=1 GOWP_ADMIN_UI_BROWSER_DURATION=10m \
  go test ./public/test/product/feature \
  -run TestAdminUIBrowserFixture -v -timeout 25m
```

短时冒烟把 duration 设成 `30s`。repeater 夹具不覆盖完整登录、持久化发布或画布交互；后台夹具只验证列表页骨架与公共控件。

## 阅读入口

[AGENTS.md](AGENTS.md) 维护全仓通则并[按任务索引技能](AGENTS.md#按任务阅读)。业务改动先从[模块索引](internal/module/CLAUDE.md)进入对应模块 README，核对职责、契约和测试。

- [贡献指南](CONTRIBUTING.md) 和 [二开速查](docs/quickstart.md) 提供起步方法。
- [架构概览](architecture.md) 展示部署形态，[专题手册](docs/guide/README.md) 和各目录的 CLAUDE.md 用于定位实现。
- [`docs/seo-traffic.md`](docs/seo-traffic.md)：流量采集、SEO 报告、知识库、技能与 AI 任务工作流的运行口径与验收记录。

## 许可与贡献

本仓库以 MIT 许可证发布，全文见 [LICENSE](LICENSE)。

发现安全漏洞请按 [SECURITY.md](SECURITY.md) 私下报告，**勿开公开 Issue**；报告范围与响应目标写在那份文件里。
改动纪律、评审期望与验证方式见 [CONTRIBUTING.md](CONTRIBUTING.md) 与 [AGENTS.md](AGENTS.md)。

开源发行仍待补的是可复现发行包与更完整的自动检查 —— 这些不由已有业务模块数量替代。
