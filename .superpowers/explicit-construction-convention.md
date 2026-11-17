# 显式构造约定

主代理最终定案，覆盖本文件此前 Env 方案。

1. Service 构造函数接 db 和必要跨模块 contract，内部组合本模块 Model。保留必要配置与双向依赖 setter；不要扩大为改写所有数据库事务实现。
2. HTTP 路由使用普通显式参数，仅接实际使用的路由组与成品 Service。API 沿用 *mw.RouteGroup，页面需要时明确接 *gin.RouterGroup。不要给每个模块统一塞三个组，不强制重命名已有 Setup 函数。
3. 禁止新增 internal/bootstrap.Env、全站 Context、环境参数包、替代容器、module.New 装配层。即使固定字段也不是本次目标。若已创建，集成代理自行删除并改成真实参数。
4. admin/workbench 页面组在启动层创建，使用现有 adminctx.PermContextMiddleware(adminSvc)，不新增 Scaffold 包装。
5. 启动层按依赖顺序普通变量构造 Service，再逐条显式连接 setter，注册 HTTP/MCP、readyz/fanout 和现有包级适配，冻结工具，最后统一启动已有后台函数并保留停止函数。不要新造 lifecycle 框架；既有独立生命周期工具可原样复用。
6. content 两个 registry 与 ai 幂等 store 各一份；具体窄接口显式连接。完整保留旧入口的工具、任务和双向 setter。
7. 每组只改自己写域，尽早写 explicit-construction-foundation.md、explicit-construction-domain.md、explicit-construction-commerce.md 新签名与移交清单。集成代理以这些真实签名为准，不反向要求模块接受 Env。
8. 全部生产与测试调用方写完后集中验证，编辑期间禁止 build/test/vet/门禁。

## 基础模块写域修正

- 2bc1a1f9-bd34-44da-ac48-a83ef14348e0 独占 mail、admin、build，以及 .superpowers/explicit-construction-foundation.md 报告（报告覆盖十个基础模块的真实签名与移交清单）。
- a25dbb06-b405-44ed-993d-7d3edeb5a324 保留 project、publication、artifact、media、blueprint、sysconfig、webhook 七个已编辑模块；不要再编辑 mail/admin/build，不写 foundation 报告，将七个模块交接写入 .superpowers/explicit-construction-foundation-seven.md。
- 双方不回滚、不覆盖另一方改动，按真实现有签名集成。若 a25dbb06 是子委派，父代理也须遵守以上互斥写域。
- 上述拆分由主代理确认，覆盖此前 foundation 十模块独占分工。

## 接口类型补充

HTTP 路由接成品 Service 不等于必须接具体 *service.Service；已有 contract 满足 Handle 使用时接口完全合适。不要仅为文档形状一致把接口改为具体类型，也不要求现在把已改签名再来回改动。后续以职责与实际调用需要为准。

## 基础组封版

两名基础编辑代理均已报告完成，基础十模块停止并行编辑，现有修改和补回功能保留。后续新增修复由集成负责人统一列出，避免双写。

主代理核实实际定义：mail_router.go:62 是 MCPTools(svc mailcontract.MailService) ([]mcp.Tool, error)，启动层取得清单后 RegisterAll；不要调用报告中过时的 RegisterMCP。

启动层必须承接 build 的 page/presentation/menu_stale 执行体、sysconfig i18n value loader、admin 部门子树 resolver，以及媒体变体/webhook/邮件三组队列处理器。project 的 SetStructureTemplateOptionsPort 和 SetLocaleRetirePort 也须显式连接。

复用已有 pkg/lifecycle/background.go 是允许的，不将已有 BackgroundTask 判成新增框架；服务全部构造与端口接齐后才 StartBackground。

## 商业组封版

commerce 代理已于 15:35 报告八模块全部完成，停止该域并行编辑。以 explicit-construction-commerce.md 最终真实签名接线，不沿用报告旧版中的 Provide/临时容器说明。orderstock.New(inventories) 只构造一次，同一实例作为 StockOperator 与 StockRowLocator 传入；避免照抄签名示例而 new 两次。公共 feature 调用方由 integration 统一更新。

商品组 15:43 最终补充：productservice.NewService(db, projects, changes, contentStore) 为四参，生产默认 contentStore 可传 nil；SetupProductRoutes 还需显式传入 reader（productsvc 本身），完整实参为 api, router, registry, productsvc, productsvc, contentTemplates, presentations, projects。以真实源码签名为准。

