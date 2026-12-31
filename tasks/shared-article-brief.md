# A：主体文章、源分类与正文块——可直接分发的实施 brief

状态：ready；本规划brief第1/3运行，仅写本文；未实施。读取时HEAD=`9cf8454ae`；pkg/RLS/admin基线采用Lead已验收 `dbcb389a8` / `3907e42bd` / `9cf8454ae`。businessentity后端/UI正在最终收口，实施启动前由Lead确认其验收并释放组合根写权，不要求修改基础API。

## 实施核准增量（优先于原清单）

- 第1次运行只读交还、零编辑：moduleWiring未持有businessentity实例。Lead已核对并批准新增第59文件 `internal/routers/providers.go`，保存真实模块实例，由wire生成赋值；不得手改生成物。编辑总cap调整为59，继续第2/3运行。
- 原第5文件纠正为 `internal/module/content/enums/content_enums.go`（实际存在）；不新增第二错误体系。
- bundle.min.js未跟踪且命中忽略规则，基线assetbuild退出0无额外tracked变更，不为凑清单强行添加忽略产物。
- 基础与治理页已正式验收并提交至373ac7d08，A拥有providers/links/wire写边界直到验收。

- 第2次运行只读交还、零编辑：`workbench_page_error_test.go` 持旧接口静态桩。批准第60文件 `internal/module/workbench/http/workbench_page_error_test.go` 同步构造接口/桩，保留原错误分支断言；总cap60，第3/3运行继续。剩余拟变接口消费者须一次完整核对后批量报告，不逐项冷交接。

- 第3运行一次消费者核对补齐两旧接口桩：`public/test/content/feature/article_visual_transaction_test.go`、`internal/module/content/http/article_visual_body_handle_test.go`；批准仅必要类型/桩适配，保留故障注入/回滚断言。总cap62，仍在第3运行，不增加运行次数；消费者证据 `/tmp/shared-article-consumers.txt`。

- 第3运行schema阶段查证：blocks的comment策略早于business_entity_site_grants的comment函数。批准第63文件 `public/schema/tables/business_entity_site_grants.sql`，将原comment基础收尾合并到已有fk段尾（删除comment标记、不重复phase）；全表DDL/主键此时已完成，业务策略留comment。不改schema引擎排序或函数权限语义。总cap63，须完整Apply及既有BusinessEntity角色回归。

## 1. Goal、交付边界与限额

交付可真实操作的“创建主体源分类→创建文章→富文本保存/打开正文画布→保存主体正文块→重开/预览→具体域授权维护”。不是跨站发布批次。主体原稿创建不写site_publish_targets；不修改snapshot、presentation、媒体或译文表；不声明已完成共享投放。

原A的42文件上限不足：原正文入口 `internal/templates/admin/content/components/article_visual_body.html:1-2` 直达 `/workbench`；`workbench/service/workbench.go:106-107` 调无project的block.Detail；`workbench/http/canvas_handle.go:94-124` 依赖block.ProjectID生成语言与预览，`:359-365` 声明保存地址 `/admin/blocks/save-content`。只迁content/block会造成真实画布404/保存失败，单测只mock新方法是假绿。因此建议A上限提高至**58个唯一文件累计**，下列58文件是完整精确白名单，不靠textarea降级或遗漏原消费者凑42。Lead分发本brief即采用此明确cap；若生成物还产生未列文件，先回交路径和原因，不私自扩界。

- 运行次数：最多3运行累计（编辑代理初次run=1/3）。
- 文件编辑：最多58个唯一文件累计，仅§2白名单；未用文件不强制改。
- 只读命令与定向验证：次数不限；无周期配额、不累计配额。标准构建命令可生成其既有忽略产物，不得手改或提交白名单外受跟踪文件。
- 禁止：业务库、全仓测试、commit、dispatch；不改基础API，不改发布/快照，不顺手迁整个workbench。

## 2. Boundary：58文件精确清单

### schema / content（1—19）

