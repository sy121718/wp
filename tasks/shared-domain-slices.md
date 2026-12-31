# 下一批正式共享原稿：文章完整垂直切片任务书

状态：ready（只读规划交付，尚未实施）。本 brief 第 1/3 次运行；唯一写入本文。基础 businessentity 正由其他代理建设，本文仅依赖已冻结设计，不以其工作树半成品推导或修改接口。

## 0. 定案与完成边界

- 已定：主体拥有原稿及必要源分类、正文块、译文、媒体；工程＋站点拥有呈现、导航、价格与覆盖；同主体不隐含权限；撤权保留已激活快照、禁新投放/重发；激活前重验；缺依赖授权阻断。依据 `tasks/plan.md:5-9`、`tasks/shared-foundation-design.md:153-163`。
- 本次最小完整交付：新建主体文章＋源分类＋富文本/画布正文＋本地媒体＋人工已审核译文 → 本域授权 → 同主体两个工程各选一个明确站点分别确认 → 从确认快照编译 → 授权下激活。跨站不造大事务。
- 商品/品牌/商品源分类/规格、仓储采购履约仍保留在总体任务范围；本文件只调整顺序，不删除 `tasks/plan.md:4-8` 后续工作。文章先行有真实规模依据：商品已有交易/库存/组合商品外键和 12 个直接消费者，文章的源分类同在 contents，仅 5 个直接消费者。
- 不新建资源注册表、全局依赖图、manifest、obligation、源版本仓或平行发布仓。既有发布内部 `publish.Manifest` 是产物协议，不把它扩成业务资源目录。

## 1. 已查事实与证据账

### 1.1 先图谱与 deps，再源码

在项目目录执行 `code-review-graph status`：61763 nodes / 685765 edges / 7097 files，main，图谱基线 commit `3d073b0433a1`；纯查询未更新。`search BuildSourceSnapshot`、`search sourceRevision` 均无命中；`search freezePublish` 命中 `presentation_publish.go:144-177`。限定名 `query callers_of ...presentation_reference_snapshot.go::Service.freezeReferences` 返回 7 条，但均标 `target_resolution=unresolved`，其中混入 page 同名方法，不能据此认定精确调用关系。实际源码补证：`presentation_publish.go:237`、`presentation_render.go:381`；page 仍保留自身冻结，不迁为主体读口。

已执行六模块 `go run ./cmd/wp deps <模块> --used-by`（均 exit 0）：product 12 模块/17 关系、content 5/7、block 6/7、media 5/5、presentation 6/9；l10n 输出“未发现直接装配关系”，**不是无人使用**。实际回接见 `internal/routers/providers_content.go:145-150,174-190` 与 `internal/routers/links.go:117-120`，必须保留。

### 1.2 当前真正链路，不把列名当能力

|环节|现状与精确证据|规划后处理|
|---|---|---|
|文章/源分类|`public/schema/tables/contents.sql:4-16`：project owner、entity_type article/article_category、revision/data；`:36-42` 正文块和分类 JSON 索引|同表区分 legacy project / shared subject，不复制根 ID|
|创建原稿|`internal/module/content/service/content_service.go:154-240`：工程校验→本工程事务→可创建块→contents→目标站点→历史→自动译文|共享创建不隐式投放、不以发起工程作为owner；根＋新块＋历史同主体事务|
|正文块|`content/service/article_form.go:130-160` 调 block.Detail/Create 并严格比较 ProjectID；`:182-203` 引用反查逐工程遍历|新增明确主体读写/反查，不能删比较直接放行|
|文章发布入口|`content/service/article_publication.go:169-187` 明确工程/站点→CreateInstance；`:209-224` 换模板|共享发布转逐站确认/快照发布，旧工程文章保留原入口|
|投放账|`presentation/contract/publish_target.go:13-30`；`presentation/service/publish_target_service.go:150-168,197-279`|现有目标意愿不等确认，不复用 ReplaceTargetsTx 一次跨工程|
|冻结|`presentation/service/presentation_publish.go:180-241` 冻结模板/站点/引用，`:244-264` 多语言编译|共享分支必须装载持久确认快照，不再调最新原稿|
|仍有活读|`presentation/service/presentation_render.go:352` registry.ResolverFor；`:457-475` 每语种 SnapshotFor；`:479-480` collections|共享分支全替成快照只读适配，禁止通过普通 resolver 暗读最新原稿|
|持久快照缺口|`document_snapshots.sql:4-10,25-30` 仅 document＋source_template_version_id＋source_entity_revision_id；`presentation_render.go:1034-1044` **source_entity_revision_id 实际写 inst.EntityID**，无源revision表FK|这是命名/语义债，不是已具备revision仓；本批明确替换误用列，见§4|
|激活|`presentation_publish.go:376-438` 锁实例、验 input_version/target enabled、写产物及语言账；`:450-452` 账后切链|新增主体锁/权限/确认代次，不能只在编译前校验|
|恢复|`presentation_publish_receipts.go:568-605` 回执可补 activate；`:611-635` 补路由/发布账；`:467-505` 回滚有回执身份判定|恢复也要分已激活幂等结案与首次补激活，后者重验|
|媒体|`sys_attachment.sql:12-30` **没有 project_id/subject_id**，generation 已有；`:37` 全局 MD5/type 去重；`media/service/media.go:124-153,739-813` 上传命中旧附件/替换内容|不能套“project改subject”；共享附件真实owner与owner内去重必须一起做|
|翻译|`sys_localization.sql:5-22,34,52-65` 工程复合PK＋version＋source_hash；`l10n/contract/contract.go:15-16,56-57` SnapshotFor/RoutesFor 工程口；`pkg/l10n/provider.go:15-38` VerifyOwner/Slots/SlotsBatch 工程口|保持 page/presentation/product 原工程Provider；共享文章使用具体域批量槽位输入，不伪造projectID|

