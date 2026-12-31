# B1-B 四份独占实施任务书

状态：设计交付；基线实际 `git rev-parse --short HEAD` = `fc4376bb4`。本brief第1/3次运行；只新写本文档。不得修改既有design.md或pkg代码，B1-A由subject-scope专责。本文是对既有最小设计的实施细化；尤其审计**不加change_data**，不新增第二真源。

## 0. 排序与写锁

四份任务分别为S（schema）、A（admin）、B（后端）、J（Jet/路由）。S与A可立即并行；B可按本文冻结DTO并编写自有代码，集成测试须等S/A/B1-A落地；J只能在B的DTO/Service签名确认后开始，不允许四代理同时改组合根。执行依赖：`B1-A + S + A → B集成验收 → J装配/UI → Lead联合验收`。不是为了形式并行而制造编译失败的同文件抢写。

每份任务：最多3次运行累计；各自文件上限为下述唯一文件数累计；只读命令/定向测试不限；无周期配额；禁止连接业务库、全仓测试、commit。不能改Boundary外文件；缺接口/权限/门禁则hand_back路径与原因。每份报告status、diff、实际命令及结果，跳过不算通过。未注册业务不得靠System actor0、超管数据绕过或工程fallback放行。

## 1. 已查事实，禁止猜测

- 身份已有 `AdminStatusReader.AdminActive(ctx,id uint64)(bool,error)`：`internal/module/admin/contract/admin_contract.go:22-25`。实现 `service/admin.go:29-41` 查询当前账号状态，id0返回false；`IsSuperAdmin`在 `admin.go:390-401` **只查is_admin，不含active**，治理要同时检查。model `GetByID`使用 `m.DB(ctx)`：`model/admin_model.go:93-102`，可复用事务，不应新造账号表/主体管理员账号。
- 审计现有 `dto.AuditLogRecord`：`dto/audit_log_resp.go:8-22`。现 `RecordAudit` 返回void、WithoutCancel+2秒、512字符截断、失败只告警：`service/audit_log.go:26-55`；model `Insert`用m.db且nil返回nil：`model/audit_log_model.go:88-92`。**不能拿现RecordAudit冒充事务强审计**，但可以增加严格Tx入口，保持旧入口语义。
- 现审计表有operator/method/path/module/action/status/query_summary text：`public/schema/tables/sys_audit_logs.sql:4-25`，append-only已有触发器。第一批每次只改一条成员/站点grant，资源批量则逐行审计，同事务；定长key/revision/reason可放512摘要，无需新增载荷列或改全局审计协议。
- HTTP审计在handler之后记录请求结果：`admin/http/audit_middleware_handle.go:43-64,131-143`；后台挂载顺序为SessionAuth→Actor→CSRF→Navigation→audit，**没有自动给每条页面加Casbin**：`internal/routers/providers.go:115-127`。每条新路由必须PageAuthz/PageAuthzAs；例子 `project/http/project_router.go:125-131`。
- 运行角色不是常量：`scripts/rls-role-setup.sh:34-50` 参数角色默认go_wp_app，但可改名；`162-179`授当前/未来表，`188-194`不给public CREATE。管理连接由 `132-156` 的配置覆盖读取，不能把应用角色加CREATEROLE。
- schema先base、再全部表各phase：`public/schema/schema.go:169-179,212-215`。base定义SQL语言函数若引用未建表会失败；角色全局建在base，依赖五表的函数与policy在表文件comment阶段统一收尾。TableStructureSQL不含base：`schema.go:132-166`，模块子集装载必须明确准备全局前置，不能假装只有五表就能独立装载。

## 实施后修正（优先于下文初始任务书）