1. `public/schema/tables/contents.sql`
2. `public/schema/tables/blocks.sql`
3. `internal/module/content/dto/shared_article.go`（新增，主体表单/响应/版本事实）
4. `internal/module/content/contract/shared_article.go`（新增，只alias/窄接口）
5. `internal/module/content/enums/content_enums.go`（新增本域错误，不建立第二错误体系）
6. `internal/module/content/model/content_model.go`
7. `internal/module/content/model/l10n_directory_model.go`
8. `internal/module/content/model/article_history_model.go`
9. `internal/module/content/model/shared_article_model.go`（新增）
10. `internal/module/content/service/content_service.go`
11. `internal/module/content/service/shared_article.go`（新增）
12. `internal/module/content/service/article_form.go`
13. `internal/module/content/service/article_canvas_history.go`
14. `internal/module/content/http/content_router.go`
15. `internal/module/content/http/shared_article_handle.go`（新增）
16. `internal/module/content/README.md`
17. `internal/module/content/service/shared_article_test.go`（新增）
18. `public/test/content/feature/shared_article_owner_test.go`（新增）
19. `public/test/content/feature/shared_article_editor_test.go`（新增）

### block（20—31）

20. `internal/module/block/dto/shared_body.go`（新增）
21. `internal/module/block/contract/shared_body.go`（新增）
22. `internal/module/block/model/block_model.go`
23. `internal/module/block/model/l10n_directory_model.go`
24. `internal/module/block/service/block_service.go`
25. `internal/module/block/service/shared_body.go`（新增）
26. `internal/module/block/service/block.go`
27. `internal/module/block/http/block_router.go`
28. `internal/module/block/http/shared_body_handle.go`（新增）
29. `internal/module/block/README.md`
30. `public/test/block/feature/shared_body_owner_test.go`（新增）
31. `internal/module/block/service/shared_body_test.go`（新增）

### 最小workbench真实画布适配（32—41）

32. `internal/module/workbench/dto/preview_req.go`
33. `internal/module/workbench/dto/draft_req.go`
34. `internal/module/workbench/dto/canvas_resp.go`
35. `internal/module/workbench/service/workbench_service.go`
36. `internal/module/workbench/service/shared_body.go`（新增）
37. `internal/module/workbench/http/workbench_router.go`
38. `internal/module/workbench/http/canvas_handle.go`
39. `internal/module/workbench/http/block_preview_handle.go`
40. `internal/module/workbench/http/canvas_bridge_handle.go`
41. `public/test/workbench/feature/shared_body_canvas_test.go`（新增）

### 组合根、模板、词库及必要前端（42—58）

42. `internal/routers/links.go`
43. `internal/routers/wiring_gen.go`（仅生成）
44. `internal/templates/admin/content/shared_articles.html`（新增）
45. `internal/templates/admin/content/shared_article_edit.html`（新增）
46. `internal/templates/admin/content/shared_categories.html`（新增）
47. `internal/templates/admin/content/shared_category_edit.html`（新增）
48. `internal/templates/admin/content/articles.html`（既有入口加主体原稿链接）
49. `internal/templates/workbench/layout.html`（保留画布宿主，主体模式语义）
50. `public/lang/zh-CN/content.json`
51. `public/lang/en-US/content.json`
52. `public/lang/zh-CN/block.json`
53. `public/lang/en-US/block.json`
54. `internal/templates/src/js/editor-app/host.ts`（仅主体冲突读取/预览参数）
55. `internal/templates/src/js/editor-app/methods/media.ts`（主体模式禁用未授权媒体入口，不改全局媒体服务）
56. `pkg/builder/editor/src/js/editor/contracts.ts`（仅EditorMeta新增subjectId/sourceLang；沿用现有编辑器契约，不改基础授权API）
57. `internal/module/block/http/shared_body_roundtrip_test.go`（新增，真实binder与保存body）
58. `internal/module/workbench/service/shared_body_test.go`（新增，片段预览与受限引用）

**模板精确计数：6个，其中新增4、既有2（44—49）**。不改原article_new/edit/category form及block_new/edit，把主体独立编辑事实留本域页面，复用现有部件与画布，不把project字段改名传subject。无需新增页面菜单/权限码表：现有文章列表可见主体入口，入口沿原路径方法Casbin；主体自身UUID明确选择，服务端重验成员，不做全主体枚举。

