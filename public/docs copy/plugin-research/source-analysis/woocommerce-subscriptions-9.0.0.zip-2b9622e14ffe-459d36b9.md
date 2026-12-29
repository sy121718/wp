# 插件/woocommerce-subscriptions-9.0.0.zip

本文件由只读静态解析器生成。特征是定位依据，不能替代业务语义、隔离、并发或运行时验证。

- 实际解析输入 SHA-256：`2b9622e14ffeb876d405d8d81ecb2f79413995f7dad0b4dc37769326327005db`
- 原始资料整包 SHA-256：`2b9622e14ffeb876d405d8d81ecb2f79413995f7dad0b4dc37769326327005db`
- 输入来源核验：`original`
- 分类：zip
- 业务域（文件名初筛，需专项按源码核实）：`commerce`
- 临时展开目录：`/tmp/gowp-plugin-research/sources/woocommerce-subscriptions-9.0.0.zip-2b9622e14ffe`
- 逐文件证据：`/tmp/gowp-plugin-research/evidence/woocommerce-subscriptions-9.0.0.zip-2b9622e14ffe.jsonl`
- 解析状态：解析完成

## 覆盖

本级 732 个文件，8,832,081 字节；文本 709 个，7,502,112 字节，183,150 行；二进制 23 个。嵌套归档单独登记，不把二进制字节称为源码。

## 实际插件入口

- `woocommerce-subscriptions/woocommerce-subscriptions.php`：WooCommerce Subscriptions；版本 `9.0.0`

## 业务特征及定位

下列次数是源码文本匹配次数，包含测试、翻译或第三方依赖，不能作为已实现功能计数。

- `subscription_membership`：42638 次；定位：`woocommerce-subscriptions/assets/css/about.css`、`woocommerce-subscriptions/assets/css/admin-empty-state.css`、`woocommerce-subscriptions/assets/css/admin.css`、`woocommerce-subscriptions/assets/css/dashboard.css`、`woocommerce-subscriptions/assets/css/gifting/shortcode-checkout.css`
- `payment`：620 次；定位：`woocommerce-subscriptions/assets/js/admin/payment-method-restrictions.js`、`woocommerce-subscriptions/assets/js/frontend/view-subscription.js`、`woocommerce-subscriptions/changelog.txt`、`woocommerce-subscriptions/includes/api/class-wc-rest-subscription-system-status-manager.php`、`woocommerce-subscriptions/includes/api/class-wc-rest-subscriptions-controller.php`
- `bundles_options`：244 次；定位：`woocommerce-subscriptions/assets/css/admin.css`、`woocommerce-subscriptions/assets/js/admin/admin.js`、`woocommerce-subscriptions/assets/js/gifting/wcs-gifting.js`、`woocommerce-subscriptions/build/apfs-frontend.js`、`woocommerce-subscriptions/changelog.txt`
- `seo`：111 次；定位：`woocommerce-subscriptions/changelog.txt`、`woocommerce-subscriptions/includes/apfs/admin/class-wcs-att-rest-plans-controller.php`、`woocommerce-subscriptions/includes/apfs/admin/class-wcs-att-rest-product-plans-controller.php`、`woocommerce-subscriptions/includes/apfs/integrations/class-wcs-att-integration-pb-cp.php`、`woocommerce-subscriptions/includes/api/v2/class-wc-rest-subscriptions-v2-controller.php`
- `shipping_tracking`：38 次；定位：`woocommerce-subscriptions/changelog.txt`、`woocommerce-subscriptions/includes/core/class-wc-subscriptions-cart.php`、`woocommerce-subscriptions/includes/core/class-wc-subscriptions-extend-store-endpoint.php`、`woocommerce-subscriptions/includes/core/class-wc-subscriptions-order.php`、`woocommerce-subscriptions/includes/core/wcs-cart-functions.php`
- `security`：31 次；定位：`woocommerce-subscriptions/src/Internal/Queue_Management/External_Trigger_Endpoint.php`、`woocommerce-subscriptions/src/Internal/Queue_Management/External_Trigger_Settings.php`、`woocommerce-subscriptions/src/Internal/Queue_Management/README.md`
- `performance_media`：11 次；定位：`woocommerce-subscriptions/build/admin.js`、`woocommerce-subscriptions/includes/admin/class-wcs-admin-assets.php`、`woocommerce-subscriptions/includes/apfs/admin/class-wcs-att-admin.php`、`woocommerce-subscriptions/includes/apfs/class-wcs-att-display.php`
- `builder`：8 次；定位：`woocommerce-subscriptions/assets/css/health-check-admin.css`、`woocommerce-subscriptions/build/apfs-frontend-rtl.css`、`woocommerce-subscriptions/build/apfs-frontend.css`、`woocommerce-subscriptions/includes/core/class-wc-subscriptions-extend-store-endpoint.php`
- `discount_pricing`：6 次；定位：`woocommerce-subscriptions/changelog.txt`、`woocommerce-subscriptions/includes/core/class-wc-subscriptions-product.php`、`woocommerce-subscriptions/includes/core/class-wcs-cart-renewal.php`、`woocommerce-subscriptions/includes/core/class-wcs-cart-resubscribe.php`
- `forms_leads_chat`：4 次；定位：`woocommerce-subscriptions/changelog.txt`、`woocommerce-subscriptions/includes/apfs/admin/class-wcs-att-admin.php`、`woocommerce-subscriptions/includes/core/class-wc-subscriptions-product.php`、`woocommerce-subscriptions/vendor/automattic/jetpack-constants/SECURITY.md`
- `gift_credit_rewards`：2 次；定位：`woocommerce-subscriptions/changelog.txt`