- 普通成员的主体行 FOR SHARE 实测受 UPDATE RLS 过滤；不放宽策略。所有主体业务/治理统一调用第八固定函数 `be_lock_scope(uuid,bigint)`：VOLATILE、事务级 advisory 锁、锁前后重验，checker 仍无 DML 权限。目录读取无主体时不调用。
- 统一事务槽承载在 ConnPool（递归识别 PreparedStmtTX），不只依赖 GORM Settings；闭槽仍保留事务事实防 fallback。异事务 ctx/句柄组合在 SQL 前拒绝，嵌套错误返回零值。公开查询使用 database.ActiveSubject/EnsureActiveTx，不直接导入 txctx。
- ListGovernance 的 Limit=0 规范为20；治理专用身份错误明确401/403，保持旧 admin 错误语义。
- 审计复用 query_summary；真实批量第二项审计失败已验证全部授权/revision/审计回滚。快照字段旧名并非已有版本仓，详见 shared-domain-slices.md 后续纠正计划。

## 2. 全部任务共用的冻结语义

主体/成员/资源四权/目标站点权是数据授权，不再建路由权限码。最终取现有Casbin路径方法、真实active账号、active主体/成员、明确资源grant、目标站点grant、源域资格的交集。edit不隐含view/launch，stock不隐含view。同主体不自动共享。缺actor/subject/授权、错误scope均拒绝。

首批只有五张主体授权表，不迁product/content/inventory owner，不建resource注册表/依赖图/manifest/obligation/event表。资源kind/key引用原模块真ID；Require只验授权，不宣称验证资源存在。GrantWriter只能由已验证真实owner的本域Service或测试调用，不挂任填kind/key的通用HTTP。

bootstrap用现有active全局超管+具体路由Casbin；创建subject同事务把创建者登记成员，不给资源/站点grant。主体列表治理允许active超管在明确治理上下文读目录，不提供对普通用户的全部主体枚举。已绑定工程不换owner/解绑、不删历史。主体disable首批只在无任何resource_grant行时允许（包含revoked行也阻断；这是未接业务未结判定前的保守切换门禁）；后续域履约接入后才能替换为真实未结源单窄口判断，不增加注册框架。

## 3. Brief S：五表、固定判定函数、角色准备

**目标**：正式schema自含、非超级无BYPASSRLS下默认拒绝、无FORCE RLS递归。文件上限10累计。

**Boundary（最多10文件）**：
1. `public/schema/base.sql`
2—6. 新 `public/schema/tables/business_entities.sql`、`business_entity_members.sql`、`business_entity_projects.sql`、`business_entity_resource_grants.sql`、`business_entity_site_grants.sql`
7. `scripts/rls-role-setup.sh`（只增加新表/函数的精确最小授权，不改配置或应用角色名）
8. 新 `public/schema/businessentity_schema_test.go`
9. 新 `public/test/rls/businessentity_scope_test.go`
10. `public/schema/README.md`（权限前置及子集装载说明）

### S1 表结构完整约定

共同审计列：create_by/update_by bigint NOT NULL、reason text NOT NULL CHECK(char_length(reason) BETWEEN 1 AND 64)、create_time/update_time timestamptz NOT NULL；所有删除RESTRICT、业务不DELETE。code/key/主键不可通过普通UPDATE换身份；Service固定列写入，必要不可变触发器归S。

- entities：id uuid PK；code text非空<=64唯一、name text非空<=120；status CHECK(active/disabled)默认active；auth_revision bigint默认1 CHECK>0。
- members：subject_id uuid、admin_id bigint>0，PK二者；status CHECK(active/revoked)；FK entity/admin；自身不含角色或隐式能力。
- projects：project_id uuid PK FK projects.id；subject_id uuid FK entity；UNIQUE(subject_id,project_id)；绑定不可变。
- resource_grants：subject_id/admin_id/resource_kind text/resource_key text/capability text/status/revision；PK(subject,admin,kind,key,capability)；FK(subject,admin)→members；key非空<=80，status active/revoked，revision>0。合法kind/capability CHECK：product/article=view/edit/launch；product_brand/product_category/article_category/block/translation/media=view/edit；warehouse/sku/stock=view/stock。无多态owner FK，不捏造resource目录。
- site_grants：subject/admin/project/site/capability/status/revision；PK(subject,admin,site,capability)；FK成员、FK(subject,project)→entity_projects、FK(site,project)→sites(id,project_id)；cap四种，status/revision约束同上。