已核实错误文件为content_enums.go。host.ts真实导入pkg/builder/editor/src/js/editor/contracts.ts，故56纳入A；原generated-contracts.d.ts只含palette/motion，与Meta无关，不改。assetbuild的bundle.min.js为未跟踪构建产物，可按项目命令生成，不作为提交文件；sourcemap默认不生成、不入库（cmd/assetbuild/main.go:91-115）。若生成新的受跟踪文件不在清单，先交Lead补精确边界。

## 3. 已读基础真实签名与约束

- `businessentity/contract/access.go:15-26`：`AccessPort.Require(context.Context,AccessRequest) error`；`ScopePort.WithinSubjectTx(context.Context,string,func(*gorm.DB)error) error`；`WithinBusinessTx(context.Context,string,SiteRef,func(*gorm.DB)error) error`；`GrantWriter.SetResourceGrantsTx(context.Context,*gorm.DB,ResourceGrantChange) error`。
- `businessentity/dto/access.go:14-32`：ResourceRef{Kind,Key}，AccessRequest{SubjectID,Resources,Capabilities,Site}，ResourceGrantChange{SubjectID,TargetAdminID,Resources,Capability,Enabled,ExpectedAuthRevision,Reason}。article=view/edit/launch；article_category/block=view/edit（`:35-42`）。Require不证明对象存在。
- `businessentity/service/scope.go:12-45`：WithinSubjectTx重验actor/active账号/锁域/成员，以`tx.Statement.Context`进入业务；不是裸GUC即许可。
- 当前工作树 `public/schema/tables/business_entity_site_grants.sql:45-53` 的 `be_lock_scope` 已采用 SECURITY DEFINER＋`pg_advisory_xact_lock(hashtextextended(subject,...))`，不是要求普通成员对subject行FOR UPDATE。A直接调用ScopePort，不自造第二锁协议，不放宽UPDATE policy。此文件在B最终收口中，以其最终受限runtime验收结果为准，不在A修改。
- `admin/contract/admin_contract.go:19-23` 的GovernancePort提供 `RequireActiveSuperAdminTx`、`RecordGovernanceTx`。资源grant真实写法见 `businessentity/service/access.go:101-155`：要求同底层active tx/subject/actor，真实超管、治理标志、锁scope与expectedAuthRevision，不是普通成员可随意授权。

### 创建bootstrap：无需改foundation

新ID尚无grant，普通Require无法授权新建。A用现有基础能力实现具体域私有治理创建事务：取可信actor→`rls.InSubjectScopeTx`绑定subject→Admin.RequireActiveSuperAdminTx→`rls.ScopeGovernanceTx`→固定be_lock_scope（由本域model固定表达式调用，或复用ScopePort已建立的成员scope）→确认active主体/成员→固定owner插文章/分类/块→强审计。只有治理创建/本域授权维护可设治理标志，普通读写只经ScopePort＋Require。

为避免超管无成员创建例外，本批治理创建者须已是active主体成员；用WithinSubjectTx进入即可，超管资格仍单独核验。新建不自动给view/edit/launch；创建后展示不泄露未获授权正文，只回执新ID和本域授权动作入口。授权维护先在治理scope读真实同subject owner，随后调GrantWriter；该治理scope不能作为普通编辑入口，也不能把grant键任填任意kind。普通成员授权后才读列表/详情。创建＋随文新块＋编辑历史＋必要强审计同一事务；失败全部回滚。

## 4. 自包含接线：A独占到wire验收，B后置

**选择已有Link，不新增provideContent/provideBlock，不改构造器位置参数。** 当前 `content/http/content_router.go:81-83` 构造后Link，`block/http/block_router.go:116-139` 构造后Link；`internal/routers/links.go:71,117` 已统一晚接两模块，正好复用。

每个接收Service只用一个businessentity下游字段，避免三个Scope/Access/Grant字段违反同下游field cap：

