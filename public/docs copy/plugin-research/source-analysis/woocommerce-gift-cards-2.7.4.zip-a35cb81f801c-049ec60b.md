# 插件/woocommerce-gift-cards-2.7.4.zip

本文件由只读静态解析器生成。特征是定位依据，不能替代业务语义、隔离、并发或运行时验证。

- 实际解析输入 SHA-256：`a35cb81f801c1b324bd77e0019d77d8be056b608c35446a7a1891e33bf9413dc`
- 原始资料整包 SHA-256：`a35cb81f801c1b324bd77e0019d77d8be056b608c35446a7a1891e33bf9413dc`
- 输入来源核验：`original`
- 分类：zip
- 业务域（文件名初筛，需专项按源码核实）：`commerce`
- 临时展开目录：`/tmp/gowp-plugin-research/sources/woocommerce-gift-cards-2.7.4.zip-a35cb81f801c`
- 逐文件证据：`/tmp/gowp-plugin-research/evidence/woocommerce-gift-cards-2.7.4.zip-a35cb81f801c.jsonl`
- 解析状态：解析完成

## 覆盖

本级 185 个文件，1,854,058 字节；文本 182 个，1,849,786 字节，55,196 行；二进制 3 个。嵌套归档单独登记，不把二进制字节称为源码。

## 实际插件入口

- `woocommerce-gift-cards/woocommerce-gift-cards.php`：WooCommerce Gift Cards；版本 `2.7.4`

## 业务特征及定位

下列次数是源码文本匹配次数，包含测试、翻译或第三方依赖，不能作为已实现功能计数。

- `gift_credit_rewards`：7902 次；定位：`woocommerce-gift-cards/assets/css/admin/admin-rtl.css`、`woocommerce-gift-cards/assets/css/admin/admin.css`、`woocommerce-gift-cards/assets/css/frontend/woocommerce-rtl.css`、`woocommerce-gift-cards/assets/css/frontend/woocommerce.css`、`woocommerce-gift-cards/assets/dist/admin/analytics.js`
- `subscription_membership`：299 次；定位：`woocommerce-gift-cards/assets/css/frontend/woocommerce-rtl.css`、`woocommerce-gift-cards/assets/css/frontend/woocommerce.css`、`woocommerce-gift-cards/assets/js/frontend/wc-gc-main.js`、`woocommerce-gift-cards/assets/js/frontend/wc-gc-main.min.js`、`woocommerce-gift-cards/changelog.txt`
- `performance_media`：135 次；定位：`woocommerce-gift-cards/assets/dist/admin/analytics.js`、`woocommerce-gift-cards/assets/dist/admin/blocks.js`、`woocommerce-gift-cards/assets/dist/admin/onboarding-task-product-type.js`、`woocommerce-gift-cards/assets/dist/admin/product-tutorial.js`、`woocommerce-gift-cards/assets/dist/frontend/blocks.js`
- `builder`：51 次；定位：`woocommerce-gift-cards/assets/css/frontend/woocommerce-rtl.css`、`woocommerce-gift-cards/assets/css/frontend/woocommerce.css`、`woocommerce-gift-cards/assets/dist/admin/blocks.asset.php`、`woocommerce-gift-cards/assets/dist/admin/blocks.js`、`woocommerce-gift-cards/assets/dist/admin/blocks.min.js`
- `bundles_options`：21 次；定位：`woocommerce-gift-cards/assets/dist/admin/analytics.js`、`woocommerce-gift-cards/assets/dist/admin/analytics.min.js`、`woocommerce-gift-cards/assets/js/admin/wc-gc-admin.js`、`woocommerce-gift-cards/assets/js/admin/wc-gc-admin.min.js`、`woocommerce-gift-cards/includes/admin/meta-boxes/class-wc-gc-meta-box-product-data.php`
- `payment`：10 次；定位：`woocommerce-gift-cards/changelog.txt`、`woocommerce-gift-cards/includes/compatibility/modules/class-wc-gc-pip-compatibility.php`、`woocommerce-gift-cards/includes/compatibility/modules/class-wc-gc-stripe-compatibility.php`、`woocommerce-gift-cards/includes/compatibility/modules/class-wc-gc-subscriptions-compatibility.php`、`woocommerce-gift-cards/includes/compatibility/modules/class-wc-gc-wc-payments-compatibility.php`
- `seo`：7 次；定位：`woocommerce-gift-cards/includes/admin/analytics/reports/expired/class-wc-gc-analytics-expired-rest-controller.php`、`woocommerce-gift-cards/includes/admin/analytics/reports/expired/stats/class-wc-gc-analytics-expired-stats-rest-controller.php`、`woocommerce-gift-cards/includes/admin/analytics/reports/issued/class-wc-gc-analytics-issued-rest-controller.php`、`woocommerce-gift-cards/includes/admin/analytics/reports/issued/stats/class-wc-gc-analytics-issued-stats-rest-controller.php`、`woocommerce-gift-cards/includes/admin/analytics/reports/used/class-wc-gc-analytics-used-rest-controller.php`
- `affiliate_funnel`：4 次；定位：`woocommerce-gift-cards/assets/dist/admin/analytics.js`、`woocommerce-gift-cards/assets/dist/admin/blocks.js`、`woocommerce-gift-cards/assets/dist/admin/onboarding-task-product-type.js`、`woocommerce-gift-cards/assets/dist/frontend/blocks.js`
- `forms_leads_chat`：1 次；定位：`woocommerce-gift-cards/changelog.txt`

