# 主题/woodmart/woodmart.zip!woodmart/inc/plugins/woodmart-core.zip

本文件由只读静态解析器生成。特征是定位依据，不能替代业务语义、隔离、并发或运行时验证。

- 实际解析输入 SHA-256：`ce6a692d112ccb9af27b37f4acd33f65a2312b21fa1cbc6d4b2251a5bab87e87`
- 原始资料整包 SHA-256：`ce6a692d112ccb9af27b37f4acd33f65a2312b21fa1cbc6d4b2251a5bab87e87`
- 输入来源核验：`original`
- 分类：zip
- 业务域（文件名初筛，需专项按源码核实）：`traffic-builder`
- 临时展开目录：`/tmp/gowp-plugin-research/sources/woodmart-core.zip-ce6a692d112c`
- 逐文件证据：`/tmp/gowp-plugin-research/evidence/woodmart-core.zip-ce6a692d112c.jsonl`
- 解析状态：解析完成

## 覆盖

本级 43 个文件，279,238 字节；文本 43 个，279,238 字节，8,541 行；二进制 0 个。嵌套归档单独登记，不把二进制字节称为源码。

## 实际插件入口

- `woodmart-core/woodmart-core.php`：Woodmart Core；版本 `1.1.8`

## 业务特征及定位

下列次数是源码文本匹配次数，包含测试、翻译或第三方依赖，不能作为已实现功能计数。

- `cart_recovery`：11 次；定位：`woodmart-core/class-post-types.php`
- `builder`：3 次；定位：`woodmart-core/importer/class-import.php`
- `discount_pricing`：2 次；定位：`woodmart-core/class-post-types.php`
- `forms_leads_chat`：2 次；定位：`woodmart-core/inc/shortcodes.php`

## 接口与持久化索引

- `hooks`：42 个不同字面量/标识符；示例 `add_meta_boxes`、`anr_get_option`、`dokan_register_nonce_check`、`http_request_timeout`、`import_allow_create_users`、`import_allow_fetch_attachments`、`import_attachment_size_limit`、`import_end`、`import_post_meta`、`import_post_meta_key`、`import_start`、`import_term_meta`、`import_term_meta_key`、`init`、`pre_option_woocommerce_registration_generate_username`、`widget_text`、`widgets_init`、`woocommerce_save_account_details`、`woodmart_alt_auth_method`、`woodmart_downloader_images_from_cdn`
- `routes`：180 个不同字面量/标识符；示例 `author_area`、`banners_carousel`、`cms_block`、`cms_block_cat`、`extra_menu`、`extra_menu_list`、`gallery`、`html_block`、`portfolio`、`pricing_plan`、`pricing_tables`、`products_tab`、`products_tabs`、`project-cat`、`promo_banner`、`social_buttons`、`team_member`、`testimonial`、`testimonials`、`user_panel`
- `classes`：31 个不同字面量/标识符；示例 `Auth`、`FacebookStrategy`、`GoogleStrategy`、`Import`、`OAuthConsumer`、`OAuthDataStore`、`OAuthException`、`OAuthRequest`、`OAuthServer`、`OAuthSignatureMethod`、`OAuthSignatureMethod_HMAC_SHA1`、`OAuthSignatureMethod_PLAINTEXT`、`OAuthSignatureMethod_RSA_SHA1`、`OAuthToken`、`OAuthUtil`、`Opauth`、`OpauthStrategy`、`OpauthStrategyTest`、`OpauthTest`、`Post_Types`
- `functions`：203 个不同字面量/标识符；示例 `__construct`、`__toString`、`accessTokenURL`、`add_signature_method`、`allow_create_users`、`allow_fetch_attachments`、`arbritary`、`auth`、`authenticateURL`、`author_select`、`authorizeURL`、`backfill_attachment_urls`、`backfill_parents`、`bought_together`、`build_http_query`、`build_signature`、`bump_request_timeout`、`callAction`、`callback`、`cdata`
- `options`：3 个不同字面量/标识符；示例 `default_role`、`wd_imported_data_`、`{$tax}_children`
- `tables`：0 个不同字面量/标识符；示例 

完整列表与每个标识符所属文件在逐文件 JSONL 证据中；不记录选项值、SQL 业务行或支付配置。

## 说明与补丁入口

- `woodmart-core/vendor/opauth/facebook/README.md`
- `woodmart-core/vendor/opauth/google/README.md`
- `woodmart-core/vendor/opauth/opauth/README.md`
- `woodmart-core/vendor/opauth/opauth/example/README.md`
- `woodmart-core/vendor/opauth/opauth/lib/Opauth/LICENSE`
- `woodmart-core/vendor/opauth/opauth/lib/Opauth/Strategy/README.md`

## 异常与限制

归档展开与文件读取未报告异常。静态规则不解析动态生成的名称，不执行运行时分支，也不判断许可证或支付商户配置是否可用。

## 迁入判定

以 go_wp 现有消费者和实际调用链为准。电商、流量与构建器的人工语义分析分别见同目录专项报告；本文件只证明资料已被展开、校验并静态扫描。