## 集成防漏清单

- 组合根继续按已定方向在应用启动处显式接线；旧 router_boundary 判据随新职责同步更新，不因旧判据新增 internal/app 或参数环境袋。
- 核对队列处理器五项、词库 value loader、部门 resolver、数据权限 bootstrap，以及所有模块页面入口均有实际调用者。
- 保留根级 /mcp、/payment/callback、/analytics/collect、/_t 三条追踪路由、登录入口及 debug 专属 dev-login 的原中间件与协议。
- 核对 readyz 的 page/presentation、Fanout 两来源、所有后台任务和两份 registry-version 启动比对；全部 setter 与工具注册完成、Freeze 后才启动任务。
- 同步 pkg/scaffold 的模块模板、adminctx_mount_test 扫描位置、router_boundary/controller_shape 过期判据、support.NewCaps 与调用方。先写完全部实现及测试，再集中验证；不要按批测试。
- 补充调查包含既有缺陷与无关清理建议，暂不据此删除死 MCP 包、扩大权限索引改造或重写 mw.Registry。路由缺失等问题在集中快照核对时逐项确认，不盲目覆盖快照。

## 商业组静态审查补漏

- 启动层显式调用 carthttp.SetupCartCallbackRoute(router, cartsvc)，新的 SetupCartRoutes 只挂购物车公开面。
- 启动层显式调用 orderhttp.SetupOrderPublicRoutes(registry, router, ordersvc, userhttp.VisitorIdentityMiddleware(users), userhttp.VisitorCSRFMiddleware())，新的 SetupOrderRoutes 只挂后台。
- inventory 的 cipherSecret 必须来自 app.secret，和 cart.cookie_secret 不同；commerce 文档旧 cookieSecret 实参名称为误导。
- ctports.NewStructureTemplate(contentTemplates) 显式传给页面编译/预览需要的 pipeline.StructureTemplatePort；不要恢复 wiring.Provide。
- block 的 SetStalePropagator、SetReferenceSources 后主动 RequireWiring；navigation 同样在端口齐全后 RequireWiring，任务启动前完成。
- review 工具 correctness/contract 两视角失败，零覆盖；只读代理的发现须由主代理源码与最终路由快照核实，不能称对抗审查通过。

## 必修构造环：会员与订单

主代理已核实 membershipservice.NewService(db, projects, purchases) 需要 order 实例，而 orderservice.NewService 最后一个参数需要 membershipcontract.Reader。这是实际构造环，不能直接拓扑排序。按既定允许必要 setter 的方案，由集成负责人协调领域组保留 membership.SetPurchaseSource：先 membership(db, projects, nil)，再 order(..., membership)，立即 membership.SetPurchaseSource(order)，全部完成后才启动日结。不要引入转发代理、接口指针袋、全站容器，也不要漏接后以 nil 降级作为完成。领域组文档里“一律删除跨模块 setter”与此处及总体约定冲突，必须纠正。该修正限这一必要循环端口及其测试/调用方。

## 领域组收尾阻断项

- internal/module/ai/inbound/http/perm_index_handle.go 的 key 拼接字符串含两个实际 NUL 字节（od 已核实），应使用源码转义 \x00，禁止实际 0x00 字节。read 已报 binary file，git diff 也判二进制。领域组须修复后再交付。
- ai 的真实 NewToolCallRecorder(w ToolCallLogWriter) 与报告的 db 参数不一致；NewSessionService 内部调用它，启动层不能照旧报告传 db。以源码为准同步交接。
- 主代理已纠正 domain 报告 SetupMasterDataRoutes 缺 project、SetupUserRoutes 多 adminPages 两处参数偏差。

## domain 组补充定案

- domain 代理不创建 RouteMount、Env 或其他统一参数包装；Setup 函数只接该模块实际使用的 RouteGroup/gin.RouterGroup、成品 Service 与必要契约参数。
- domain 代理不写 internal/routers 的启动装配文件；显式 Service 构造、setter、MCP/任务/包级副作用的导出入口和完整清单交 integration 统一接线。
- mcp.Registry 仅在某个 HTTP/MCP 页面路由本身确实需要它时作为明确参数传入；工具注册始终由启动层直接完成，不由模块路由隐式注册。
- admin/product/order 等跨域能力全部作为普通入参或启动层 setter，不使用 Require/Opt 或容器查找。
