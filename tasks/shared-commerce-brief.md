# 商品共享原稿与仓储／采购／订单：下一批精确任务书

状态：ready（供主代理审阅与拆发，未实施）。本brief第2/3次运行（按主代理验收意见仅纠正文案，其余冻结）；只编辑本文1文件，累计1/1；只读命令与安全定向验证不限，无周期配额。不操作业务库、不全仓测试、不dispatch、不commit。

## 1. 冻结输入与实施次序

- 沿用 `tasks/plan.md:5-9,39-40`：主体拥有共享原稿及必要关联、仓储；工程／站点继续拥有经营、价格覆盖、展示、发布和销售。查看／编辑／投放／仓储四权互不隐含；同主体显式授权，跨主体拒绝。旧ID保留，不按SKU、slug或同名仓自动合并。
- 撤权禁止新投放、重发、新预留；已激活发布快照不随撤权删除。原凭证只有专门结清授权才能继续，不能加行、换SKU／仓／主体／站或重开已结单。新订阅周期、补发换货、新导入、新重试预留都是新业务，不属于结清。
- 基础已提交至373ac7d08；读取时HEAD为9a804f3a2。现行接口以 `businessentity/contract/access.go:15-27` 为准，设计文档的“未实施”字样不再代表基础现状。本文下列新接口均是待实施设计，不冒充现有能力。
- 只交付三个可验收垂直切片：C1共享原稿创建／编辑／授权；C2主体仓储＋工程采购入库／采购退回；C3本站新订单预留至支付／发货／售后结清。顺序C1→C2→C3；C1完成不等于已能跨工程销售，C2完成不等于已开放共享库存给订单。
- 文章代理独占content／block／workbench及providers／links／wire；本brief不改这些文件。需要其成果的切片验收在其冻结接口后进行。不得靠临时兼容口、默认授权或删工程过滤让中间批次看似通过。

## 2. 已查证事实（路径前缀 `internal/module/` 或 `public/schema/tables/`）

|事实|源指针与结论|
|---|---|
|SKU主档不属于商品variant|`inventory_skus.sql:4-9,39-40`：inventory拥有工程内唯一SKU；`product_variants.sql:5-18,41-47`：variant从product继承owner，sku_lines是SKU编码×数量组合，不含仓库成本。product本身另有sku_code且工程内唯一，见 `products.sql:6,32,45-47`。不可把variant当实物SKU，也不可将三个编码身份合并。|
|库存不是variant余额|`inventory_stocks.sql:6-16,40-46,54-76`：(warehouse_id,sku_code)唯一，product/variant为可空线索；quantity为库存真源，reserved和预留明细须一致。该表注释:70仍提warehouse_skus，真实variant定义:18,47是sku_lines，实施时一起纠正旧注释，不照注释重建旧模型。|
|预留是源凭证对真实库存行的剩余额度|`inventory_reservations.sql:4-11,22,29-30`：主键(project_id,source_type,source_ref,stock_id)，并有(project_id,stock_id)→stocks(project_id,id)复合FK。库存主体化后仍把销售工程直接塞进此FK必失败／错归属；必须区分资源owner与消费工程。:33明确无明细不得推断归属。|
|仓、批次、成本必须成组处理|`inventory_warehouses.sql:25-38`含工程默认仓与扣减优先级；`inventory_batches.sql:6-20,27-29,42-54`含仓、stock_id、SKU、FIFO、单位成本／主币成本；`inventory_batch_allocations.sql:6-17,37-43`持批次分摊成本与ref；`inventory_cost_adjustments.sql:22,47`不可变冲销单；`inventory_cost_revaluations.sql:25,44`冻结后不回溯历史。不能改owner后漏掉批次、调拨、盘点与成本路径。|
|采购归purchase而非inventory|`purchase/README.md:3`；实际表名是inventory_purchase_*，不是purchase_orders。`inventory_purchase_orders.sql:6-20,59-65`工程／来源／仓及币种汇率；`inventory_purchase_receipts.sql:29-31,50-59`请求幂等与源单／仓；`inventory_purchase_receipt_items.sql:7-15,40-46`行与成本快照。采购经营单继续工程owner，不能随仓储无差别改主体owner。|
|收货现有共享事务|`purchase/service/purchase_receipt.go:109-124,249-252`锁采购单，再在同tx调用ChangeStockTxWithBatch；`:353-428`还有生产入库。必须让主体库存沿同连接参与，不能提交采购后异步补库存。|
|订单已有冻结事实与事务|`order_items.sql:14-31,64`冻结variant和sku_lines；`order/service/order.go:111-116,902`建单事务内预留；`order/service/order_reserve_retry.go:214-255`导入／建单共用预留，allow_unreserved只针对缺货。授权拒绝不可降格为缺货而放行。|
|履约和售后不仅是一个Reserve口|`order/service/order_fulfil.go:148-170,497-521`包裹引用、原预留引用与撤单；`order/service/aftersale.go:322-331,587-628`售后可换variant／新报价／退回／补发。换货补发不能套原凭证结清绕过新资源授权。|
|基础作用域只面向后台成员|`businessentity/service/scope.go:12-29,47-71`先actor成员，再绑定主体／唯一工程／站；`contract/access.go:15-27`没有SettlementPort、访客经营执行口。访客、订阅任务、支付webhook不能伪装后台actor0或默认成员。|

