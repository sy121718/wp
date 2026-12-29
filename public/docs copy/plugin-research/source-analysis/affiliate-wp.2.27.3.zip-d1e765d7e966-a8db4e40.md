# 插件/affiliate-wp.2.27.3.zip

本文件由只读静态解析器生成。特征是定位依据，不能替代业务语义、隔离、并发或运行时验证。

- 实际解析输入 SHA-256：`d1e765d7e9665889abbbe2bdf00432422c069bec01c45886277d0902bf13db03`
- 原始资料整包 SHA-256：`d1e765d7e9665889abbbe2bdf00432422c069bec01c45886277d0902bf13db03`
- 输入来源核验：`original`
- 分类：zip
- 业务域（文件名初筛，需专项按源码核实）：`commerce`
- 临时展开目录：`/tmp/gowp-plugin-research/sources/affiliate-wp.2.27.3.zip-d1e765d7e966`
- 逐文件证据：`/tmp/gowp-plugin-research/evidence/affiliate-wp.2.27.3.zip-d1e765d7e966.jsonl`
- 解析状态：解析完成

## 覆盖

本级 858 个文件，27,123,040 字节；文本 765 个，20,046,345 字节，519,455 行；二进制 93 个。嵌套归档单独登记，不把二进制字节称为源码。

## 实际插件入口

- `affiliate-wp/affiliate-wp.php`：AffiliateWP；版本 `2.27.3`
- `affiliate-wp/includes/libraries/action-scheduler/action-scheduler.php`：Action Scheduler；版本 `3.4.0`

## 业务特征及定位

下列次数是源码文本匹配次数，包含测试、翻译或第三方依赖，不能作为已实现功能计数。

- `affiliate_funnel`：101662 次；定位：`affiliate-wp/affiliate-wp.php`、`affiliate-wp/assets/css/admin-review-affiliate-affiliates.min.css`、`affiliate-wp/assets/css/admin-review-affiliate.css`、`affiliate-wp/assets/css/admin.css`、`affiliate-wp/assets/css/admin.min.css`
- `forms_leads_chat`：951 次；定位：`affiliate-wp/assets/js/admin-drm.js`、`affiliate-wp/assets/js/admin-drm.min.js`、`affiliate-wp/assets/js/batch.js`、`affiliate-wp/assets/vue/wizard/dist/js/wizard.js`、`affiliate-wp/includes/admin/add-ons.php`
- `subscription_membership`：650 次；定位：`affiliate-wp/assets/vue/wizard/dist/js/wizard.js`、`affiliate-wp/includes/abstracts/class-affwp-opt-in-platform.php`、`affiliate-wp/includes/admin/class-about.php`、`affiliate-wp/includes/admin/settings/class-settings.php`、`affiliate-wp/includes/admin/tools/tools.php`
- `builder`：358 次；定位：`affiliate-wp/assets/css/editor.css`、`affiliate-wp/assets/css/editor.min.css`、`affiliate-wp/assets/js/admin-integration-elementor.js`、`affiliate-wp/assets/js/admin-integration-elementor.min.js`、`affiliate-wp/assets/js/editor/blocks/affiliate-area/edit.js`
- `payment`：67 次；定位：`affiliate-wp/includes/admin/settings/class-settings.php`、`affiliate-wp/includes/integrations/class-edd.php`、`affiliate-wp/includes/integrations/class-learndash.php`、`affiliate-wp/includes/integrations/class-stripe.php`、`affiliate-wp/includes/integrations/class-thrive-apprentice.php`
- `seo`：28 次；定位：`affiliate-wp/assets/fonts/font-awesome/font-awesome.min.css`、`affiliate-wp/assets/fonts/font-awesome/fonts/fontawesome-webfont.svg`、`affiliate-wp/includes/REST/v1/class-affiliates-endpoints.php`、`affiliate-wp/includes/REST/v1/class-campaigns-endpoints.php`、`affiliate-wp/includes/REST/v1/class-creatives-endpoints.php`
- `performance_media`：21 次；定位：`affiliate-wp/assets/js/lity.js`、`affiliate-wp/assets/js/lity.min.js`、`affiliate-wp/assets/js/vendor/fancybox/fancybox.esm.js`、`affiliate-wp/assets/js/vendor/fancybox/fancybox.umd.js`、`affiliate-wp/assets/vue/wizard/dist/js/wizard.js`
- `shipping_tracking`：6 次；定位：`affiliate-wp/assets/vue/wizard/dist/js/wizard.js`、`affiliate-wp/includes/components/wizard/class-bootstrap.php`、`affiliate-wp/includes/libraries/action-scheduler/license.txt`、`affiliate-wp/includes/libraries/sandhills/persistent-dismissible/LICENSE`

## 接口与持久化索引

