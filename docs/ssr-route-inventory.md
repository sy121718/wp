# 后台共享授权的 125 个 JSON 入口复核表

[盘点口径和复查命令](ssr-route-audit.md) · [已有库升级](ssr-authorization-upgrade.md)

按旧盘点的互斥分组列出，先看当时归为单个界面入口的 39 项。每行第一列是复核前的请求。退役行给出迁移后的 Casbin 目标，保留行仍按原方法与路径鉴权。迁移目标用于授权，不能将原始 JSON 请求直接重发给页面或表单。

“授权依赖”列记录其他请求以该权限执行代调或附加检查。它们没有直接请求第一列的接口。调用依据以仓内源码为限，测试仅证明契约或业务行为。仅有独立能力差异时列明差异，不据此推断已有站外调用。

## 单个界面入口（39 项，退役 21，保留 18）

| 原请求 | 结论及新授权目标 | 依据 | 授权依赖 | 源码 |
|---|---|---|---|---|
| `GET /api/admin/menu/list` | 退役 → `GET /admin/administrators/menus/drawer` | 管理员菜单授权仅由分配菜单抽屉读取，未见独立数据调用 | — | [admin_router.go](../internal/module/admin/inbound/http/admin_router.go) |
| `GET /api/admin/role/list` | 退役 → `GET /admin/administrators/roles/drawer` | 管理员角色分配仅由角色抽屉读取，未见独立数据调用 | — | [admin_router.go](../internal/module/admin/inbound/http/admin_router.go) |
| `GET /api/ai/session/get` | 保留 | 仅查询会话数据，详情页面另需事件读取权限 | — | [ai_router.go](../internal/module/ai/inbound/http/ai_router.go) |
| `GET /api/ai/token/list` | 保留 | 可选择本人令牌或超管全部令牌，管理页与个人页范围分别固定 | — | [ai_router.go](../internal/module/ai/inbound/http/ai_router.go) |
| `GET /api/ai/toolcall/list` | 退役 → `GET /admin/ai/audit` | 审计页共用工具调用流水筛选及用户范围，未见独立数据调用 | — | [ai_router.go](../internal/module/ai/inbound/http/ai_router.go) |
| `GET /api/comment/list` | 退役 → `GET /admin/comments` | 评论管理页面已有同一列表查询，未见独立数据调用 | — | [comment_router.go](../internal/module/comment/inbound/http/comment_router.go) |
| `GET /api/imbot/report/list` | 退役 → `GET /admin/imbot/reports` | 报告页已包含定时任务列表，未见独立数据调用 | — | [imbot_router.go](../internal/module/imbot/inbound/http/imbot_router.go) |
| `GET /api/inventory/movement/list` | 保留 | 支持独立按变体与来源类型筛选，inventory_change_test.go 回读流水 | — | [inventory_handle.go](../internal/module/inventory/inbound/http/inventory_handle.go) |
| `GET /api/inventory/reason/list` | 保留 | 独立提供方向、关键词和启停过滤，管理页固定列出全部原因 | — | [inventory_handle.go](../internal/module/inventory/inbound/http/inventory_handle.go) |
| `GET /api/inventory/transfer/get` | 退役 → `GET /admin/inventory/transfers/detail` | InventoryTransferDetailPage 已覆盖该业务，未发现独立 JSON 请求。保留附加权限校验 | 附加 `GET /admin/inventory/transfers/action/approve`、`GET /admin/inventory/transfers/action/receive`、`GET /admin/inventory/transfers/action/reject`、`GET /admin/inventory/transfers/action/return`、`GET /admin/inventory/transfers/action/ship` | [inventory_transfer_handle.go](../internal/module/inventory/inbound/http/inventory_transfer_handle.go) |
| `GET /api/inventory/transfer/list` | 退役 → `GET /admin/inventory/transfers` | InventoryTransfersPage 已覆盖该业务，未发现独立 JSON 请求 | — | [inventory_transfer_handle.go](../internal/module/inventory/inbound/http/inventory_transfer_handle.go) |
| `GET /api/livechat/conversations` | 退役 → `GET /admin/livechat/conversations` | 客服会话页使用相同的会话查询，未见独立数据调用 | — | [livechat_router.go](../internal/module/livechat/inbound/http/livechat_router.go) |
| `GET /api/masterdata/change/list` | 保留 | 按实体读取原始变更记录，masterdata_change_test.go 验证数据契约 | — | [masterdata_handle.go](../internal/module/masterdata/inbound/http/masterdata_handle.go) |
| `GET /api/membership/tier/list` | 退役 → `GET /admin/membership` | MembershipPage 已覆盖该业务，未发现独立 JSON 请求。保留附加权限校验 | 附加 `GET /admin/customers/membership/edit`、`POST /api/membership/assign/set` | [membership_handle.go](../internal/module/membership/inbound/http/membership_handle.go) |
| `GET /api/menu/tree` | 保留 | 树形查询区别于菜单管理列表 | — | [admin_router.go](../internal/module/admin/inbound/http/admin_router.go) |
| `GET /api/order/carrier/list` | 保留 | 支持只读取启用的承运商，管理页固定包含停用记录 | — | [order_shipment_handle.go](../internal/module/order/inbound/http/order_shipment_handle.go) |
| `GET /api/order/return/list` | 保留 | 售后列表查询与仅有的处理抽屉不是同一能力 | 代调 `GET /api/v1/aftersales` | [return_handle.go](../internal/module/order/inbound/http/return_handle.go) |
| `GET /api/product/attribute/list` | 退役 → `GET /admin/product-attributes` | ProductAttributesPage 已覆盖该业务，未发现独立 JSON 请求 | — | [product_catalog_handle.go](../internal/module/product/inbound/http/product_catalog_handle.go) |
| `GET /api/product/brand/list` | 退役 → `GET /admin/product-brands` | ProductBrandsPage 已覆盖该业务，未发现独立 JSON 请求 | 代调 `GET /api/v1/product-brands` | [product_catalog_handle.go](../internal/module/product/inbound/http/product_catalog_handle.go) |
| `GET /api/product/category/list` | 退役 → `GET /admin/product-categories` | ProductCategoriesPage 已覆盖该业务，未发现独立 JSON 请求 | 代调 `GET /api/v1/product-categories` | [product_catalog_handle.go](../internal/module/product/inbound/http/product_catalog_handle.go) |
| `GET /api/product/tag/list` | 保留 | 支持按标签类型 kind 筛选，标签页没有类型条件 | 代调 `GET /api/v1/product-tags` | [product_catalog_handle.go](../internal/module/product/inbound/http/product_catalog_handle.go) |
| `GET /api/project/detail` | 保留 | 工程完整详情，设置页只供编辑站点配置 | 代调 `GET /api/v1/projects/{id}` | [project_router.go](../internal/module/project/inbound/http/project_router.go) |
| `GET /api/role/menu/list` | 退役 → `GET /admin/roles/permissions/drawer` | 角色权限由分配权限抽屉读取，未见独立数据调用 | — | [admin_router.go](../internal/module/admin/inbound/http/admin_router.go) |
| `GET /api/sites/list` | 退役 → `GET /admin/sites` | 列表页加载工程站点全集，工作台沿用授权，未见独立数据调用 | — | [site_admin_handle.go](../internal/module/project/inbound/http/site_admin_handle.go) |
| `GET /api/theme/export` | 退役 → `GET /admin/themes/export` | 界面下载和开放接口已分别支持文件与结构化设置导出，开放接口同步迁移授权 | 代调 `GET /api/v1/themes/export` | [project_router.go](../internal/module/project/inbound/http/project_router.go) |
| `POST /api/mail/account/default` | 退役 → `POST /admin/mail/account/default` | MailAccountDefault 已覆盖该业务，未发现独立 JSON 请求 | — | [mail_account_handle.go](../internal/module/mail/inbound/http/mail_account_handle.go) |
| `POST /api/mail/account/test` | 保留 | 返回收件地址与投递失败分类 ErrorKind，页面仅提供操作提示 | — | [mail_handle.go](../internal/module/mail/inbound/http/mail_handle.go) |
| `POST /api/mail/automation/status` | 退役 → `POST /admin/mail/automation/status` | MailAutomationStatus 已覆盖该业务，未发现独立 JSON 请求 | — | [mail_automation_handle.go](../internal/module/mail/inbound/http/mail_automation_handle.go) |
| `POST /api/mail/automation/tick` | 保留 | 可指定 limit 并回传 queued 数量，页面固定推进 500 条 | — | [mail_handle.go](../internal/module/mail/inbound/http/mail_handle.go) |
| `POST /api/mail/segment/preview` | 保留 | 可用已有分群 ID 回读条件并预览，页面只提交条件文本 | — | [mail_segment_api_handle.go](../internal/module/mail/inbound/http/mail_segment_api_handle.go) |
| `POST /api/media/delete` | 保留 | [媒体库](../internal/templates/src/js/media-admin.ts)通过 [M.api](../internal/templates/src/js/media-lib.ts) 动态拼出删除地址，一次可删 100 个附件，表单与开放接口仅覆盖单条 | 代调 `DELETE /api/v1/media/{id}` | [media_handle.go](../internal/module/media/inbound/http/media_handle.go) |
| `POST /api/media/update` | 保留 | 可选择性修改元数据，表单总是同时传递所有字段 | 代调 `PATCH /api/v1/media/{id}` | [media_handle.go](../internal/module/media/inbound/http/media_handle.go) |
| `POST /api/presentation/delete` | 保留 | 通用实例删除，页面仅覆盖文章批量下架 | — | [presentation_router.go](../internal/module/presentation/inbound/http/presentation_router.go) |
| `POST /api/presentation/update-url` | 保留 | 通用实例地址修改，页面仅覆盖文章 | — | [presentation_router.go](../internal/module/presentation/inbound/http/presentation_router.go) |
| `POST /api/sites/appearance` | 保留 | 接受自定义外观 JSON，站点表单按皮肤应用 | — | [site_handle.go](../internal/module/project/inbound/http/site_handle.go) |
| `POST /api/sites/domains` | 退役 → `POST /admin/sites/domains/bind` | 域名绑定表单提供同一绑定操作，未见独立数据调用 | — | [site_admin_handle.go](../internal/module/project/inbound/http/site_admin_handle.go) |
| `POST /api/theme/copy` | 退役 → `POST /admin/themes/copy` | 主题复制表单调用相同复制服务，未见独立数据调用 | — | [project_router.go](../internal/module/project/inbound/http/project_router.go) |
| `POST /api/theme/import` | 退役 → `POST /admin/themes/import` | 主题导入表单和开放接口均可导入设置，开放接口同步迁移授权 | 代调 `POST /api/v1/themes/import` | [project_router.go](../internal/module/project/inbound/http/project_router.go) |
| `POST /api/theme/preset` | 退役 → `POST /admin/themes/preset` | 主题预设表单和开放接口均可应用预设，开放接口同步迁移授权 | 代调 `POST /api/v1/themes/preset` | [project_router.go](../internal/module/project/inbound/http/project_router.go) |

