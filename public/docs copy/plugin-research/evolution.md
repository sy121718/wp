# 插件能力持续演进台账

用户已确认目标：把大部分有用插件能力做成 go_wp 的完整业务，并持续用插件源码对照改进已有业务。全量解析是来源索引，不能作为功能完成；也不能以列出“待实施”结束工作。

架构只引用 [AGENTS.md](../../../AGENTS.md)。来源覆盖见 [inventory.md](inventory.md)，已完成研究见 [commerce.md](commerce.md) / [traffic.md](traffic.md)。本台账记录开发闭环，不引入运行时自改代码、自动部署或另一个插件运行时。

## 状态与交付证据

- **未开始**：有明确的下一实际动作及依赖，尚未进入实现。
- **实施中**：代码、调用链或验收仍在推进，已经通过的部分单独写清，不提前算完成。
- **已验证**：所列能力的真实消费者、业务等式、失败分支、隔离和必要权限/渲染已验收；不扩张为原插件所有能力已完成。
- **外部联调阻塞**：只用于真正需要商户账号、供应商服务、实际设备或线上观测的那一步；内部账本、流程、恢复和假供应商契约测试仍继续实施。
- **不适用**：明确产品或运行时职责不适用的具体原因。不能用该状态代替较大实现工作。

条目数量只用于定位，不作为完成度或正确性证明。变更后先沿真实消费者检查，再运行定向测试；报告和台账同步保存具体代码、用例和未完成行为。新插件版本继续复用现有归档/摘要解析，对变化的规则及消费者重新验收。

## 本轮七项能力与已验证范围

| ID / 状态 | 来源与完整行为 | 当前消费者、归属和依赖 | 下一实际动作与验收证据 |
|---|---|---|---|
| COM-01 · 已验证（所列范围） | Tier Pricing Table `src/PriceManager.php`、`PricingRule.php`：数量档位、最少起订量、边界数量与固定/百分比价格 | product 统一批量报价 → 商品页/cart/order；整数分口径、客户端不传可信金额 | 后台商品/变体档位维护、统一报价、购物车与订单快照已接入；边界/溢出/漂移/未知库存的隔离PG与真实发布购物浏览器通过。后续扩展沿统一报价继续；证据及未完成域见 [电商实施](evolution-commerce.md) |
| COM-02 · 已验证（所列范围） | Product Options `Choice_Stock_Sync.php` / Product Bundles：可选子 SKU、数量总约束、加价与稳定选择身份 | product 规则 → cart 选择行 → order 选择/价格/SKU 需求快照 → inventory 预占/释放 | 真实访客选项、同规格独立行、失效行安全删除、标准/独立授权手工改单及售后控件已接入。隔离PG与Chrome验证选择请求、落库快照、冻结SKU及退款/释放；手工构成有独立原因/审计。详见电商专项 |
| ACQ-01 · 已验证（所列范围） | Gravity Forms/CF7/Otter：收件后的通知意图、失败可见、人工恢复 | presentation 收件/通知 outbox → mail 窄发送契约 → 当前 queue provider/lifecycle → 收件后台 | 同事务意图、accepted/rejected/unknown、失效尝试与人工恢复已接后台；6组PG故障/重放/隔离及Jet通过。当前worker关闭如实queued，未声称真实客户送达。详见 [获客实施](evolution-acquisition.md) |
| ACQ-02 · 已验证（所列范围） | Cart Abandonment Recovery：多封递进跟进、各步延迟、成交/退订/抑制终止 | cart 站点快照与步骤事实 → mail 发送/抑制 → 当前任务入口与弃购后台 | 7组真实PG覆盖逐步状态、稳定身份、unknown人工恢复、改配置冷却、启用时点及历史隔离；fake SMTP验证营销头/退订与DATA后断线，不发送客户邮件。详见获客专项 |
| TRF-01 · 已验证 | Yoast 内链/可索引事实：本站公开可索引 active 内容的入链与孤立页 | `SEOAuditService.RunSEOAudit` → `POST /api/publication/seo-audit` → 现有 SEO 后台 HTML；publication 拥有路由/产物，project 窄口给语言 URL 方案 | 真实PG/HTML和定向用例已覆盖语言首页、访问守卫、redirect、nofollow、自链、扫描上限、跨站/工程与权限；零入链和覆盖不足分开。见 `published_audit_reports_test.go` 与 [流量实施](evolution-traffic.md) |
| TRF-02 · 已验证（静态诊断） | WP Rocket/Autoptimize/Smush/构建器资产：页面与站点去重的资源字节、真实 JS/CSS 传递依赖与声明策略 | 同一 publication 审计入口读取激活 HTML、产物附属资源与共享内容寻址资源；不访问外网或访客整页控制面 | 真实PG/HTML及解析单测验证传递依赖、动态候选、内联重叠、srcset未知、资源范围与产物故障。页面字节与站点去重分开；真实浏览器性能测量仍属PERF-01 |
| MED-01 · 已验证（所列范围） | Smush 批量优化：启动、暂停、恢复、取消、逐文件持久结果和实际字节变化 | media variant 引擎 + media 自有 job/item + 现有 lifecycle/queue；原图只读，当前 asynq/worker 配置不改 | 持久任务/逐项结果及后台控制已落地；4组真实PG与WebP/负节省通过，根代理真实浏览器验证启动/暂停/恢复/出图。取消、旧租约、换图不发布过期结果，原图只读；见流量专项 |

