# scripts 目录说明

本目录保留构建、部署和辅助脚本。

## 构建与发布

首次克隆或改动前端源后，先生成 `go:embed` 所需的资产。公共 UI、编辑器和应用资产由[复合文件系统](../internal/templates/static_embed.go)合并。源码与生成物约定见[前端契约](../docs/frontend-typescript.md)。

```bash
go run ./cmd/assetbuild
go run ./cmd/wp check
go run ./cmd/wp build -o app
```

开发时可运行 `bash scripts/dev.sh`。安装 Air 后，[项目配置](../.air.toml)会在受监听的 Go 源文件保存时更新前端资产、生成模块接线并编译，成功后自动重启。单次启动可运行 `go run ./cmd/wp serve`。原生 `go build`、`go test` 及 IDE 默认运行配置不会触发接线生成。

发布前先检查提交的接线，避免构建时自动生成覆盖过期证据。模块装配变化后执行 `go run ./cmd/wp wire`，核对并提交[接线文件](../internal/routers/wiring_gen.go)。仅检查生成物可用 `go run ./cmd/module-wire -check`，详见[模块指南](../docs/guide/modules.md)。

按[任务范围](../AGENTS.md#测试)选择检查。整仓测试、vet 与 `bash scripts/check-all.sh` 仅在用户明确要求时执行，后者加 `--with-db` 包含依赖数据库的检查。

```bash
bash scripts/check-assets-fresh.sh      # 校验产物是否过期（已进 check-all）
bash scripts/check-workbench.sh
```

`check-workbench.sh` 要求开发环境有 Node：检查 Go 生成契约是否漂移、工作台 ESM 能否解析及加载、公共控件资产和实际面板编辑链路。Node 不参与生产资产构建。修改对齐重复项声明后，在仓库根目录运行 `go run ./cmd/workbench-contracts` 更新生成文件。

### 工作台浏览器专项

默认检查仍执行 `--contracts`、`--go`、`--node` 三组。修改主题、画布或编辑器交互后，单独运行以下命令。

```bash
go run ./cmd/assetbuild
bash scripts/check-workbench.sh --browser
```

开发机需有 Go、Node、Puppeteer（可用 `puppeteer-core`），并能启动本地无头 Chrome 或 Chromium、监听回环地址。非默认安装时可将 `GOWP_PUPPETEER_MODULE` 指向模块绝对路径、`GOWP_CHROME` 指向浏览器可执行文件，供 Node 夹具使用。主题矩阵使用 Go 的 chromedp，需能从系统安装位置或 `PATH` 找到浏览器。

脚本自动设置专项所需的构建标签和浏览器开关，按组检查以下行为。

- 控制台 CSS 层序、尺度令牌唯一性及六档层级。登录页、后台角色页、控件展示页和工作台分别覆盖中英文（`zh-CN`、`en-US`）、亮暗主题和 1440、768、375 像素宽度，共 48 组。逐组核对译文、关键控件可见性和页面横向溢出，另验画布配色隔离。
- 同一节点的迟到补丁、不同节点的并行更新，以及画布桥接替换节点后的状态。
- AI 生成页面的选框与焦点、编辑器浮层交互。

每个指定用例都必须在 `go test -count=1 -v` 日志中有独立的通过记录。执行失败、用例改名后未匹配或跳过都会使脚本返回非零状态。几何与按钮的长时浏览器验收另行运行。

## 巡检与守卫脚本

按改动选择对应脚本，测试包和定位方法见[门禁指南](../docs/guide/testing-and-gates.md)。

[权限对账](check-permission-gaps.sh)需要可连接的隔离库与 psql，例如 `GOWP_AUDIT_CONFIG=/path/to/test-config.yaml bash scripts/check-permission-gaps.sh`。先确认实际连接，再核对以下范围。

- 受保护的 API 和显式守卫引用的目标需有对应方法和路径的 p 策略。访客 `/api/site/` 与登录、登出、个人资料和验证码等认证自助入口按脚本中的 VISITOR_PREFIX、AUTH_SELF_PREFIX 区分。
- 仅代调的入口逐个核对其后台目标，代调入口本身不能单独分配权限。
- 反向核对未删除且带路径的内部资源能否命中有效路由或显式授权目标。可导航页面的资格另查[菜单绑定检查](check-menu-page-binding.sh)。

| 脚本 | 拦什么 | 依赖 |
|---|---|---|
| `check-permission-gaps.sh` | 运行时路由与数据库策略不同步：有路由无策略（**含超管全员 403**）、内部资源无端点（勾了没用） | 本地数据库 |
| `check-i18n-coverage.sh` | 后台、画布与站点模板里的硬编码中文超出基线（基线数值在 `i18n-coverage-baseline.txt`） | 无 |
| `check-multidevice-css.sh` | 组件产出里的裸 `:hover`、写死宽度等违反多端硬规则的写法（`SKY_CSS_GUARD=error` 时是硬门禁） | 无 |
| `check-htmx-api.sh` | 禁止在 Jet、HTML、TypeScript 与组件脚本中重新引入 HTMX 请求属性、事件、调用或运行时文件。 | Python 3 |
| `check-js-controls.sh` | 前端控件的 `*.test.cjs` 行为测试（逐文件串行，避免 vm 夹具互相干扰） | node |
| `check-static-scans.sh` | 两组纯静态 Go 扫描：`public/test/security` 与 `public/test/architecture`（后者含 Controller 形状、分层边界、模板与文案域、CSS 前缀成对，以及已从 scripts 迁入的内部错误泄漏/service DB 边界/契约依赖/控制器词条字面量/路由注册落点/媒体单一入口/页面视图 DTO 台账门禁） | 无 |
| `check-ts-typecheck.sh` | 分别检查全部声明和严格 TS 工程。可显式用 `--trial esbuild latest HEAD` 在临时快照中试切与回退，见[流程](../docs/frontend-typescript.md) | 常规使用锁定的 go tool tsgo，试切另需浏览器环境 |
| `browser-perf/run.py` | 指定提交采集后台、画布与发布页冷暖缓存原始样本和中位数 | Python 3、Go、Node、Puppeteer、Chrome |
| `icon-catalog.sh` | 图标数据漂移：Go 侧 `svg/*.svg` 与 `catalog.go` 是唯一真源，前端 `generated-*.ts` 由 `go run ./cmd/icon-catalog` 生成；改了 Go 却没重新生成会导致「界面里搜不到这个图标」而不报错 | 无 |
| `check-assets-fresh.sh` | 构建期资产产物与源文件不一致（编辑器 bundle、Trix/theme/ui 的 min 版本、`.ts` 转译产物） | 无（首次需能取 Go 模块） |
| `check-jetcheck.sh` | 跨目录检查 Jet 结构，组件检查属性与 DTO，后台一次检查词条和页面字段。用 `go run ./cmd/jetcheck -v` 查未覆盖项。 | Go |
| `check-viewtest.sh` | 真实 Jet 渲染作用域、失败出口与后台公共上下文的集成回归；真实浏览器用例由 `GOWP_HTML_UI_BROWSER=1` 显式开启 | 无（浏览器用例需 node） |

桌面专项独立运行。使用 [native-desktop/check.sh](native-desktop/check.sh) 在隔离 X11 桌面启动 Chrome 和 Fcitx5，核验系统拼音组字和浏览器 200% 缩放。依赖、执行入口与覆盖范围见[复验记录](../docs/ui-business-migration/README.md#浏览器原生缩放与系统输入法)。

### 常见失败

- [内部错误泄漏](../public/test/architecture/internal_error_leak_gate_test.go)要沿实际协议修复。业务错误在 enums 声明 key 与状态码，文案归词库。HTML、Action 与数据 JSON 经各自共享出口处理，禁止将内部原文交给用户。
- [Service 数据边界](../public/test/architecture/service_db_boundary_gate_test.go)检查直接查库和跨模块引入 model/service。沿事务句柄查到最终查询，把表操作放回所属 Model，跨模块按契约读取。扫描无法替代事务归属和实际调用链检查。
- 禁止旧交互回流，另用 `bash scripts/check-controls-no-htmx.sh` 核对嵌入控件和合并包。

### 结构与现有库接入

结构来源和装载流程见[数据库指南](../docs/guide/database.md)。用 `bash scripts/tests/test_schema_package.sh` 检查包内用例和摘要稳定性。

- [schema-adopt.sh](schema-adopt.sh) 对照临时库和目标库的结构与系统必需键，覆盖词条、资源、角色和策略。`--db DBNAME` 只核验目标库，已有一行水位时加 `--refresh`。核验本身会创建并清理临时比对库。经授权写入或刷新水位才加 `--apply`。
- **普通刷新遇多余表会拒绝，空表也不删除。** `--drop-extra` 与 `--apply` 同用会在全部核验完成前逐表执行 DROP TABLE CASCADE，可能删除非空表及依赖对象。后续核验失败不会撤销已执行的删除。回归见[接入保护测试](tests/test_schema_adopt_guard.py)。
- [rls-role-setup.sh](rls-role-setup.sh) 会创建或更新角色并授权。按[工程隔离顺序](../AGENTS.md#数据库)操作，优先使用受保护的口令文件或环境变量，避免将密码写入命令行。

### 环境清理

[cleanup-test-dbs.sh](cleanup-test-dbs.sh) 默认只列候选库与体积。`--probes` 调整探针库筛选范围。执行 `--apply` 前逐一核实目标、用途和授权，名称匹配不能证明库已废弃。

### 备份与恢复

- [backup.sh](backup.sh) 保存 PostgreSQL 自定义格式备份、行数快照、清单和校验和。核对实际数据库、ARTIFACT_ROOT、STORAGE_DIR 和 BACKUP_DIR。站点产物使用 `tar -czf` 保留符号链接本身。检查站点及媒体归档确实存在，查看日志与 manifest.env 的 schema_head。
- [restore.sh](restore.sh) 用 `--drill <备份目录>` 在临时库演练恢复并逐表核对行数。实际恢复须另核目标，`--to <新库> <备份目录>` 用于已建数据库，`--site <备份目录>` 恢复站点和媒体。核对激活链接、可访问性、代码版本和结构水位。
- [index-usage-report.sh](index-usage-report.sh) 的 `--save <名字>` 保存基线，`--diff <名字>` 对比增量。选择完整业务周期，再核对约束、执行计划与替代索引。换库、服务重启、统计重置及旧七列快照须重新采样。单独重置索引统计也要重采，计数回升后仅凭差值无法识别。单次零扫描不足以决定删除。

## 画布与 Jet 性能回归

Linux 下在仓库根运行 [Jet 内存压力测试](jet-memory.sh)，第二个参数可指定新建的结果目录。默认目录位于系统临时目录，记录 Go 版本、源码摘要、每个阶段的 CSV 和运行日志。CI 的普通测试任务另跑一次 full。

| 命令 | 负载 |
| --- | --- |
| `bash scripts/jet-memory.sh smoke` | 缩小样本，检查脚本和环境 |
| `bash scripts/jet-memory.sh full` | 6 并发、4 轮，共 428,640 次 |
| `bash scripts/jet-memory.sh high` | 24 并发、3 轮，共 1,388,320 次 |
| `bash scripts/jet-memory.sh race` | 缩小样本并启用竞态检查 |
| `bash scripts/jet-memory.sh profile` | full 加堆剖析，保留测试程序、pprof 文件和相对预热的分配与持有量 |

[压力用例](../pkg/view/engine/memory_stress_test.go)覆盖转义、结构体、映射、插槽、函数、故障恢复、串并行混合以及连续长跑。逐次核对输出与请求标记。相同工作集双次 GC 后堆比预热增长超过 8 MiB 或多出两个以上协程时失败。固定工作量下比较累计分配和 GC 次数，常驻内存还受 Go 运行时和系统回收策略影响。可用 `JETMEM_WORKERS`、`JETMEM_ROUNDS`、`JETMEM_SCALE` 和 `JETMEM_SAMPLE_MS` 修改并发、轮次、负载百分比及采样间隔。

构建前端后，运行[访客页面测试](../internal/routers/visitor_profile_test.go)。常规测试检查样页内容、体积、编码及 304。基准的 publish 为未启用节点缓存，warmPublish 为可复用的预热静态子树。计时包含文档解析、组件编译与组装，不含数据库、发布切换和成品检查。访客基准使用临时目录与本机 HTTP 请求，不能用于推算公网 LCP。

```bash
go run ./cmd/assetbuild
go test -count=1 -v ./internal/routers -run '^Test(CanvasFootprint|PublishedPageShapes|VisitorProfile)$'
GOMAXPROCS=3 go test ./internal/routers -run '^$' -bench '^Benchmark(CanvasProfile|VisitorProfile)$' -benchmem -benchtime=650ms -count=3
```