### 2.1 先图谱／deps，再源码的消费者闭包

已执行code-review-graph status／search ReserveStock／impact --files inventory_stock_reserve.go；现有图谱构建于9551514bd1f6，与读取时HEAD不同，impact给0跨文件边不能据此宣称无消费者。因此用wp deps四域--used-by反查装配，再核对下列源码，不重建图谱、不写图谱缓存。

- product直接装配涉及order/cart/subscription/funnel/comment/workbench/mail/inventory/purchase/page/presentation/content。inventory涉及order/purchase/product/overview/imbot；purchase涉及overview及inventory在途回接；order涉及payment/cart/subscription/funnel/loyalty/affiliate/customer/workbench/imbot/product及inventory发包回调。它们是核对清单，不代表可以越界修改文章文件。
- 购物车：`cart/service/cart.go:228,240,306`→QuotePurchaseLines／QuoteCartPricing；`cart_checkout.go:71,120,138,162`→报价、CreateOrder、PayOrder；`saved_products.go:142`与`cart_reorder.go:24`也会再消费新商品事实。
- 商品报价：`product/contract/purchase.go:13-19,46-48`目前只有ProjectID／SiteID；`product/service/product_purchase.go:241-279,382-421`读品牌／源分类／variant及SKU可售量，不能只改VariantSnapshots漏掉报价路径。
- 订阅：`subscription/service/subscription.go:291-294,504-524`从源订单冻结工程／站点生成新周期CreateOrder；不得拿原订单授权当续期永久许可。
- 支付：`payment/service/transaction.go:314-336`已验真事件→ApplyPaymentTx；`refund.go:204`→ApplyRefundTx；`order/contract/payment_ledger.go:28-35`明确同工程事务。不能为共享仓储把整个支付事务切到另一个工程或放宽金额／币种核验。
- 外部导入：`order/service/order_import.go:1223-1224,1376,1486`整批建单、报价、构建订单请求；`order/http/order_router.go:327-344`真实入口；`product/service/product_import.go:19-20`整表草稿；`inventory/service/inventory_batch_import.go:32-35`批次导入。不得从导入SKU反推主体／来源站。
- 投放与间接构建消费者：`product/service/product_launch.go:18-45,245-295`仍按工程读站点／投放；`product/service/product_publish.go:67-110,134-145`失效outbox仍按工程路由。这些必须后置对接文章发布seam，不能将共享owner ID填入project_id。

## 3. 公共接缝、层归属与排他装配

