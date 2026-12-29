# 插件/wp-rocket.zip

本文件由只读静态解析器生成。特征是定位依据，不能替代业务语义、隔离、并发或运行时验证。

- 实际解析输入 SHA-256：`2229d292f68beb6efbe376832caf4b9ae31304b8e6b8f20cb45fc02458b251db`
- 原始资料整包 SHA-256：`2229d292f68beb6efbe376832caf4b9ae31304b8e6b8f20cb45fc02458b251db`
- 输入来源核验：`original`
- 分类：zip
- 业务域（文件名初筛，需专项按源码核实）：`traffic-builder`
- 临时展开目录：`/tmp/gowp-plugin-research/sources/wp-rocket.zip-2229d292f68b`
- 逐文件证据：`/tmp/gowp-plugin-research/evidence/wp-rocket.zip-2229d292f68b.jsonl`
- 解析状态：解析完成

## 覆盖

本级 1624 个文件，21,919,993 字节；文本 1576 个，18,730,452 字节，500,474 行；二进制 48 个。嵌套归档单独登记，不把二进制字节称为源码。

## 实际插件入口

- `wp-rocket/inc/Dependencies/ActionScheduler/action-scheduler.php`：Action Scheduler；版本 `3.9.0`
- `wp-rocket/vendor/wordpress/mcp-adapter/mcp-adapter.php`：MCP Adapter；版本 `0.5.0`
- `wp-rocket/wp-rocket.php`：WP Rocket；版本 `3.23.2.2`

## 业务特征及定位

下列次数是源码文本匹配次数，包含测试、翻译或第三方依赖，不能作为已实现功能计数。

- `performance_media`：6921 次；定位：`wp-rocket/assets/css/wpr-admin.css`、`wp-rocket/assets/css/wpr-admin.min.css`、`wp-rocket/assets/js/cpcss-removal.js`、`wp-rocket/assets/js/cpcss-removal.min.js`、`wp-rocket/assets/js/lazyload/11.0.6/lazyload.js`
- `subscription_membership`：2078 次；定位：`wp-rocket/assets/css/wpr-admin.css`、`wp-rocket/assets/css/wpr-admin.min.css`、`wp-rocket/assets/js/wpr-admin.js`、`wp-rocket/assets/js/wpr-admin.min.js`、`wp-rocket/composer.lock`
- `seo`：1114 次；定位：`wp-rocket/inc/3rd-party/plugins/varnish-http-purge.php`、`wp-rocket/inc/3rd-party/themes/studiopress.php`、`wp-rocket/inc/Addon/Cloudflare/Subscriber.php`、`wp-rocket/inc/Dependencies/ActionScheduler/classes/data-stores/ActionScheduler_HybridStore.php`、`wp-rocket/inc/Dependencies/Monolog/Handler/StreamHandler.php`
- `security`：635 次；定位：`wp-rocket/composer.json`、`wp-rocket/inc/Addon/Sucuri/Subscriber.php`、`wp-rocket/inc/Engine/Admin/Beacon/Beacon.php`、`wp-rocket/inc/Engine/Admin/Settings/Page.php`、`wp-rocket/inc/Engine/Admin/Settings/Settings.php`
- `builder`：385 次；定位：`wp-rocket/assets/js/elementor-animation.js`、`wp-rocket/assets/js/elementor-animation1.2.6.js`、`wp-rocket/composer.json`、`wp-rocket/dynamic-lists-delayjs.json`、`wp-rocket/dynamic-lists.json`
- `affiliate_funnel`：68 次；定位：`wp-rocket/assets/css/wpr-admin.css`、`wp-rocket/assets/css/wpr-admin.min.css`、`wp-rocket/assets/js/wpr-admin.js`、`wp-rocket/assets/js/wpr-admin.min.js`、`wp-rocket/dynamic-lists-delayjs.json`
- `forms_leads_chat`：29 次；定位：`wp-rocket/assets/js/wpr-admin.js`、`wp-rocket/composer.lock`、`wp-rocket/dynamic-lists-delayjs.json`、`wp-rocket/dynamic-lists.json`、`wp-rocket/inc/Dependencies/ActionScheduler/classes/abstracts/ActionScheduler_Abstract_ListTable.php`
- `bundles_options`：7 次；定位：`wp-rocket/dynamic-lists-delayjs.json`、`wp-rocket/dynamic-lists.json`
- `gift_credit_rewards`：7 次；定位：`wp-rocket/dynamic-lists-delayjs.json`
- `discount_pricing`：5 次；定位：`wp-rocket/dynamic-lists-delayjs.json`、`wp-rocket/vendor/voku/simple_html_dom/src/voku/helper/HtmlDomParser.php`
- `shipping_tracking`：2 次；定位：`wp-rocket/inc/Dependencies/ActionScheduler/license.txt`、`wp-rocket/vendor/wp-media/mcp-oauth/LICENSE`

## 接口与持久化索引