```
// 分别声明于content/block所属service文件，不放pkg，不加注册框架。
type SharedAccessPort interface {
    businessentitycontract.ScopePort
    businessentitycontract.AccessPort
    businessentitycontract.GrantWriter
}
```

content.Service新增 `shared SharedAccessPort`、`governance admincontract.GovernancePort`；ContentLinkDeps新增Shared/Governance。block.Service同理；BlockLinkDeps新增Shared/Governance。保持原NewService参数及旧单测构造不变。ContentDeps/BlockDeps各增加Shared/Governance晚接字段，Module.Link原样传入具体Service.Link。字段标为仅Link来源（采用项目已有Link依赖排除方式），不让生成器另找任意结构同签名来源；不自动让AdminPort成为foundation环。

`links.go` 在businessentity已构造后，向两模块**同一次Link**传 `Shared:w.businessentity.Service`（实际实例字段以当前生成器命名为准）与 `Governance:w.admin.Service`；保留原Content Link的Blocks/Templates/Targets/Locator及Block Link的DocumentRecorders/ReferenceSources/StalePropagator。启动完成时新增 `RequireSharedWiring() error`，nil就报错，不靠“新功能不可用但启动成功”。纯旧工程Service单测不调用生产启动自检可保持构造。

content原Blocks字段类型由旧BlockService收敛为本域 `ArticleBlocksPort`（嵌入旧BlockService和新增SharedBodyReader/Writer），仍一个block来源字段；只由block.Service满足，不叠加第二同下游字段。workbench原Blocks字段同样声明 `WorkbenchBlocksPort` 嵌入旧BlockService＋SharedBodyReader/Writer，更新workbench.Router Deps与New参数静态类型，生成来源仍原 `block.Service`。workbench不直接注入businessentity，由block.SharedBody读/保存时重验；画布不是权限证明。

`go run ./cmd/wp wire`生成43，`go run ./cmd/wp check`确认来源；若Link顺序尚无businessentity，则将A的具体接线加入现有已构造后的Link阶段，不加第二provider或运行时查找。最终图中businessentity须先构造，无content↔block↔businessentity反向业务依赖。A全程独占42/43以及14/27/37，后续B不得并行修改；A完成wire/check并移交后B才可接着改。

## 5. owner XOR与旧工程消费者过滤——必须一次封住

contents/blocks新增nullable SubjectID，project nullable，CHECK owner XOR；保留旧ID；工程/主体两套partial UNIQUE（contents按entity_type/slug，blocks按lower(name)）；subject FK RESTRICT；原project FK只命中legacy行；FORCE RLS保留。subject分支按真实行resource kind/key的be_resource(view/edit)判定，治理INSERT/授权维护仅受限be_govern分支；工程分支必须 `subject_id IS NULL AND project_id=app.project_id`。不能只放宽旧project policy或靠Service筛选。

**旧模型查询与写入均加owner分支**：所有旧project方法明确project非空且subject_id IS NULL；不论当前数据库角色是否可绕RLS都不返回主体行。新subject方法只能subject=指定值且project_id IS NULL。不得以COALESCE(project_id,subject_id)统一查询。

已定位要覆盖的全部本次旧域访问入口（不是要求每个消费者改文件）：

|旧入口/模型|消费者与过滤验收|
|---|---|
|`content/model/content_model.go:47-100,259-326,342-462,501-620`：scoped/Create/Get/GetBySlug/List/Count/Search/Options/Collection/Transaction/Lock/ListByIDs/Update/Delete/正文反查|旧HTTP/OpenAPI/导入、comment、workbench文章选择、contenttemplate、page/presentation entity resolver与collection；全部仅legacy owner，带错project也不得读主体|
|`content/model/l10n_directory_model.go:14-18`|旧翻译目录仅工程；`content/service/l10n_provider.go:49-88` VerifyOwner/Slots/Batch经旧model必须拒主体；不把subject伪装project|
|`content/model/article_history_model.go:12-20`|旧editlog query维持project+NULL subject；共享历史在新增本域model按subject单独锁/写meta/item，不调用要求project的editlog.Load/Append冒充|
|`block/model/block_model.go:84-129,163-205,232-265`：List/Exists/Get/Locate/Update/Delete/Lock/引用反查|content/product/navigation/page/presentation/workbench原读写、Clone/BulkDelete、文档录入、删除影响反查只读legacy；最危险Detail(ID无project)必须LocateProjectID仍限定NULL subject|
|`block/model/l10n_directory_model.go:14-18` 与`block/service/l10n_provider.go:46-60`|旧翻译目录和槽位批量锁只读legacy|
|`content/service/article_form.go:182-203` 与article_canvas_history.go|原按工程循环的正文反查/画布历史仅legacy；新增subject版本按共享授权读取，不枚举主体、不泄露无权名称|