|持有者|责任与冻结接口设计|禁止事项|
|---|---|---|
|product|本域owner、品牌／源分类／属性／标签／bundle闭包、variant继承、批量真实存在性；新增具名OwnerScope与按ID批量共享读口，不改变原ProjectID读口的含义。Require只判grant，存在与owner仍由本域证明。|注册resource运行时目录、同码自动合并、把view当stock／launch。|
|inventory|主体资源owner；仓／SKU／stock／batch／allocation真源。库存契约新增具名StockScope{SubjectID, ConsumerProjectID, ConsumerSiteID}及SourceDocument{Kind,Key,LineKey}，与原source_ref展示号分开。接收同一tx，不自开新连接；真实库存owner与消费源单分别验证。|从source_ref字符串猜订单；泛型CRUD；商品variant余额镜像。|
|purchase／order|各自持工程经营源单、冻结行、状态与余额；顶层服务持一次操作事务。采购收货／退货由purchase统筹，订单创建／取消／分包／售后由order统筹；inventory内部只决定本域批次锁与数量／成本变化。|foundation持有源单状态、obligation镜像、跨模块model直连。|
|businessentity|C3新增SettlementPort.RequireSettlementTx(ctx,tx,SettlementRef,Action)，仅验证专门源单授权、成员与绑定；本域服务验证源单与余额。若需专门表，只建源凭证授权表，无状态／金额／库存镜像；授权维护必须经真实源单域。|通用“结清=true”绕过新预留、给不存在源单授权。|
|order＋中立作用域|C3先冻结无后台actor的经营执行seam：业务服务依据真实Host／已授权站点／已锁源单／明确动作签发有界同进程内部调用事实。pkg/rls只建立subject/project/site槽，不证明业务许可；仅允许具体资源／源行及数量上限，不持任意资源通配授权。现ScopePort后台成员契约不改语义。|降低WithinSubjectTx成员门槛、伪造后台actor、把前端SubjectID当可信输入、另造token或密码协议。|

**共享事务**：后台操作由ScopePort.WithinSubjectTx／WithinBusinessTx统筹；所有下游使用tx.Statement.Context与同底层tx。C2采购无站点事实时使用主体＋原单工程双槽，不随意补站；C3销售必须可信原站点。独立主体RLS与工程RLS并存；同事务异工程拒绝仍成立。锁序固定主体授权修订→源单→按稳定ID排序仓／stock→batch→allocation／reservation；回调不得倒序再锁主体。

**排他尾闸**：文章边界解除并冻结后，由单一接线负责人独占 `internal/routers/providers_commerce.go`（实际:25邮件卡片、:35-37订单前置、:50-52在途／发包、:61支付）、`internal/routers/links.go`（实际:65 variant回接、:123库存、:124购买检查）、`internal/routers/providers_content.go`、`internal/routers/providers.go`、`internal/routers/modules.go`及`internal/routers/wiring_gen.go`。只动真实需要项，cap7文件累计；wire生成不手改。不得由C1/C2/C3代理并行抢写。page／presentation／content／block／workbench的契约适配由主代理另行在原owner边界排他安排，不在本brief授权。

## 4. 三个完整垂直切片任务书

### C1 商品共享原稿维护与显式授权（不开放共享销售）

**目标／完成定义**：同主体被授view+edit的成员可创建、读取、编辑共享商品及其完整必要资料／variant；可在本域经真实owner核验后按资源矩阵授商品view／edit／launch；stock仅属于仓／SKU／stock资源，商品不得暗加stock能力。创建共享草稿→编辑依赖→保存／导入→再次读回，整闭包同事务；跨工程可编辑不等于可在本站报价／销售／发布。旧工程owner原路径不变。

**源指针**：products.sql:6,45-51；product_variants.sql:18,41-47；product/service/product_service.go:28-67；product_import.go:19-20；product_purchase.go:241-279；product/http/product_router.go:173-183。读取已完成的文章／媒体／翻译owner接口后再适配，不反向改其实现。

**精确写边界／cap**（其余只读）：`internal/module/product/{service,model,dto,contract,http,enums}/`内本切片原稿CRUD、taxonomy、variant、bundle、导入、授权及相应测试；`internal/templates/admin/product/`仅已有原稿表单／授权交互；schema仅 `products.sql`、`product_variants.sql`、`product_brands.sql`、`product_categories.sql`、`product_attributes.sql`、`product_tags.sql`、`product_bundle_items.sql`；`public/test/product/feature/`仅新增`shared_draft_test.go`与必要fixture；`public/lang/{zh-CN,en-US}/`仅商品分片；`internal/module/product/README.md`。生产／模板／schema／词库／测试／说明合计cap60文件累计，不是可用文件数目标；超过需hand_back，不追加宽泛allowlist。禁止改现有工程销售／发布接口语义与共享基础实现。

