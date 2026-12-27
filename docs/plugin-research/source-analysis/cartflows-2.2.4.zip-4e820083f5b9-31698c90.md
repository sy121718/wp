# 插件/cartflows-pro2.2.3.zip!cartflows-2.2.4.zip

本文件由只读静态解析器生成。特征是定位依据，不能替代业务语义、隔离、并发或运行时验证。

- 实际解析输入 SHA-256：`4e820083f5b97a1ae0ad335540f7ca2a428c944faebd41ca35ec7c79ffca5f82`
- 原始资料整包 SHA-256：`4e820083f5b97a1ae0ad335540f7ca2a428c944faebd41ca35ec7c79ffca5f82`
- 输入来源核验：`original`
- 分类：zip
- 业务域（文件名初筛，需专项按源码核实）：`commerce`
- 临时展开目录：`/tmp/gowp-plugin-research/sources/cartflows-2.2.4.zip-4e820083f5b9`
- 逐文件证据：`/tmp/gowp-plugin-research/evidence/cartflows-2.2.4.zip-4e820083f5b9.jsonl`
- 解析状态：解析完成

## 覆盖

本级 838 个文件，29,274,910 字节；文本 779 个，24,759,258 字节，277,737 行；二进制 59 个。嵌套归档单独登记，不把二进制字节称为源码。

## 实际插件入口

- `cartflows/cartflows.php`：CartFlows；版本 `2.2.4`
- `cartflows/libraries/action-scheduler/action-scheduler.php`：Action Scheduler；版本 `3.6.4`
- `cartflows/libraries/nps-survey/nps-survey.php`：NPS Survey；版本 `1.0.12`

## 业务特征及定位

下列次数是源码文本匹配次数，包含测试、翻译或第三方依赖，不能作为已实现功能计数。

- `builder`：6599 次；定位：`cartflows/.abilities-audit/discovery.md`、`cartflows/.abilities-audit/modules/admin-settings/mining.md`、`cartflows/.abilities-audit/modules/landing/mining.md`、`cartflows/.claude/skills/cartflows-dev-skill-reference.md`、`cartflows/CLAUDE.md`
- `affiliate_funnel`：3000 次；定位：`cartflows/.claude/skills/cartflows-dev-skill-reference.md`、`cartflows/CLAUDE.md`、`cartflows/abilities/class-cartflows-ability-config.php`、`cartflows/abilities/class-cartflows-ability-runtime.php`、`cartflows/admin-core/ajax/importer.php`
- `bundles_options`：254 次；定位：`cartflows/.claude/skills/cartflows-dev-skill-reference.md`、`cartflows/admin-core/assets/build/editor-app.js`、`cartflows/admin-core/assets/build/settings-app.js`、`cartflows/assets/css/checkout-template-rtl.css`、`cartflows/assets/css/checkout-template.css`
- `cart_recovery`：146 次；定位：`cartflows/admin-core/ajax/importer.php`、`cartflows/admin-core/api/learn.php`、`cartflows/admin-core/assets/build/settings-app.js`、`cartflows/admin-core/inc/admin-menu.php`、`cartflows/languages/cartflows-de_DE-a16b96e830c4f45adef92677e88b7c0b.json`
- `payment`：92 次；定位：`cartflows/admin/assets/css/notices-rtl.css`、`cartflows/admin/assets/css/notices.css`、`cartflows/admin-core/api/learn.php`、`cartflows/admin-core/assets/build/editor-app.js`、`cartflows/admin-core/assets/build/settings-app.js`
- `subscription_membership`：85 次；定位：`cartflows/admin-core/ajax/meta-data.php`、`cartflows/admin-core/assets/build/editor-app.js`、`cartflows/admin-core/assets/build/settings-app.js`、`cartflows/admin-core/assets/importer-data/cartflows-elementor-flows-and-steps-1.json`、`cartflows/admin-core/inc/global-settings.php`
- `security`：48 次；定位：`cartflows/admin-core/ajax/importer.php`、`cartflows/admin-core/inc/admin-helper.php`、`cartflows/changelog.txt`、`cartflows/classes/importer/batch-process/class-cartflows-batch-process.php`、`cartflows/wizard/ajax/wizard.php`
- `performance_media`：36 次；定位：`cartflows/.claude/skills/cartflows-dev-skill-reference.md`、`cartflows/CLAUDE.md`、`cartflows/admin-core/assets/build/editor-app.js`、`cartflows/admin-core/assets/build/settings-app.js`、`cartflows/assets/js/checkout-template.js`
- `forms_leads_chat`：27 次；定位：`cartflows/.claude/skills/cartflows-dev-skill-reference.md`、`cartflows/admin-core/assets/build/settings-app.js`、`cartflows/docs/wiki/Database-Schema.md`、`cartflows/docs/wiki/Editor-App.md`、`cartflows/docs/wiki/Feature-Modules.md`
- `seo`：8 次；定位：`cartflows/.abilities-audit/modules/checkout/expert-review.md`、`cartflows/libraries/action-scheduler/classes/data-stores/ActionScheduler_HybridStore.php`、`cartflows/modules/flow/classes/class-cartflows-step-post-type.php`、`cartflows/modules/gutenberg/dist/blocks.build.js`、`cartflows/modules/gutenberg/src/controls/spectra-icons-v6.php`
- `shipping_tracking`：3 次；定位：`cartflows/classes/logger/class-cartflows-log-handler-interface.php`、`cartflows/classes/logger/class-cartflows-logger-interface.php`、`cartflows/libraries/action-scheduler/license.txt`
- `discount_pricing`：2 次；定位：`cartflows/readme.txt`

