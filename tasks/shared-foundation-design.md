# 站群共享：最小正式基础 seam 实施设计

状态：设计交付，未实施。brief C，第1/3次运行；只新增本文档。本文经YAGNI收敛，替代先前草案：**不新增业务资源注册表、通用依赖图、manifest、obligation、事件仓或通用业务运行时。**

## 1. 已批准输入与最小裁决

批准真源 `tasks/plan.md:5-9`：主体拥有共享原稿及必要品牌/源分类/正文区块/翻译/媒体、仓储；工程＋站点隔离经营、展示、发布和销售；四能力独立、同主体显式授权、跨主体拒绝；撤权保留已发布快照，禁新增投放/重发/新预留，原凭证凭专门权限结清；逐站确认。不存在需要重问的产品决策。

### 1.1 独立 businessentity 模块，不塞 project

新建 `internal/module/businessentity`，中文“经营主体”。只拥有主体、成员、工程归属及显式授权事实。资源owner直接存回各域实体，内容、库存、发布和源单事实仍由原模块拥有。

依据：`projects.sql:4-14` 没有主体；`project/http/project_router.go:47-76` 已管理工程、站点、HostRegistry；project现有35个直接消费者，不能把存在性读口悄悄变授权读口。`admin/contract/admin_contract.go:39-55` 管全局角色/账号权限，不是主体成员。`record_assignments.sql:37-45` 只影响“我的”视图，subject指admin/role，不替代权限。

依赖：业务模块→businessentity/contract；businessentity→admin账号有效读口、project窄存在性/站点读口；project不反向依赖businessentity。pkg不导入internal；businessentity不导入product/content/inventory等具体业务包。新增模块只在 `internal/routers/modules.go:54-58` 的Manifest清单登记一次，静态wire。

### 1.2 删除重复真源后的复用表

|需求|唯一真源/实施方式|不新增什么|
|---|---|---|
|资源归属|各域实体的subject_id，与旧project_id做owner XOR|不建resources注册表，不分配第二个资源ID|
|依赖闭包|商品品牌/分类/规格外键、正文区块引用、翻译与媒体实际字段；所属域批量读取|不建全局依赖边表，不登记业务解析回调框架|
|逐站投放与确认|`site_publish_targets`投放意愿；原presentation快照/版本流程扩展确认依据|不建manifest及manifest_items|
|已发布快照|document_snapshots→presentation_artifacts→presentation_publications及publication_receipts|不建第二发布仓|
|未结业务|orders、inventory_reservations、inventory_outbound_orders、采购/调拨原单及冻结行|不建obligations目录，不复制源单状态/余额|
|后台审计|现有sys_audit_logs，必要扩展结构化变更载荷及事务写窄口|不建businessentity_events|
|旧ID核准|仓外审批映射文件＋核准切换报告，正式owner落各域表；旧ID保留|不建常驻migration资源目录|

证据：`site_publish_targets.sql:1,4-14,35`；`document_snapshots.sql:4-10`；`presentation_instances.sql:12-13,62`；`presentation_artifacts.sql:7-9,43`；`presentation_publications.sql:4-18,25`；`publication_receipts.sql:4-17`；`orders.sql:15-17,168`；`inventory_reservations.sql:4-8,22,29-30`；`inventory_outbound_orders.sql:1,8,57`；`sys_audit_logs.sql:1-25`。上述短路径均在 `public/schema/tables/`。

## 2. 必要新增表：第一批五张，履约接入时再加一张

每表一文件 `public/schema/tables/<name>.sql`。UUID应用生成；admin_id引用现有bigint账号。统一审计列create_time/update_time、create_by/update_by、reason；状态变更保留行、不DELETE。所有revision bigint>0。FK均RESTRICT；actor永远来自可信上下文，不接受表单传入。

### 2.1 主体/成员/工程归属（第一批）