本轮交易界面进一步验证了正式核价与显式支付准备：报价本身不取支付令牌；支付方式条件改变应付后按新报价重新准备，同渠道同金额可复用。真实发布Chrome覆盖银行转账、支付失败、全额免费和无渠道；后台Chrome覆盖标准/手工改单请求、券资格创建/编辑/详情。截图在本轮可视化目录，均为隔离模拟商品；没有真实商户外网联调。

本轮生产文件由三个编辑责任域分别拥有；公共权限 seed 由电商责任域集中增量，组合根接线按实际依赖明确沟通。工作区既有改动保留，不提交、不迁移现有业务数据库。

## 已验证基线（继续保留回归）

| ID / 状态 | 已确认行为、消费者 | 实现与验证证据 |
|---|---|---|
| BASE-01 · 已验证 | 跨 SKU 买赠按实际行数量选择赠品，报价与落单一致 | `order/service/discount_rule_eval.go`；`TestBogoQuoteEqualsPersistedOrderAcrossProducts` 与规则单测，见 commerce.md |
| BASE-02 · 已验证 | 收货国家/省份进入优惠报价，折后金额判断免邮，报价失败停止建单 | `cart/service/cart_checkout.go`、`order/service/discount_rule.go`；`TestShippingRegionDiscountQuoteEqualsOrder` |
| BASE-03 · 已验证 | 激活 HTML 图片 Sitemap、noindex 与 hreflang 排除，读取失败保留旧文件 | `publication_sitemap_images.go`、`pkg/seo/sitemap.go`；`TestRefreshSiteFilesUsesActiveImagesAndPreservesSitemapOnMissingArtifact`，见 traffic.md |
| BASE-04 · 已验证 | 当前机器人 robots、页面/单链接 nofollow 控制跟链并保留审计证据 | `seo_crawl_parse.go`、`seo_crawl_engine.go`；robots 与真实调度定向用例，见 traffic.md |

## 后续可执行能力与依赖

这些是明确待推进的工作，不是本次七项交付的完成声明；完成当前依赖后继续领取下一项。

