# 插件/woo-cart-abandonment-recovery-2.2.2-official.zip

本文件由只读静态解析器生成。特征是定位依据，不能替代业务语义、隔离、并发或运行时验证。

- 实际解析输入 SHA-256：`6f358a8c769cc1bbcd25ff33e08da054ad5f633690447b3ae4d6ee2022589fbd`
- 原始资料整包 SHA-256：`6f358a8c769cc1bbcd25ff33e08da054ad5f633690447b3ae4d6ee2022589fbd`
- 输入来源核验：`original`
- 分类：zip
- 业务域（文件名初筛，需专项按源码核实）：`commerce`
- 临时展开目录：`/tmp/gowp-plugin-research/sources/woo-cart-abandonment-recovery-2.2.2-official.zip-6f358a8c769c`
- 逐文件证据：`/tmp/gowp-plugin-research/evidence/woo-cart-abandonment-recovery-2.2.2-official.zip-6f358a8c769c.jsonl`
- 解析状态：解析完成

## 覆盖

本级 340 个文件，6,105,602 字节；文本 323 个，5,108,752 字节，100,313 行；二进制 17 个。嵌套归档单独登记，不把二进制字节称为源码。

## 实际插件入口

- `woo-cart-abandonment-recovery/lib/nps-survey/nps-survey.php`：NPS Survey；版本 `1.0.24`
- `woo-cart-abandonment-recovery/woo-cart-abandonment-recovery.php`：Cart Abandonment Recovery for WooCommerce；版本 `2.2.2`

## 业务特征及定位

下列次数是源码文本匹配次数，包含测试、翻译或第三方依赖，不能作为已实现功能计数。

- `cart_recovery`：6528 次；定位：`woo-cart-abandonment-recovery/admin/ajax/ajax-base.php`、`woo-cart-abandonment-recovery/admin/ajax/ajax-detailed-report.php`、`woo-cart-abandonment-recovery/admin/ajax/ajax-errors.php`、`woo-cart-abandonment-recovery/admin/ajax/ajax-follow-up-report.php`、`woo-cart-abandonment-recovery/admin/ajax/ajax-init.php`
- `forms_leads_chat`：130 次；定位：`woo-cart-abandonment-recovery/admin/build/settings-rtl.css`、`woo-cart-abandonment-recovery/admin/build/settings.css`、`woo-cart-abandonment-recovery/admin/build/settings.js`、`woo-cart-abandonment-recovery/admin/inc/meta-options.php`、`woo-cart-abandonment-recovery/admin/src/components/Settings/LicenseSettings.js`
- `affiliate_funnel`：99 次；定位：`woo-cart-abandonment-recovery/admin/build/settings.js`、`woo-cart-abandonment-recovery/admin/inc/wcar-admin.php`、`woo-cart-abandonment-recovery/admin/src/components/followUpTemplates/smsTemplates/SmsPreview.js`、`woo-cart-abandonment-recovery/admin/src/components/followUpTemplates/whatsappTemplates/WhatsappPreview.js`、`woo-cart-abandonment-recovery/modules/cart-abandonment/includes/cartflows-ca-cf-promotion-page.php`
- `builder`：32 次；定位：`woo-cart-abandonment-recovery/.eslintignore`、`woo-cart-abandonment-recovery/.stylelintignore`、`woo-cart-abandonment-recovery/classes/class-cartflows-ca-loader.php`、`woo-cart-abandonment-recovery/lib/bsf-analytics/modules/utm-analytics.php`、`woo-cart-abandonment-recovery/modules/cart-abandonment/includes/cartflows-ca-cf-promotion-page.php`
- `subscription_membership`：31 次；定位：`woo-cart-abandonment-recovery/admin/build/settings.js`、`woo-cart-abandonment-recovery/lib/bsf-analytics/class-bsf-analytics-events.php`、`woo-cart-abandonment-recovery/readme.txt`
- `performance_media`：6 次；定位：`woo-cart-abandonment-recovery/.eslintignore`、`woo-cart-abandonment-recovery/.prettierignore`、`woo-cart-abandonment-recovery/.stylelintignore`、`woo-cart-abandonment-recovery/development.md`、`woo-cart-abandonment-recovery/lib/nps-survey/dist/main.js`
- `bundles_options`：1 次；定位：`woo-cart-abandonment-recovery/lib/bsf-analytics/class-bsf-analytics.php`
- `payment`：1 次；定位：`woo-cart-abandonment-recovery/modules/cart-abandonment/classes/class-cartflows-ca-tracking.php`