1. `business_entities`：id UUID PK；code text非空唯一且不可变；name text非空；status CHECK(active/disabled)；auth_revision bigint默认1。名称不是身份。subject行也是授权写/撤权串行锁。
2. `business_entity_members`：PK(subject_id,admin_id)；FK subject→entities、admin→sys_admin；status CHECK(active/revoked)。成员不隐含资源/站点能力。平台超管无grant也不允许读业务资源。
3. `business_entity_projects`：project_id UUID PK FK projects；subject_id UUID FK entities；UNIQUE(subject_id,project_id)。工程最多一个主体；首批只允许未绑定工程首次绑定，不提供解绑/换主体接口。未绑定工程保留旧工程路径，但共享入口拒绝。

### 2.2 四能力资源授权与站点授权（第一批）

4. `business_entity_resource_grants`：subject_id、admin_id、resource_kind text、resource_key text、capability text、status(active/revoked)、revision；PK(subject_id,admin_id,resource_kind,resource_key,capability)；FK(subject_id,admin_id)→members。resource_key是原模块真实主键的规范文本，不强制UUID（媒体可能是数值）；无新资源注册ID。
5. `business_entity_site_grants`：subject_id、admin_id、project_id、site_id、capability、status、revision；PK(subject_id,admin_id,site_id,capability)；FK(subject_id,admin_id)→members；FK(subject_id,project_id)→entity_projects；FK(site_id,project_id)→sites(id,project_id)。不另建站点镜像目录。

capability CHECK(view/edit/launch/stock)。resource_kind首批封闭集合product/article/product_brand/product_category/article_category/block/translation/media/warehouse/sku/stock。适用矩阵：product/article=view/edit/launch；品牌/源分类/block/translation/media=view/edit；仓/SKU/stock=view/stock。用同一表CHECK显式列出合法kind/capability组合，不建能力字典运行时。site_grants同样四能力，不通配；实际动作由业务服务明确要求哪种能力。

**约束边界必须诚实：** 多态授权表不可能对所有业务实体建一个真实FK，故它不是owner真源，也不能证明对象存在。授权维护必须先经对应域具体读口校验owner和对象，业务读取又必须在自己表上核验owner；RLS使用当前行的subject/kind/key匹配grant，孤立grant绝不使异主体实体可读。资源软退役保留ID不复用；首批不提供任意kind/key直接写grant的通用HTTP入口（见§3）。后续域增一个kind必须同步CHECK、显式治理适配和隔离测试，不自动发现注册。

### 2.3 原凭证结清授权（履约批新增，不抢先实现）

6. `business_entity_settlement_grants`：subject_id、admin_id、project_id、site_id、document_kind、document_key、action、status、revision；PK(subject_id,admin_id,document_kind,document_key,action)；FK成员、主体工程、站点工程。kind封闭order/purchase/transfer/return，action封闭read/fulfil/release/receive/return/refund/cancel；CHECK合法组合按实际源单动作列出，不接受reserve/edit/launch。无需obligation状态表，源单是否open、数量金额余额、冻结行一律由源单所属Service锁内核验。

无隐式角色继承/批量默认授权。edit不隐含view/launch，stock不隐含view；UI编辑要求view+edit；确认要求根launch、根及必要闭包view、目标站点launch。角色策略仍只由现有Casbin解释，数据grant不另造路由权限码。

## 3. 可信身份、最小接口与授权维护

### 3.1 复用现有Actor，禁止新principal体系

`pkg/web/actor/actor.go:8-32` 已有Actor/From；`internal/middleware/builtin/actor_context.go:8-15`、`internal/routers/platform.go:213-215`、`internal/routers/providers.go:123-126` 已从真实会话绑定。Actor.ID必须>0；零值System不能自动放行。访客ID在 `actor.go:61-76` 独立保存，不能当后台成员。current_user不是后台账号。