### S2 函数与RLS签名

所有函数显式public schema，search_path固定pg_catalog,public，默认VOLATILE或STABLE依语义，不IMMUTABLE。读取事务本地设置使用安全转换，非法值返回NULL/false，不拼SQL。

```
public.be_subject() RETURNS uuid
public.be_actor() RETURNS bigint
public.be_is_active_admin(actor bigint, require_super boolean) RETURNS boolean
public.be_member(subject uuid, actor bigint) RETURNS boolean
public.be_govern(subject uuid, actor bigint) RETURNS boolean
public.be_resource(subject uuid, actor bigint, kind text, key text, capability text) RETURNS boolean
public.be_site(subject uuid, actor bigint, project uuid, site uuid, capability text) RETURNS boolean
```

be_actor/subject取 `app.actor_id/app.subject_id`；actor必须>0；所有外参actor/subject必须等于当前设置才有业务允许结果。be_member查active主体、active成员、active账号。be_resource/site再查active对应grant；be_site同时核对entity_projects主体绑定。be_govern只允许scope匹配、active真实超管、`app.subject_governance`严格等于当前actor文本；该标志只由B内部治理事务在通过Service治理检查后设置，永不授商品等业务表权限。GUC不是抵抗泄露数据库凭据的身份保证，不夸大。

`be_is_active_admin`是admin所有权的固定SQL身份查询（只读sys_admin status/is_admin），定义物理SQL集中schema，由S维护，A只提供Go读口，不再增加互相重叠的SQL函数文件。属于固定基础RLS查证，不让Go model跨模块联表。

五表FORCE+ENABLE RLS。普通SELECT：entities按be_member或be_govern；members仅当前actor自身或govern；projects当前主体有效成员或govern；资源/站点grant仅当前actor自己的行或govern。INSERT/UPDATE仅be_govern且本行subject=scope，UPDATE WITH CHECK同；禁止DELETE。创建subject先生成UUID并绑定scope，再治理INSERT及创建成员。状态disabled后的治理恢复必须能通过be_govern（govern查active账号超管，不要求主体active），普通member/resource/site必须要求主体active。

### S3 角色/递归的明确实现

角色固定内部名 `businessentity_checker` 可作为函数执行属主，但**runtime角色名称不硬编码**。base只幂等创建/严格核验该checker为NOLOGIN/NOSUPERUSER/NOBYPASSRLS/NOINHERIT，无成员关系；现有同名角色属性不符直接失败，不静默修成更大权限。需要管理连接CREATEROLE，函数ALTER OWNER还要求能SET ROLE checker/授予该角色的管理员能力和目标schema CREATE，实际部署用超级管理连接最明确；runtime不获CREATEROLE/SET ROLE checker。缺权限必须清楚失败，不自动省略RLS函数。

checker只需public USAGE、自有五表SELECT、sys_admin的id/status/is_admin列SELECT及函数执行必需权限，不授业务表或DML。ALTER FUNCTION OWNER必须在schema安装会话完成；角色不持久获得public CREATE（安装期间转属主所需权限在事务中临时授给checker，转属后REVOKE）。检查PG角色成员权限，不把rolbypassrls误判为可CREATEROLE（现脚本自检并不充分，勿沿用其判断作为新函数安装保障）。

**FORCE RLS递归**：不使用“普通policy TO PUBLIC调用be_member + checker专属恒真policy”这种可能仍求值递归的组合。每条会调用判定函数的policy使用明确CASE：`CASE WHEN current_user='businessentity_checker' THEN true ELSE <普通允许谓词> END`；checker仅有SELECT，不能借此写。PostgreSQL CASE短路使checker读取授权表时不再递归。函数owner为checker，外层runtime直接访问仍走ELSE，FORCE保持有效。无BYPASSRLS、不改row_security=off。

固定查证函数REVOKE EXECUTE FROM PUBLIC，再由角色配置脚本对参数 `$ROLE` 逐函数GRANT EXECUTE；新建表SQL的schema安装测试需由管理装配给其实际随机runtime角色做同样授权。不得在schema里猜go_wp_app存在。policy运行不等于拥有函数执行权，缺GRANT按拒绝处理。测试不得拿超级连接冒充runtime。