**接口与消费者**：共享owner输入具名化，未迁移行仍project owner；variant由product继承，不建第二owner。品牌／分类／属性／标签／bundle目标及正文block／媒体／译文全批核验同主体、存在和必要view；主体SKU闭包在C2前尚未可用时，共享draft可保存未完成SKU配置，但投放／销售必须明确失败，不借旧工程SKU兜底。授权动作调用GrantWriter，无资源通用CRUD。现有product.Project读口保持只返回工程owner行，避免cart/order/mail/workbench忽然获得共享原稿。

**正反验收**：①A/B工程同主体授权后可编辑同一原ID，缺view或edit任一拒绝、不同主体404、主体／依赖缺失整批回滚；②导入重复SKU／slug不静默合并，variant／bundle与品牌分类owner一致，旧ID／历史／旧工程测试不变；③未完成闭包不能投放，新共享原稿不经本站确认不能出现在公开目录／购物车。无布局调整不要求截图，若调整布局则相同场景前后图。

**验证／证据**：定向product service单测＋隔离模板克隆feature，收尾product相关整包；记录允许／拒绝HTTP状态、独立连接读回、ID集合与依赖摘要。不得以超级用户成功证明RLS。合入前与文章发布尾闸分开验收。

### C2 主体仓储与工程采购收货／采购退回（不开放共享订单预留）

**目标／完成定义**：同主体显式stock授权的成员能选择主体仓与SKU，工程采购单收货生成主体stock／batch／movement及冻结成本；原单采购退货沿原receipt／batch冲减，余额和成本一致。仓储调拨／盘点／成本重估／批次导入同批迁完owner路径，不能留下用工程查共享stock的旁路。

**源指针**：inventory/README.md:3-5；inventory/http/inventory_router.go:267-285；inventory_reservations.sql:22,29-30；purchase_receipt.go:109-124,249-252,353-428；purchase/service/service.go:21-54；inventory_batches.sql:18-29；inventory_cost_revaluations.sql:25,44。

**精确写边界／cap**：`internal/module/inventory/{service,model,dto,contract,http,enums}/`内仓储owner、SKU、库存／预留拒绝边界、batch／allocation、调拨／盘点／成本／导入及关联测试；`internal/module/purchase/{service,model,dto,http,enums}/`内采购下单选仓、收货／生产入库、退货、在途和财务读回及关联测试；schema为inventory/http清单:267-285的17张表／分区（其中movement含default分区）以及 `inventory_sources.sql`、`inventory_purchase_orders.sql`、`inventory_purchase_order_lines.sql`、`inventory_purchase_receipts.sql`、`inventory_purchase_receipt_items.sql`、`inventory_purchase_returns.sql`、`inventory_purchase_return_items.sql`、`inventory_purchase_bills.sql`、`inventory_purchase_payments.sql`；模板仅`internal/templates/admin/{inventory,purchase}/`相关原表单；测试仅`public/test/{inventory,purchase}/feature/`；说明仅两域README，词库仅两域现有中英分片。总cap110文件累计。该切片为不可拆开的跨域迁移原子验收单元，内部允许顺序小提交但不单独开放不完整共享入口；cap不足立即回交，不漏迁表凑cap。

**接口与数据约束**：库存资源增加subject owner，保留未核准旧行project owner互斥；SKU编码与仓code按owner范围唯一、保留ID与来源工程，不自动合并历史同码。采购源单仍project；新增显式resource_subject_id／stock引用，owner与工程消费分列。reservation保留消费工程／来源并增加subject侧stock一致性FK，不能再要求消费project=stock旧owner project；subject、消费project、source doc与stock完整键共同防止跨主体／跨源核销。采购／库存关联补同owner复合约束，不能仅FK(id)放行跨主体；nullable legacy分支仍严格匹配旧工程。无可靠主体／批次映射的旧行留原路径。成本币种／冻结汇率归原凭证，禁止跨工程currency配置重新换算旧成本。默认仓／扣减优先级按主体授权仓集合解析，不跨主体兜底。

