# go_wp

[中文贡献指南](CONTRIBUTING.md)

go_wp 是 CMS、可视化建站工具与静态发布引擎。后台编辑页面文档和内容，构建器把它们编译为不可变 HTML/CSS/JS，发布存储负责激活 URL。普通静态访问不执行模板、不查数据库；需要实时数据的访客能力经**明确注册的访客业务 API**（JSON）提供，不再走运行时 HTML 片段出口。

项目处于开发阶段，协议和扩展接口仍在整理。上面这些能力的成熟度与接入范围各不相同，不能把「模块存在」等同于已具备完整的开源发行。

## 能力概览

下面这些是**已经跑通并带测试**的路径，不是规划清单：

- **可视化建站**：组件库 + Page Document 文档协议 + 工作台画布；组件自带模板、样式与增强资产，经 `go:embed` 打进二进制。
- **自动发布实例**：内容与展示模板组合成 PresentationInstance，与手工 Page 共用同一编译与发布管线。
- **静态发布引擎**：不可变 Artifact + 内容寻址资源 + URL 激活与回滚；发布前可预览，且预览字节 == 发布字节。
- **访客业务 API**：购物车、商品筛选、实时可用量、站内搜索等能力以 JSON 端点提供（白名单只读或纯计算），不把访客请求带进页面渲染主链路。运行时 HTML 片段出口已退役。
- **CMS**：文章、媒体库、复用区块、分类与标签。
- **商品与库存**：商品 / 变体 / 属性 / 分类 / 品牌 / 标签 / 定价工具 / 捆绑配置；仓库、库存真源、流水、物料清单、货源、采购入库。
- **交易链路**：购物车（客户端签名 cookie）、结算、订单状态机、优惠码、退货入库、访客订单自助查询。
- **站点运营**：SEO 评分、sitemap、结构化数据、内链建议、多语言站、多主题、访问统计、邮件、访客账号。
- **治理**：Casbin 三层鉴权链、权限点与菜单 seed、主数据字段级审计（append-only）、构建任务队列。

各模块的完整职责与边界见 [`AGENTS.md`](AGENTS.md)、[`docs/framework-contracts.md`](docs/framework-contracts.md)（现行框架契约摘要）、[`docs/quickstart.md`](docs/quickstart.md)（二开快速上手）、[`docs/guide/README.md`](docs/guide/README.md)（分主题框架开发手册）与各模块目录下的 `CLAUDE.md`。

## 架构

```text
CMS 内容 + Page / ContentTemplate
              ↓
DocumentSnapshot + BuildContext + Registry
              ↓
Publish Compiler → 不可变 Artifact
              ↓
ArtifactStore → PublicationStore 激活 → Static Server / CDN

实时交互 → 明确注册的访客业务 API → 业务数据（JSON）
```

Page 是手工页面；PresentationInstance 是由内容与展示模板生成的自动发布实例。两者共享编译与发布管线。Blueprint 只初始化页面，后续修改不传播。

技术栈为 Go 1.27、Gin、Jet、PostgreSQL、Redis、Session + Cookie 和 Casbin。后台是 **MVC + Service**：控制器选模板并带业务 data，Jet 渲染；Service 承载业务规则与事务；交互用原生 JavaScript 与 HTMX，没有独立前端打包工程。Redis 是必需的关键组件。

响应协议见 [`AGENTS.md`](AGENTS.md) 的「响应协议」一节（页面 GET 成功回模板，其余回 JSON `{code, message, data}`），本文不复制判据。

## 快速开始

需要 Go 1.27+、本机 PostgreSQL 与 Redis。开发阶段不依赖 Docker。两条命令：

```bash
go run ./cmd -migrate-only   # 载入结构、系统数据与月分区后退出
# 幂等初始化管理员账号（密码经环境变量传入，禁止命令行明文；重复执行不覆盖已有账号）
GOWP_INIT_ADMIN_PASSWORD='<强密码≥12位含字母与数字/符号>' \
  go run ./cmd -init-admin -init-admin-username opsadmin
bash scripts/dev.sh          # 开发模式，air 热重载；没有 air 时用 go run ./cmd
```

然后访问 `http://127.0.0.1:8080`。健康检查：`GET /livez`（存活）、`GET /readyz`（就绪）。