## 接口与持久化索引

- `hooks`：400 个不同字面量/标识符；示例 `WC_GC_DEBUG_ORDER_ITEM_CAPTURED_CACHE`、`WC_GC_DEBUG_ORDER_ITEM_REFUNDED_CACHE`、`add_option_wc_gc_expiration_reminders_days_before`、`add_option_wc_gc_expiration_reminders_enabled`、`admin_enqueue_scripts`、`admin_footer`、`admin_init`、`admin_menu`、`admin_notices`、`admin_print_styles`、`after_setup_theme`、`before_delete_post`、`before_woocommerce_init`、`cron_schedules`、`elementor/widget/render_content`、`enqueue_block_assets`、`enqueue_block_editor_assets`、`get_comment`、`https_local_ssl_verify`、`import_upload_size_limit`
- `routes`：0 个不同字面量/标识符；示例 
- `classes`：122 个不同字面量/标识符；示例 `ExpiredBalanceReportTable`、`ExpiredReport`、`IssuedBalanceReportTable`、`IssuedReport`、`ReportChart`、`ReportSummary`、`UsedBalanceReportTable`、`UsedReport`、`WC_GC_Abilities`、`WC_GC_Abstract_Module`、`WC_GC_Account`、`WC_GC_Activity_DB`、`WC_GC_Activity_Data`、`WC_GC_Activity_List_Table`、`WC_GC_Admin`、`WC_GC_Admin_Activity_Page`、`WC_GC_Admin_Ajax`、`WC_GC_Admin_Analytics`、`WC_GC_Admin_Analytics_Sync`、`WC_GC_Admin_Exporters`
- `functions`：902 个不同字面量/标识符；示例 `AjaxAdapter`、`AllowClear`、`ArrayAdapter`、`AttachBody`、`BaseAdapter`、`BaseConstructor`、`BaseSelection`、`CloseOnSelect`、`DecoratedClass`、`Defaults`、`Dropdown`、`EventRelay`、`HidePlaceholder`、`InfiniteScroll`、`MaximumInputLength`、`MaximumSelectionLength`、`MinimumInputLength`、`MinimumResultsForSearch`、`MultipleSelection`、`Options`
- `options`：32 个不同字面量/标识符；示例 `date_format`、`gmt_offset`、`intro_content`、`posts_per_page`、`start_of_week`、`wc_gc_allow_multiple_recipients`、`wc_gc_bcc_recipients`、`wc_gc_db_version`、`wc_gc_disable_cart_ui`、`wc_gc_disable_coupons_with_gift_cards`、`wc_gc_expiration_reminders_days_before`、`wc_gc_expiration_reminders_enabled`、`wc_gc_expiration_reminders_schedule_all_timestamp`、`wc_gc_is_redeeming_enabled`、`wc_gc_maintenance_notices`、`wc_gc_meta_box_notices`、`wc_gc_notice_options`、`wc_gc_settings_send_as_gift_status`、`wc_gc_unmask_codes_for_shop_managers`、`wc_gc_update_init`
- `tables`：0 个不同字面量/标识符；示例 

完整列表与每个标识符所属文件在逐文件 JSONL 证据中；不记录选项值、SQL 业务行或支付配置。

## 说明与补丁入口

- `woocommerce-gift-cards/changelog.txt`
- `woocommerce-gift-cards/patches/@wordpress+env+10.17.0.patch`
- `woocommerce-gift-cards/readme.txt`

## 异常与限制

归档展开与文件读取未报告异常。静态规则不解析动态生成的名称，不执行运行时分支，也不判断许可证或支付商户配置是否可用。

## 迁入判定

以 go_wp 现有消费者和实际调用链为准。电商、流量与构建器的人工语义分析分别见同目录专项报告；本文件只证明资料已被展开、校验并静态扫描。