## 接口与持久化索引

- `hooks`：1397 个不同字面量/标识符；示例 `__experimental_woocommerce_blocks_payment_gateway_features_list`、`action_scheduler_after_execute`、`action_scheduler_after_process_queue`、`action_scheduler_before_process_queue`、`action_scheduler_begin_execute`、`action_scheduler_failed_action`、`action_scheduler_failed_execution`、`action_scheduler_init`、`action_scheduler_pastdue_actions_seconds`、`action_scheduler_queue_runner_batch_size`、`action_scheduler_run_queue`、`action_scheduler_unexpected_shutdown`、`activated_subscription`、`add_meta_boxes`、`add_option_`、`add_post_metadata`、`added_post_meta`、`addons_add_to_cart_url`、`admin_enqueue_scripts`、`admin_footer`
- `routes`：2 个不同字面量/标识符；示例 `shop_subscription`、`subscriptions`
- `classes`：591 个不同字面量/标识符；示例 `API`、`Abilities_Registrar`、`Abstract_WCS_Ability`、`AglInstaller`、`AjaxController`、`AkauntingInstaller`、`AnnotateCmsInstaller`、`AsgardInstaller`、`AttogramInstaller`、`Auto_Enable`、`Background_Processing`、`BaseInstaller`、`BitrixInstaller`、`BonefishInstaller`、`Bootstrap`、`BotbleInstaller`、`BulkActions`、`CakePHPInstaller`、`CandidateStore`、`CandidatesListTable`
- `functions`：3834 个不同字面量/标识符；示例 `Ae`、`Ai`、`As`、`At`、`AxisLabel`、`Be`、`Bi`、`Br`、`Bs`、`Bt`、`CanvasAxisLabel`、`Ce`、`Cn`、`Cr`、`CssTransformAxisLabel`、`Ct`、`De`、`Di`、`Dn`、`Ds`
- `options`：99 个不同字面量/标识符；示例 `active_plugins`、`admin_email`、`always_send`、`apfs_version`、`api_password`、`api_signature`、`api_username`、`blog_charset`、`blogname`、`date_format`、`enabled`、`enabled_for_subscriptions`、`gmt_offset`、`heading`、`html_type`、`identity_token`、`invoice_prefix`、`page_on_front`、`posts_per_page`、`receiver_email`
- `tables`：2 个不同字面量/标识符；示例 `migration`、`statement`

完整列表与每个标识符所属文件在逐文件 JSONL 证据中；不记录选项值、SQL 业务行或支付配置。

## 说明与补丁入口

- `woocommerce-subscriptions/changelog.txt`
- `woocommerce-subscriptions/includes/deprecated/README.md`
- `woocommerce-subscriptions/languages/README.md`
- `woocommerce-subscriptions/readme.txt`
- `woocommerce-subscriptions/src/Internal/Queue_Management/README.md`
- `woocommerce-subscriptions/src/Internal/README.md`
- `woocommerce-subscriptions/vendor/automattic/jetpack-constants/CHANGELOG.md`
- `woocommerce-subscriptions/vendor/automattic/jetpack-constants/LICENSE.txt`
- `woocommerce-subscriptions/vendor/automattic/jetpack-constants/README.md`
- `woocommerce-subscriptions/vendor/automattic/jetpack-constants/SECURITY.md`
- `woocommerce-subscriptions/vendor/composer/LICENSE`
- `woocommerce-subscriptions/vendor/composer/installers/LICENSE`

## 异常与限制

归档展开与文件读取未报告异常。静态规则不解析动态生成的名称，不执行运行时分支，也不判断许可证或支付商户配置是否可用。

## 迁入判定

以 go_wp 现有消费者和实际调用链为准。电商、流量与构建器的人工语义分析分别见同目录专项报告；本文件只证明资料已被展开、校验并静态扫描。
