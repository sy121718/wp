# 插件/WooCommerce Cart Abandonment Recovery.zip

本文件由只读静态解析器生成。特征是定位依据，不能替代业务语义、隔离、并发或运行时验证。

- 实际解析输入 SHA-256：`06acde205726c7769dfcc470e520dbe8a468c75c6c213fe1991756627479595a`
- 原始资料整包 SHA-256：`06acde205726c7769dfcc470e520dbe8a468c75c6c213fe1991756627479595a`
- 输入来源核验：`original`
- 分类：zip
- 业务域（文件名初筛，需专项按源码核实）：`commerce`
- 临时展开目录：`/tmp/gowp-plugin-research/sources/WooCommerce-Cart-Abandonment-Recovery.zip-06acde205726`
- 逐文件证据：`/tmp/gowp-plugin-research/evidence/WooCommerce-Cart-Abandonment-Recovery.zip-06acde205726.jsonl`
- 解析状态：解析完成

## 覆盖

本级 62 个文件，742,981 字节；文本 56 个，394,526 字节，12,327 行；二进制 6 个。嵌套归档单独登记，不把二进制字节称为源码。

## 实际插件入口

- `woo-cart-abandonment-recovery/woo-cart-abandonment-recovery.php`：WooCommerce Cart Abandonment Recovery；版本 `1.2.19`

## 业务特征及定位

下列次数是源码文本匹配次数，包含测试、翻译或第三方依赖，不能作为已实现功能计数。

- `cart_recovery`：872 次；定位：`woo-cart-abandonment-recovery/admin/assets/js/admin-mce.js`、`woo-cart-abandonment-recovery/admin/assets/js/admin-settings.js`、`woo-cart-abandonment-recovery/admin/bsf-analytics/class-bsf-analytics.php`、`woo-cart-abandonment-recovery/changelog.txt`、`woo-cart-abandonment-recovery/classes/class-cartflows-ca-admin-notices.php`
- `affiliate_funnel`：2 次；定位：`woo-cart-abandonment-recovery/modules/weekly-email-report/templates/email-cf-block.php`
- `builder`：1 次；定位：`woo-cart-abandonment-recovery/classes/class-cartflows-ca-loader.php`
- `payment`：1 次；定位：`woo-cart-abandonment-recovery/modules/cart-abandonment/classes/class-cartflows-ca-tracking.php`

## 接口与持久化索引

- `hooks`：53 个不同字面量/标识符；示例 `add_option_`、`admin_enqueue_scripts`、`admin_init`、`admin_menu`、`admin_notices`、`astra_notice_after_markup`、`astra_notice_after_markup_{$notice[`、`astra_notice_before_markup`、`astra_notice_before_markup_`、`astra_notice_before_markup_{$notice[`、`astra_notice_inside_markup_{$notice[`、`astra_notices_user_cap_check`、`bsf_core_stats`、`carflows_ca_languages_directory`、`cartflows_ca_cart_abandonment_cut_off_time`、`cartflows_ca_init`、`cartflows_ca_loaded`、`cartflows_ca_send_report_summary_email`、`cartflows_ca_send_weekly_report_email`、`cartflows_ca_update_after`
- `routes`：0 个不同字面量/标识符；示例 
- `classes`：24 个不同字面量/标识符；示例 `ASTCustomizer`、`Astra_Notices`、`BSF_Analytics`、`BSF_Analytics_Loader`、`BSF_Analytics_Stats`、`CARTFLOWS_CA_Loader`、`Cartflows_Ca_Admin_Notices`、`Cartflows_Ca_Admin_Report_Emails`、`Cartflows_Ca_Cron`、`Cartflows_Ca_Database`、`Cartflows_Ca_Email_Schedule`、`Cartflows_Ca_Email_Templates`、`Cartflows_Ca_Email_Templates_Table`、`Cartflows_Ca_Helper`、`Cartflows_Ca_Module_Loader`、`Cartflows_Ca_Order_Table`、`Cartflows_Ca_Setting_Functions`、`Cartflows_Ca_Settings`、`Cartflows_Ca_Tabs`、`Cartflows_Ca_Tracking`
- `functions`：206 个不同字面量/标识符；示例 `__construct`、`abandoned_cart_count`、`abandoned_cart_tracking_menu`、`activation_reset`、`add_action_links`、`add_analytics_option_callback`、`add_data_attributes`、`add_email_template`、`add_email_template_meta`、`add_notice`、`add_option_to_network`、`admin_email_callback`、`allowed_screen_for_notices`、`array2csv`、`cart_abandonment_tracking_script`、`cartflows_ca_update_order_status_action`、`check_if_all_table_created`、`check_if_already_purchased_by_email_product_ids`、`check_if_similar_cart`、`clone_email_template`
- `options`：35 个不同字面量/标识符；示例 `admin_email`、`blogname`、`date_format`、`general`、`gmt_offset`、`time_format`、`timezone_string`、`wcar_email_admin_on_recovery`、`wcf_ca_admin_email`、`wcf_ca_all_db_tables_created`、`wcf_ca_auto_delete_coupons`、`wcf_ca_coupon_amount`、`wcf_ca_coupon_code_status`、`wcf_ca_coupon_expiry`、`wcf_ca_coupon_expiry_unit`、`wcf_ca_cron_run_time`、`wcf_ca_delete_plugin_data`、`wcf_ca_discount_type`、`wcf_ca_excludes_orders`、`wcf_ca_free_shipping_coupon`
- `tables`：1 个不同字面量/标识符；示例 `IF`

完整列表与每个标识符所属文件在逐文件 JSONL 证据中；不记录选项值、SQL 业务行或支付配置。

## 说明与补丁入口

- `woo-cart-abandonment-recovery/changelog.txt`

## 异常与限制

归档展开与文件读取未报告异常。静态规则不解析动态生成的名称，不执行运行时分支，也不判断许可证或支付商户配置是否可用。

## 迁入判定

以 go_wp 现有消费者和实际调用链为准。电商、流量与构建器的人工语义分析分别见同目录专项报告；本文件只证明资料已被展开、校验并静态扫描。
