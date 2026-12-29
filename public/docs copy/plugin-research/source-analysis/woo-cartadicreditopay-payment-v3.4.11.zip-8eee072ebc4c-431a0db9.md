# 插件/woo-cartadicreditopay-payment-v3.4.11.zip

本文件由只读静态解析器生成。特征是定位依据，不能替代业务语义、隔离、并发或运行时验证。

- 实际解析输入 SHA-256：`8eee072ebc4c1ed5facc3e319eab37fb3a79585124c30fb5cc052c378bf51ef0`
- 原始资料整包 SHA-256：`8eee072ebc4c1ed5facc3e319eab37fb3a79585124c30fb5cc052c378bf51ef0`
- 输入来源核验：`original`
- 分类：zip
- 业务域（文件名初筛，需专项按源码核实）：`commerce`
- 临时展开目录：`/tmp/gowp-plugin-research/sources/woo-cartadicreditopay-payment-v3.4.11.zip-8eee072ebc4c`
- 逐文件证据：`/tmp/gowp-plugin-research/evidence/woo-cartadicreditopay-payment-v3.4.11.zip-8eee072ebc4c.jsonl`
- 解析状态：解析完成

## 覆盖

本级 64 个文件，403,928 字节；文本 64 个，403,928 字节，4,008 行；二进制 0 个。嵌套归档单独登记，不把二进制字节称为源码。

## 实际插件入口

- `woo-cartadicreditopay-payment/wintopay-payments.php`：Wintopay for WooCommerce；版本 `3.4.11`

## 业务特征及定位

下列次数是源码文本匹配次数，包含测试、翻译或第三方依赖，不能作为已实现功能计数。

- `payment`：458 次；定位：`woo-cartadicreditopay-payment/assets/js/cartadicreditopay_iframe.js`、`woo-cartadicreditopay-payment/assets/js/sensorsdataAction.js`、`woo-cartadicreditopay-payment/build/index.js`、`woo-cartadicreditopay-payment/includes/abstract/abstract-wc-payment-gateway-wintopay.php`、`woo-cartadicreditopay-payment/includes/abstract/abstract-wc-wintopay-settings.php`
- `subscription_membership`：147 次；定位：`woo-cartadicreditopay-payment/build/index.js`、`woo-cartadicreditopay-payment/includes/class-wc-wintopay-cartadicreditopay-block-support.php`、`woo-cartadicreditopay-payment/includes/gateways/class-wintopay-gateway-cc.php`、`woo-cartadicreditopay-payment/includes/wc-wintopay-functions.php`、`woo-cartadicreditopay-payment/includes/wc-wintopay-hooks.php`
- `performance_media`：3 次；定位：`woo-cartadicreditopay-payment/assets/js/sensorsdata.min.js`
- `affiliate_funnel`：2 次；定位：`woo-cartadicreditopay-payment/assets/js/sensorsdata.min.js`
- `shipping_tracking`：1 次；定位：`woo-cartadicreditopay-payment/includes/wc-wintopay-hooks.php`

## 接口与持久化索引

- `hooks`：30 个不同字面量/标识符；示例 `admin_notices`、`admin_post_wintopay_update_action`、`ast_save_tracking_details_end`、`ast_shipment_status_updated`、`before_shipping_provider_list`、`before_woocommerce_init`、`plugin_action_links_`、`plugins_api`、`plugins_loaded`、`pre_set_site_transient_update_plugins`、`wc_cartadicreditopay_update_api`、`wc_wintopay_form_fields_`、`wc_wintopay_payment_gateways`、`wc_wintopay_settings_nav_tabs`、`woocommerce_api_cartadicreditopay_callback`、`woocommerce_api_cartadicreditopay_callback_iframe`、`woocommerce_before_thankyou`、`woocommerce_blocks_loaded`、`woocommerce_blocks_payment_method_type_registration`、`woocommerce_init`
- `routes`：0 个不同字面量/标识符；示例 
- `classes`：47 个不同字面量/标识符；示例 `Hn`、`WC_Cartadicreditopay_License`、`WC_Cartadicreditopay_Update_Checker`、`WC_Cartadicreditopay_Updater`、`WC_Gateway_Cartadicreditopay_Block_Support`、`WC_Payment_Gateway_Wintopay`、`WC_Wintopay_API_Settings`、`WC_Wintopay_Admin_Settings`、`WC_Wintopay_Install`、`WC_Wintopay_Manager`、`WC_Wintopay_OTHER_Settings`、`WC_Wintopay_Settings_API`、`WC_Wintopay_Settings_Trait`、`WTPApi`、`WTPBaseGateway`、`WTPBaseModel`、`WTPCallbackFactory`、`WTPCallbackModel`、`WTPCallbackProcess`、`WTPCallbackService`
- `functions`：400 个不同字面量/标识符；示例 `Ae`、`Ai`、`An`、`Ar`、`At`、`Be`、`Bi`、`Bn`、`Br`、`Bt`、`Ce`、`Ci`、`Cn`、`Cr`、`Ct`、`De`、`Di`、`Dn`、`Dr`、`Dt`
- `options`：9 个不同字面量/标识符；示例 `admin_email`、`description`、`iframeToken`、`woocommerce_cartadicreditopay_api_settings`、`woocommerce_cartadicreditopay_cc_settings`、`woocommerce_cartadicreditopay_local_settings`、`woocommerce_cartadicreditopay_support_cc`、`woocommerce_cartadicreditopay_support_local`、`woocommerce_email_from_address`
- `tables`：0 个不同字面量/标识符；示例 

完整列表与每个标识符所属文件在逐文件 JSONL 证据中；不记录选项值、SQL 业务行或支付配置。

## 说明与补丁入口


## 异常与限制

归档展开与文件读取未报告异常。静态规则不解析动态生成的名称，不执行运行时分支，也不判断许可证或支付商户配置是否可用。

## 迁入判定

以 go_wp 现有消费者和实际调用链为准。电商、流量与构建器的人工语义分析分别见同目录专项报告；本文件只证明资料已被展开、校验并静态扫描。