subjectId只能是选择请求；businessentity服务从actor重验账号active、主体active、成员active。现有SessionAuth、CSRF、Casbin不变。**最终许可=现有路径＋方法权限∩主体成员∩资源能力∩目标站点能力∩业务状态资格。** 无资源/跨主体对象404；已知对象无动作403；版本/作用域冲突409；缺必需选择400；基础设施故障503，均走共享安全出口。

### 3.2 冻结契约（拟定，不是现行实现）

`internal/module/businessentity/contract/access.go`仅接口和不可变DTO，DTO真源同模块dto：

```go
type ResourceRef struct { Kind, Key string }
type SiteRef struct { ProjectID, SiteID string }
type Capability string // view/edit/launch/stock

type AccessRequest struct {
    SubjectID string
    Resources []ResourceRef
    Capabilities []Capability
    Site *SiteRef
}
type AccessPort interface {
    Require(ctx context.Context, req AccessRequest) error
}
type ScopePort interface {
    WithinSubjectTx(ctx context.Context, subjectID string, fn func(*gorm.DB) error) error
    WithinBusinessTx(ctx context.Context, subjectID string, site SiteRef, fn func(*gorm.DB) error) error
}
type GrantWriter interface {
    SetResourceGrantsTx(ctx context.Context, tx *gorm.DB, req ResourceGrantChange) error
}
```

Require全批、全部能力必须满足；resources上限200且非空、capabilities去重后1..4；不返回部分允许列表。资源存在性与owner由调用者所属域读取自己的表核验，Require只判“这些明确键的授权”，函数文档不得宣称验证资源存在。Site可空仅用于原稿维护，投放与经营消费必填。

ScopePort只建立当前actor成员作用域，业务方法仍调用Require；不把“进入主体”当全部资源权限。Require已有事务复用，独立读取自开只读授权事务。写入口先ScopePort，锁subject后Require，避免TOCTOU；事务内读不得退回缓存/原连接。

ResourceGrantChange含SubjectID、TargetAdminID、Resources、Capability、Enabled、ExpectedAuthRevision、Reason。TargetAdminID是被授权人，不是操作者。GrantWriter不是HTTP通用写入口，只供具体域的授权维护Service在自己读取/锁定真实资源后调用；写口验证同一个底层tx/subject槽/当前actor治理资格。

第一批businessentity具体Service（Handle直接注入具体Service）：CreateSubject(ctx, CreateSubjectReq)(SubjectResp,error)、BindProject(ctx, BindProjectReq)error、SetMember(ctx, SetMemberReq)error、SetSiteGrant(ctx, SiteGrantReq)error、SetStatus(ctx, SubjectStatusReq)error。请求不含actor；都带reason/expectedRevision。第一批资源grant写口只通过隔离测试和内部契约验证，不挂无业务验证的通用资源授权页。product/content/inventory各自后续新增“本域资源授权”动作，具体Service校验真实owner后调用GrantWriter，无运行时业务资源注册框架。

站点候选继续由project.SiteReader按工程读，服务批量用site_grants交集过滤；暂不新增跨主体全实例ListTargets。筛选前分页不能导致漏项：按授权站点ID集合限制后取页，limit1..100；需要批量站点读口时由project提供按明确IDs窄口，不改现有ListSites语义。

### 3.3 bootstrap/停用/归属与删除

- 治理操作仅真实启用全局超管＋具体Casbin目标；主体成员不自授。创建主体同事务登记创建者为active成员，但不授任何资源/站点能力。不创建默认账号/密码，不提供匿名“首个用户认领”。无可用超管按既有管理员恢复流程，不新造bootstrap后门。
- 最后一个成员可撤，平台治理可明确重新登记；不设隐含永久主体管理员。
- 主体停用：有未结源单时409，先通过源单模块窄读口取得聚合未结事实；没有接入该域核验时该域迁移开关不能开启。已发布快照不算未结源单；停用后静态已激活页面保留，所有新共享动作与结清拒绝。启用仅恢复未撤销grant，不能复活已撤记录。原始成员/授权/历史不删。
- 工程一经绑定首批不可改主体/解绑，project通用编辑不能传subject覆盖。后续纠错走核准迁移，不在此批加转让状态机。
- entity_projects对projects的RESTRICT阻止既有删除CASCADE毁共享历史；成员、grant、源单FK同理。project删除捕获该约束转业务409，非数据库错误泄漏；无需project依赖businessentity。站点有site_grant/发布历史/源单时拒物理删除，使用disabled。各域已共享实体不物理删，按archived/retired保留ID，后续域批补相应约束。