已阅读目标六模块 README，以及 writing-gowp-modules、database-and-rls、code-review-graph、planning-and-task-breakdown 技能。`content/README.md` 明确独立画布保存不增加文章revision，故闭包不能仅比根revision；块version必须独立纳入digest。

## 2. 层归属与保留消费者

|拥有者|新增职责|明确不改变|
|---|---|---|
|content|主体文章/源分类 owner、真实字段解析、分类父链、文章授权维护、不可变原稿投影|旧工程文章 CRUD/OpenAPI/导入、历史摘要与本工程工作台；不把已共享文章塞回旧工程读口|
|block|同表两类owner；主体正文块、嵌套主体块的授权/版本/文档|page、navigation、contenttemplate、presentation 站点外观块继续工程隔离；product 旧描述块不自动迁移|
|media|必要附件owner、ready衍生项与generation、有权限的批量URL匹配、发布可保留字节|order/inventory/purchase/page 原有接口语义不被悄改；旧附件不猜历史owner|
|l10n|主体文章/正文块人工译文 owner、version/hash、批量approved快照|UI i18n 不迁；page/presentation 的路径与站点译文仍工程；工程AI设置/作业不借共享原稿扩权|
|presentation|单站确认、不可变输入、编译、激活与回执恢复|站点模板/路由/SEO覆盖/input_version/旧产物、逐语种原子提交及失败恢复|
|组合根/底层|静态窄口接线，复用基础Scope/Access/GrantWriter|不新增全局服务定位或依赖注册框架；单工程事务约束不放宽|

实际必须保留/验收的直接使用方：content→comment/workbench/contenttemplate/page/presentation；block→content/workbench/product/navigation/page/presentation；media→order/inventory/purchase/page/presentation；presentation→content/workbench/project/media/product/navigation。以上来自 deps；间接翻译/媒体回调通过 `providers_content.go:145-190` 和 `links.go:117-120` 已补证。不存在“同主体即可向旧工程方法返回所有共享实体”的兼容路径。

## 3. owner、外键、唯一键及正文块混表裁决

### 3.1 正文块：同表，但不是同一权限域

保留 `blocks` 表与ID；新增 nullable subject_id，project_id 改nullable，CHECK 二者恰一非空（XOR）。原工程行保留project；新主体正文行只有subject。两套部分唯一索引分别 `(project_id,lower(name)) WHERE project_id IS NOT NULL` 和 `(subject_id,lower(name)) WHERE subject_id IS NOT NULL`，删除重复旧非必要唯一形态前检查现有冲突。主体只接正文/可复用嵌套块；不能把 header/footer 等站点结构块自动转主体，也不能用 kind 推测owner。