## 多个界面入口（36 项，退役 20，保留 16）

| 原请求 | 结论及新授权目标 | 依据 | 授权依赖 | 源码 |
|---|---|---|---|---|
| `GET /api/ai/session/events` | 保留 | 单独分页读取事件，详情和工作台导出分别复用此权限 | 附加 `GET /admin/ai/sessions/detail` | [ai_router.go](../internal/module/ai/inbound/http/ai_router.go) |
| `GET /api/content/list` | 保留 | 通用内容查询，文章和分类页面分别固定实体类型 | 代调 `GET /api/v1/article-categories`、`GET /api/v1/articles` | [content_router.go](../internal/module/content/inbound/http/content_router.go) |
| `GET /api/contenttemplate/list` | 退役 → `GET /admin/content-templates` | 模板列表与编辑入口共用列表权限，画布保存走独立写接口，未见独立数据调用 | — | [contenttemplate_router.go](../internal/module/contenttemplate/inbound/http/contenttemplate_router.go) |
| `GET /api/imbot/bot/list` | 退役 → `GET /admin/imbot/bots` | 机器人列表页同一查询，能力片段复用权限，未见独立数据调用 | — | [imbot_router.go](../internal/module/imbot/inbound/http/imbot_router.go) |
| `GET /api/inventory/purchase/get` | 退役 → `GET /admin/inventory/purchases/detail` | PurchaseDetailPage 已覆盖该业务，未发现独立 JSON 请求 | — | [purchases_handle.go](../internal/module/purchase/inbound/http/purchases_handle.go) |
| `GET /api/mail/automation/list` | 保留 | API 支持按状态筛选和指定每页条数，页面仅按页查询 | — | [mail_handle.go](../internal/module/mail/inbound/http/mail_handle.go) |
| `GET /api/mail/contact/list` | 退役 → `GET /admin/mail/contacts` | MailContactsPage 已覆盖该业务，未发现独立 JSON 请求 | — | [mail_contact_handle.go](../internal/module/mail/inbound/http/mail_contact_handle.go) |
| `GET /api/order/coupon/list` | 退役 → `GET /admin/coupons` | CouponsPage 已覆盖该业务，未发现独立 JSON 请求 | — | [coupon_handle.go](../internal/module/order/inbound/http/coupon_handle.go) |
| `GET /api/product/list` | 退役 → `GET /admin/products` | ProductsPage 已覆盖该业务，未发现独立 JSON 请求 | 代调 `GET /api/v1/products`<br>附加 `GET /admin/products/launch-publication` | [product_pages_handle.go](../internal/module/product/inbound/http/product_pages_handle.go) |
| `GET /api/sysconfig/get` | 保留 | 脱敏配置全集，系统设置各分组页面分别加载 | — | [sysconfig_router.go](../internal/module/sysconfig/inbound/http/sysconfig_router.go) |
| `GET /api/translations/list` | 退役 → `GET /admin/translations` | 翻译页与列表原共用处理器，编辑与进度等沿用读权限，未见独立数据调用 | 附加 `POST /api/translations/ai/role-preview` | [l10n_router.go](../internal/module/l10n/inbound/http/l10n_router.go) |
| `POST /api/content/delete` | 保留 | 通用内容删除，文章和分类页面分别提供单条及批量操作 | 代调 `DELETE /api/v1/articles/{id}` | [content_router.go](../internal/module/content/inbound/http/content_router.go) |
| `POST /api/content/update` | 保留 | 通用内容修改接口，界面为文章、分类等单独表单 | 代调 `PATCH /api/v1/articles/{id}`<br>附加 `POST /admin/articles/visual-body` | [content_router.go](../internal/module/content/inbound/http/content_router.go) |
| `POST /api/inventory/purchase/production` | 保留 | 支持 receivedAt 指定生产入库时间，表单只能取当前时间 | — | [purchase_router.go](../internal/module/purchase/inbound/http/purchase_router.go) |
| `POST /api/inventory/reason/create` | 退役 → `POST /admin/inventory/reason/create` | InventoryReasonCreate 已覆盖该业务，未发现独立 JSON 请求 | — | [inventory_reason_handle.go](../internal/module/inventory/inbound/http/inventory_reason_handle.go) |
| `POST /api/inventory/reason/delete` | 退役 → `POST /admin/inventory/reason/delete` | InventoryReasonDelete 已覆盖该业务，未发现独立 JSON 请求 | — | [inventory_reason_handle.go](../internal/module/inventory/inbound/http/inventory_reason_handle.go) |
| `POST /api/inventory/reason/update` | 退役 → `POST /admin/inventory/reason/update` | InventoryReasonUpdate 已覆盖该业务，未发现独立 JSON 请求 | — | [inventory_reason_handle.go](../internal/module/inventory/inbound/http/inventory_reason_handle.go) |
| `POST /api/inventory/source/create` | 保留 | 支持写入独立 metadata 并返回货源 ID，页面只接受业务配置 config | — | [purchase_router.go](../internal/module/purchase/inbound/http/purchase_router.go) |
| `POST /api/inventory/source/delete` | 退役 → `POST /admin/inventory/sources/delete` | SourceDelete 已覆盖该业务，未发现独立 JSON 请求 | — | [sources_handle.go](../internal/module/purchase/inbound/http/sources_handle.go) |
| `POST /api/inventory/source/update` | 保留 | 支持局部更新货源 metadata，页面未提供此字段 | — | [purchase_router.go](../internal/module/purchase/inbound/http/purchase_router.go) |
| `POST /api/inventory/stock/change` | 保留 | 库存变更支持 WeightedCost，表单不提供该字段，inventory_change_test.go 验证变更结果 | — | [inventory_handle.go](../internal/module/inventory/inbound/http/inventory_handle.go) |
| `POST /api/inventory/stock/ensure` | 保留 | EnsureStock 幂等补建库存，表单调用 CreateStock | — | [inventory_handle.go](../internal/module/inventory/inbound/http/inventory_handle.go) |
| `POST /api/inventory/warehouse/delete` | 退役 → `POST /admin/inventory/warehouse/delete` | InventoryWarehouseDelete 已覆盖该业务，未发现独立 JSON 请求 | — | [inventory_warehouse_handle.go](../internal/module/inventory/inbound/http/inventory_warehouse_handle.go) |
| `POST /api/mail/account/delete` | 退役 → `POST /admin/mail/account/delete` | MailAccountDelete 已覆盖该业务，未发现独立 JSON 请求 | — | [mail_account_handle.go](../internal/module/mail/inbound/http/mail_account_handle.go) |
| `POST /api/mail/account/save` | 退役 → `POST /admin/mail/account/save` | MailAccountSave 已覆盖该业务，未发现独立 JSON 请求 | — | [mail_account_handle.go](../internal/module/mail/inbound/http/mail_account_handle.go) |
| `POST /api/mail/automation/delete` | 退役 → `POST /admin/mail/automation/delete` | MailAutomationDelete 已覆盖该业务，未发现独立 JSON 请求 | — | [mail_automation_handle.go](../internal/module/mail/inbound/http/mail_automation_handle.go) |
| `POST /api/mail/campaign/delete` | 退役 → `POST /admin/mail/campaign/delete` | MailCampaignDelete 已覆盖该业务，未发现独立 JSON 请求 | — | [mail_campaign_handle.go](../internal/module/mail/inbound/http/mail_campaign_handle.go) |
| `POST /api/mail/campaign/start` | 保留 | 立即启动并返回覆盖人数 Total 和入队状态，排程表单只回执操作成功 | — | [mail_handle.go](../internal/module/mail/inbound/http/mail_handle.go) |
| `POST /api/mail/contact/import` | 保留 | 返回新增、更新、跳过和逐行错误数据，页面仅有成功回执 | — | [mail_handle.go](../internal/module/mail/inbound/http/mail_handle.go) |
| `POST /api/mail/contact/status` | 退役 → `POST /admin/mail/contact/status` | MailContactStatus 已覆盖该业务，未发现独立 JSON 请求 | — | [mail_contact_handle.go](../internal/module/mail/inbound/http/mail_contact_handle.go) |
| `POST /api/mail/segment/delete` | 退役 → `POST /admin/mail/segment/delete` | MailSegmentDelete 已覆盖该业务，未发现独立 JSON 请求 | — | [mail_segment_handle.go](../internal/module/mail/inbound/http/mail_segment_handle.go) |
| `POST /api/mail/segment/save` | 退役 → `POST /admin/mail/segment/save` | MailSegmentSave 已覆盖该业务，未发现独立 JSON 请求 | — | [mail_segment_handle.go](../internal/module/mail/inbound/http/mail_segment_handle.go) |
| `POST /api/mail/template/delete` | 退役 → `POST /admin/mail/template/delete` | MailTemplateDelete 已覆盖该业务，未发现独立 JSON 请求 | — | [mail_template_handle.go](../internal/module/mail/inbound/http/mail_template_handle.go) |
| `POST /api/presentation/preview` | 保留 | 通用实例预览，界面按商品等业务场景限定 | — | [presentation_router.go](../internal/module/presentation/inbound/http/presentation_router.go) |
| `POST /api/presentation/rebuild` | 保留 | 通用实例重建，页面按业务类型套用模板 | — | [presentation_router.go](../internal/module/presentation/inbound/http/presentation_router.go) |
| `POST /api/sites/create` | 保留 | 创建并返回新站点标识和详情，表单只刷新列表 | — | [site_handle.go](../internal/module/project/inbound/http/site_handle.go) |