- `hooks`：1083 个不同字面量/标识符；示例 `action_scheduler/created_table`、`action_scheduler/migrate_action_dry_run`、`action_scheduler/migrate_action_failed`、`action_scheduler/migrate_action_incomplete`、`action_scheduler/migrated_action`、`action_scheduler/migration_batch_complete`、`action_scheduler/migration_batch_size`、`action_scheduler/migration_batch_starting`、`action_scheduler/migration_complete`、`action_scheduler/migration_config`、`action_scheduler/migration_interval`、`action_scheduler/no_action_to_migrate`、`action_scheduler/progress_tick`、`action_scheduler_admin_notice_html`、`action_scheduler_admin_view_class`、`action_scheduler_after_execute`、`action_scheduler_after_process_queue`、`action_scheduler_allow_async_request_runner`、`action_scheduler_async_request_sleep_seconds`、`action_scheduler_before_execute`
- `routes`：21 个不同字面量/标识符；示例 `affiliate_area`、`affiliate_content`、`affiliate_conversion_script`、`affiliate_coupons`、`affiliate_creative`、`affiliate_creatives`、`affiliate_login`、`affiliate_referral_url`、`affiliate_registration`、`affiliatewp/affiliate-area`、`affiliatewp/affiliate-content`、`affiliatewp/affiliate-creative`、`affiliatewp/affiliate-creatives`、`affiliatewp/affiliate-referral-url`、`affiliatewp/field-$block`、`affiliatewp/login`、`affiliatewp/non-affiliate-content`、`affiliatewp/opt-in`、`affiliatewp/registration`、`non_affiliate_content`
- `classes`：419 个不同字面量/标识符；示例 `AFFWP_Plugin_Updater`、`About`、`AbstractEnum`、`ActionMigrator`、`ActionScheduler`、`ActionScheduler_Abstract_ListTable`、`ActionScheduler_Abstract_QueueRunner`、`ActionScheduler_Abstract_QueueRunner_Deprecated`、`ActionScheduler_Abstract_RecurringSchedule`、`ActionScheduler_Abstract_Schedule`、`ActionScheduler_Abstract_Schema`、`ActionScheduler_Action`、`ActionScheduler_ActionClaim`、`ActionScheduler_ActionFactory`、`ActionScheduler_AdminView`、`ActionScheduler_AdminView_Deprecated`、`ActionScheduler_AsyncRequest_QueueRunner`、`ActionScheduler_CanceledAction`、`ActionScheduler_CanceledSchedule`、`ActionScheduler_Compatibility`
- `functions`：3162 个不同字面量/标识符；示例 `Ae`、`AffiliateArea`、`AffiliateContentEdit`、`AffiliateCreativeEdit`、`AffiliateCreatives`、`AffiliateLogin`、`AffiliateReferralUrl`、`AffiliateRegistration`、`AffiliateWPField`、`AffiliateWPFieldCheckbox`、`AffiliateWPFieldEmail`、`AffiliateWPFieldMultiple`、`AffiliateWPFieldPassword`、`AffiliateWPFieldPhone`、`AffiliateWPFieldSubmitButton`、`AffiliateWPFieldTermsOfUse`、`AffiliateWPFieldText`、`AffiliateWPFieldTextArea`、`AffiliateWPFieldWebsite`、`AffiliateWPNotification`
- `options`：62 个不同字面量/标识符；示例 `_affwp_pmp_product_settings_{$level_id}`、`_affwp_pmp_product_settings_{$level}`、`_affwp_pmp_product_settings_{$membership_level}`、`active_plugins`、`admin_email`、`affwp_affiliates_first_created`、`affwp_alltime_earnings`、`affwp_ap_version`、`affwp_completed_upgrades`、`affwp_creative_name_privacy`、`affwp_creative_name_upgrade_date`、`affwp_creatives_first_created`、`affwp_display_setup_screen`、`affwp_drm_current_state`、`affwp_drm_last_changed_state_time`、`affwp_drm_notifications`、`affwp_email_summary_now`、`affwp_emailed_dyk_blurbs`、`affwp_first_installed`、`affwp_flush_rewrites`
- `tables`：3 个不同字面量/标识符；示例 `database`、`statement`、`the`

完整列表与每个标识符所属文件在逐文件 JSONL 证据中；不记录选项值、SQL 业务行或支付配置。

## 说明与补丁入口

- `affiliate-wp/includes/core/license/license-data-functions.php`
- `affiliate-wp/includes/libraries/action-scheduler/lib/cron-expression/LICENSE`
- `affiliate-wp/includes/libraries/action-scheduler/license.txt`
- `affiliate-wp/includes/libraries/sandhills/persistent-dismissible/LICENSE`
- `affiliate-wp/readme.txt`

## 异常与限制

归档展开与文件读取未报告异常。静态规则不解析动态生成的名称，不执行运行时分支，也不判断许可证或支付商户配置是否可用。

## 迁入判定

以 go_wp 现有消费者和实际调用链为准。电商、流量与构建器的人工语义分析分别见同目录专项报告；本文件只证明资料已被展开、校验并静态扫描。