RLS 为相斥分支：project行仅原工程作用域；subject行仅独立主体scope＋真实行kind/key view grant。主体事务不可读工程块，工程事务不因绑定同主体自动读主体块。共享正文引用只能指同subject正文块；工程外观引用不通过主体现文读口获得额外资源。原 `blocks.sql:44` project FK保留nullable；新增subject FK RESTRICT，取消会删除主体数据的project级联路径。引用反查同时查共享引用，但返回前做资源授权，禁止用反查泄露其他主体文章名。

### 3.2 contents 与 JSON 引用

`contents` 同样owner XOR；分owner的 `(owner,entity_type,slug)` 唯一键，project FK仅保留旧行，subject FK RESTRICT。保留所有历史ID，不同工程同slug不同文章不自动合并。源文章分类与根同subject；`data.categoryIds`/遗留categoryId、分类parentId父链、bodyBlockId及切回富文本仍保留的bodyBlockId均读实际字段校验，不能靠JSON索引冒充FK。循环、缺ID、异主体、无view全拒。锁subject→按ID排序分类/文章/块；根编辑不授权子编辑。

### 3.3 翻译：真正复合键改造

`sys_localization` 保留混表，不给nullable project列继续当PK。改为内部不可变UUID id主键；原业务身份以两条部分UNIQUE约束保留：project分支 `(project_id,entity_type,entity_id,slot_path,lang)`；subject分支对应subject_id；owner XOR。所有upsert/乐观锁查询必须带明确分支＋entity/slot/lang＋version/source token，不允许对新增id单独更新。

subject翻译 key（grant的 resource_kind=translation）固定为该行UUID，避免超过基础授权key<=80的限制；导入/人工保存创建新行时先生成UUID并做真实本域owner/治理授权校验，授权无通配与隐式继承。approved为空/源hash失配的译文不进快照；指定发布语言所必需的正文/槽位缺已审值时409，不偷读其他工程译文。新建行如何由治理者授权与写入在同一主体事务完成，由B批负责，不要求先授权不存在的键。

旧 `sys_localization_project_id_fkey` 变nullable仍约束旧行，主体行另有subject FK；旧工程删库级联不会命中subject行。`sys_l10n_job`、`sys_l10n_setting` 保持工程语义，本次共享入口仅人工/导入审核，不调用 EnqueueAuto(projectID=subjectID)；共享自动翻译明确留后续，不做假成功队列。`pkg/l10n.Provider` 旧签名不改，B新增仅面向具体共享内容的槽位输入口，避免所有站点Provider一起迁移。

### 3.4 媒体：当前无owner，不能推断历史工程

`sys_attachment` 新增 nullable subject_id＋其FK（RESTRICT）；NULL明确是未迁移legacy附件，不把它解释成“任何主体可见”。共享入口只接受真实同subject附件；历史引用无核准owner时阻断确认。owner内MD5/type唯一索引与legacy NULL分支的既有唯一约束分别保留；上传相同字节不得复用另一主体/legacy附件ID。category_id 是全局文件夹，不证明业务归属；共享附件本批可category_id=NULL，不以文件夹授主体权。

`sys_media_variant.attachment_id` FK保留，衍生项owner由真实父附件推导，不复制另一个subject真源。**旧无owner参数的媒体读口必须限定legacy `subject_id IS NULL`**，例如 `media/model/attachment_model.go:81-94,116-121` 的 ListByIDs/GetByMD5AndType；新主体附件不能从旧List/Detail/下载/URL probe/优化入口绕出。共享访问使用新显式主体读口；order/inventory/purchase/page继续只见其原legacy结果，不把新增subject附件混入。所有状态/删除/替换/优化写先锁附件并重验owner/能力。已确认媒体必须固定字节：确认/编译阶段把当前generation对应原图及选用ready变体复制为不可变内容寻址资源（沿用现有Artifact资源存储接口）；payload保存字节hash及冻结locator，缺字节失败，不持旧可变URL冒充快照。不新建媒体版本仓；不在编译中下载外站或创建新尺寸。未受控远程媒体在共享切片中阻断确认，先经现有上传动作导入本地主体媒体。

### 3.5 投放与呈现：工程复合FK绝不能替subject

`site_publish_targets.sql:32` 与 `presentation_instances.sql:56-59` 的 `(site_id,project_id)→sites(id,project_id)` **原样保留**；target/instance/project均目标工程，不是来源工程。两表增加 source_subject_id（nullable，旧工程源为空）；主体目标增加 `(source_subject_id,project_id)→business_entity_projects(subject_id,project_id)`，因此同主体不同工程可分别投放，跨主体目标在DB也失败。