**消费者闭包**：purchase.Inventory与inventory.InTransit（providers_commerce:50-51）；product库存可用量／成本、overview、imbot只适配其明确读scope，不扩大后台工程汇总。C3前旧订单读写只对旧工程stock有效；访问共享stock或调用新共享Reserve入口默认拒绝，不能借C2完成自动开放新销售。

**正反验收**：①主体仓采购收货同tx产receipt+stock+batch+成本，注入batch失败独立读回零部分写；②同主体另一工程仅在显式仓储授权后可采购消费同仓，不授权／跨主体／伪造stock_id整批拒绝，库存余额=分批余量，reserved=原凭证明细合计；③原receipt退货只冲其可退上限，重复request_id同载荷幂等、异载荷409，并发不可超退；调拨两仓、盘点、重估／冲销均保持成本凭证、原ID及既有历史。撤权后未引入专门Settlement前共享结清明确拒绝，不回退普通工程权限。

**验证／证据**：inventory/purchase定向单测和隔离PG feature，非超级且无BYPASSRLS角色验证跨主体与同主体未授权；逐仓／SKU／批次／allocation／reservation／币种核对而非只对总数。所有跨域写证明同底层连接与中途失败回滚；收尾两域相关整包。所需组合根变更待排他尾闸。

### C3 站点经营新单预留与原凭证履约结清（含间接入口）

**目标／完成定义**：可信本站购物车／结账创建工程订单，消费显式委托的主体资源；支付、取消、分包发货、退回／退款完整闭环。撤资源权后禁一切新预留，但已冻结原单凭专门授权能结清；不得更新最新原稿来改历史sku_lines或原成本。

**源指针**：order.go:111-116,743,902；order_reserve_retry.go:214-255,340-380；order_fulfil.go:148-170,497-521；aftersale.go:322-331,587-628；cart_checkout.go:120-162；subscription.go:291-294,524；payment/transaction.go:314-336；order_import.go:1223-1224,1376；businessentity/scope.go:47-71。

**精确写边界／cap**：`internal/module/order/{service,model,dto,contract,http,tasks,enums}/`仅新单／报价／预留／取消／履约／售后／支付落账／导入／来源scope及相应测试；`internal/module/inventory/{service,model,dto,contract}/`仅C2已经冻结的StockScope／原凭证预留、出入库、成本／回调接口适配；`internal/module/product/{service,model,dto,contract}/`仅本站授权报价／variant共享读投影；`internal/module/{cart,subscription,payment}/service/`相关消费者与同目录测试；`internal/module/businessentity/{service,model,dto,contract,enums}/`仅源凭证专门授权；`pkg/rls/`与`pkg/database/txctx/`仅经营范围槽与冲突测试；任何新seam不得预设放宽actor0或已有后台成员契约；schema仅orders、order_items、order_package_plans、order_package_plan_items、order_returns、order_return_items及新增源凭证授权具名表（表名随接口冻结，非通用resource目录）；既有包裹／售后表名已由`order/http/manifest.go:16-26`核验；测试仅上述六业务域及businessentity的feature；模板只order原凭证授权／结清相关表单；词库只相应现有中英分片；说明仅相关README。总cap120文件累计。不新增经营委托数据库或新安全协议，优先使用受限同进程契约。

**先冻结接口再派发**：本切片负责人连续持有经营执行／结清seam与订单核心，其他适配只能在其冻结后进行。保留PurchaseScope.ProjectID／SiteID为消费经营范围，新增资源subject上下文不替换它；批量报价验证本站确认投放、有效发布及资源允许的新经营动作。站点价格／选项与工程优惠／税／运费仍本域决策；不能用主体商品价格覆盖另一站经营配置。后台用四权，访客用可信Host／客户身份＋明确站点委托，支付用已验真原单事实，任务用持久initiating_actor或特定周期／源单事实，全部不得actor0。SettlementPort只判断专门授权，本域锁原单和冻结行核余额，授权表只引用源单，不存open／quantity／amount副本。