### S4 验收

隔离模板克隆，两个随机名称runtime角色均NOSUPER/NOBYPASS且不继承checker；角色属性与函数属主实际回读。正反向测试：缺/非法scope、actor0、停用账号/主体/成员、跨主体站点FK、四权独立、普通DML拒绝、治理写允许、禁删/换身份、checker无DML；FORCE下复杂授权查询不递归；runtime无checker成员资格且不能SET ROLE。完整schema.Apply成功；Tables子集缺全局前置给明确错误/文档，不能跳过角色准备。命令定向 `go test ./public/schema ./public/test/rls -run 'BusinessEntity'`，跳过PG不算通过。

## 4. Brief A：admin身份与严格事务审计

**目标**：复用AdminStatusReader/IsSuperAdmin，增加最小同事务身份检查与强审计，不改旧HTTP审计总协议、不改schema。文件上限7累计。

**Boundary**：`internal/module/admin/contract/admin_contract.go`；新 `dto/governance_audit.go`；`service/audit_log.go`；新 `service/governance_audit_test.go`；`model/audit_log_model.go`；新 `model/governance_audit_test.go`；必要 `service/admin.go`。不改sys_audit_logs.sql、AuditLogRecord或审计中间件。

### A1 完整新增签名

```go
// dto；contract用type alias，不复制字段
type GovernanceAudit struct {
    SubjectID string
    TargetKind string // subject/member/project/site_grant/resource_grant
    TargetKey string // <=80；复合key用业务稳定短键，详见下述摘要限制
    Action string // create/bind/grant/revoke/enable/disable
    Capability string // 空或四能力
    BeforeRevision int64
    AfterRevision int64
    Reason string // 1..64 rune
}
type GovernancePort interface {
    RequireActiveSuperAdminTx(ctx context.Context, tx *gorm.DB) error
    RecordGovernanceTx(ctx context.Context, tx *gorm.DB, input GovernanceAudit) error
}
```

GovernancePort只为foundation，AdminStatusReader保持原签名且继续满足现消费者。RequireActiveSuperAdminTx从actor.From(ctx).ID读取，必须>0，验证传入tx与database.ActiveTx(ctx)同底层连接；用admin model自有查询且当前事务 `FOR SHARE` 锁账号行，检查status active AND is_admin=1，不信Actor.Name、IsSuperAdmin单独结果或System。没有真实HTTP的内部测试同样须真实账号actor；治理Casbin由J路由执行，不在A复制权限解释器。

Model新增 `InsertTx(ctx context.Context, tx *gorm.DB, row *AuditLogEntity) error`：nil/missing active tx返回错误，不回退m.db；固定Create，不自开事务。Service RecordGovernanceTx验证actor/subject UUID与字段、AfterRevision>BeforeRevision（create为0→1），调用严格Tx入口，错误原样包装返回给主事务；不得WithoutCancel/后台goroutine/只告警假成功。

### A2 复用字段，不新增change_data

QuerySummary现列是text且UI/export已有显示：service/audit_log.go:50,233；旧RecordAudit的512截断不改。新严格入口用pkg/jsonx将以下固定摘要写QuerySummary，编码后<=512 UTF-8 bytes，超限返回400/422而非截断：`s`主体UUID、`k`TargetKind、`id`TargetKey、`a`Capability、`b`BeforeRevision、`n`AfterRevision、`r`Reason。Reason业务校验同时限制编码预算；界面必须留输入返回错误。复合授权目标用目标adminID与真实siteID/resourceKey组成稳定key（TargetKey总体<=80字节）；编码预算不够直接返回输入错误并保留表单，**不能截断身份字段，也不临时拆不同语义审计行**。批量资源授权逐资源写一条完整审计，任一摘要超过预算全事务拒绝；首批治理HTTP为单目标动作，不会有无界数组。