target新增 confirmed_instance_id、confirmed_snapshot_id、root_revision、dependency_digest、confirmed_by、confirmed_at、auth_revision；confirmed_snapshot/instance建立 `(confirmed_snapshot_id,confirmed_instance_id)→document_snapshots(id,presentation_instance_id)`；与target的site/entity一致性由presentation同事务锁真实instance核验。target已有revision作为确认/意愿代次，每次确认递增，不另造一套确认版本仓。enabled=true没有确认并不等于可发布。

`presentation_instances`实体是多态entity_type/entity_id，本来无contents FK，不新增跨模块JOIN或用project条件伪证来源owner；由注入content窄口返回真实subject证据。现有 `document_snapshots→presentation_instances`、`presentation_artifacts(snapshot_id,presentation_instance_id)→document_snapshots`、active/staged artifact复合FK全部保留。source_template_version_id仍指本站模板版本。

### 3.6 商品后续必须保留的实物约束

不在本切片改商品表；下一商品任务必须明确处理：`products.sql:80-89` brand/block/primary_category是单ID FK，不能证明同owner；category_ids JSON须批量核验；`product_categories.sql:39-42` parent同理；`product_variants.sql:42` 从商品推owner，不能凭其无project列默认全局。商品新owner时，品牌/源分类/描述块须owner匹配约束或本域锁内验证；定价规则、组合商品、库存、采购、订阅、购物车/订单读口仍按目标经营工程与站点授权，不全量换subject。真实外键消费者例：`inventory_stocks.sql:54,60`、`inventory_stock_movements.sql:65`、`subscription_plans.sql:11`、`product_bundle_items.sql:42-48`、`product_purchase_rules.sql:23-25`。商品/仓储未验收前保持未迁移工程路径，不交付“共享商品已完成”的表述。

## 4. 冻结载荷与新签名（拟定接口，不冒充已实现）

跨域 seam 由**同一文章发布负责人**最终冻结并持有；基础Scope/Access/GrantWriter直接复用 `shared-foundation-implementation.md`，不改businessentity契约。下面DTO放所属模块dto、contract仅alias/interface。

### 4.1 原稿与依赖读取

```
// content：批量读真实文章/分类字段，调用者已处subject scope，方法自己仍重验owner及view。
ReadSharedArticles(ctx context.Context, subjectID string, ids []string) ([]SharedArticleFact, error)
ReadSharedCategories(ctx context.Context, subjectID string, ids []string) ([]SharedCategoryFact, error)
CreateSharedArticle(ctx context.Context, req *CreateSharedArticleReq) (*SharedArticleFact, error)
SaveSharedArticle(ctx context.Context, req *SaveSharedArticleReq) (*SharedArticleFact, error)
SetSharedArticleGrants(ctx context.Context, req *SharedArticleGrantReq) error
// block：只读主体正文；不改旧BlockReader的工程语义。
ReadSharedBodyBlocks(ctx context.Context, subjectID string, ids []string) ([]SharedBodyBlockFact, error)
// media：URL来自真实字段，不按全库URL探测；返回完整缺失错误，不返回部分成功。
ReadSharedMedia(ctx context.Context, subjectID string, urls []string) ([]SharedMediaFact, error)
// l10n：输入源槽位由content/block提供，不把subjectID传给旧Provider的projectID。
ReadSharedApproved(ctx context.Context, subjectID string, slots []SharedSourceSlots, langs []string) (*SharedApprovedFact, error)
```

每次ids/urls<=200，空输入早退且不读全表；编排闭包最多2000个节点、深度32、同一subject、去重并按kind/key排序，循环/缺失/超限一律报错不截断。SharedArticleFact含ID/SubjectID/Slug/Revision/规范data/CreatedAt/UpdatedAt/真实categoryIDs/bodyBlockID/mediaURLs；SharedCategoryFact含父ID/文本/版本；SharedBodyBlockFact含ID/SubjectID/Version/Document及直接引用；SharedMediaFact含原uint64 ID/SubjectID/Generation/原文件与ready变体字节身份。不得用更新时间替代缺少的明确版本，必要的新版本列由本域写入口原子推进。