deps已反查：content直接5模块/7关系，block6/7。保留content→comment/workbench/contenttemplate/page/presentation；block→content/workbench/product/navigation/page/presentation，实际晚接在links。对旧工程方法返回空/404，不为迁移添加“同主体兜底”。同工程跨站外观也不因共享owner变化开放。

JSON依赖：源分类parent链、categoryIds/遗留categoryId、bodyBlockId及切回富文本仍保留关联都查真实owner；主体正文嵌套块同subject，view/edit分别核验，visited去重，循环/缺失/异主体拒绝。最多2000节点、深度32、单批200。新主体块仅正文kind=block，不支持header/footer等站点结构，也不允许正文引用工程块。

## 6. 拟定本域签名与真实页面路径

contract只DTO alias/interface，DTO拥有SubjectID/ID/ExpectedRevision/ExpectedVersion，不接受Actor/ProjectID覆盖owner。以下签名由A整体实现与接线：

```
content.Service:
  ListSharedArticles(ctx, *SharedArticleQuery) (*SharedArticlePage, error)
  GetSharedArticle(ctx, subjectID, id string) (*SharedArticleFact, error)
  CreateSharedArticle(ctx, *SharedArticleCreateReq) (*SharedArticleFact, error)
  SaveSharedArticle(ctx, *SharedArticleSaveReq) (*SharedArticleFact, error)
  SaveSharedCategory(ctx, *SharedCategorySaveReq) (*SharedCategoryFact, error)
  SetSharedArticleGrants(ctx, *SharedArticleGrantReq) error
  ReadSharedArticles(ctx, subjectID string, ids []string) ([]SharedArticleFact, error)
  ReadSharedCategories(ctx, subjectID string, ids []string) ([]SharedCategoryFact, error)
block.Service:
  ReadSharedBodyBlocks(ctx, subjectID string, ids []string) ([]SharedBodyBlockFact, error)
  GetSharedBody(ctx, subjectID, id string) (*SharedBodyBlockFact, error)
  CreateSharedBodyTx(ctx, tx, *SharedBodyCreateReq) (*SharedBodyBlockFact, error)
  SaveSharedBody(ctx, *SharedBodySaveReq) (*SharedBodyBlockFact, error)
  SetSharedBodyGrants(ctx, *SharedBodyGrantReq) error
```

CreateSharedBodyTx要验证同底层active subject tx，不能自行另开事务；文章Create/首次开启visual时创建块同事务。共享文章root revision与块version分别推进；保存画布不靠涨root revision假装覆盖依赖版本，仍记录本域历史。分类保存类型由固定DTO决定，不能req任意entity_type。授权维护article/article_category/block键分别在所属域锁真实owner后调GrantWriter，reason/expectedAuthRevision真实校验。

页面/动作：`GET /admin/shared-articles?subjectId=...`、`GET /admin/shared-articles/edit?subjectId=...&id=...`（无id为新建），同页POST create/save；`/admin/shared-article-categories`及edit/save；`POST /admin/shared-articles/grants`；`POST /admin/shared-body-blocks/grants`；画布保存 `POST /admin/shared-body-blocks/save-content`。新路由显式Session/CSRF/原content或block对应路径方法Casbin；不因新URL自动放行。授权动作额外真实active超管；普通查看无grant403/404按既有安全出口，不泄露名称。