## 动态路径（7 项，退役 6，保留 1）

| 原请求 | 结论及新授权目标 | 依据 | 授权依赖 | 源码 |
|---|---|---|---|---|
| `DELETE /api/sites/{id}` | 退役 → `POST /admin/sites/delete` | 草稿删除表单调用同一删除服务，未见独立数据调用 | — | [site_admin_handle.go](../internal/module/project/inbound/http/site_admin_handle.go) |
| `DELETE /api/sites/{id}/domains/{domain}` | 退役 → `POST /admin/sites/domains/unbind` | 解绑操作已有同一域名表单，未见独立数据调用 | — | [site_admin_handle.go](../internal/module/project/inbound/http/site_admin_handle.go) |
| `GET /api/sites/{id}` | 保留 | 按 ID 获取结构化站点详情，编辑和域名抽屉分别加载 | — | [site_handle.go](../internal/module/project/inbound/http/site_handle.go) |
| `POST /api/sites/{id}/activate` | 退役 → `POST /admin/sites/activate` | 激活表单和原接口同一服务，未见独立数据调用 | — | [site_admin_handle.go](../internal/module/project/inbound/http/site_admin_handle.go) |
| `POST /api/sites/{id}/default` | 退役 → `POST /admin/sites/default` | 默认站点表单和原接口同一服务，未见独立数据调用 | — | [site_admin_handle.go](../internal/module/project/inbound/http/site_admin_handle.go) |
| `POST /api/sites/{id}/disable` | 退役 → `POST /admin/sites/disable` | 停用表单和原接口同一服务，未见独立数据调用 | — | [site_admin_handle.go](../internal/module/project/inbound/http/site_admin_handle.go) |
| `POST /api/sites/{id}/domains/{domain}/verify` | 退役 → `POST /admin/sites/domains/verify` | 域名所有权校验表单提供同一操作，检查复用权限，未见独立数据调用 | — | [site_admin_handle.go](../internal/module/project/inbound/http/site_admin_handle.go) |