治理HTTP沿现有后台Jet/Action：页面 `/business-entities`；POST `/business-entities/create`、`/bind-project`、`/members/save`、`/site-grants/save`、`/status`；真实路径sys_resource/sys_casbin_rule同批登记。没有调用者的JSON API不加。

## 4. 独立主体RLS与单工程事务的组合

### 4.1 中立低层，不改变原工程不变量

事实：`pkg/database/txctx/txctx.go:21-30,65-100` 只有project共享槽；`pkg/rls/rls.go:21-38,92-110` 锁定单工程；`pkg/database/tx.go:42-46,55-74` 管统一事务/提交回调。

新增 `pkg/rls/subject.go`：

```go
func InSubjectScopeTx[R any](ctx context.Context, db *gorm.DB,
    subjectID string, actorID uint64, fn func(*gorm.DB) (R,error)) (R,error)
```

只做UUID/actor校验、事务本地设置、共享槽、提交回调，不证明成员或资源能力。业务只用ScopePort。扩展txctx共享槽增加subjectID/actorID/siteID，空→绑定一次、同值复用、异值拒绝；保持Active(ctx)现有签名，新增ActiveSubject/BindSubject/BindSite。GORM派生句柄同底层ConnPool必须共享槽，不能仅按*gorm.DB指针判同事务。用参数化 `set_config(...,true)` 设置app.subject_id/app.actor_id；site由WithinBusinessTx设置app.site_id。

|外层→内层|精确结果|
|---|---|
|无→subject S|新事务，绑定S/actor|
|S→S同actor|同事务，同一AfterCommit|
|S→T或换actor|硬拒绝，不另开连接|
|S→工程P|ScopePort核验P绑定S后，原InProjectScope绑定P|
|工程P→S|ScopePort核验P绑定S后同事务补S|
|S/P→工程Q，即使同主体|保持ErrProjectScopeMismatch|
|S/P/站A→站B|拒绝；跨站确认分别事务|
|普通WithTx→S→T（使用父旧ctx）|共享槽先锁S，后T拒绝|

纯主体编辑不设置工程；单站投放/订单＋共享库存使用同一S/P/站事务。共享仓不再借“原工程”切scope。跨工程逐站投放不是一个大事务，按站有结果/可重试，不伪称跨站全成败。单站一次确认/写意愿全成败。

### 4.2 行策略与授权判定

新五表及后续subject业务表ENABLE+FORCE RLS，runtime非超级无BYPASSRLS。缺scope、空/非法UUID、actor0、停用账号/主体/成员均读零写拒绝，错误不能回退工程。RLS业务SELECT须本行subject匹配且对本行kind/key有view；UPDATE须edit（仓储用stock），WITH CHECK禁止改owner/key。需要launch但无view者只可触发受控拒绝/概要，不能读原稿。主体行与旧project行按XOR独立策略，避免permissive OR工程规则泄漏。

授权函数在schema定义，固定search_path/显式schema、无动态SQL，只读自有五张授权表；账号有效性通过admin拥有的固定布尔查证函数，不让业务model联表读sys_admin。为避免自有授权表RLS递归，判定函数SECURITY DEFINER角色 `businessentity_checker` 为NOLOGIN/NOSUPERUSER/NOBYPASSRLS，只授自有表SELECT＋这些表仅TO checker的恒真SELECT策略；runtime策略显式TO runtime而非PUBLIC。checker无DML、不是runtime成员、无业务表权限；函数只返回bool、不返回目录行。

