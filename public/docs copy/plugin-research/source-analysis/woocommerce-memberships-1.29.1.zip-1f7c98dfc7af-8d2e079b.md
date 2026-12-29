# 插件/woocommerce-memberships-1.29.1.zip

本文件由只读静态解析器生成。特征是定位依据，不能替代业务语义、隔离、并发或运行时验证。

- 实际解析输入 SHA-256：`1f7c98dfc7af0252b50dc9184aee6c24e7b96434b22a66d151dbf073819d995c`
- 原始资料整包 SHA-256：`1f7c98dfc7af0252b50dc9184aee6c24e7b96434b22a66d151dbf073819d995c`
- 输入来源核验：`original`
- 分类：zip
- 业务域（文件名初筛，需专项按源码核实）：`commerce`
- 临时展开目录：`/tmp/gowp-plugin-research/sources/woocommerce-memberships-1.29.1.zip-1f7c98dfc7af`
- 逐文件证据：`/tmp/gowp-plugin-research/evidence/woocommerce-memberships-1.29.1.zip-1f7c98dfc7af.jsonl`
- 解析状态：解析完成

## 覆盖

本级 667 个文件，11,326,021 字节；文本 608 个，9,397,747 字节，231,405 行；二进制 59 个。嵌套归档单独登记，不把二进制字节称为源码。

## 实际插件入口

- `woocommerce-memberships/lib/prospress/action-scheduler/action-scheduler.php`：Action Scheduler；版本 `3.0.0-RC-4`
- `woocommerce-memberships/vendor/woocommerce/action-scheduler/action-scheduler.php`：Action Scheduler；版本 `2.2.5`
- `woocommerce-memberships/woocommerce-memberships.php`：WooCommerce Memberships；版本 `1.29.1`

## 业务特征及定位

下列次数是源码文本匹配次数，包含测试、翻译或第三方依赖，不能作为已实现功能计数。

- `subscription_membership`：30068 次；定位：`woocommerce-memberships/assets/css/admin/wc-memberships-admin.min.css`、`woocommerce-memberships/assets/css/admin/wc-memberships-profile-fields.min.css`、`woocommerce-memberships/assets/css/admin/wc-memberships-setup-wizard.min.css`、`woocommerce-memberships/assets/css/admin/wc-memberships-user-memberships.min.css`、`woocommerce-memberships/assets/css/blocks/wc-memberships-blocks-editor.min.css`
- `payment`：29724 次；定位：`woocommerce-memberships/vendor/composer/autoload_classmap.php`、`woocommerce-memberships/vendor/composer/autoload_static.php`、`woocommerce-memberships/vendor/composer/installed.json`、`woocommerce-memberships/vendor/skyverge/wc-plugin-framework/woocommerce/Blocks/Block_Integration.php`、`woocommerce-memberships/vendor/skyverge/wc-plugin-framework/woocommerce/Blocks/Blocks_Handler.php`
- `discount_pricing`：426 次；定位：`woocommerce-memberships/assets/css/admin/wc-memberships-admin.min.css`、`woocommerce-memberships/assets/css/admin/wc-memberships-setup-wizard.min.css`、`woocommerce-memberships/assets/js/admin/wc-memberships-plans.min.js`、`woocommerce-memberships/changelog.txt`、`woocommerce-memberships/src/Admin/class-wc-memberships-admin-membership-plan-rules.php`
- `builder`：174 次；定位：`woocommerce-memberships/assets/js/blocks/wc-memberships-blocks.min.js`、`woocommerce-memberships/changelog.txt`、`woocommerce-memberships/class-wc-memberships.php`、`woocommerce-memberships/src/Admin/meta-boxes/class-wc-memberships-meta-box-post-memberships-data.php`、`woocommerce-memberships/src/Blocks/Block.php`
- `seo`：8 次；定位：`woocommerce-memberships/lib/prospress/action-scheduler/classes/data-stores/ActionScheduler_HybridStore.php`、`woocommerce-memberships/src/API/Controller/Membership_Plans.php`、`woocommerce-memberships/src/API/Controller/User_Memberships.php`、`woocommerce-memberships/src/Rules/Adapters/AccessScheduleNormalizer.php`、`woocommerce-memberships/vendor/skyverge/wc-plugin-framework/woocommerce/Abilities/Rest/AbilityRestRegistrar.php`
- `forms_leads_chat`：6 次；定位：`woocommerce-memberships/assets/js/admin/wc-memberships-profile-fields.js`、`woocommerce-memberships/src/Admin/Profile_Fields/Edit_Screen.php`、`woocommerce-memberships/src/Admin/class-wc-memberships-admin-user-memberships.php`、`woocommerce-memberships/vendor/skyverge/wc-plugin-framework/woocommerce/payment-gateway/class-sv-wc-payment-gateway-hosted.php`
- `bundles_options`：4 次；定位：`woocommerce-memberships/changelog.txt`、`woocommerce-memberships/src/class-wc-memberships-member-discounts.php`、`woocommerce-memberships/src/functions/wc-memberships-functions-member-discounts.php`
- `shipping_tracking`：4 次；定位：`woocommerce-memberships/lib/prospress/action-scheduler/license.txt`、`woocommerce-memberships/vendor/skyverge/wc-plugin-framework/woocommerce/payment-gateway/External_Checkout/Google_Pay/Google_Pay.php`、`woocommerce-memberships/vendor/skyverge/wc-plugin-framework/woocommerce/payment-gateway/External_Checkout/apple-pay/class-sv-wc-payment-gateway-apple-pay.php`、`woocommerce-memberships/vendor/woocommerce/action-scheduler/license.txt`