列表以显式subjectId为选择请求，服务端Scope成员验证，不强制提供全主体目录选择。新建回执给ID及治理授权动作，不在没有view时渲染正文。新页面通过49的既有工作台布局复用真实编辑器，不造JSON textarea。

## 7. workbench最小端到端，不迁经营/发布/翻译

1. EditorQueryReq/PreviewQueryReq/BlockPreviewDraftReq增加subjectId和sourceLang；sourceLang是本次原稿内容语言的明确输入/服务事实（原稿页保存到article.data的具名源语言字段），不能取“第一个工程”的默认语言。服务校验合法语言代码、与根/块来源一致；本批只编辑源语言，不展示可切译文下拉，译文入口后置B。
2. 主体block请求显式subjectID走GetSharedBody；旧BlockByID/旧Detail不接受subject fallback。CanvasMeta新增subjectId/sourceLang与共享保存Target，Extras沿现有saveBody映射把subjectId送至新保存动作（`host.ts:476-490`已支持任意声明extras），没有subject时原target不变。
3. `canvas_handle.go:94-124`新增共享分支，块事实、标题、版本、源语言、可引用块清单由Service一次给齐，handler不查库或拼业务。PreviewURL包含subjectId，layout hidden preview form同步传入；保存成功/409保留输入、版本更新后可重开，不能只在服务单测调用成功。
4. 共享预览不能直接把subjectID传给Page.CompilePreview的projectID。workbench新增SharedBody预览Service从block窄口读有权递归块，展开为纯文档后通过既有builder组件/编译公开能力做**无工程结构/导航/集合的正文片段预览**，仍使用现有editor bridge。不要另造渲染器：复用现有pipeline组件集与builder compiler；不需要page/presentation源码变更。若具体组件只能依赖工程数据，本批共享正文验证时拒绝该组件并清楚提示，不空白渲染。纯文本/富文本/布局及递归共享正文块必须真实可预览。
5. 原稿预览只源语言；拒绝未授权媒体/业务动态集合/站点导航/页面结构引用。禁止借preview“临时进某工程”获得其它资源。sourceLang无值时表单报必选，不猜主体默认语言；B未来可用主体翻译功能扩展，不在A碰pkg/l10n Provider。
6. `host.ts:409-425`冲突peer目前按instance或page取数，新共享block冲突读取必须指向本域有权限的共享block详情HTTP（结构化消费者就是工作台冲突重放），不能误请求page/detail。返回协议与现有工作台冲突结构对齐；不吞409、不强制覆盖。

## 8. 媒体与译文后置B，但A必须封入口与引用

按Lead本次收敛要求，A**不实现共享媒体/译文**，不迁media owner。当前附件表没有owner，媒体库upload/list及Probe均没有主体参数；因此A不能把现有媒体接口当已授权共享媒体。

- A的subject文章/分类/块服务拒绝持久化任何非空媒体URL、附件ID、封面、图片/视频/音频/文件/背景图组件、富文本中的img/video/audio/source/object/embed等实际媒体引用；扫描按已有富文本/AST工具对允许字段解析，CSS URL和嵌套node属性同样校验。普通外链文字URL不是媒体授权，禁止把URL扩为任意下载。
- 主体画布媒体按钮、拖拽上传和弹层在55/54明确禁用，不能只隐藏一个按钮；所有保存/预览服务再验，直接伪造POST仍失败。原legacy媒体库保持原行为；A不新增“subjectId传到现media接口就有效”的假参数。
- 主体原稿页不展示翻译/自动预译/发布成功动作；保存不调EnqueueAuto(projectID=subjectID)。源码编辑只显示源语言，B接入真实翻译owner后再解锁。原工程文章/块自动预译不变。
- block编译/预览服务拒绝依赖旧工程source resolver；不把收藏的legacy附件或任意富文本外链图片混进主体闭包。UI给可辨识业务错误，使用50—53词库具名key，中英同步。