## 另有引用线索（30 项，退役 2，保留 28）

| 原请求 | 结论及新授权目标 | 依据 | 授权依赖 | 源码 |
|---|---|---|---|---|
| `GET /api/ai/provider/list` | 退役 → `GET /admin/ai/providers` | 模型供应商卡片已加载同一供应商列表，模型查找复用权限，未见独立数据调用 | — | [ai_router.go](../internal/module/ai/inbound/http/ai_router.go) |
| `GET /api/ai/session/list` | 退役 → `GET /admin/ai/sessions` | 会话页按同一所有者与筛选条件查询，概览与工作台复用权限，未见独立数据调用 | — | [ai_router.go](../internal/module/ai/inbound/http/ai_router.go) |
| `GET /api/analytics/summary` | 保留 | 按过滤参数获取统计汇总，流量等多个页面分别组装不同报告 | 代调 `GET /api/v1/analytics/summary` | [analytics_router.go](../internal/module/analytics/inbound/http/analytics_router.go) |
| `GET /api/block/list` | 保留 | 直接数据调用，见源码列 | 代调 `GET /api/v1/blocks` | [ipi_blocks.py](../scripts/wp-import/ipi_blocks.py) |
| `GET /api/customer/list` | 保留 | customer_pick.ts 按关键词检索顾客，读取 JSON 选项。保留附加权限校验 | 附加 `GET /admin/customers/membership/edit`、`POST /api/membership/assign/set`、`POST /api/membership/assign/unlock` | [customer_admin_handle.go](../internal/module/customer/inbound/http/customer_admin_handle.go) |
| `GET /api/livechat/settings` | 保留 | ai-fab.ts 直接读取客服开关 | — | [ai-fab.ts](../internal/templates/src/js/ui/ai-fab.ts) |
| `GET /api/media/list` | 保留 | 直接数据调用，见源码列 | 代调 `GET /api/v1/media`<br>附加 `POST /admin/media/optimization/cancel`、`POST /admin/media/optimization/pause`、`POST /admin/media/optimization/resume`、`POST /admin/media/optimization/start` | [media.ts](../internal/templates/src/js/editor-app/methods/media.ts) |
| `GET /api/navigation/list` | 保留 | 直接数据调用，见源码列 | 代调 `GET /api/v1/navigations` | [ipi_site.py](../scripts/wp-import/ipi_site.py) |
| `GET /api/page/detail` | 保留 | 直接数据调用，见源码列 | 代调 `GET /api/v1/pages/{id}` | [host.ts](../internal/templates/src/js/editor-app/host.ts) |
| `GET /api/page/list` | 保留 | 直接数据调用，见源码列 | 代调 `GET /api/v1/pages` | [host.ts](../internal/templates/src/js/editor-app/host.ts) |
| `GET /api/product/get` | 保留 | 返回商品详情，评级、模板或采购选项均为独立局部操作 | 代调 `GET /api/v1/products/{id}`、`POST /api/v1/products/draft-copy` | [product_handle.go](../internal/module/product/inbound/http/product_handle.go) |
| `GET /api/theme/list` | 保留 | 直接数据调用，见源码列 | — | [ipi_blocks.py](../scripts/wp-import/ipi_blocks.py) |
| `POST /api/ai/chat` | 保留 | 以表单输入新建会话，返回生成结果，续写已有会话走独立入口 | 代调 `GET /api/v1/overview`<br>附加 `GET /admin/products/launch-publication` | [ai_router.go](../internal/module/ai/inbound/http/ai_router.go) |
| `POST /api/content/create` | 保留 | 直接数据调用，见源码列 | 代调 `POST /api/v1/articles` | [article_import.py](../scripts/wp-import/article_import.py) |
| `POST /api/contenttemplate/create` | 保留 | 直接数据调用，见源码列 | — | [layout.html](../internal/templates/workbench/layout.html) |
| `POST /api/contenttemplate/update` | 保留 | 画布工作台保存模板的动态目标地址 | — | [canvas_handle.go](../internal/module/workbench/inbound/http/canvas_handle.go) |
| `POST /api/inventory/purchase/receipt` | 保留 | 支持 receivedAt 指定实际收货时间，表单只能取当前时间 | — | [purchase_router.go](../internal/module/purchase/inbound/http/purchase_router.go) |
| `POST /api/mail/template/save` | 保留 | template/index.ts 的 saveCanvasData 保存画布数据 | — | [mail_handle.go](../internal/module/mail/inbound/http/mail_handle.go) |
| `POST /api/media/upload` | 保留 | 直接数据调用，见源码列 | 代调 `POST /api/v1/media/upload` | [media_upload.html](../internal/templates/admin/media/media_upload.html) |
| `POST /api/order/create` | 保留 | CreateAPIOrder 与人工录单 CreateAdminOrder 的输入和执行场景不同 | — | [order_handle.go](../internal/module/order/inbound/http/order_handle.go) |
| `POST /api/page/create` | 保留 | 直接数据调用，见源码列 | 代调 `POST /api/v1/pages`<br>附加 `POST /admin/ai/workbench/replica` | [ipi_home.py](../scripts/wp-import/ipi_home.py) |
| `POST /api/page/delete` | 保留 | 直接数据调用，见源码列 | 代调 `DELETE /api/v1/pages/{id}` | [ipi_site.py](../scripts/wp-import/ipi_site.py) |
| `POST /api/page/draft/save` | 保留 | 直接数据调用，见源码列 | 代调 `PATCH /api/v1/pages/{id}`、`POST /api/v1/pages/selection-candidate`、`POST /api/v1/pages/validate-candidate`、`POST /api/v1/pages/{id}/nodes/delete`、`POST /api/v1/pages/{id}/nodes/insert`、`POST /api/v1/pages/{id}/nodes/move`、`POST /api/v1/pages/{id}/nodes/patch` | [detach_slot_refs.py](../scripts/wp-import/detach_slot_refs.py) |
| `POST /api/page/publish` | 保留 | 直接数据调用，见源码列 | 代调 `POST /api/v1/pages/{id}/publish` | [host.ts](../internal/templates/src/js/editor-app/host.ts) |
| `POST /api/presentation/create` | 保留 | 直接数据调用，见源码列 | — | [detail_build.py](../scripts/wp-import/detail_build.py) |
| `POST /api/project/create` | 保留 | 直接数据调用，见源码列 | — | [ipi_site.py](../scripts/wp-import/ipi_site.py) |
| `POST /api/project/update` | 保留 | 直接数据调用，见源码列 | — | [ipi_fonts.py](../scripts/wp-import/ipi_fonts.py) |
| `POST /api/theme/create` | 保留 | 直接数据调用，见源码列 | — | [ipi_site.py](../scripts/wp-import/ipi_site.py) |
| `POST /api/theme/delete` | 保留 | 直接数据调用，见源码列 | — | [ipi_site.py](../scripts/wp-import/ipi_site.py) |
| `POST /api/theme/update` | 保留 | 直接数据调用，见源码列 | 代调 `POST /api/v1/themes/update` | [ipi_blocks.py](../scripts/wp-import/ipi_blocks.py) |