此方案不承诺抵抗被盗runtime数据库凭据任意自设GUC，保护正常受信应用链的错误/越界scope；不把GUC叫作不可伪造身份。治理是Service私有事务入口，同一runtime池，先真实超管+Casbin核验再事务本地治理标志；SQL还查actor真实is_admin。治理策略只作用自有表，不授业务表读写。CreateSubject先生成UUID、绑定该subject槽再INSERT，因此无需无主体写例外。

实施核实后统一锁序：先调用固定 `be_lock_scope(subject,actor)` 取得主体事务级 advisory 锁并锁后重验，再核验成员、按主键排序的资源实体、站点与业务单据。普通成员对主体行 FOR SHARE/FOR UPDATE 会受 UPDATE RLS 过滤，禁止据此放宽策略；治理变更持同一 advisory 锁后再锁主体 revision 行。首批保守串行化，不先做分片。撤权增 auth_revision；撤权先提交新写拒绝，业务先提交则不追溯。读结果不当写许可。编译过程不持长锁，激活前重新取锁重验。最外层 commit 回调一次，rollback 不发成功事件。

SQL基础函数只在schema维护；Go使用gorm条件/子查询调用固定布尔谓词，新增set_config集中在pkg/rls作用域实现，不扩散裸SQL，不扩大业务跨模块联表例外；门禁修改不得靠加通用allowlist豁免实现。

## 5. 原稿闭包、确认与撤权：复用正式发布事实

资源owner分别落product（商品/品牌/源分类/规格）、content（文章/源文章分类）、block（原稿正文块）、l10n（资源翻译）、media（必要媒体/衍生项）。全局UI词库i18n不迁；page/站点全局模板不因引用自动变主体。站点价格/导航/分类呈现/SEO覆盖留原工程站点。

商品真实引用见 `products.sql:80-86`，文章块索引 `contents.sql:36`；按字段读取，不建立通用依赖登记。各域提供明确批量窄读口，形如 `ResolveSharedDependencies(ctx context.Context, subjectID string, keys []string) ([]DependencyFact,error)`；keys<=200，Fact含原Kind/Key、owner、版本、真实直接引用。每域维护自己的解析与模型查询，上层product/article编排静态注入block/media/l10n窄口，基础businessentity不反向解析业务。

闭包visited去重，最多2000节点、深度32；循环/缺引用/跨主体/未获view/超限全部拒绝，不截断。修改根要根view+edit，修改子须子自己的view+edit，无能力继承。源分类父链一起核验，不自动重挂根。

逐站确认在presentation现有投放版本/源实体版本流程内记录 root_revision、dependency_digest、confirmed_by、confirmed_at、auth_revision；这些字段属于站点确认事实，可在site_publish_targets增加具名列，精确快照内容落现有source_entity_revision/document_snapshot，不新增manifest。编译使用确认时冻结的闭包版本，不能重新读“最新原稿”。若现有源实体revision无法覆盖完整闭包，扩充现有revision载荷为有界闭包快照，而不是另建通用版本仓。新确认必须根launch+完整闭包view+目标站点launch，版本不等409。

撤成员/资源/站点权：只改授权和auth_revision，不删publication/artifact；已激活静态GET完全不查新授权。已确认但未激活不是已发布，激活前实时重验，撤权则任务失败保留旧激活产物。原稿更新不自动同步本站快照；重发要求当前完整授权，旧快照不能当永久重发许可。主动撤回按现有站点撤回权限执行，不要求重新授原稿编辑权，但不能借撤回重发；禁用Host仍按原访问守卫拒绝。

## 6. 原凭证结清：不建obligation目录

履约批增加SettlementPort：

