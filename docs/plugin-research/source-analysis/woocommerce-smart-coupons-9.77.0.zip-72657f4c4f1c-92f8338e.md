# 插件/woocommerce-smart-coupons-9.77.0.zip

本文件由只读静态解析器生成。特征是定位依据，不能替代业务语义、隔离、并发或运行时验证。

- 实际解析输入 SHA-256：`72657f4c4f1cfe76f470aafdb190bcddeb5c289d41701ca8b3efd58e3a084544`
- 原始资料整包 SHA-256：`72657f4c4f1cfe76f470aafdb190bcddeb5c289d41701ca8b3efd58e3a084544`
- 输入来源核验：`original`
- 分类：zip
- 业务域（文件名初筛，需专项按源码核实）：`commerce`
- 临时展开目录：`/tmp/gowp-plugin-research/sources/woocommerce-smart-coupons-9.77.0.zip-72657f4c4f1c`
- 逐文件证据：`/tmp/gowp-plugin-research/evidence/woocommerce-smart-coupons-9.77.0.zip-72657f4c4f1c.jsonl`
- 解析状态：解析完成

## 覆盖

本级 254 个文件，11,094,593 字节；文本 221 个，7,911,970 字节，208,334 行；二进制 33 个。嵌套归档单独登记，不把二进制字节称为源码。

## 实际插件入口

- `woocommerce-smart-coupons/woocommerce-smart-coupons.php`：WooCommerce Smart Coupons；版本 `9.77.0`

## 业务特征及定位

下列次数是源码文本匹配次数，包含测试、翻译或第三方依赖，不能作为已实现功能计数。

- `gift_credit_rewards`：5381 次；定位：`woocommerce-smart-coupons/assets/css/product-page-gift-form.css`、`woocommerce-smart-coupons/assets/css/product-page-gift-form.min.css`、`woocommerce-smart-coupons/assets/css/smart-coupon.css`、`woocommerce-smart-coupons/assets/css/smart-coupon.min.css`、`woocommerce-smart-coupons/assets/js/blocks/store-credit-balance.js`
- `subscription_membership`：804 次；定位：`woocommerce-smart-coupons/blocks/class-sc-actiontab-extend-store-endpoint.php`、`woocommerce-smart-coupons/blocks/class-wc-sc-extend-store-endpoint.php`、`woocommerce-smart-coupons/changelog.txt`、`woocommerce-smart-coupons/includes/class-wc-sc-coupon-actions.php`、`woocommerce-smart-coupons/includes/class-wc-sc-coupon-process.php`
- `builder`：603 次；定位：`woocommerce-smart-coupons/blocks/blocks.php`、`woocommerce-smart-coupons/blocks/build/style-woocommerce-smart-coupons-available-coupons-block.css`、`woocommerce-smart-coupons/blocks/build/woocommerce-smart-coupons-available-coupons-block-frontend.js`、`woocommerce-smart-coupons/blocks/build/woocommerce-smart-coupons-available-coupons-block.asset.php`、`woocommerce-smart-coupons/blocks/build/woocommerce-smart-coupons-available-coupons-block.js`
- `discount_pricing`：54 次；定位：`woocommerce-smart-coupons/includes/class-wc-sc-admin-welcome.php`、`woocommerce-smart-coupons/includes/class-wc-sc-coupon-fields.php`
- `affiliate_funnel`：54 次；定位：`woocommerce-smart-coupons/includes/class-wc-sc-admin-welcome.php`
- `performance_media`：46 次；定位：`woocommerce-smart-coupons/blocks/build/woocommerce-smart-coupons-action-tab-frontend.js`、`woocommerce-smart-coupons/blocks/build/woocommerce-smart-coupons-available-coupons-block.js`、`woocommerce-smart-coupons/blocks/build/woocommerce-smart-coupons-send-coupon-form-block.js`、`woocommerce-smart-coupons/includes/class-wc-sc-gift-card-image.php`
- `shipping_tracking`：39 次；定位：`woocommerce-smart-coupons/includes/class-wc-sc-settings.php`、`woocommerce-smart-coupons/includes/class-wc-smart-coupons.php`、`woocommerce-smart-coupons/templates/coupon-design/shipment.php`
- `bundles_options`：23 次；定位：`woocommerce-smart-coupons/assets/css/smart-coupons-admin.css`、`woocommerce-smart-coupons/assets/css/smart-coupons-admin.min.css`、`woocommerce-smart-coupons/changelog.txt`、`woocommerce-smart-coupons/includes/class-wc-sc-gift-card-image.php`、`woocommerce-smart-coupons/includes/class-wc-sc-product-fields.php`
- `payment`：21 次；定位：`woocommerce-smart-coupons/changelog.txt`、`woocommerce-smart-coupons/includes/class-wc-sc-coupons-by-payment-method.php`、`woocommerce-smart-coupons/includes/compat/class-wcs-sc-compatibility.php`
- `forms_leads_chat`：1 次；定位：`woocommerce-smart-coupons/assets/js/gift-card-image.js`

