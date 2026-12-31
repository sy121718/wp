# AGENTS.md

go_wp 是 CMS、可视化建站器与静态发布引擎。这里维护全仓通则和稳定边界。[README](README.md) 介绍产品与启动，[架构图](architecture.md) 说明系统拓扑。具体做法维护在对应技能，代码位置和本域约束维护在目录说明与模块 README。按任务读取。技能和目录说明不得放宽全仓通则，文档与实现不符时查证真实调用并纠正过期内容。

## 语言与查证

回复、分析、计划、报告、注释用简体中文。代码标识符、命令、上游数据保留原文。

判断库的行为、签名或能力时先查实际调用、测试和本机源码。仓内看 `pkg/web`、`pkg/view/engine`（[上游基线](pkg/view/engine/UPSTREAM.md)）、`pkg/view/jet`，外部依赖按 go.mod 版本查 Go 模块缓存。未命中再按 [context7.json](context7.json) 查文档并回填新事实。仍不清楚就用最小可运行样例实测。结论附路径或输出，不凭记忆断言。

## 按任务阅读

业务改动从 [模块索引](internal/module/CLAUDE.md) 和目标模块的 `internal/module/<mod>/README.md` 开始，跨域时查实际依赖的契约和消费者。再选本次涉及的技能与目录。

| 任务 | 技能与定位 |
|---|---|
| 模块、装配与分层 | [编写模块](.agents/skills/writing-gowp-modules/SKILL.md) · [架构精简](.agents/skills/architecture-simplification/SKILL.md) · [基础设施](pkg/CLAUDE.md) |
| 接口与权限 | [绑定与写操作](.agents/skills/binding-and-write-actions/SKILL.md) · [鉴权与访问面](.agents/skills/auth-and-site-face/SKILL.md) |
| 存储与事务 | [数据库与 RLS](.agents/skills/database-and-rls/SKILL.md) · [业务一致性](.agents/skills/business-consistency/SKILL.md) · [异步与可靠性](.agents/skills/async-and-reliability/SKILL.md) · [公共资源](public/CLAUDE.md) |
| 界面与语言 | [后台 Jet](.agents/skills/admin-ui-jet-native/SKILL.md) · [取词与文案](.agents/skills/i18n-and-copy/SKILL.md) · [体验审查](.agents/skills/ui-ux-review/SKILL.md) · [模板目录](internal/templates/CLAUDE.md) |
| 构建器与发布 | [行业主题设计](.agents/skills/theme-design/SKILL.md) · [构建器组件](.agents/skills/builder-components/SKILL.md) · [生产就绪](.agents/skills/production-readiness/SKILL.md) |
| 重构与审查 | [重构](.agents/skills/refactoring/SKILL.md) · [代码审查](.agents/skills/code-review/SKILL.md) · [性能审查](.agents/skills/performance-review/SKILL.md) |
| 验证 | [测试与门禁](.agents/skills/testing-and-arch-gates/SKILL.md) · [浏览器验收](.agents/skills/browser-e2e/SKILL.md) · [测试目录](public/test/CLAUDE.md) · [脚本](scripts/README.md) |

## 架构

MVC + Service。依赖沿 `cmd → internal/routers → internal/module → pkg`，含注入的回调。组合根不直接依赖业务 dto/model，同模块控制器和任务直接使用具体 Service，跨模块只经契约，pkg 不导入 internal。开发阶段直接替换错误形态，同步全部消费者和过期测试，删除旧接口、兼容层和双轨实现。存量问题标为待实施，不作为新增先例。

### 分层判据

- Go 属后端。控制器统一绑定与 DTO 基础校验，传递可信上下文，编排一个或多个服务并选响应出口。零业务计算，不查库、不取词、不加工显示，不为缩行加转发层。
- Service 负责业务校验、事务、查询编排、匹配聚合、状态和动作资格，一次给齐结果与分页事实。金额精确解析为整数分，检查溢出，区分无效与零。真实内容和译文属于业务数据。
- Model 负责本模块表读写、聚合 SQL 与锁。跨模块走窄 contract 批量取数再本地计算，禁止 N+1。
- 每次受保护请求由服务端独立核验权限和数据范围，写入重验业务资格。导航显隐、客户端状态不能代替授权。

### 响应协议

路由在鉴权前明确协议，不按路径或请求头猜。页面与局部返回 Jet HTML，共用区域结构。纯操作默认用 Action（`X-UI-Action: 1`），需公共 HTML 提示时显式用 `SuccessFragment()`。数据消费者用 JSON，独立文档与流按自身协议。使用真实 HTTP 状态，回执和数据的 code 与之相同。失败走共享安全出口，局部保留输入，不泄漏内部错误，失败或迟到时不执行成功动作。

### 写操作

按声明绑定输入，身份与归属从可信上下文取得。Service 统筹多写同事务，竞争写用锁或原子条件，批量全成败，外部副作用可查、幂等、可重放。Go、TS、脚本和检查工具显式处理错误，回滚或清理失败时仍保留主错误、失败步骤与排查上下文。禁止吞错、假成功或用豁免绕过检查。

### 前端层与入口

Jet、HTML、CSS、TS/JS 按资产职责归前端。模板声明结构、界面 URL、显隐、纯显示格式、样式、取词与成功动作，浏览器负责交互，均不补算业务结果。Go 不拼界面、不选样式。复用原生语义和[公共部件](docs/ui-components.md)，重资源按需加载，不引入 HTMX 或 SPA。模板目录的 Go 只做嵌入与渲染适配。