OperatorID/Name从可信actor；Method=`INTERNAL`、Path=`businessentity/governance`、Module=`businessentity`、Action=`governance.<action>`、StatusCode=200、ProjectID只在真实工程动作有值，其余空；这些表示已提交业务变更事件，HTTP中间件另外记请求观察，两者不同action，不改现有审计字段语义。函数先写审计，最终随外层commit才可见；回滚无记录。

### A3 验收

nil tx、actor0、禁用超管、active普通管理员、缺账号全拒绝；真实active超管同事务可写。强审计插入失败原业务回滚；回滚事务审计不存在；摘要关键身份不截断、超预算拒绝；旧RecordAudit日志告警语义和原测试保持。实际命令 `go test ./internal/module/admin/service ./internal/module/admin/model -run 'Governance|Audit'`，真实PG隔离feature由Lead与B集成验收。不得因任务需要变更审计显示/导出协议。

## 5. Brief B：businessentity后端与冻结消费契约

**目标**：只实现五表对应业务、作用域适配、授权判定、治理Service；不写http/Jet/组合根。依赖S/A/B1-A。文件上限15累计。

**Boundary（建议固定15文件）**：新 `internal/module/businessentity/dto/{requests,responses,access}.go`；`contract/access.go`；`enums/errors.go`；`model/{entities,model,access}.go`；`service/{service,scope,governance,access}.go`；`README.md`；新 `public/test/businessentity/feature/{foundation_test,governance_test}.go`。禁止写http、pkg、admin、schema、templates。

### B1 冻结完整DTO

```go
type Capability string // view/edit/launch/stock常量
type ResourceRef struct { Kind, Key string }
type SiteRef struct { ProjectID, SiteID string }
type AccessRequest struct {
    SubjectID string
    Resources []ResourceRef
    Capabilities []Capability
    Site *SiteRef
}
type ResourceGrantChange struct {
    SubjectID string
    TargetAdminID uint64
    Resources []ResourceRef
    Capability Capability
    Enabled bool
    ExpectedAuthRevision int64
    Reason string
}
type CreateSubjectReq struct { Code, Name, Reason string }
type RevisionReq struct { SubjectID string; ExpectedAuthRevision int64; Reason string }
type BindProjectReq struct { RevisionReq; ProjectID string }
type MemberReq struct { RevisionReq; AdminID uint64; Enabled bool }
type SiteGrantReq struct { RevisionReq; AdminID uint64; SiteRef; Capability Capability; Enabled bool }
type SubjectStatusReq struct { RevisionReq; Enabled bool }
type SubjectQuery struct { After string; Limit int }
type SubjectResp struct { ID, Code, Name, Status string; AuthRevision int64 }
type MemberResp struct { AdminID uint64; Status string }
type SiteGrantResp struct { AdminID uint64; SiteRef; Capability Capability; Status string }
type GovernanceDetail struct { Subject SubjectResp; Members []MemberResp; Sites []SiteGrantResp }
type SubjectPage struct { Items []SubjectResp; Next string; HasMore bool }
```

首批治理详情最多200成员、200站点grant；超过上限409并提示改用定向查询，不能默默截断后允许全量覆盖。所有写是单目标PATCH语义，不用页面回传列表整批替换。

```go
type AccessPort interface { Require(context.Context, AccessRequest) error }
type ScopePort interface {
    WithinSubjectTx(context.Context, string, func(*gorm.DB) error) error
    WithinBusinessTx(context.Context, string, SiteRef, func(*gorm.DB) error) error
}
type GrantWriter interface {
    SetResourceGrantsTx(context.Context, *gorm.DB, ResourceGrantChange) error
}
```

contract只接口及DTO alias，未定义泛型/业务注册表。构造依赖固定为：

```go
type AdminPort interface {
    admincontract.AdminStatusReader
    admincontract.GovernancePort
}
type ProjectPort interface {
    Exists(context.Context, string) (bool,error)
    GetSite(context.Context, string,string) (*projectcontract.SiteResp,error)
}
type Deps struct { DB *gorm.DB; Admin AdminPort; Projects ProjectPort }
func NewService(Deps) (*Service,error)
```