## 接口与持久化索引

- `hooks`：670 个不同字面量/标识符；示例 `action_scheduler/created_table`、`action_scheduler/migrate_action_dry_run`、`action_scheduler/migrate_action_failed`、`action_scheduler/migrate_action_incomplete`、`action_scheduler/migrated_action`、`action_scheduler/migration_batch_complete`、`action_scheduler/migration_batch_size`、`action_scheduler/migration_batch_starting`、`action_scheduler/migration_complete`、`action_scheduler/migration_config`、`action_scheduler/migration_interval`、`action_scheduler/no_action_to_migrate`、`action_scheduler/progress_tick`、`action_scheduler_admin_notice_html`、`action_scheduler_admin_view_class`、`action_scheduler_after_execute`、`action_scheduler_after_process_queue`、`action_scheduler_allow_async_request_runner`、`action_scheduler_async_request_sleep_seconds`、`action_scheduler_before_execute`
- `routes`：10 个不同字面量/标识符；示例 `cartflows/v1`、`cartflows_checkout`、`cartflows_optin`、`cartflows_order_details`、`cartflows_product_add_to_cart`、`cartflows_product_title`、`wcfb/checkout-form`、`wcfb/next-step-button`、`wcfb/optin-form`、`wcfb/order-detail-form`
- `classes`：369 个不同字面量/标识符；示例 `AD`、`ASTCustomizer`、`AbSteps`、`ActionMigrator`、`ActionScheduler`、`ActionScheduler_Abstract_ListTable`、`ActionScheduler_Abstract_QueueRunner`、`ActionScheduler_Abstract_QueueRunner_Deprecated`、`ActionScheduler_Abstract_RecurringSchedule`、`ActionScheduler_Abstract_Schedule`、`ActionScheduler_Abstract_Schema`、`ActionScheduler_Action`、`ActionScheduler_ActionClaim`、`ActionScheduler_ActionFactory`、`ActionScheduler_AdminView`、`ActionScheduler_AdminView_Deprecated`、`ActionScheduler_AsyncRequest_QueueRunner`、`ActionScheduler_CanceledAction`、`ActionScheduler_CanceledSchedule`、`ActionScheduler_Compatibility`
- `functions`：2425 个不同字面量/标识符；示例 `AE`、`AN`、`A_`、`Ab`、`Ac`、`Ae`、`Ai`、`Ao`、`Ar`、`As`、`At`、`Ax`、`Az`、`BA`、`BE`、`BI`、`Ba`、`Bb`、`Be`、`Bi`
- `options`：65 个不同字面量/标识符；示例 `_cartflows_common`、`_cartflows_global_scripts`、`_cartflows_old_global_checkout`、`_cartflows_old_global_checkout	`、`_cartflows_store_checkout`、`_cartflows_wizard_store_checkout_set`、`admin_email`、`allowed_astra_notices`、`bsf_product_referers`、`cartflows-assets-version`、`cartflows-legacy-admin`、`cartflows-legacy-meta-show-design-options`、`cartflows-old-ui-user`、`cartflows-version`、`cartflows_abilities_api_edit`、`cartflows_abilities_api_write`、`cartflows_delete_plugin_data`、`cartflows_docs_data`、`cartflows_funnel_creation_method`、`cartflows_has_old_custom_scripts`
- `tables`：1 个不同字面量/标识符；示例 `statement`

完整列表与每个标识符所属文件在逐文件 JSONL 证据中；不记录选项值、SQL 业务行或支付配置。

## 说明与补丁入口