## 接口与持久化索引

- `hooks`：864 个不同字面量/标识符；示例 `action_scheduler/created_table`、`action_scheduler/migrate_action_dry_run`、`action_scheduler/migrate_action_failed`、`action_scheduler/migrate_action_incomplete`、`action_scheduler/migrated_action`、`action_scheduler/migration_batch_complete`、`action_scheduler/migration_batch_size`、`action_scheduler/migration_batch_starting`、`action_scheduler/migration_complete`、`action_scheduler/migration_config`、`action_scheduler/migration_interval`、`action_scheduler/no_action_to_migrate`、`action_scheduler/progress_tick`、`action_scheduler_admin_notice_html`、`action_scheduler_admin_view_class`、`action_scheduler_after_execute`、`action_scheduler_after_process_queue`、`action_scheduler_allow_async_request_runner`、`action_scheduler_async_request_sleep_seconds`、`action_scheduler_before_execute`
- `routes`：2 个不同字面量/标识符；示例 `wc_membership_plan`、`wc_user_membership`
- `classes`：442 个不同字面量/标识符；示例 `AJAX`、`API`、`AbilitiesHandler`、`AbilitiesProviderContract`、`Ability`、`AbilityAnnotations`、`AbilityCategory`、`AbilityRestRegistrar`、`AbstractAbilitiesProvider`、`Abstract_Cacheable_API_Base`、`Abstract_Hosted_Payment_Handler`、`Abstract_Payment_Handler`、`Abstract_Settings`、`AccessScheduleNormalizer`、`AccessScheduleValidator`、`ActionMigrator`、`ActionScheduler`、`ActionScheduler_Abstract_ListTable`、`ActionScheduler_Abstract_QueueRunner`、`ActionScheduler_Abstract_QueueRunner_Deprecated`
- `functions`：3121 个不同字面量/标识符；示例 `Et`、`Gt`、`Ie`、`It`、`Ln`、`Lt`、`Me`、`Nt`、`Ot`、`Ue`、`We`、`Xe`、`Ye`、`Yn`、`__call`、`__clone`、`__construct`、`__get`、`__sleep`、`__toString`
- `options`：78 个不同字面量/标识符；示例 `action_scheduler_migration_status`、`active_plugins`、`allowed_membership_plans`、`charge_virtual`、`cron`、`date_format`、`default_role`、`disallowed_membership_plans`、`enable_paid_capture`、`enable_partial_capture`、`gmt_offset`、`min_amount`、`page_on_front`、`permalink_structure`、`posts_per_page`、`show_on_front`、`sv_wc_apple_pay_cert_path`、`sv_wc_apple_pay_merchant_id`、`sv_wc_{$this->id}_button_style`、`sv_wc_{$this->id}_display_locations`
- `tables`：2 个不同字面量/标识符；示例 `array`、`statement`

完整列表与每个标识符所属文件在逐文件 JSONL 证据中；不记录选项值、SQL 业务行或支付配置。

## 说明与补丁入口

- `woocommerce-memberships/changelog.txt`
- `woocommerce-memberships/lib/prospress/action-scheduler/README.md`
- `woocommerce-memberships/lib/prospress/action-scheduler/lib/cron-expression/LICENSE`
- `woocommerce-memberships/lib/prospress/action-scheduler/lib/cron-expression/README.md`
- `woocommerce-memberships/lib/prospress/action-scheduler/license.txt`
- `woocommerce-memberships/lib/prospress/action-scheduler/readme.txt`
- `woocommerce-memberships/readme.txt`
- `woocommerce-memberships/vendor/composer/LICENSE`
- `woocommerce-memberships/vendor/skyverge/wc-plugin-framework/woocommerce/changelog.txt`
- `woocommerce-memberships/vendor/skyverge/wc-plugin-framework/woocommerce/payment-gateway/assets/images/license.txt`
- `woocommerce-memberships/vendor/woocommerce/action-scheduler/README.md`
- `woocommerce-memberships/vendor/woocommerce/action-scheduler/lib/cron-expression/LICENSE`
- `woocommerce-memberships/vendor/woocommerce/action-scheduler/lib/cron-expression/README.md`
- `woocommerce-memberships/vendor/woocommerce/action-scheduler/license.txt`

## 异常与限制

归档展开与文件读取未报告异常。静态规则不解析动态生成的名称，不执行运行时分支，也不判断许可证或支付商户配置是否可用。

## 迁入判定

以 go_wp 现有消费者和实际调用链为准。电商、流量与构建器的人工语义分析分别见同目录专项报告；本文件只证明资料已被展开、校验并静态扫描。