Project.Service和SiteService是两个来源，不能要求二者自动匹配同一个实例。固定由B在service/service.go声明 `type ProjectPorts struct { ExistsPort interface { Exists(context.Context,string)(bool,error) }; Sites projectcontract.SiteReader }` 并实现ProjectPort：Exists仅调用ExistsPort.Exists，GetSite仅调用Sites.GetSite；J组合根以该具名值注入Projects。它是解除真实双来源的适配，不承载权限/数据库查询、不拆成Service第三个下游字段。固定此方案，不留给编辑代理再选。

### B2 Service方法（J直接用具体Service，不再造HTTP服务接口）

```
CreateSubject(context.Context,*CreateSubjectReq)(*SubjectResp,error)
BindProject(context.Context,*BindProjectReq) error
SetMember(context.Context,*MemberReq) error
SetSiteGrant(context.Context,*SiteGrantReq) error
SetStatus(context.Context,*SubjectStatusReq) error
ListGovernance(context.Context,*SubjectQuery)(*SubjectPage,error)
GetGovernance(context.Context,subjectID string)(*GovernanceDetail,error)
```

Service也实现AccessPort/ScopePort/GrantWriter。Governance入口必须RequireActiveSuperAdminTx，actor0没有特例。Create生成UUID→B1-A主体scope→严格超管检查→治理本地GUC→插主体/member→审计；创建者无资源/站点授权。治理读取也真实超管检查再设治理上下文，不回退普通成员。

已有主体写锁subject FOR UPDATE；expectedRevision严格相等，变更+1；无实质变化保留revision且不写变更审计（请求观察照旧）。BindProject校验存在、第一次绑定，FK最终防竞态，不能换主体。SiteGrant用ProjectPort实际GetSite核对站点属于工程且工程绑定同subject；active仅授符合现站点状态的操作，不授disabled站新launch。SetMember核验目标AdminActive，撤销保留旧grant但普通判定因成员revoked立即拒绝；重新登记成员不自动复活原grant，撤成员时同事务撤其资源/站点grant，逐条强审计。

SetStatus首批只准无resource_grant历史行的主体disable，尚无共享业务owner迁移；有行409，不猜未结状态。主体disable不删除数据；enable仅切主体status，不恢复revoked grant。禁止物理delete。

WithinSubjectTx验证actor>0、AdminActive、be_member或内部治理入口；公开ScopePort不能自动给超管govern。WithinBusinessTx同事务先subject、再查entity_projects匹配、InProjectScope同工程、绑定site（用B1-A确定API）；读真实站点，拒跨站scope切换，不能在主体库存业务里另进仓旧工程。

Require全批resources1..200、cap1..4，每项合法组合、当前subject成员、全部resource grant和可选site grant均满足；一次批量查询，不N+1；空集不是全资源。写事务锁subject后调用；Require不负责对象存在。GrantWriter限同底层事务/subject、严格治理资格，并要求请求方已经真实本域owner核验（尚无通用HTTP）。批量任一失败全部回滚，单条审计不截断。

### B3 错误与验收

enums声明400输入/401身份/403治理资格/404越界对象/409revision或归属冲突/503依赖失败，消息key<=15字符，纯业务错误不拼SQL。没有权限的主体/资源不得泄露名称。

隔离fixture用schema.Apply模板克隆；S函数真runtime角色测RLS，Go服务用真实actor账号。覆盖actor0、active普通管理员、disabled超管、same subject不同grant、跨主体站点、先撤权后写、新成员不自动grant、重新登记不复活、旧ID不重写、审计失败回滚、并发revision只能一胜、异project/site scope拒绝；通过不等于业务原稿已迁移。命令 `go test ./internal/module/businessentity/... ./public/test/businessentity/...`；依赖未齐不能挂空实现假绿。

## 6. Brief J：治理Jet/真实路由/唯一静态装配

**目标**：消费B具体Service完成最小可用治理，不能补业务权限算法。依赖B冻结与验收；S/A/B不能再写J边界。文件上限15累计。