## 接口与持久化索引

- `hooks`：567 个不同字面量/标识符；示例 `action_scheduler_failed_action`、`action_scheduler_failed_execution`、`add_meta_boxes`、`admin_action_duplicate_coupon`、`admin_enqueue_scripts`、`admin_footer`、`admin_footer_text`、`admin_head`、`admin_init`、`admin_menu`、`admin_notices`、`after_wp_tiny_mce`、`auto_apply_coupons_expires_limit`、`before_delete_post`、`before_handle_non_product_type_coupons_attribute`、`before_handle_non_product_type_coupons_taxonomy`、`before_woocommerce_init`、`block_categories_all`、`cfw_cart_updated`、`cfw_checkout_main_container_start`
- `routes`：8 个不同字面量/标识符；示例 `sc_coupon_category`、`smart_coupon_countdown`、`smart_coupons`、`smart_coupons_balance`、`wc/v3`、`wc_sc_available_coupons`、`wc_sc_balance`、`woocommerce-smart-coupons/coupon`
- `classes`：121 个不同字面量/标识符；示例 `Ab`、`Jc`、`Kc`、`Lc`、`SA_WC_Compatibility_4_4`、`SA_WC_SC_Compatibility`、`SC_ActionTab_Extend_Store_Endpoint`、`Sa`、`Singleton`、`Ta`、`WCOPC_SC_Compatibility`、`WCS_SC_Compatibility`、`WC_SC_Acknowledgement_Email`、`WC_SC_Act_Deact`、`WC_SC_Admin_Coupons_Dashboard_Actions`、`WC_SC_Admin_Notifications`、`WC_SC_Admin_Pages`、`WC_SC_Admin_Welcome`、`WC_SC_Aelia_CS_Compatibility`、`WC_SC_Ajax`
- `functions`：1269 个不同字面量/标识符；示例 `Ac`、`Ae`、`At`、`Bb`、`Bc`、`Be`、`Ca`、`Cb`、`Cc`、`Ce`、`Da`、`Dt`、`Eb`、`Ee`、`Et`、`Fb`、`Fe`、`Ft`、`Ga`、`Gb`
- `options`：122 个不同字面量/标识符；示例 `_sc_max_coupon_generate_in_a_session`、`_sc_max_coupon_per_coupon_per_user`、`admin_email`、`all_tasks_count_woo_sc`、`blogname`、`bulk_coupon_action_woo_sc`、`current_time_woo_sc`、`date_format`、`empty_reference_smart_coupons`、`gmt_offset`、`pay_from_smart_coupon_of_original_order`、`permalink_structure`、`remaining_tasks_count_woo_sc`、`sa_cbl_additional_locations`、`sa_sc_db_version`、`sc_applied_coupon_profile_`、`sc_dismissed_notices`、`sc_display_global_coupons`、`sc_flushed_rules`、`sc_gift_certificate_shop_loop_button_text`
- `tables`：2 个不同字面量/标识符；示例 `IF`、`query`

完整列表与每个标识符所属文件在逐文件 JSONL 证据中；不记录选项值、SQL 业务行或支付配置。

## 说明与补丁入口

- `woocommerce-smart-coupons/changelog.txt`
- `woocommerce-smart-coupons/readme.txt`

## 异常与限制

归档展开与文件读取未报告异常。静态规则不解析动态生成的名称，不执行运行时分支，也不判断许可证或支付商户配置是否可用。

## 迁入判定

以 go_wp 现有消费者和实际调用链为准。电商、流量与构建器的人工语义分析分别见同目录专项报告；本文件只证明资料已被展开、校验并静态扫描。
