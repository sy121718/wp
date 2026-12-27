# 插件/woo-cartadicreditopay-google-apple-payment-v4.5.2.zip

本文件由只读静态解析器生成。特征是定位依据，不能替代业务语义、隔离、并发或运行时验证。

- 实际解析输入 SHA-256：`2a5fbf9774b11242f2cb24b9033ea6d515ef5eba1f571ab7b01f875d4730f2f1`
- 原始资料整包 SHA-256：`2a5fbf9774b11242f2cb24b9033ea6d515ef5eba1f571ab7b01f875d4730f2f1`
- 输入来源核验：`original`
- 分类：zip
- 业务域（文件名初筛，需专项按源码核实）：`commerce`
- 临时展开目录：`/tmp/gowp-plugin-research/sources/woo-cartadicreditopay-google-apple-payment-v4.5.2.zip-2a5fbf9774b1`
- 逐文件证据：`/tmp/gowp-plugin-research/evidence/woo-cartadicreditopay-google-apple-payment-v4.5.2.zip-2a5fbf9774b1.jsonl`
- 解析状态：解析完成

## 覆盖

本级 28 个文件，60,833 字节；文本 28 个，60,833 字节，1,875 行；二进制 0 个。嵌套归档单独登记，不把二进制字节称为源码。

## 实际插件入口

- `woo-cartadicreditopay-google-apple-payment/wintopay-ga-payments.php`：Wintopay Google/Apple for WooCommerce；版本 `4.5.2`

## 业务特征及定位

下列次数是源码文本匹配次数，包含测试、翻译或第三方依赖，不能作为已实现功能计数。

- `payment`：127 次；定位：`woo-cartadicreditopay-google-apple-payment/assets/js/checkout_ga.js`、`woo-cartadicreditopay-google-apple-payment/block/class-wintopay-ga-block-support.php`、`woo-cartadicreditopay-google-apple-payment/build/index.js`、`woo-cartadicreditopay-google-apple-payment/class-wintopay-ga-functions.php`、`woo-cartadicreditopay-google-apple-payment/class-wintopay-ga-hooks.php`

## 接口与持久化索引

- `hooks`：8 个不同字面量/标识符；示例 `plugin_action_links_`、`plugins_loaded`、`woocommerce_api_cartadicreditopay_callback_ga`、`woocommerce_blocks_loaded`、`woocommerce_blocks_payment_method_type_registration`、`woocommerce_payment_gateways`、`woocommerce_update_options_payment_gateways_`、`wp_enqueue_scripts`
- `routes`：0 个不同字面量/标识符；示例 
- `classes`：23 个不同字面量/标识符；示例 `GaBaseGateway`、`GaBaseModel`、`GaCallbackFactory`、`GaCallbackModel`、`GaCallbackProcess`、`GaCallbackService`、`GaClient`、`GaConfig`、`GaGatewayFactory`、`GaGatewayService`、`GaHttpHelper`、`GaLocalGateway`、`GaLocalGatewayRequest`、`GaLocalGatewayResponse`、`GaLocalGatewayService`、`GaRedirectModel`、`GaRedirectProcess`、`GaRedirectService`、`GaRequestModel`、`GaResponseModel`
- `functions`：71 个不同字面量/标识符；示例 `__construct`、`api_cartadicreditopay_ga_callback`、`arraySortAndRemoveEmptyParam`、`buildHeader`、`canUpdateOrderStatus`、`cartadicreditopay_add_ga_gateway_class`、`cartadicreditopay_ga_save_trade_id`、`cartadicreditopay_ga_woocommerce_addon_settings_link`、`cartadicreditopay_init_ga_gateway_class`、`checkArrayValueEmpty`、`confirmAmountByCurrency`、`confirmCustomerInfo`、`confirmOrderAndProductAmount`、`create`、`curlGet`、`curlPost`、`formatErrorInfo`、`formatPrivateKey`、`formattedProducts`、`get`
- `options`：7 个不同字面量/标识符；示例 `api_key`、`google_apple_gateways`、`md5_key`、`merchant_id`、`return_url`、`title`、`woocommerce_cartadicreditopay_ga_settings`
- `tables`：0 个不同字面量/标识符；示例 

完整列表与每个标识符所属文件在逐文件 JSONL 证据中；不记录选项值、SQL 业务行或支付配置。

## 说明与补丁入口


## 异常与限制

归档展开与文件读取未报告异常。静态规则不解析动态生成的名称，不执行运行时分支，也不判断许可证或支付商户配置是否可用。

## 迁入判定

以 go_wp 现有消费者和实际调用链为准。电商、流量与构建器的人工语义分析分别见同目录专项报告；本文件只证明资料已被展开、校验并静态扫描。