新创建主体原稿由现有active超管治理资格＋主体成员＋本域创建动作权限建立owner，创建不自动授view/edit/launch；治理者在创建事务或随后具体域授权动作调用GrantWriter，无任意kind/key通用授权接口。读取返回前仍验具体resource grant；跨主体404，无动作403，版本冲突409，依赖故障503。

### 4.2 单站确认/发布

```
ConfirmSharedArticle(ctx context.Context, req *ConfirmSharedArticleReq) (*SharedArticleConfirmation, error)
PublishConfirmedArticle(ctx context.Context, req *PublishConfirmedArticleReq) error
```

Confirm请求显式SubjectID、ArticleID、ProjectID、SiteID、ExpectedRootRevision、ExpectedTargetRevision、TemplateID/ExpectedTemplateVersion、ExpectedDependencyDigest（来自同一准备表单的服务事实）；不收actor，不允许默认站点。Prepare/表单读取可复用同一闭包组装器但无写入。Publish请求含ProjectID/SiteID/ArticleID/ConfirmedSnapshotID/ExpectedTargetRevision；SubjectID从target/snapshot真实记录解析后重验，不信客户端覆盖。跨工程界面一次显示各站确认结果，但每次提交一个站，失败站可重试，不撤销已确认别站。

确认：WithinBusinessTx(S,P,site)→锁subject→验证成员与根view+launch、每个依赖view、目标站点launch→本域批量取完整闭包→版本/digest一致→锁/确保本站instance并校验模板版本→写document_snapshot与target确认引用。主体数据创建/编辑不携带TargetSiteIDs写投放；共享文章取消某站投放须明确撤回动作，不通过保存原稿时省略列表删除旧快照。

### 4.3 document_snapshots 终态字段与载荷

删除误导性 `source_entity_revision_id`，改为 `source_entity_id uuid NOT NULL` 与 `source_entity_revision bigint NULL`；共享article行revision必须>0；旧工程/其他entity没有可靠revision时NULL，不伪造为1。旧ID原值仅转到source_entity_id，历史快照不回读最新内容补revision。增加 `input_payload jsonb NULL`、`input_digest text NULL`，共享确认行必须二者非空。保留document作为本站原始模板文档；payload是同一快照行的具名冻结输入，不是manifest/另一个仓。

`input_payload` V1：

- `schemaVersion:1, subjectId, projectId, siteId, entityType:"article", entityId, rootRevision`；根identity/owner与实例一致。
- `article:{id,slug,revision,data,createdAt,updatedAt}`：data含完整允许业务字段和完整富文本正文，不含私有meta/item审计。
- `categories:[{id,parentId,revision,data}]`：实际选择及全部父链，不混入站点分类呈现。
- `bodyBlocks:[{id,subjectId,version,document}]`：正文＋递归引用完整文档；`references`复用既有 `pkg/publish.ReferenceSnapshot` 的Blocks/Templates形状保存本站外观结构文档，避免与主体正文map合并后丢owner判据。
- `translations:{digest,rows:[{id,entityType,entityId,slotPath,lang,version,text,sourceHash,fieldKind}]}`：只含approved，原文hash/版本俱全。复用 `pkg/publish.L10nSnapshot` 构建输出；新增行id/version作为冻结证据，不改其既有站点消费者。
- `media:[{id,subjectId,generation,sourceURL,original:{hash,locator,mime,size},variants:[{kind,hash,locator,width,height}]}]`：原图与实际选用ready衍生文件均固定不可变字节。
- `siteInputs:{templateVersionId,effectiveDocument,siteSettings,langs,defaultLang,routeEntries}`：模板/外观/导航结构/语言/URL与覆盖为本站事实，确认后修改需重确认（input_version/target revision同时防竞态）。
- `confirmedBy,confirmedAt,authRevision`：真实发起人和授权观察值；运行权限仍由当前授权判定。

所有map/列表规范排序后jsonx编码，input_digest为完整payload内容摘要；dependency_digest只含根/分类/块/译文/媒体真实版本与字节身份，UI变更不能污染原稿版本。确认snapshot不可UPDATE；新确认新增snapshot行并更新target。digest不含临时路径、系统时钟抖动字段，confirmedAt等审计字段与内容摘要的排除规则在DTO规范编码函数中明确固定并测试。

### 4.4 真实读取路径与禁止fallback