## 代调依赖（13 项，退役 5，保留 8）

| 原请求 | 结论及新授权目标 | 依据 | 授权依赖 | 源码 |
|---|---|---|---|---|
| `GET /api/inventory/purchase/list` | 退役 → `GET /admin/inventory/purchases` | PurchasesPage 已覆盖该业务，未发现独立 JSON 请求 | 代调 `GET /api/v1/purchase`、`POST /api/v1/purchase/drafts/remark` | [purchases_handle.go](../internal/module/purchase/inbound/http/purchases_handle.go) |
| `GET /api/inventory/source/list` | 保留 | 按关联方过滤及严格校验，inventory_source_test.go 验证 JSON 语义 | 代调 `GET /api/v1/purchase/sources`、`POST /api/v1/purchase/drafts` | [purchase_router.go](../internal/module/purchase/inbound/http/purchase_router.go) |
| `GET /api/inventory/stock/list` | 保留 | 按变体与外部 SKU 精确查询原始库存，页面查询的是仓库 SKU 聚合行 | 代调 `GET /api/v1/inventory/stocks`、`POST /api/v1/inventory/transfers` | [inventory_handle.go](../internal/module/inventory/inbound/http/inventory_handle.go) |
| `GET /api/inventory/warehouse/list` | 退役 → `GET /admin/inventory/warehouses` | InventoryWarehousesPage 已覆盖该业务，未发现独立 JSON 请求 | 代调 `GET /api/v1/inventory/warehouses`、`POST /api/v1/inventory/transfers`、`POST /api/v1/inventory/warehouses/rename`、`POST /api/v1/purchase/drafts` | [inventory_warehouse_handle.go](../internal/module/inventory/inbound/http/inventory_warehouse_handle.go) |
| `GET /api/mail/account/list` | 保留 | 按 purpose 过滤完整发信账号集合，后台按页读取全部用途 | 代调 `GET /api/v1/mail/options`、`POST /api/v1/mail/drafts` | [mail_handle.go](../internal/module/mail/inbound/http/mail_handle.go) |
| `GET /api/mail/campaign/list` | 退役 → `GET /admin/mail/campaigns` | MailCampaignsPage 已覆盖该业务，未发现独立 JSON 请求 | 代调 `GET /api/v1/mail/campaigns`、`POST /api/v1/mail/drafts/subject` | [mail_campaign_handle.go](../internal/module/mail/inbound/http/mail_campaign_handle.go) |
| `GET /api/mail/segment/list` | 退役 → `GET /admin/mail/segments` | MailSegmentsPage 已覆盖该业务，未发现独立 JSON 请求 | 代调 `GET /api/v1/mail/options`、`POST /api/v1/mail/drafts` | [mail_segment_handle.go](../internal/module/mail/inbound/http/mail_segment_handle.go) |
| `GET /api/mail/template/list` | 退役 → `GET /admin/mail/templates` | MailTemplatesPage 已覆盖该业务，未发现独立 JSON 请求 | 代调 `GET /api/v1/mail/options`、`POST /api/v1/mail/drafts` | [mail_template_handle.go](../internal/module/mail/inbound/http/mail_template_handle.go) |
| `POST /api/inventory/purchase/create` | 保留 | 可指定采购单号、预计到货时间与元数据，表单未提供这些字段 | 代调 `POST /api/v1/purchase/drafts` | [purchase_router.go](../internal/module/purchase/inbound/http/purchase_router.go) |
| `POST /api/inventory/purchase/update` | 保留 | 支持局部更新预计到货时间和元数据，表单要求整批替换明细 | 代调 `POST /api/v1/purchase/drafts/remark` | [purchase_router.go](../internal/module/purchase/inbound/http/purchase_router.go) |
| `POST /api/inventory/warehouse/create` | 保留 | multi_storefront_fresh_install_e2e_test.go 读取建仓回执并继续配置商品 | 代调 `POST /api/v1/inventory/warehouses` | [inventory_handle.go](../internal/module/inventory/inbound/http/inventory_handle.go) |
| `POST /api/inventory/warehouse/update` | 保留 | 支持局部更新仓库 metadata，页面未提供此字段 | 代调 `POST /api/v1/inventory/warehouses/rename` | [inventory_handle.go](../internal/module/inventory/inbound/http/inventory_handle.go) |
| `POST /api/mail/campaign/save` | 保留 | 支持配置发送时使用的 Variables，表单只维护活动基本字段 | 代调 `POST /api/v1/mail/drafts`、`POST /api/v1/mail/drafts/subject` | [mail_handle.go](../internal/module/mail/inbound/http/mail_handle.go) |