**经营执行seam独立安全验收**：由履约批单负责人冻结同进程受限契约，必要输入为可信Host绑定的project/site、服务端解析的subject、入口类型、已验真访客／任务／回调身份、源单／冻结行ID、明确动作、资源ID集合及数量／金额上限、请求幂等键。签发前服务锁真实源单、核对主体／站点绑定与原状态／余额，并对新单动作重验本站投放及当前新预留资格；下游核对同tx／scope／源单／动作与精确行集合，拒绝追加资源、重放异载荷与跨站。撤权后不得签发新预留事实；原凭证结清则凭专门授权和原冻结余额签发仅释放／原预留发货／原退回退款事实。该内部调用事实不是客户端可提交的subject或万能permit，不从一个合法源单扩展成任意仓储操作。

**消费者闭包**：①cart含收藏、再购买、报价与checkout，不能只改购物车Add；②subscription每个新周期重验新预留资格，旧周期原单履约可结清；③payment webhook／同步return／退款不依赖最新商品grant，仍校验原币种金额与原站，回调幂等；④后台、API、外部导入及预留重试都走同一新业务边界，导入整批失败不半落库，缺来源站的历史原单拒绝共享执行，不拿当前Host补源；⑤aftersale换variant、加行、补发或新仓是新业务，退回／退款仅按原发货／支付上限。funnel／comment／mail／overview等直接消费者若只需原接口保持语义则不改；否则由主代理补准确适配边界，不能默许越域改。

**正反验收**：①同主体A/B站只在明确站点委托下共享同仓，订单／支付／客户／优惠／价格／搜索与公开发布继续本站隔离，同工程跨站及跨主体均负测；②两订单竞争同stock并发不超售，A部分出库撤余不动B预留；一事务任一步失败全回滚，支付未知结果先对账、同键异载荷409；③撤权后新建／续期／导入／retry／补发均拒绝，专门授权原单可释放／按原预留发货／原退回退款，越原余额、换SKU／仓、已结单重开拒绝，账号／成员停用不凭结清绕过。原冻结事实与旧发布保持不变。

**验证／证据**：三类真实actor分开验证：后台成员、Host访客、外部已验真回调／定时任务；使用隔离模板克隆PG，各入口HTTP状态＋独立事务读回＋库存／预留／批次／包裹／支付等式。收尾仅涉及包与相关feature，不运行全仓。最终装配由尾闸负责人wire→核对生成来源→check；build按主代理已批准预算执行。本规划阶段不执行上述实现验收。

## 5. 派发限制与未推断事实

- 每份实际实施brief最多3运行累计；编辑cap按上述切片累计，命令／定向安全验证不限，无周期配额；禁止业务库、全仓测试和擅自commit。主代理可按冻结接口拆成更小独占文件包，但不能将“改schema”“补授权”“接消费者”分别宣称完整交付。
- cap较大是仓储／履约真实耦合成本，不伪装成5文件机械替换。开工前从本节允许的子树收窄成实际文件清单；不得新增resource注册表、obligation镜像、通用CRUD框架或兼容双轨。
- **已知但未冻结的技术事实**：文章共享依赖／逐站发布最终接口与其提交行号；C3同进程受限经营执行口和源凭证授权表的最终具名签名。均由负责域查实际实现后冻结，不重问已定产品问题。
- **仅未来切库前置**：真实主体与工程绑定、管理员与显式资源／站点权、物理仓／SKU／批次映射、同码冲突处置及历史无source_site／无reservation明细的证据。映射逐行保留旧表／旧工程／旧ID／主体／决策／凭证／审批人；无核准不迁移、不合并。它们不阻塞本地正式模型和隔离fixture开发，但阻止真实库切换。
- 本次验证只读：已读取基础设计、四域README、相关技能、graph/deps及上述真实调用／schema；未跑业务测试、未触业务库、未改任何业务源码。主代理验收本文及精确文件名后再派发，不能将本文ready解释成三个切片已实现。