`PublishConfirmedArticle`→target确认引用→模型按 `(snapshotID,instanceID)` 装载payload→校验identity/digest→frozenDetailRender→compileLangs。文章/SEO resolver直接从payload.article/data构造；正文块resolver从payload.bodyBlocks；站点结构引用从payload.references；L10nSnapshot从payload.translations；图片probe从payload.media冻结locator；URL从payload.siteInputs.routeEntries。共享分支不得到 `presentation_render.go:352` registry最新读取、`:470` 实时译文或media live URL探测；缺payload/未识别版本直接409，不降级走工程Resolver。

文章模板中动态集合也不能在确认后活读最新共享原稿。确认时将本次模板/嵌套块实际使用的白名单集合查询（既有CollectionSource，不添加DSL）结果以 `{source,filter,range,items,total}` 冻结进siteInputs集合字段；只允许该确定输入集合适配器读取，未知查询或超过闭包/载荷限制阻断。商品等暂未迁移的数据源仍按目标工程/站点已发布事实读取并在确认时冻结，不把它当作主体商品授权；若暂不能提供确定投影，本切片拒绝含该动态源的共享文章模板，必须可见报错，不能静默空列表。

持久化产物复用**确认时同一snapshot ID**，修改 `persistMultiLangArtifactsTx` 不再在共享路径新建“当前模板+entityID”的假快照；旧工程路径迁列名但保留原发布行为。新确认/重建必须当前完整授权，旧snapshot不是永久许可。

## 5. 激活、撤权、恢复的串行裁决

编译不持长锁。激活入口/批量重建/改URL/恢复历史产物/后台回执首次补切链均归同一presentation负责人：以真实 initiating actor（payload.confirmedBy及本次发布动作人分别记录，不能System0替代）重进主体＋目标工程站点scope，subject FOR UPDATE→重验active账号/成员、根view+launch、闭包view、站点launch→锁target/instance并比较confirmed_snapshot_id、target revision、input_version→登记/提交。auth_revision变化不一概永远拒绝：必须实时Require；受影响能力被撤则拒，未受影响可在重新核验后继续。

首次访问面切链必须与撤权用同一subject锁串行化，锁保持到本次PublicationStore指针切换及其结果被判定（不把“授权检查后DB提交再无锁切链”当安全）。原账后切链协议仍保留；切链失败保留pending，但后续恢复需重新获权。撤权若先提交，未首次激活的pending不得补切；发布先在锁内完成切链则是已激活历史，撤权不追溯删除。不要修改publication的既有身份协议或扩大其业务依赖；必要的持锁编排在presentation调用方完成。

`recoverOneReceipt:587-605` 是必须补的入口；实际访问面已指向该回执正确产物时只幂等结案不重新激活，未指向时视为新激活重验。旧产物回滚只修复原有已经发生的切换，不借恢复旧snapshot开新投放。主动撤回独立按既有站点权限/回执执行，不要求重新授原稿编辑权，也不级联删snapshot/artifact/media固定字节。原稿/块/译文/附件更新只影响新确认，不修改旧payload或旧HTML。

## 6. 最多三批，独占任务边界

共同限制：每份brief最多3运行累计；唯一编辑文件累计按下述硬上限；只读命令/安全定向验证不限；无周期配额；不连业务库、不跑全仓测试、不commit。未给到的外部接口文件须hand_back，不能顺手改。各批文件上限是安全止损线，不是必须填满的目标；实现前列精确文件清单，不足以完整交付则回交Lead重划，不删测试/跳过消费者来凑数。

### A：主体文章/源分类＋正文块创建维护（后端与真实编辑入口）

**单负责人 A，最多编辑42文件累计，run=0/3。** Boundary：`internal/module/content/{dto,enums,model,service,http}`、`internal/module/block/{dto,enums,model,service,http,contract}`，相关两域后台模板，`public/schema/tables/{contents,blocks}.sql`、两域相关feature/单元测试和README。不改presentation、media、l10n和组合根；待注入依赖由B统一装配前，新增构造字段保持显式错误，不假装生产启用。

交付：owner XOR/部分唯一键/RLS；文章源分类父链与块递归真实校验；已有原稿页新增明确主体模式或同页主体选项，不另造任意资源JSON入口；主体原稿创建/保存/块画布/本域授权动作；导入/旧工程入口不得触发共享写；新增content/block窄读口遵守§4。新共享路径无TargetSiteIDs隐式写投放。旧工程API/块消费者不改签名语义。