```go
type SettlementRef struct {
    SubjectID, ProjectID, SiteID string
    DocumentKind, DocumentKey string
}
type SettlementPort interface {
    RequireSettlementTx(ctx context.Context, tx *gorm.DB,
        ref SettlementRef, action SettlementAction) error
}
```

此口只判专门授权与主体/成员/站点绑定，**不声称判断源单open或余额**。order/purchase/inventory各自Service锁真实源单、原冻结行/预留/出库凭证，核验subject/可信来源站点/原单状态/剩余数量金额，再调用专门权限口。源单事实不拷贝到foundation。文档/原凭证授权维护同样由真实源单所属Service验证，不能直接授不存在文档。

账号/主体/成员active＋现有动作Casbin＋专门原凭证grant＋源单资格全部通过，普通resource grant撤销不阻断专门结清。成员撤销后须明确恢复或授权另一现有成员，不能以结清绕过成员状态。只读该单必要冻结事实，不开放最新原稿或其他订单。不能加行/换SKU/换仓/换主体/换站/重开已结单；新预留绝不属于结清。退货/退款沿原发货/支付凭证和原上限；同幂等键异载荷409。

后台任务重新验证initiating_actor；访客订单由真实Host/访客鉴权及既有源单流程进入，库存内部执行凭证限定为源单已有动作，不伪装后台成员actor0，不授新预留。历史缺source_site或缺原凭证保持原事实，拒绝共享结清，不从现Host/SKU猜来源。

## 7. 旧ID、审计与历史保护

各域保留旧业务主键和历史引用。核准映射文件每行至少old_table/old_project/old_key/subject/decision/evidence_ref/approver，按整个原稿闭包核准，真实仓/批次单独凭盘点凭证。没有核准、同slug/SKU/同名仓冲突均blocked，不选第一条、不自动加后缀、不合并。映射属于一次性审批证据，不建常驻资源运行时目录。

owner切换后业务表CHECK(num_nonnulls(project_id,subject_id)=1)，授权只看本行真实owner。未核准旧行继续工程owner，不能加入共享；每个闭包同事务迁移，缺一个引用全回滚。迁移前后核对旧ID集合、引用、行数/摘要、分仓批次数量/成本/预留余额；不靠总数一样就认通过。

复用 `sys_audit_logs.sql:1-25` 平台append-only审计。第一基础批在admin增加事务审计窄口 `RecordGovernanceTx(ctx,tx,GovernanceAudit) error`，类型含subject、target、action、before/after revision、reason；在现有表增加 `change_data jsonb`（默认{}，仅结构化授权变更，无正文/密钥）供subject/revision审计，subject在载荷具名字段而非新增事件表。业务治理与该审计同事务，失败回滚；现有HTTP操作审计仍记录请求结果，两类以同requestID区分业务变更/请求观察，不重复计成两次变更。admin拥有其model，businessentity只调契约。现有masterdata契约要求ProjectID（`masterdata/contract/masterdata_service.go:17-36`），不伪造工程去塞主体审计。

## 8. 第一实施批：可直接派发的基础边界

### B1-A 中立作用域（先行）

独占文件：`pkg/database/txctx/txctx.go`及新subject_test.go；`pkg/rls/subject.go`、subject_test.go；必要调整rls.go仅复用共享槽、不改旧InProjectScope语义。复用现有actor，不新增身份中间件/第二上下文。新增低层设置和slot API按§4，业务入口按§3。

验收：§4全部矩阵；外层旧ctx/GORM派生句柄不能换主体/actor/project/site；同连接事务本地设置提交/回滚后消失；回调一次/回滚零；原工程测试不退化。命令 `go test ./pkg/web/actor ./pkg/database/txctx ./pkg/rls`；真实PG只隔离模板克隆。

### B1-B 主体与授权正式真源（依赖B1-A，同一基础负责人）

独占目录/文件：