> **安全提示**：`public/schema/tables/sys_admin.sql` 仍包含历史默认 `admin` 种子行（后续 schema 专项需清理或分离）；生产部署请勿依赖默认种子或开发快登，初始化新管理员后务必禁用/轮换遗留默认账号。
>
> **工具边界**：`wp doctor -config <path>` 支持在脱离源码仓的纯发行目录中独立运行（无 `go.mod` 时回落当前目录并校验内嵌 schema/lang 摘要；其余 `wp` 子命令仍需源码仓）；`go run ./cmd/wp module:info -suite <name>` 输出的是**套件裁剪计划**，并非运行时插件开关（组合根仍显式调用各模块 `Setup`）；`go run ./cmd/wp openapi` 导出的是基于权限目录与平台入口的 **API 路径目录 JSON**（不含完整 DTO schema）；`make:event` 对应的 `pkg/event` 总线当前未在组合根全局装配。

完整的本地起步、门禁含义、测试约定与提交要求见 [CONTRIBUTING.md](CONTRIBUTING.md)。

数据库连接读配置里的 `GOWP_DATABASE_*`；服务启动时是否自动载入结构由 `database.run_migrations` 控制（`true` 自动执行，`false` 需要手动跑 `-migrate-only`）。

`scripts/` 下有两类脚本，用途不同：

- **当前入口**：`dev.sh`（本地起服务）、`check-*.sh`（CI 门禁，由 `scripts/check-all.sh` 统一调用）。
- **发行与部署辅助**：`build-release.sh`（通用单实例打包）、`deploy.sh` 与 `server-deploy.sh`（无硬编码默认值的参数化切版脚本；目标主机/路径/配置/进程管理须显式传入）。
- **已删除**（2026-11）：`build-all.*`、`build-frontend.*`、`prepare-embed.*`。它们依赖的 `web/`
  前端工程与 `internal/embed/dist` 在本仓不存在，打包步骤早已被 `go build ./...` 与 CI 覆盖，
  留着只会让人以为存在一条前端打包链路。直接编译就是全部步骤。
- **已删除**（2026-11-16）：`Makefile`（它的目标都可用上面的直接命令等价执行）、
  `visual-baseline.py` 与 `testdata/visual-baseline/`（基线目录已不存在，脚本无法运行）。

## 目录

| 路径 | 职责 |
|---|---|
| `cmd/`、`config/` | 进程入口、配置与生命周期装配 |
| `pkg/builder/` | 文档协议、组件注册、受限样式编译、产物生成 |
| `pkg/builder/components/` | 通用组件实现及就近嵌入的模板、样式、增强资产 |
| `internal/builder/extensions/` | 业务组件、预设与数据适配，装配时注册接入 |
| `internal/module/` | CMS、页面、发布、后台及业务模块；跨模块经契约协作 |
| `internal/templates/` | 后台与工作台模板、公共控件和静态资产 |
| `pkg/` | 基础设施能力 |
| `public/schema/` | 数据库结构与系统初始数据（一表一文件） |
| `public/test/` | 功能、集成测试与测试支撑 |

组件模板与样式、后台与工作台模板（`internal/templates/admin_embed.go`）及应用/公共静态资产清单（`internal/templates/static_embed_manifest.go`）在非开发模式下通过 `go:embed` 打入二进制；`config.yaml`、上传媒体（`public/storage`）以及构建产物与激活目录（`GO_WP_ARTIFACT_ROOT` 默认 `public/runtime`，激活根为 `<root>/public/active`）属于持久运行目录，必须独立配置与备份。

## 本地运行

准备 PostgreSQL 与 Redis，然后配置本地连接及会话密钥：

```bash
cp config.yaml.example config.yaml
go mod download
go run ./cmd
```

健康检查为 `GET /livez` 和 `GET /readyz`。生产构建在 Git 工作区执行包路径命令，保留 VCS 构建信息供组件变更识别：

```bash
go build -o app ./cmd
```

组件实现变化后，已发布 Artifact 不会自行改变；启动时可标记待重建页面，再经重建或发布流程更新。

## 生产部署检查清单

debug 模式带三处放宽 —— 一键登录入口、CORS 反射任意 Origin、信任所有代理，
所以下面几条不是建议而是发布前必须核对的取值：