验收正向：治理者建主体分类＋文章＋共享正文块，授权后获权成员可读写；根/块/历史任一步失败全回滚；父分类与正文块版本都进事实投影。反向：actor0、同主体无grant、跨主体块/分类、项目伪装subject、并发expectedRevision/expectedVersion、分类/块循环均拒；旧工程及同工程跨站外观隔离保持。

定向测试：`public/test/content/feature/article_visual_transaction_test.go`、`article_visual_body_authz_test.go`、`article_category_hierarchy_test.go`、`article_canvas_history_test.go`、`article_history_rls_test.go`；block/model和service范围测试；新增 `shared_article_owner_test.go` 与共享块RLS测试。A停止处：主体与项目读取都可单独验证，但不能对外声称跨站发布完成。

### B：主体译文/媒体＋闭包组装＋单站确认（冻结所有跨域 seam）

**单负责人 B（也是文章发布seam负责人），最多编辑58文件累计，run=0/3。依赖A及foundation验收。** Boundary：`internal/module/{l10n,media}/{dto,enums,model,service,http,contract}`、必要对应模板；新增content `contract/shared_article.go`/`service/shared_article_dependencies.go`（不重写A拥有文件）；presentation `dto/shared_article_confirmation.go`、`contract/shared_article.go`、`service/shared_article_confirmation.go`、model确认/快照文件；schema `sys_attachment.sql`、`sys_localization.sql`、`document_snapshots.sql`、`site_publish_targets.sql`、`presentation_instances.sql`；相应定向测试。**整个 `internal/routers/providers_content.go`、`links.go`、`wiring_gen.go`、presentation/router依赖字段由B独占**，不得并行让C改。

B负责静态注入foundation/各域批量窄口与既有Provider回调、wire/check，需变动的routers清单由Lead一次纳入B；pkg若需要新泛化类型应优先避免，用模块DTO与既有pkg publish类型适配，不重写pkg/l10n.Provider。媒体不可变字节写入复用当前ArtifactStore，若其现有接口不足，B先提交精确接口证据hand_back，不在无边界下改pkg。

交付：附件真实owner＋owner内去重/ready变体/不可变字节；人工译文真实owner＋复合唯一＋乐观锁＋明确授权动作；完整闭包与有界冻结载荷；每个目标工程/站点独立准备及确认页动作；source_entity_revision_id语义纠正及**所有引用该列的现存代码/测试机械同步**。已查本域完整命中清单并纳入B独占：`internal/module/presentation/model/{presentation_model.go,presentation_receipt_identity_test.go,wave4b_model_test.go}`、`internal/module/presentation/service/presentation_render.go`、`internal/module/product/service/{product_catalog_testfixture_test.go,product_publish_record_page_status_sql_test.go}`、`public/schema/tables/document_snapshots.sql`、`public/test/block/feature/block_source_ref_guard_test.go`、`public/test/content/feature/public_search_site_test.go`、`public/test/product/feature/product_publish_record_scan_test.go`。product文件只允许列名/新增nullable列适配，不改商品语义。B先完成旧路径列名迁移并验证，C后接管render编译逻辑，不并发。确认写target/snapshot同事务，未投放不动旧产物。

正向：同subject P1/S1、P2/S2各自确认，同根不同本站模板/SEO/路径快照；人工approved译文与媒体固定字节能从DB快照完整读回；同MD5不同owner不串附件。反向：缺源分类/块/译文/media grant、legacy无owner媒体、远程URL、不同subject工程、目标站未授权、target/root/dependency版本任一冲突、冻结载荷超界均全回滚；新确认不影响已确认另一站。

测试：l10n `write_chain_test.go`、`presentation_chain_test.go`、`invalidation_chain_test.go` 保留旧工程行为；media `media_status_contract_test.go`、`media_absolute_url_test.go` 与generation/replace定向用例；presentation新增 `shared_article_confirmation_test.go` 验完整payload/确定digest/并发回滚；schema空库与隔离模板克隆的非超级非BYPASSRLS角色验证。A/B两批完毕仍不开放共享发布成功动作，C验收后才启用发布按钮。

### C：只读确认快照编译→授权激活→回执恢复，完成联合切片

