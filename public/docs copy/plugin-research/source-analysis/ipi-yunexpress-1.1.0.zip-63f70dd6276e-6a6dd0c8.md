# 插件/ipi-yunexpress-1.1.0.zip

本文件由只读静态解析器生成。特征是定位依据，不能替代业务语义、隔离、并发或运行时验证。

- 实际解析输入 SHA-256：`63f70dd6276e4bbe5cf08818770e42dbacdf4a6abc0a1f302d490d019ea3c9f5`
- 原始资料整包 SHA-256：`63f70dd6276e4bbe5cf08818770e42dbacdf4a6abc0a1f302d490d019ea3c9f5`
- 输入来源核验：`original`
- 分类：zip
- 业务域（文件名初筛，需专项按源码核实）：`commerce`
- 临时展开目录：`/tmp/gowp-plugin-research/sources/ipi-yunexpress-1.1.0.zip-63f70dd6276e`
- 逐文件证据：`/tmp/gowp-plugin-research/evidence/ipi-yunexpress-1.1.0.zip-63f70dd6276e.jsonl`
- 解析状态：解析完成

## 覆盖

本级 5 个文件，52,348 字节；文本 5 个，52,348 字节，1,849 行；二进制 0 个。嵌套归档单独登记，不把二进制字节称为源码。

## 实际插件入口

- `ipi-yunexpress/ipi-yunexpress.php`：IPI 云途物流；版本 `1.1.0`

## 业务特征及定位

下列次数是源码文本匹配次数，包含测试、翻译或第三方依赖，不能作为已实现功能计数。

- `shipping_tracking`：114 次；定位：`ipi-yunexpress/includes/class-yp-admin.php`、`ipi-yunexpress/includes/class-yp-api.php`、`ipi-yunexpress/includes/class-yp-settings.php`、`ipi-yunexpress/includes/class-yp-shipping-method.php`、`ipi-yunexpress/ipi-yunexpress.php`
- `bundles_options`：1 次；定位：`ipi-yunexpress/includes/class-yp-admin.php`

## 接口与持久化索引

- `hooks`：13 个不同字面量/标识符；示例 `admin_notices`、`admin_post_ipi_yp_download_label`、`admin_post_ipi_yp_ship_order`、`init`、`plugins_loaded`、`woocommerce_admin_order_data_after_shipping_address`、`woocommerce_admin_process_product_object`、`woocommerce_product_options_general_product_data`、`woocommerce_settings_ipi-yunexpress`、`woocommerce_settings_tabs_array`、`woocommerce_shipping_methods`、`woocommerce_update_options_ipi-yunexpress`、`woocommerce_update_options_shipping_`
- `routes`：0 个不同字面量/标识符；示例 
- `classes`：4 个不同字面量/标识符；示例 `API`、`Admin`、`Settings`、`Shipping_Method`
- `functions`：53 个不同字面量/标识符；示例 `__construct`、`action_url`、`add_tab`、`all`、`base_url`、`build_payload`、`calculate_shipping`、`cancel_order`、`cheapest_relevant`、`clear_token_cache`、`collapse_quotes`、`create_order`、`declared_total`、`default_dimensions`、`default_weight`、`defaults`、`fetch_rate`、`from_settings`、`fx_rate`、`get`
- `options`：13 个不同字面量/标识符；示例 `battery_tag`、`channel`、`default_dimension`、`default_weight`、`fallback_cost`、`free_over`、`fx_mode`、`fx_rate`、`markup`、`min_fee`、`title`、`woocommerce_dimension_unit`、`woocommerce_weight_unit`
- `tables`：0 个不同字面量/标识符；示例 

完整列表与每个标识符所属文件在逐文件 JSONL 证据中；不记录选项值、SQL 业务行或支付配置。

## 说明与补丁入口


## 异常与限制

归档展开与文件读取未报告异常。静态规则不解析动态生成的名称，不执行运行时分支，也不判断许可证或支付商户配置是否可用。

## 迁入判定

以 go_wp 现有消费者和实际调用链为准。电商、流量与构建器的人工语义分析分别见同目录专项报告；本文件只证明资料已被展开、校验并静态扫描。
