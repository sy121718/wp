# 插件/_trash/product-options-old-versions-20261107/woocommerce-product-options-2.4.0-q3zh-qty8-to-qty9-sku-alias.patch

本文件由只读静态解析器生成。特征是定位依据，不能替代业务语义、隔离、并发或运行时验证。

- 实际解析输入 SHA-256：`06c2ce37404cf4d2d50148d31ad45e7e397fb3ffa3678dd720e6c36f604bb821`
- 原始资料整包 SHA-256：`06c2ce37404cf4d2d50148d31ad45e7e397fb3ffa3678dd720e6c36f604bb821`
- 输入来源核验：`original`
- 分类：standalone
- 业务域（文件名初筛，需专项按源码核实）：`commerce`
- 临时展开目录：`/tmp/gowp-plugin-research/sources/woocommerce-product-options-2.4.0-q3zh-qty8-to-qty9-sku-alias.patch-06c2ce37404c`
- 逐文件证据：`/tmp/gowp-plugin-research/evidence/woocommerce-product-options-2.4.0-q3zh-qty8-to-qty9-sku-alias.patch-06c2ce37404c.jsonl`
- 解析状态：解析完成

## 覆盖

本级 1 个文件，13,798 字节；文本 1 个，13,798 字节，393 行；二进制 0 个。嵌套归档单独登记，不把二进制字节称为源码。

## 业务特征及定位

下列次数是源码文本匹配次数，包含测试、翻译或第三方依赖，不能作为已实现功能计数。

- `bundles_options`：8 次；定位：`woocommerce-product-options-2.4.0-q3zh-qty8-to-qty9-sku-alias.patch`

## 接口与持久化索引

- `hooks`：8 个不同字面量/标识符；示例 `woocommerce_add_to_cart_validation`、`woocommerce_order_status_cancelled`、`woocommerce_order_status_completed`、`woocommerce_order_status_processing`、`woocommerce_product_get_sku`、`woocommerce_product_object_updated_props`、`woocommerce_product_variation_get_sku`、`wpo_choice_stock_sync_manual`
- `routes`：0 个不同字面量/标识符；示例 
- `classes`：0 个不同字面量/标识符；示例 
- `functions`：13 个不同字面量/标识符；示例 `cache_loaded_sku`、`decode_choices_column`、`find_choice`、`get_product_by_sku`、`is_option_choice_product`、`original_sku`、`prune_sku_aliases`、`register`、`resolve_product_by_sku`、`resolve_sku`、`sku_alias_map`、`sync_product_sku`、`validate_add_to_cart`
- `options`：0 个不同字面量/标识符；示例 
- `tables`：0 个不同字面量/标识符；示例 

完整列表与每个标识符所属文件在逐文件 JSONL 证据中；不记录选项值、SQL 业务行或支付配置。

## 说明与补丁入口

- `woocommerce-product-options-2.4.0-q3zh-qty8-to-qty9-sku-alias.patch`

## 异常与限制

归档展开与文件读取未报告异常。静态规则不解析动态生成的名称，不执行运行时分支，也不判断许可证或支付商户配置是否可用。

## 迁入判定

以 go_wp 现有消费者和实际调用链为准。电商、流量与构建器的人工语义分析分别见同目录专项报告；本文件只证明资料已被展开、校验并静态扫描。