**单负责人 C，最多编辑38文件累计，run=0/3。依赖B冻结 seam。** Boundary：`internal/module/presentation/{service,model,dto,http}`（B确认相关文件须B退出后移交C，可顺序编辑，不并发）、content的 `service/article_publication.go` 与 `http/article_publish_handle.go`、相关后台发布模板/测试、`public/test/presentation/feature`、两域README。不改schema/组合根/businessentity/pkg；接口不足交给Lead/B同一seam负责人，不让C重选一套契约。

交付：§4.4快照编译适配；持久产物复用确认snapshot；共享文章正常发布/多语种/重建/改URL/历史恢复/自动任务/未结回执首次切链均走§5；原工程商品/文章发布保持原语义。逐站页面列出确认版本、目标站、成功/失败，不输出仅意愿已启用却声称已发布。旧接口既有消费者逐一回归，禁止服务端按root source project猜站点。

正向：确认后修改原稿/块/译文/媒体，再编译确认快照得到旧字节；新的确认才能读新内容；两站激活互不改变；同payload重复编译相同Artifact；失败pending恢复幂等且不夺回新回执。反向：确认后撤资源/成员/站点权、编译后撤权、账本已提交但首次切链前撤权、pending恢复时撤权，均保留旧激活产物且禁新指针；已激活后撤权GET仍读旧静态；缺payload绝不回退最新resolver；同工程跨站、跨主体均拒。

测试：`presentation/service/presentation_reference_snapshot_test.go:150-223`、`presentation_publish_plan_test.go`、`publish_target_withdraw_race_test.go`、`publish_target_tx_recovery_test.go`、模型回执identity测试；新增 `shared_article_publish_snapshot_test.go`、`shared_article_revoke_activation_test.go`（含提交后首次切链/恢复竞态），feature `guard_publish_test.go`/`publish_target_error_status_test.go`；content原发布测试与product现有发布/公开目录回归只跑受影响包，不扩大到全仓。

## 7. Lead验收与未验证项

每批负责人交付status、精确diff、签名/消费者清单、实际命令和输出；Lead独立看最终diff并复跑风险相关测试。代码批按项目标准 `go build ./...`、本批受影响模块测试、必要wire/check与门禁；真实PG只隔离模板克隆。前端源修改先assetbuild；布局改动交同viewport/theme前后截图，无可靠Before则交After并说明。本文为文档规划，未运行任何构建、业务测试、数据库或浏览器，不把规划判据写成已通过。

未验证/实施前必须核实：
1. foundation最终实现/验收签名、真实SQL授权谓词及事务锁接口；本文不读取在建半成品推断能力。
2. ArtifactStore对附件原图/变体不可变复制的可复用公开方法、资源保留/GC引用规则，本次仅确认现有发布ArtifactStore链路存在，未对其方法作超范围承诺；B需安全定向检视接口后冻结，缺能力交还Lead，不写平行资源仓。
3. 原稿编辑共享模式具体模板文件数、媒体优化/删除所有间接入口，实施前按本批diff与deps补齐；快照列名本域机械消费者已列入B，上线前还需针对工作树并发新引用复查；上限不足hand_back，不截断迁移。
4. 图谱对同名接收者解析不精确，本文只把源码明确调用当证据；图谱中未命中不证明实现不存在。
5. 存量subject/媒体/分类历史映射未获核准；本轮仅新建正式主体资源和隔离测试，不自动迁移，不操作业务库。

交付结论：文章是本轮最小完整共享切片；三批是同一垂直链的顺序检查点，不是把全仓schema先改完再补授权。所有跨域确认/冻结seam由B唯一负责，C只实现已冻结的编译/激活消费者；任何已知缺口在进入下一批前回交Lead明确边界，不以“后续补授权”放行。

### 冻结补充：锁模式以受限 runtime 证据为准

本文前述 subject 锁序与 FOR UPDATE 表述只规定授权变更与业务确认/激活必须具有可证明的并发互斥关系，不将普通共享业务读写的实际锁模式写死为 FOR UPDATE。**实际锁模式由 foundation 受限 runtime 证据定稿，不能放宽 UPDATE policy**；普通业务采用经真实受限角色验证可行的锁协议（含正在验证的 FOR SHARE），治理撤权采用与其冲突且有既定治理权限的锁协议。编译不持长锁，确认、激活及首次补切链与撤权仍须按最终协议验证串行顺序、持锁边界与失败恢复；不得为取得锁扩大普通成员 UPDATE 权限或绕过 RLS。本文据此冻结，不新增任务；A 内容/块实施待基础验收后由 Lead 分发。
