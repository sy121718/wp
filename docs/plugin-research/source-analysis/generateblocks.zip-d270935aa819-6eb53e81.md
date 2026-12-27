# 插件/generateblocks.zip

本文件由只读静态解析器生成。特征是定位依据，不能替代业务语义、隔离、并发或运行时验证。

- 实际解析输入 SHA-256：`d270935aa81900889c8487c636e9a0f49e4cc655caebf3e4870e0b2b45c978b9`
- 原始资料整包 SHA-256：`d270935aa81900889c8487c636e9a0f49e4cc655caebf3e4870e0b2b45c978b9`
- 输入来源核验：`original`
- 分类：zip
- 业务域（文件名初筛，需专项按源码核实）：`traffic-builder`
- 临时展开目录：`/tmp/gowp-plugin-research/sources/generateblocks.zip-d270935aa819`
- 逐文件证据：`/tmp/gowp-plugin-research/evidence/generateblocks.zip-d270935aa819.jsonl`
- 解析状态：解析完成

## 覆盖

本级 140 个文件，4,309,931 字节；文本 132 个，4,205,929 字节，21,072 行；二进制 8 个。嵌套归档单独登记，不把二进制字节称为源码。

## 实际插件入口

- `generateblocks/plugin.php`：GenerateBlocks；版本 `2.4.1`

## 业务特征及定位

下列次数是源码文本匹配次数，包含测试、翻译或第三方依赖，不能作为已实现功能计数。

- `builder`：336 次；定位：`generateblocks/dist/block-styles-imported.asset.php`、`generateblocks/dist/block-styles.js`、`generateblocks/dist/blocks/element/index.asset.php`、`generateblocks/dist/blocks/element/index.js`、`generateblocks/dist/blocks/loop-item/index.asset.php`
- `shipping_tracking`：10 次；定位：`generateblocks/dist/blocks/element/index.js`、`generateblocks/dist/blocks/loop-item/index.js`、`generateblocks/dist/blocks/looper/index.js`、`generateblocks/dist/blocks/media/index.js`、`generateblocks/dist/blocks/query/index.js`
- `payment`：2 次；定位：`generateblocks/dist/styles-builder.js`
- `seo`：1 次；定位：`generateblocks/includes/class-meta-handler.php`
- `performance_media`：1 次；定位：`generateblocks/includes/functions.php`

## 接口与持久化索引

- `hooks`：139 个不同字面量/标识符；示例 `admin_body_class`、`admin_enqueue_scripts`、`admin_init`、`admin_menu`、`admin_notices`、`admin_print_scripts-$settings`、`admin_print_styles-$dashboard`、`after_setup_theme`、`block_categories_all`、`block_editor_settings_all`、`customize_save_after`、`enqueue_block_editor_assets`、`excerpt_allowed_blocks`、`excerpt_allowed_wrapper_blocks`、`excerpt_length`、`excerpt_more`、`generateblocks_after_container_close`、`generateblocks_after_container_open`、`generateblocks_allow_dynamic_data_in_event_handlers`、`generateblocks_allowed_option_keys_rest_api`
- `routes`：8 个不同字面量/标识符；示例 `generateblocks/button`、`generateblocks/button-container`、`generateblocks/container`、`generateblocks/grid`、`generateblocks/headline`、`generateblocks/image`、`generateblocks/query-loop`、`generateblocks/v1`
- `classes`：80 个不同字面量/标识符；示例 `Au`、`Bc`、`Cu`、`GenerateBlocks_Block`、`GenerateBlocks_Block_Button`、`GenerateBlocks_Block_Button_Container`、`GenerateBlocks_Block_Container`、`GenerateBlocks_Block_Element`、`GenerateBlocks_Block_Grid`、`GenerateBlocks_Block_Headline`、`GenerateBlocks_Block_Image`、`GenerateBlocks_Block_Loop_Item`、`GenerateBlocks_Block_Looper`、`GenerateBlocks_Block_Media`、`GenerateBlocks_Block_Query`、`GenerateBlocks_Block_Query_Loop`、`GenerateBlocks_Block_Query_No_Results`、`GenerateBlocks_Block_Query_Page_Numbers`、`GenerateBlocks_Block_Shape`、`GenerateBlocks_Block_Text`
- `functions`：878 个不同字面量/标识符；示例 `Aa`、`Ac`、`Ad`、`Ae`、`Ai`、`Al`、`Ao`、`Ar`、`At`、`Au`、`Ba`、`Bd`、`Be`、`Bi`、`Bn`、`Bo`、`Br`、`Bt`、`Ca`、`Cc`
- `options`：15 个不同字面量/标识符；示例 `_transient_timeout_`、`date_format`、`gb_use_v1_blocks`、`generate_settings`、`generateblocks`、`generateblocks_do_activation_redirect`、`generateblocks_dynamic_css_posts`、`generateblocks_dynamic_css_time`、`generateblocks_pattern_libraries`、`generateblocks_version`、`page_for_posts`、`posts_per_page`、`sticky_posts`、`widget_block`、`woocommerce_shop_page_id`
- `tables`：0 个不同字面量/标识符；示例 

完整列表与每个标识符所属文件在逐文件 JSONL 证据中；不记录选项值、SQL 业务行或支付配置。

## 说明与补丁入口

- `generateblocks/readme.txt`

## 异常与限制

归档展开与文件读取未报告异常。静态规则不解析动态生成的名称，不执行运行时分支，也不判断许可证或支付商户配置是否可用。

## 迁入判定

以 go_wp 现有消费者和实际调用链为准。电商、流量与构建器的人工语义分析分别见同目录专项报告；本文件只证明资料已被展开、校验并静态扫描。