**Boundary**：新 `internal/module/businessentity/http/{businessentity_router,businessentity_handle}.go`；新 `internal/templates/admin/businessentity/{index,detail}.html`；新 `public/lang/{zh-CN,en-US}/businessentity.json`；`public/schema/tables/{sys_resource,sys_casbin_rule}.sql`只加真实路由种子；`internal/routers/{modules,providers_foundation,wiring_gen}.go`；新 `public/test/businessentity/feature/{http_test,browser_test}.go`；必要 `internal/templates/templates.go`仅在实际嵌入未自动覆盖时；余量1文件供必要manifest适配，禁止新TS/CSS/平行API。

Module构造/Deps固定：

```
type Deps struct {
    Platform *platform.Platform
    Admin businessentityservice.AdminPort
    Projects businessentityservice.ProjectPort
}
func NewBusinessentityModule(Deps)(*Module,error)
func Manifest() modulekit.Manifest
func (*Module) Setup()
```

若项目模块生成器要求导出名与字段模式，按既有模块实际命名调整符号，不改变端口签名/能力；组合根不得依赖dto/model。Service导出作为单一字段供后续业务注入。Tables只列五表。project组合适配由provideBusinessentity提供，明确同一工程/站点两个实际服务来源，不让自动匹配任意同签名实现。

页面路由全部在 `p.AdminPages`：

|方法/路径|出口|动作|
|---|---|---|
|GET /admin/business-entities|PageAuthz＋Jet index|ListGovernance|
|GET /admin/business-entities/detail|PageAuthz＋Jet detail，query subjectId|GetGovernance|
|POST /admin/business-entities/create|PageAuthzAs实际POST＋Action|CreateSubject|
|POST /admin/business-entities/bind-project|同上|BindProject|
|POST /admin/business-entities/members/save|同上|SetMember|
|POST /admin/business-entities/site-grants/save|同上|SetSiteGrant|
|POST /admin/business-entities/status|同上|SetStatus|

以上是完整路由，不另挂API JSON影子。Controller只绑定DTO/基础校验/调用Service/选出口；actor由现链注入。表单只显式单目标变化，隐藏expectedRevision；失败保持输入、409提示重读、不触发成功刷新；所有动作CSRF，成功Action声明刷新/转详情。查看/编辑授权入口显隐按同一真实目标权限，不能代替服务端守卫。无resource任意授权表单、无假“共享资源已迁移”页面。

sys_resource和sys_casbin_rule独立加入实际目标；种子不能默认给所有角色。既有超管策略按项目真实约定补，缺策略超管也403。原生select输入ID后由Service实际校验，不在Controller按名字猜归属。

翻译新key完整语义且<=15字母数字，Jet直接t；Go不拼HTML/标题/样式。新页面无原布局Before，提供After截图说明新增场景即可；三视口、键盘、空态/无权/409留值。运行wire/check，生成物只命令生成；assetbuild按规则；相关http/feature定向，不跑全仓。

## 7. Lead联合验收清单与真实限制

S/A/B/J各报告必须列文件计数、边界diff、非超级角色证据/测试命令；Lead读最终diff，独立 `go build ./...`、wp check、相关模块测试。各任务不顺手修已有架构门禁问题，不改B1-A pkg。

首批不会改变任何现有资源owner，也不会拿合成授权当真实业务映射。数据库主体权限与Casbin取交集；System actor0不能治理/读共享数据。原稿闭包、逐站快照、履约原单专门结清是后续批次，当前不建空表/接口预占。

**需Lead明确知道的最小权限前置**：创建checker及函数转属主需要可管理角色/对象的schema安装连接，现应用运行角色刻意无public CREATE/CREATEROLE；不能在只有runtime连接的环境默默安装。此为部署事实前置，不是新增产品问题，当前只在隔离管理装配验证。若现schema.Apply测试权限不能满足，S应报明确hand_back，不切BYPASSRLS、不降FORCE。

本文依据只读命令与代码；没有实现或测试通过声明，未连接业务库，未dispatch子代理。