- 新 `internal/module/businessentity/{dto,enums,model,service,contract,http}/`，五张表business_entities/business_entity_members/business_entity_projects/business_entity_resource_grants/business_entity_site_grants；schema/base.sql固定判定函数及最小NOLOGIN checker角色。
- `internal/module/admin/contract/admin_contract.go`追加审计窄口与身份布尔窄口（既有AdminStatusReader可复用部分）；admin对应service/model实现；`sys_audit_logs.sql`增加change_data。身份查询仍admin拥有，不从foundation model直连。
- `internal/module/project/service/project.go`仅删除绑定约束错误安全转换；不把ProjectReader改授权读口，不反向注入foundation。
- `internal/routers/modules.go`登记Manifest；providers_foundation.go仅必要适配；wiring_gen.go只wp wire生成。新模块Tables完整自有五表。
- `internal/templates/admin/businessentity/`最小治理页、public/lang中英分片、sys_resource.sql/sys_casbin_rule.sql真实路由种子；新 `public/test/businessentity/feature/`。
- 新表由 `public/schema/schema.go:54-66` 自动发现；order.txt只登记需要data段的系统种子顺序（schema.go:277-284），不插入真实主体/成员/授权默认数据。

第一批实现ScopePort/AccessPort/GrantWriter及主体/成员/工程绑定/站点grant/启停治理；不新增settlement表、闭包读口、源单目录、资源注册/依赖图/manifest，不改product/content/inventory owner，不提供无域验证的通用resource grant HTTP。

停用未结检查暂不需要业务扫描：首批未迁业务资源，无新业务可进入主体；B2/B3启用共享前须在明确上层编排接入各源单未结聚合，若未接则拒绝相应共享切换，不用运行时注册表。已绑定工程删除靠FK RESTRICT+安全409保护。

B1隔离判据：

1. 两主体，各两工程/两站，active/revoked成员和独立四权；空scope/错误subject/actor0/账号停用/主体停用均拒绝。
2. FK拒绝把另一主体工程站点写入本站grant；成员不授资源，资源权不授站点，edit不授view/launch。
3. 无资源grant超管普通业务访问拒绝；只有真实超管＋治理Casbin可改目录；伪造请求actor不生效；缺策略超管也403。
4. 通过测试夹具写明确kind/key grant，Require仅证授权；对真实业务实体owner核验在B2补，不把该测试说成真实共享已完成。
5. 并发撤权/授权写统一subject锁，revision不符409，授权与审计中途失败同回滚；无业务表owner变更。
6. 有主体绑定工程删除409且行保留；启停不删授权；撤销grant重新启用主体不复活。

命令：`go run ./cmd/wp wire`、`go run ./cmd/wp check`、`go build ./...`、`go test ./internal/module/businessentity/... ./public/test/businessentity/... ./internal/module/admin/...`，相关project删除定向用例；assetbuild按前端修改规则；不跑全仓测试。Lead需读diff并用非超级无BYPASSRLS隔离角色独立验收。

## 9. 后续可交付批次与独占边界

|批次|前置|完整范围|验证门槛|
|---|---|---|---|
|B2 原稿闭包|B1契约冻结|product与content分别完整域；block/l10n/media各自owner/窄批量引用读口；各域真实实体schema、service/model/contract/http、模板/测试；本域资源授权动作经真实owner校验后调GrantWriter|闭包缺引用/越权/跨主体/循环拒绝；owner XOR；根权不授子；旧ID历史保留；迁移闭包失败全回滚|
|B3 逐站确认发布|B2完整闭包|presentation现有target/source revision/snapshot/编译/激活链路；product/content消费新确认口；不新建manifest|逐站version冲突409；原稿变更不动旧产物；撤权新激活拒绝、旧快照仍访问；主动撤回独立验证|
|B4 仓储＋原凭证|B1＋库存/订单端口先冻结|inventory/purchase/order完整预留/履约/收退货/盘点/调拨/成本链；新增第六张专门授权表及SettlementPort；原单状态保留原域|新reserve撤权拒绝；原凭证专门授权可按剩余量结清；不能换仓/SKU/站；订单失败库存同事务回滚；并发不超卖；重复幂等不重扣|
|B5 联合经营|B3/B4|客户统计/评论/导航/搜索/站点地图/缓存/邮件/编辑器/后台任务/外部API全部真实消费者|可信Host同工程异站、跨工程/跨主体、历史无来源、撤权未结单、恢复及旧路径清理|