后置理由不是残缺假绿：A交付的是可完整创建维护、画布可保存/预览的**无媒体源语言原稿**，明确未支持的资源引用请求被阻断；媒体/译文/跨站确认及发布的完整链仍按 `shared-domain-slices.md` B/C推进。不得为缩范围去掉真实画布或把非法引用静默删除。

## 9. Acceptance Criteria / Required Evidence

### 必须通过的正反判据

- 真实登录/Actor经HTTP完成主体分类创建→文章创建→具体域授权→有权成员读取/编辑→正文画布打开/预览/保存/刷新；保存后DB读回主体owner与块version，且原工程列表/Detail(ID无project)/OpenAPI/翻译目录/选择器均不泄露主体行。
- 根view/edit分权、子分类/块自身view/edit；无grant/actor0/跨主体/project伪装subject/根权冒充子权拒绝。owner双有/双空、跨主体分类/块、parent/block循环、expected版本冲突、HTML/AST隐藏媒体、直接调用旧保存/preview接口全部拒绝；一个事务任一步失败不留下文章/块/历史半行。
- 新路由真实Casbin与CSRF测试；Production Link缺任一依赖启动失败；wire来源是businessentity.Service/admin.Service/block.Service唯一来源，旧构造单测不代表装配完成。
- 主体源语言不借默认工程；preview为真实HTML和editor bridge，未支持组件/媒体/译文明确报错，不白屏假成功。无共享发布按钮成功态，不改任何snapshot列/发布记录。

### 定向验收命令与证据

实施前先 `go run ./cmd/assetbuild`（首次前端变更约定）。变更后 `go run ./cmd/wp wire`、`go run ./cmd/wp check`，查43来源变化及56的最小Meta类型增量；不改无关palette/motion生成契约，不手改生成物。

测试目标：`go build ./...`；A三模块 `go test ./internal/module/content/... ./internal/module/block/... ./internal/module/workbench/...`，相关feature分别 `go test ./public/test/content/... ./public/test/block/... ./public/test/workbench/...`（开发时以新增Shared/既有ArticleVisual、BlockPreview用例定向，收尾相关整包一次）；门禁按Lead任务标准运行 `bash scripts/check-all.sh`，既有红单独复核，不扩全仓测试。真实PG仅隔离模板克隆，非超级/无BYPASSRLS，skip不计通过；subject scope与跨工程嵌套拒绝不变。

现有关键回归：content `article_visual_transaction_test.go`、`article_visual_body_authz_test.go`、`article_history_rls_test.go`、`article_canvas_history_test.go`、`article_category_hierarchy_test.go`；block `block_source_ref_guard_test.go`及HTTP `block_save_content_ts_roundtrip_test.go`；workbench `workbench_block_preview_test.go`、`workbench_panel_guard_test.go`。只需跑受影响用例，不要求将这些文件都修改。

报告status（ready/hand_back/blocked/failed）、58白名单实际改动清单、diff、所有生成物来源、wire/check输出、测试命令与pass/fail/skip、受限runtime RLS结果、真实HTTP写入与DB回读、同viewport/theme的编辑页/画布截图（无可靠Before交After并说明）；Lead独立验收后才释放组合根给B。

## 10. 本规划的证据边界

已实际读取当前foundation contract/service/SQL及content/block/workbench构造/模型/路由/模板/TS，先graph `search BlockLinkDeps`，再deps content/block used-by（沿本次命令实际输出补证），未实施、未连DB。58文件中新增文件为设计目标；现有错误文件名与资产生成输出在编辑前校核，不声称未读取文件已存在。已核实片段预览可复用 `pkg/builder/builder.go:45,201-219,272-276,343-347,579,909` 的ParsePage、CompileMode、BlockResolver、ComponentSet、Context、Language、Compile、RenderDocument；嵌入组件集及资源选择模式参考 `internal/builder/publish/publisher.go:17-44`，共享路径选择Preview而非Publish，不调用发布激活。仅保留两个实施核对点：①foundation最终Link实例字段/顺序与受限锁验收；②assetbuild是否带出白名单外受跟踪生成物。其余按本文既定方案实施，不再扩探索媒体/自动翻译/发布。
