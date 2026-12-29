# 插件/woo-discount-rules-pro-2.6.16.zip

本文件由只读静态解析器生成。特征是定位依据，不能替代业务语义、隔离、并发或运行时验证。

- 实际解析输入 SHA-256：`fac134837d6735d159d41162c5dcdeae8c79b78ee93a982a764de4d3f4e18271`
- 原始资料整包 SHA-256：`fac134837d6735d159d41162c5dcdeae8c79b78ee93a982a764de4d3f4e18271`
- 输入来源核验：`original`
- 分类：zip
- 业务域（文件名初筛，需专项按源码核实）：`commerce`
- 临时展开目录：`/tmp/gowp-plugin-research/sources/woo-discount-rules-pro-2.6.16.zip-fac134837d67`
- 逐文件证据：`/tmp/gowp-plugin-research/evidence/woo-discount-rules-pro-2.6.16.zip-fac134837d67.jsonl`
- 解析状态：解析完成

## 覆盖

本级 212 个文件，1,057,534 字节；文本 196 个，1,039,631 字节，25,788 行；二进制 16 个。嵌套归档单独登记，不把二进制字节称为源码。

## 实际插件入口

- `woo-discount-rules-pro/woo-discount-rules-pro.php`：Discount Rules PRO 2.0；版本 `2.6.16`

## 业务特征及定位

下列次数是源码文本匹配次数，包含测试、翻译或第三方依赖，不能作为已实现功能计数。

- `discount_pricing`：1059 次；定位：`woo-discount-rules-pro/App/Conditions/BillingCity.php`、`woo-discount-rules-pro/App/Conditions/CartCoupon.php`、`woo-discount-rules-pro/App/Conditions/CartItemProductAttributes.php`、`woo-discount-rules-pro/App/Conditions/CartItemProductCategory.php`、`woo-discount-rules-pro/App/Conditions/CartItemProductCombination.php`
- `performance_media`：11 次；定位：`woo-discount-rules-pro/vendor/yahnis-elsts/plugin-update-checker/Puc/v4p9/StateStore.php`、`woo-discount-rules-pro/vendor/yahnis-elsts/plugin-update-checker/Puc/v4p9/UpdateChecker.php`
- `bundles_options`：5 次；定位：`woo-discount-rules-pro/App/Rules/BOGO.php`、`woo-discount-rules-pro/readme.txt`
- `subscription_membership`：1 次；定位：`woo-discount-rules-pro/App/Conditions/CartItemProductCombination.php`
- `seo`：1 次；定位：`woo-discount-rules-pro/vendor/yahnis-elsts/plugin-update-checker/Puc/v4p9/Plugin/Package.php`

## 接口与持久化索引

- `hooks`：138 个不同字面量/标识符；示例 `active_plugins`、`admin_enqueue_scripts`、`admin_init`、`admin_menu`、`admin_notices`、`advanced_woo_discount_rules_adjustment_type`、`advanced_woo_discount_rules_admin_after_load_rule_fields`、`advanced_woo_discount_rules_admin_filter_fields`、`advanced_woo_discount_rules_admin_rule_notices`、`advanced_woo_discount_rules_advance_table_based_on_rule`、`advanced_woo_discount_rules_after_apply_discount`、`advanced_woo_discount_rules_after_bxgy_discount_type_options`、`advanced_woo_discount_rules_after_free_product_added_to_cart`、`advanced_woo_discount_rules_after_free_product_count_updated`、`advanced_woo_discount_rules_after_processed_bogo_free_auto_add`、`advanced_woo_discount_rules_after_save_rule`、`advanced_woo_discount_rules_apply_discount_to_child`、`advanced_woo_discount_rules_apply_discount_to_variants`、`advanced_woo_discount_rules_apply_free_shipping`、`advanced_woo_discount_rules_apply_the_discount_as_fee_in_cart`
- `routes`：0 个不同字面量/标识符；示例 
- `classes`：117 个不同字面量/标识符；示例 `BOGO`、`BXGYAutoAdd`、`BillingCity`、`BuyXGetX`、`BuyXGetY`、`BuyXGetYCheapestFromCategories`、`BuyXGetYCheapestFromProducts`、`BuyXGetYCheapestInCart`、`CartCoupon`、`CartItemProductAttributes`、`CartItemProductCategory`、`CartItemProductCombination`、`CartItemProductOnsale`、`CartItemProductSku`、`CartItemProductTags`、`CartItemProducts`、`CartItemProductsTaxonomy`、`CartItemcategoryCombination`、`CartItemsQuantity`、`CartItemsWeight`
- `functions`：435 个不同字面量/标识符；示例 `__construct`、`__get`、`__isset`、`__set`、`_addCustomSchedule`、`add`、`addAdjustmentType`、`addAdvanceTable`、`addAdvanceTableForBuyXGetY`、`addCheckForUpdatesLink`、`addClassMap`、`addConditional`、`addDebugBarPanel`、`addEventAfterHandleAutoAdd`、`addEventsAfterUpdateOrRemoveCartItem`、`addFields`、`addFilter`、`addFilters`、`addFreeProductCartItemKey`、`addHttpRequestArgFilter`
- `options`：4 个不同字面量/标识符；示例 `active_plugins`、`advanced_woo_discount_rules_licence_status`、`advanced_woo_discount_rules_licence_verified_time`、`gmt_offset`
- `tables`：0 个不同字面量/标识符；示例 

完整列表与每个标识符所属文件在逐文件 JSONL 证据中；不记录选项值、SQL 业务行或支付配置。

## 说明与补丁入口

- `woo-discount-rules-pro/readme.txt`
- `woo-discount-rules-pro/vendor/composer/LICENSE`
- `woo-discount-rules-pro/vendor/yahnis-elsts/plugin-update-checker/README.md`
- `woo-discount-rules-pro/vendor/yahnis-elsts/plugin-update-checker/license.txt`

## 异常与限制

归档展开与文件读取未报告异常。静态规则不解析动态生成的名称，不执行运行时分支，也不判断许可证或支付商户配置是否可用。

## 迁入判定

以 go_wp 现有消费者和实际调用链为准。电商、流量与构建器的人工语义分析分别见同目录专项报告；本文件只证明资料已被展开、校验并静态扫描。