## 接口与持久化索引

- `hooks`：155 个不同字面量/标识符；示例 `add_option_`、`add_option_wcf_ca_cron_run_time`、`add_option_wcf_ca_scheduler_engine`、`admin_enqueue_scripts`、`admin_footer`、`admin_head`、`admin_init`、`admin_menu`、`admin_notices`、`admin_post_wcar_rollback`、`astra_notice_after_markup`、`astra_notice_after_markup_{$notice[`、`astra_notice_before_markup`、`astra_notice_before_markup_{$notice[`、`astra_notice_inside_markup_{$notice[`、`astra_notices_user_cap_check`、`before_woocommerce_init`、`bsf_admin_notice_before_markup_`、`bsf_core_stats`、`bsf_usage_tracking_enabled`
- `routes`：0 个不同字面量/标识符；示例 
- `classes`：124 个不同字面量/标识符；示例 `ASTCustomizer`、`Ajax_Base`、`Ajax_Detailed_Report`、`Ajax_Errors`、`Ajax_Follow_Up_Report`、`Ajax_Init`、`Ajax_Setting`、`ApiBase`、`ApiInit`、`Astra_Notices`、`BSF_Analytics`、`BSF_Analytics_Events`、`BSF_Analytics_Helper`、`BSF_Analytics_Loader`、`BSF_Analytics_Stats`、`BSF_UTM_Analytics`、`Bs`、`CARTFLOWS_CA_Loader`、`Cartflows_CA_Email_Template_Importer_Exporter`、`Cartflows_Ca_Admin_Notices`
- `functions`：1560 个不同字面量/标识符；示例 `AA`、`AD`、`AI`、`AL`、`AN`、`AO`、`AP`、`AR`、`AS`、`AT`、`AU`、`A_`、`Aa`、`Ac`、`Ad`、`Ae`、`Af`、`Am`、`Ap`、`Ax`
- `options`：57 个不同字面量/标识符；示例 `admin_email`、`allowed_astra_notices`、`blogname`、`bsf_product_referers`、`cartflows_ca_partner_url_param`、`cartflows_ca_use_new_ui`、`cf_analytics_optin`、`date_format`、`general`、`gmt_offset`、`nps-survey-cartflows-ca`、`time_format`、`timezone_string`、`usage_events_pending`、`usage_events_pushed`、`wc_am_client_`、`wcar_db_version`、`wcar_do_redirect`、`wcar_email_admin_on_recovery`、`wcar_onboarding_completed`
- `tables`：3 个不同字面量/标识符；示例 `IF`、`logic`、`via`

完整列表与每个标识符所属文件在逐文件 JSONL 证据中；不记录选项值、SQL 业务行或支付配置。

## 说明与补丁入口

- `woo-cart-abandonment-recovery/admin/src/components/Settings/LicenseSettings.js`
- `woo-cart-abandonment-recovery/changelog.txt`
- `woo-cart-abandonment-recovery/development.md`
- `woo-cart-abandonment-recovery/lib/bsf-analytics/changelog.txt`
- `woo-cart-abandonment-recovery/lib/nps-survey/assets/fonts/LICENSE-Figtree.txt`
- `woo-cart-abandonment-recovery/lib/nps-survey/changelog.txt`
- `woo-cart-abandonment-recovery/readme.txt`

## 异常与限制

归档展开与文件读取未报告异常。静态规则不解析动态生成的名称，不执行运行时分支，也不判断许可证或支付商户配置是否可用。

## 迁入判定

以 go_wp 现有消费者和实际调用链为准。电商、流量与构建器的人工语义分析分别见同目录专项报告；本文件只证明资料已被展开、校验并静态扫描。