| 配置 | 生产取值 | 误配的表现 |
|---|---|---|
| `server.mode` | `release` | debug 实例注册 `/admin/dev-login`（无需凭据的登录入口）、所有响应带 `X-GOWP-Debug: 1`、未配白名单时反射任意 Origin |
| `server.cors_allowed_origins` | 显式列出后台域名 | release 下白名单为空会拒绝一切跨域（fail-closed，不会静默放开），需要跨域访问的运维台连不上 |
| `server.site_https` | `true` | 站点对外的协议真源。未显式配置时 release 默认 `true`；只有明确声明纯 HTTP 站点才写 `false`。错写 `false` 会让会话 cookie 丢掉 `Secure` |
| `server.debug_allow_public` | `false` | 为 `true` 时 debug/test 绑定全部网络接口（默认只绑 `127.0.0.1`），启动日志会有一条醒目警告 |
| `auth.session_secret` | ≥32 字符随机值 | release 下弱密钥直接拒绝启动 |

反向代理必须正确传递 `Host`（否则产物里的绝对链接指向错误域名）。
`X-Forwarded-For` 与 `X-Forwarded-Proto` 当前**不参与任何安全判定**：release 模式
`SetTrustedProxies(nil)`，`c.ClientIP()` 恒取直连对端，cookie 的 `Secure` 由
`server.site_https` 决定。也就是说伪造这两个头影响不了 cookie 安全属性；
代价是前置反代时审计日志记到的是反代地址而不是真实访客 IP。

## 验证与契约生成

```bash
go test ./...
go vet ./...
go build ./...

# 工作台完整检查：要求 Node，只用于开发验证，不参与生产打包
bash scripts/check-workbench.sh

# 修改组件的对齐重复项声明后生成；生成文件随源码提交
go run ./cmd/workbench-contracts
go run ./cmd/workbench-contracts -check
```

普通 `go test` 会检查生成文件漂移；没有 Node 时部分 JS 检查会跳过，完整工作台检查则明确失败。数据库测试应使用专用测试实例，可通过 `PGHOST`、`PGPORT`、`PGUSER`、`PGPASSWORD`、`PGDATABASE` 和 `TEST_REDIS_ADDR` 配置；部分测试支持容器回退。验收时须检查 skip 原因，不能只看退出码。

不依赖数据库的交互验证页是按需启动的**手工夹具**：起一个回环地址站点并常驻到 duration 结束，不会自己跑完，因此不进默认验收。两者在常驻前都会自检页面与静态资源，取不到就直接失败。

```bash
# 编辑器 repeater：真实面板、控件、撤销逻辑与编译器，文档只保存在内存
GOWP_REPEATER_BROWSER=1 GOWP_REPEATER_BROWSER_DURATION=10m \
  go test ./internal/module/workbench/inbound/http \
  -run TestRepeaterBrowserFixture -v -timeout 20m

# 后台分类 / 品牌 / 标签列表页
GOWP_ADMIN_UI_BROWSER=1 GOWP_ADMIN_UI_BROWSER_DURATION=10m \
  go test ./public/test/product/feature \
  -run TestAdminUIBrowserFixture -v -timeout 25m
```

短时冒烟把 duration 设成 `30s`。repeater 夹具不覆盖完整登录、持久化发布或画布交互；后台夹具只验证列表页骨架与公共控件。

## 阅读入口

第一次进入这个仓库，先读 [`AGENTS.md`](AGENTS.md)：分层判据、架构不变量与开发红线都在那里。准备动手改代码，再读 [`CONTRIBUTING.md`](CONTRIBUTING.md) 与各目录下的 `CLAUDE.md`（模块分层、模板约定、测试组织）。

- `AGENTS.md`：**唯一规则源** —— 架构（MVC + Service）、层判据、响应协议、取词规则、架构不变量、迁移与 seed 纪律。
- `CONTRIBUTING.md`：本地起步、门禁、测试与提交约定（面向首次接触本仓库的开发者）。
- `internal/module/CLAUDE.md`、`internal/templates/CLAUDE.md`、`pkg/CLAUDE.md`、`public/test/CLAUDE.md`：目录级规则。
- [`docs/seo-traffic.md`](docs/seo-traffic.md)：流量采集、SEO 报告、知识库、技能与 AI 任务工作流的运行口径与验收记录。
## 许可与贡献

本仓库以 MIT 许可证发布，全文见 [LICENSE](LICENSE)。

发现安全漏洞请按 [SECURITY.md](SECURITY.md) 私下报告，**勿开公开 Issue**；报告范围与响应目标写在那份文件里。
改动纪律、评审期望与验证方式见 [CONTRIBUTING.md](CONTRIBUTING.md) 与 [AGENTS.md](AGENTS.md)。

开源发行仍待补的是可复现发行包与更完整的自动检查 —— 这些不由已有业务模块数量替代。