- `cartflows/.abilities-audit/discovery.md`
- `cartflows/.abilities-audit/master-tracking.md`
- `cartflows/.abilities-audit/modules/admin-settings/expert-review.md`
- `cartflows/.abilities-audit/modules/admin-settings/implementation.md`
- `cartflows/.abilities-audit/modules/admin-settings/mining.md`
- `cartflows/.abilities-audit/modules/admin-settings/selections.md`
- `cartflows/.abilities-audit/modules/checkout/expert-review.md`
- `cartflows/.abilities-audit/modules/checkout/implementation.md`
- `cartflows/.abilities-audit/modules/checkout/mining.md`
- `cartflows/.abilities-audit/modules/checkout/selections.md`
- `cartflows/.abilities-audit/modules/email-report/expert-review.md`
- `cartflows/.abilities-audit/modules/email-report/implementation.md`
- `cartflows/.abilities-audit/modules/email-report/mining.md`
- `cartflows/.abilities-audit/modules/email-report/selections.md`
- `cartflows/.abilities-audit/modules/flow/expert-review.md`
- `cartflows/.abilities-audit/modules/flow/mining.md`
- `cartflows/.abilities-audit/modules/flow/selections.md`
- `cartflows/.abilities-audit/modules/landing/expert-review.md`
- `cartflows/.abilities-audit/modules/landing/implementation.md`
- `cartflows/.abilities-audit/modules/landing/mining.md`
- `cartflows/.abilities-audit/modules/landing/selections.md`
- `cartflows/.abilities-audit/modules/optin/expert-review.md`
- `cartflows/.abilities-audit/modules/optin/implementation.md`
- `cartflows/.abilities-audit/modules/optin/mining.md`
- `cartflows/.abilities-audit/modules/optin/selections.md`
- `cartflows/.abilities-audit/modules/thankyou/expert-review.md`
- `cartflows/.abilities-audit/modules/thankyou/implementation.md`
- `cartflows/.abilities-audit/modules/thankyou/mining.md`
- `cartflows/.abilities-audit/modules/thankyou/selections.md`
- `cartflows/.abilities-audit/modules/woo-dynamic-flow/expert-review.md`
- `cartflows/.abilities-audit/modules/woo-dynamic-flow/implementation.md`
- `cartflows/.abilities-audit/modules/woo-dynamic-flow/mining.md`
- `cartflows/.abilities-audit/modules/woo-dynamic-flow/selections.md`
- `cartflows/.claude/skills/cartflows-dev-skill-reference.md`
- `cartflows/CLAUDE.md`
- `cartflows/changelog.txt`
- `cartflows/docs/wiki/AJAX-API-Reference.md`
- `cartflows/docs/wiki/Architecture-Overview.md`
- `cartflows/docs/wiki/Build-System.md`
- `cartflows/docs/wiki/Changelog.md`
- `cartflows/docs/wiki/Contributing-Guide.md`
- `cartflows/docs/wiki/Database-Schema.md`
- `cartflows/docs/wiki/Deployment-Guide.md`
- `cartflows/docs/wiki/Editor-App.md`
- `cartflows/docs/wiki/Environment-Configuration.md`
- `cartflows/docs/wiki/Feature-Modules.md`
- `cartflows/docs/wiki/Frontend-Architecture.md`
- `cartflows/docs/wiki/Getting-Started.md`
- `cartflows/docs/wiki/Home.md`
- `cartflows/docs/wiki/Page-Builder-Integrations.md`
- `cartflows/docs/wiki/REST-API-Reference.md`
- `cartflows/docs/wiki/Settings-App.md`
- `cartflows/docs/wiki/State-Management.md`
- `cartflows/docs/wiki/Testing-Guide.md`
- `cartflows/docs/wiki/Troubleshooting-FAQ.md`
- `cartflows/docs/wiki/WooCommerce-Integration.md`
- `cartflows/docs/wiki/WordPress-Coding-Standards.md`
- `cartflows/docs/wiki/WordPress-Hooks-Reference.md`
- `cartflows/docs/wiki/WordPress-Plugin-Structure.md`
- `cartflows/docs/wiki/_Sidebar.md`
- `cartflows/libraries/action-scheduler/changelog.txt`
- `cartflows/libraries/action-scheduler/lib/cron-expression/LICENSE`
- `cartflows/libraries/action-scheduler/license.txt`
- `cartflows/libraries/action-scheduler/readme.txt`
- `cartflows/libraries/bsf-analytics/changelog.txt`
- `cartflows/libraries/nps-survey/changelog.txt`
- `cartflows/modules/gutenberg/readme.txt`
- `cartflows/readme.txt`

## 异常与限制

归档展开与文件读取未报告异常。静态规则不解析动态生成的名称，不执行运行时分支，也不判断许可证或支付商户配置是否可用。

## 迁入判定

以 go_wp 现有消费者和实际调用链为准。电商、流量与构建器的人工语义分析分别见同目录专项报告；本文件只证明资料已被展开、校验并静态扫描。