| ID / 状态 | 插件族与缺失行为 | 现有消费者、归属 / 依赖 | 下一实际动作 / 完成判据 |
|---|---|---|---|
| COM-03 · 未开始 | WooCommerce：税区、含税/未税报价与退款税额 | order/cart/fx；依赖统一商品报价 | 先定义税费业务等式与舍入，沿报价/建单/退款交付同一快照；用真实 PG 验证，不只加税率表单 |
| COM-04 · 已验证部分，继续实施 | Smart Coupons：商品/规格包含排除、件数、邮箱/注册资格和自动单券；地区资格及批量发券尚未实施 | order保存/编辑/详情 → cart明细/正式核价 → 锁内核销/行分摊/退款；名称选品和规则回显已接后台 | 隔离PG验证资格/自动择优/冻结优惠/退款；Chrome验证创建/编辑/详情和自动券核价，不公开自动码。下一项做批量码数量限制、唯一性、原子创建/回滚、授权导出；地区与支付资格另明确规则 |
| FIN-01 · 未开始 | Gift Cards/Smart Coupons：礼品卡/储值发行、处理中占用、余额与退款冲正 | 独立权益/资金账本 → order/payment 窄契约 | 无需外部账号即可实现内部账本；验证余额等于生效流水、币种、过期、并发、取消与部分退款 |
| FIN-02 · 未开始 | Points and Rewards：赚取/兑换、比例与限制、过期与退款冲正 | loyalty 权益账本 → order/payment/membership | 定义按订单和明细稳定身份入账/冲正；服务端重算兑换，重放不重复生效 |
| MEM-01 · 未开始 | Memberships：购买特定商品授予计划、内容分阶段访问 | membership → order 生效事实、publication 访问守卫 | 在已有等级/有效期基础上补计划与授予流水；受限内容不能编入公开产物 |
| SUB-01 · 未开始 | Subscriptions：合约、账期、续费订单、暂停/取消与持久重试 | 独立 subscription → order/payment/mail | 内部期次去重、到期状态与未知付款恢复先实现；支付商户授权扣款联调另列外部步骤 |
| AFF-01 · 未开始 | AffiliateWP：推广者、归因、佣金确认/退款撤销与结算 | 独立 affiliate → analytics/order/payment | 区分 UTM 与佣金身份，落可对账流水；已结算后退款与人工恢复有明确事实 |
| FUN-01 · 未开始 | CartFlows：活动步骤、order bump、购后 offer 与实验版本 | 活动域 → product/cart/order/payment/analytics + 静态版本页面 | 先做稳定分组和顾客显式接受，服务重验资格；未接受、失败和重放不改已支付订单或重复扣款 |
| SHIP-01 · 未开始 | Shipment Tracking：多包裹轨迹、CSV 导入及回放 | shipping 供应商域 → order/inventory | 先做运单与轨迹身份、导入预览、失败/未知恢复；假供应商测试并发与幂等 |
| SHIP-02 · 未开始 | YunExpress：报价、重量尺寸/币种、创建/查询/面单/撤单 | shipping provider → cart/checkout/order | 内部适配和契约测试可先完成；真实渠道报价/面单在商户账号阶段联调 |
| PAY-01 · 未开始 | Wintopay：查询、退款与钱包驱动内部协议 | payment 现有 outbound/channel → order | 回读原件模型与接口，补明确能力和安全失败；未知付款先对账，不能自动盲重试 |
| EXT-01 · 外部联调阻塞 | Wintopay Google/Apple 与授权续扣的真实商户结果 | 依赖 PAY-01/SUB-01 及可用商户测试配置 | 获得测试商户、回调域与钱包配置后运行真实端到端；该阻塞不阻止内部付款/退款/期次状态实现 |
| EXT-02 · 外部联调阻塞 | YunExpress 真实渠道/面单、外部物流轨迹 | 依赖 SHIP-01/02 与供应商测试账号 | 有账号后核对供应商实际单位、签名、超时与重复请求；不虚构零运费或成功运单 |
| FORM-01 · 未开始 | Gravity Forms/Otter：多步骤表单、草稿续填与条件字段 | presentation FormContract → 发布表单/收件 → ACQ-01 | 先设计跨步草稿与过期事实，服务端完整重验；切步骤或客户端隐藏不能绕过规则 |
| FORM-02 · 未开始 | CF7/Flamingo：收件运营、垃圾隔离、搜索/导出和通知联动 | presentation 收件、现有鉴权/限流 | 先回读现有收件消费者，补真实缺口；不能以重复建第二份线索表替代运营流程 |
| SEO-01 · 已验证（诊断部分） | Yoast：重定向循环、多跳、失效目标、canonical多值/链/语言冲突 | publication路由与激活HTML → 既有SEO审计HTML | 3个核心定向用例及真实PG/授权/CSRF/Jet通过，站外请求0；详见流量专项TRF-03。后续按维护消费者补明确缺口，不改发布规则冒充修复 |
| SEO-02 · 未开始 | Yoast：视频/额外图片候选 Sitemap、结构化数据完整性 | publication/seo → 已激活文档 | 按实际视频/图片事实设计扩展；验证 noindex、跨站、下线与文件故障，不承诺外部收录 |
| PERF-01 · 未开始 | Rocket/Autoptimize：实际浏览器请求/缓存/延后策略验收 | 发布产物诊断 TRF-02 → 可选受控浏览器测量 | 明确未启用、首次启用、重复进入和切走迟到的请求证据；再决定需要调整的资产策略 |
| BUILD-01 · 未开始 | Elementor/ACF/Pro：受控内容源与字段映射编辑体验 | builder/workbench → 既有业务 contract → 静态编译 | 从实际字段缺口做契约与编辑器映射；避免任意 PHP/SQL/脚本运行时 |
| BUILD-02 · 未开始 | Kadence/GenerateBlocks/Otter/Spectra/Stackable/Ultimate Addons：组件与高级布局 | 现有 registry、组件资产、工作台 inspector | 逐项对照现有组件选择尚不能表达的行为，补完整编辑/预览/发布/按需资产验收，不按组件名字重复造一套 |
| BUILD-03 · 未开始 | Private Motion/Revslider：分层时间轴、滚动叙事、交互触发 | 既有 section motion/slider/carousel/工作流 | 以 reduced-motion、键盘、销毁/重挂及静态产物确定性为完成判据；不引入外部运行时解释整页 |
| THEME-01 · 未开始 | Astra/Woodmart/Starter Templates/Child：主题预设与依赖清晰的导入 | theme/blueprint/presets/现有商品展示 | 对可复用设计建立本系统预设并逐页验收；导入前校验、失败可定位，不持续复制外站 ID |
| SHOP-01 · 未开始 | Woodmart：心愿单、商品对比与访问身份同步 | product/user/visitor 业务事实 + Jet/组件 | 先明确匿名/登录合并、可售范围与跨站归属；不是只增加按钮或 localStorage 展示 |
| CHAT-01 · 未开始 | RapidChat：会话运营、未读、接待与隐私清理 | 既有 livechat/访客会话/后台 | 回读现有会话链并补运营缺口；连接重放、账号/站点范围和清理状态一致 |
| SEC-01 · 未开始 | Wordfence：对当前 HTTP 入口适用的规则/限流与可追踪拒绝 | 现有认证、CSRF、WAF/限流能力 | 以真实入口核对可吸收的规则与日志；不照搬 PHP 文件扫描器，不将关键词匹配当安全通过 |
| DEVICE-01 · 未开始 | IPI Driver：受控 WebHID 设备配置组件 | 独立站点组件与现有静态资产管线 | 先划设备协议/固件/浏览器权限边界与内部状态；实际硬件验收单列，禁止研究破解保护的路径 |
| WP-01 · 不适用 | WordPress PHP 页面缓存、enqueue/hook、主题 PHP、插件激活/更新链 | go_wp 以 Go/Jet 与不可变静态发布承担职责 | 不引入第二套 WordPress/PHP 运行时；其中有用的缓存、资产和界面行为继续在对应能力项实施 |
| DATA-01 · 不适用 | 原站 SQL/商户截图/旧运维 PHP 直接执行或导入 | 来源只作字段/业务规则参考 | 业务数据须另做显式映射、预览冲突、归属验证和事务导入；不能把原站 ID/凭据直接接入本系统 |

## 持续推进方式

每轮从当前实际消费者确认缺口 → 写清层归属与保留/改变行为 → 改完整调用链与失败恢复 → 定向测试和真实界面验收 → 将本项状态、证据和下一依赖更新在这里及所属专项。上一轮的“已验证”始终限定到所写行为，插件升级或相关消费者变化后继续回归。

当前工程未提交改动不自动代表部署。运行环境和外部账号阻塞如实记录，但不作为停止内部可执行工作的理由。