## 取词与文案

完整语义 key 匹配 `^[A-Za-z][A-Za-z0-9]{0,14}$`，用具名占位，不拼 key 或拆句。界面 key 直接写在 Jet，用全局 t。业务错误在 enums 声明 key 与状态码，消息由共享出口按请求语言解析。出厂词条只维护在 `public/lang` 中英分片。变更同步消费者与门禁，保护运营译文和额外语言。

## 数据库

`public/schema` 是结构唯一来源，一表一文件，摘要不符拒绝重放。禁止跨模块直连或联表，仅保留商品目录和发布记录页两处既定只读查询。裸 SQL 只减不增，JSON 统一用 `pkg/jsonx`。经核准共享的原稿、必要关联资料与仓储资源归经营主体；工程与站点继续隔离经营、展示、发布和销售。共享资源所有权以所属模块实体为真源，同主体不隐含查看、编辑、投放或仓储能力，必须显式授权，跨主体拒绝。尚未迁移的实体保持现有工程归属，不得猜测历史映射或以共享名义绕过工程校验。分别判断实体、投放和有效发布，分别验证跨主体、跨工程和同工程跨站点隔离。

工程 RLS 先覆盖 `pkg/rls.InProjectScope`；主体共享必须使用独立且默认拒绝的主体作用域，不回退工程权限，不放宽同一事务内异工程拒绝。再切非超级且无 `BYPASSRLS` 的连接角色，最后启用 `require_rls_role=true`。主体作用域只承载范围，不能代替可信身份、成员、资源及目标站点授权。

撤权保留已确认且已激活的发布快照与历史，禁止新增投放、重发和新预留；已确认但未激活的任务仍须在激活前重验授权。未结业务只能凭原业务凭证及专门结清权限处理，不得加行、换资源或重开已结凭证。主动撤回单独授权执行，不以删除级联代替。原稿依赖完整核验与逐站确认，缺失或未授权时阻断投放，不跨工程兜底。

## 架构不变量

保留编号供代码注释引用。

1. 控制面与访问面分离。访客普通 GET 依 Host 快照和 PublicationStore 激活状态读静态产物，未知或停用域名不回落，不查控制库、不运行 Jet 或 AST。注册的访客业务端点按可信 Host 归属及各自鉴权、CSRF 与限流策略处理，可用固定模板，不回读页面或区块 AST。构建与预览留在控制面。`POST /analytics/collect` 进入处理器后恒回 204，不保证写入成功，前置限流仍可拒绝。AccessGuard 只读会话，不查 PG、不续期，失败拒绝。
2. Page 和 PresentationInstance 共用 Publish Compiler → ArtifactStore → PublicationStore。
3. Blueprint 用完即弃，ContentTemplate 每次参与构建。
4. Document 只存白名单 FieldBinding、CollectionSource、MediaBinding，禁止查询 DSL。
5. 相同输入产生字节相同的 Artifact。
6. 模块、组件和协议遵守各自冻结边界，不越权。
7. 构建期共享数据源形状归 `pkg/builder/source`，contract 不直接或间接依赖 builder/core。
8. 模块根下 `http/` 与可选的 `tasks/` 同级。在[主路由](internal/routers/modules.go)的 `ModuleManifests()` 登记一次。窄依赖由 `Deps` 构造注入一次，来源唯一且语义一致才自动匹配，否则显式指定。组合根用 `provide` 适配、`ready` 初始化，仅真环或必须等注册完成的依赖用 `Link`。编译前生成静态接线，按依赖构造，按清单挂载，统一管理生命周期。禁止手改生成物、另写模块构造调用、全局服务定位、运行时反射容器和自动发现。`platform` 只承载平台句柄。
9. 依赖从业务模块指向通用能力、站点引擎和基础层。引擎和通用能力的服务不导入具体业务包，由下层定义端口，上层在组合根登记。

## 测试

- 需求决定实现，不为过期断言保留错误架构。先完成模块代码，再按新契约更新测试。日常只跑相关包和门禁。真实 PG feature 用隔离模板库克隆，不碰业务库、不手建表或重放种子。开发时用 `-run` 定向，收尾每个相关模块整包一次。
- 新边界先写可复现违规的判据，台账双向核对、只减不增。回读实际行为，验证权限、隔离、事务及真实响应，不能只看计数。
- 仅用户明确要求整仓验收时才运行 `go test ./...`、`go vet ./...`、`bash scripts/check-all.sh`（含库用 `--with-db`）。

## 流程

1. 直接在 main 工作，不开分支或 worktree。改规则前重读原文。先写层归属表，明确改动、职责与保留行为，判据不齐不动代码。
2. 主代理规划与验收，一次完整交接给指定编辑代理，集中验收。按一屏或一域控制范围，先删旧形态，沿真实调用链完成替换。
3. 首次克隆或修改前端源后先 `go run ./cmd/assetbuild`。改动既有契约或依赖来源前，用 [`go run ./cmd/wp deps <模块目录名> --used-by`](docs/guide/modules.md#查询模块依赖) 反查直接使用方，再沿调用链补查回调和间接依赖。装配变更后运行 `go run ./cmd/wp wire`，核对生成代码中的来源变化，再运行 `go run ./cmd/wp check`，生成物随源码提交。代码验收检查 `go build ./...`、相关测试和门禁，同步移除已解决的台账项，清理失效引用、过期注释及重复实现。
4. 每屏或每域单独提交，文档与代码分开。逐文件精确暂存，查证陌生变更，保留并行工作。提交说明用中文写清文件和改动。