B2可按模块独占并行，但基础公共契约由一位负责人连续维护；业务组需跨边界变契约即hand_back，不自行扩授权。B4预留与订单同事务端口先由单一负责人连续冻结再分域，不把仓表迁完视为闭环完成。

## 10. 静态装配及所有首批直接消费者

实际已运行 `for m in project admin product content inventory purchase order; do go run ./cmd/wp deps "$m" --used-by; done`，全退出0；仅直接装配，不代替回调/传递追查。结构工具先执行code-review-graph status/search，后做定向文本核对，无更新图谱。

第一基础批新增直接依赖只有：businessentity→admin账号状态/治理审计、project工程存在/站点读口；治理Handle→本模块具体Service。ScopePort/AccessPort/GrantWriter先由隔离测试验证，B2开始才注入真实原稿业务。中间件不新增依赖。B2 product/content/block/l10n/media/presentation按所需窄口注入；B4 inventory/purchase/order接Scope/Access/Settlement。原消费者不因新增基础模块自动改语义。

|既有模块|直接消费模块全名单|计数|
|---|---|---|
|project|ai、imbot、livechat、fx、overview、publication、masterdata、membership、order、payment、cart、giftcard、loyalty、affiliate、subscription、funnel、content、comment、analytics、seo、knowledge、skill、workbench、user、customer、media、inventory、purchase、product、contenttemplate、block、navigation、page、presentation、l10n|35模块/69装配关系|
|admin|ai、imbot、livechat、security、order、workbench、project、mail、purchase|9/16|
|product|order、cart、subscription、funnel、content、comment、workbench、mail、inventory、purchase、page、presentation|12/17|
|content|comment、workbench、contenttemplate、page、presentation|5/7|
|inventory|imbot、overview、order、purchase、product|5/7|
|purchase|overview、inventory|2/2|
|order|imbot、payment、cart、loyalty、affiliate、subscription、funnel、workbench、customer、inventory、purchase、product|12/14|

敏感接线：`order/http/order_router.go:131-155`、`product/http/product_router.go:327-333`、`content/http/content_router.go:34-51`、`inventory/http/inventory_router.go:66-67`、`purchase/http/purchase_router.go:180-186`；回接 `internal/routers/links.go:65,119,123-124`；采购/库存/订单 `providers_commerce.go:50-52`；客户 `customer/http/customer_router.go:29,35`。实施前重读行号，不手改生成物。

## 11. 不变量、风险与交付声明

`AGENTS.md:54-56`需按已批准决策改成“主体共享owner/独立scope，工程站点经营”；`AGENTS.md:62-70`控制面/Host/统一编译/静态装配/跨模块方向全部保持。`pkg/rls/rls.go:21-25`异工程事务拒绝保持。规则修改由后续实施负责人重读原文后同批同步，不由本文偷偷实施。

真实主体、真实管理员授权、物理仓/批次与历史来源仍需凭证，这是未来切换事实前置，不是未决产品问题；不阻断B1空库/合成隔离测试。发现现有源revision无法容纳完整快照、门禁禁止拟定安全函数，必须hand_back具体文件/接口，不用加注册表或BYPASSRLS兜底。

本次只写本文档。未连接业务库、未执行replay/迁移、未跑全仓测试、未commit。父级并行订单/搜索变更不属于本文修改，未触碰。