- `hooks`：727 个不同字面量/标识符；示例 `acf/save_post`、`action_scheduler/created_table`、`action_scheduler/migrate_action_dry_run`、`action_scheduler/migrate_action_failed`、`action_scheduler/migrate_action_incomplete`、`action_scheduler/migrated_action`、`action_scheduler/migration_batch_complete`、`action_scheduler/migration_batch_size`、`action_scheduler/migration_batch_starting`、`action_scheduler/migration_complete`、`action_scheduler/migration_config`、`action_scheduler/migration_interval`、`action_scheduler/no_action_to_migrate`、`action_scheduler/progress_tick`、`action_scheduler_admin_notice_html`、`action_scheduler_admin_view_class`、`action_scheduler_after_execute`、`action_scheduler_after_process_queue`、`action_scheduler_allow_async_request_runner`、`action_scheduler_async_request_sleep_seconds`
- `routes`：0 个不同字面量/标识符；示例 
- `classes`：1000 个不同字面量/标识符；示例 `AJAXControllerTrait`、`AMP`、`APIClient`、`APIKey`、`APIKeyFactory`、`AbilitiesInterface`、`AbilityArgumentNormalizer`、`AboveTheFold`、`AbstractAPIClient`、`AbstractASQueue`、`AbstractCSSOptimization`、`AbstractContext`、`AbstractDataManager`、`AbstractDataTransferObject`、`AbstractDomParser`、`AbstractEnum`、`AbstractExtension`、`AbstractFileSystem`、`AbstractGFOptimization`、`AbstractHandler`
- `functions`：4674 个不同字面量/标识符；示例 `At`、`Ct`、`Dt`、`Function`、`It`、`LazyLoad`、`Mt`、`PageManager`、`RocketBrowserCompatibilityChecker`、`Rt`、`St`、`Tt`、`__call`、`__callStatic`、`__clone`、`__construct`、`__destruct`、`__get`、`__invoke`、`__isset`
- `options`：80 个不同字面量/标识符；示例 `active_plugins`、`aioseop_options`、`automatic_platform_optimization`、`automatic_platform_optimization_cache_by_device_type`、`autoptimize_css`、`autoptimize_css_aggregate`、`autoptimize_css_defer`、`autoptimize_css_include_inline`、`autoptimize_html`、`autoptimize_imgopt_settings`、`autoptimize_js`、`autoptimize_js_aggregate`、`autoptimize_uucss_settings`、`bigcommerce_account_page_id`、`bigcommerce_address_page_id`、`bigcommerce_cart_page_id`、`bigcommerce_checkout_page_id`、`bigcommerce_login_page_id`、`bigcommerce_orders_page_id`、`blog_charset`
- `tables`：1 个不同字面量/标识符；示例 `statement`

完整列表与每个标识符所属文件在逐文件 JSONL 证据中；不记录选项值、SQL 业务行或支付配置。

## 说明与补丁入口

- `wp-rocket/SECURITY.md`
- `wp-rocket/inc/Dependencies/ActionScheduler/changelog.txt`
- `wp-rocket/inc/Dependencies/ActionScheduler/license.txt`
- `wp-rocket/inc/Dependencies/ActionScheduler/readme.txt`
- `wp-rocket/vendor/cloudflare/cf-ip-rewrite/readme.md`
- `wp-rocket/vendor/composer/LICENSE`
- `wp-rocket/vendor/symfony/css-selector/CHANGELOG.md`
- `wp-rocket/vendor/symfony/css-selector/LICENSE`
- `wp-rocket/vendor/symfony/css-selector/README.md`
- `wp-rocket/vendor/symfony/polyfill-php80/LICENSE`
- `wp-rocket/vendor/symfony/polyfill-php80/README.md`
- `wp-rocket/vendor/voku/simple_html_dom/.github/CONTRIBUTING.md`
- `wp-rocket/vendor/voku/simple_html_dom/.github/ISSUE_TEMPLATE.md`
- `wp-rocket/vendor/voku/simple_html_dom/CHANGELOG`
- `wp-rocket/vendor/voku/simple_html_dom/LICENSE`
- `wp-rocket/vendor/voku/simple_html_dom/README.md`
- `wp-rocket/vendor/voku/simple_html_dom/README_API.md`
- `wp-rocket/vendor/voku/simple_html_dom/build/docs/api.md`
- `wp-rocket/vendor/wordpress/mcp-adapter/LICENSE.md`
- `wp-rocket/vendor/wordpress/mcp-adapter/README.md`
- `wp-rocket/vendor/wordpress/php-mcp-schema/CHANGELOG.md`
- `wp-rocket/vendor/wordpress/php-mcp-schema/LICENSE.md`
- `wp-rocket/vendor/wordpress/php-mcp-schema/README.md`
- `wp-rocket/vendor/wp-media/mcp-oauth/LICENSE`
- `wp-rocket/views/settings/page-sections/license.php`
- `wp-rocket/views/settings/partials/rocket-insights/license-banner-plan-price.php`
- `wp-rocket/views/settings/partials/rocket-insights/license-banner.php`

## 异常与限制

归档展开与文件读取未报告异常。静态规则不解析动态生成的名称，不执行运行时分支，也不判断许可证或支付商户配置是否可用。

## 迁入判定

以 go_wp 现有消费者和实际调用链为准。电商、流量与构建器的人工语义分析分别见同目录专项报告；本文件只证明资料已被展开、校验并静态扫描。
