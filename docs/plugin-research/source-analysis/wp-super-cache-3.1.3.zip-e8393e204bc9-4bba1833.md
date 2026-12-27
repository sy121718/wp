# 插件/wp-super-cache-3.1.3.zip

本文件由只读静态解析器生成。特征是定位依据，不能替代业务语义、隔离、并发或运行时验证。

- 实际解析输入 SHA-256：`e8393e204bc9e69ec876b5ecb419df25651fb25b791029063d5c7e52fe98bc02`
- 原始资料整包 SHA-256：`e8393e204bc9e69ec876b5ecb419df25651fb25b791029063d5c7e52fe98bc02`
- 输入来源核验：`original`
- 分类：zip
- 业务域（文件名初筛，需专项按源码核实）：`traffic-builder`
- 临时展开目录：`/tmp/gowp-plugin-research/sources/wp-super-cache-3.1.3.zip-e8393e204bc9`
- 逐文件证据：`/tmp/gowp-plugin-research/evidence/wp-super-cache-3.1.3.zip-e8393e204bc9.jsonl`
- 解析状态：解析完成

## 覆盖

本级 92 个文件，3,492,928 字节；文本 73 个，1,990,300 字节，42,952 行；二进制 19 个。嵌套归档单独登记，不把二进制字节称为源码。

## 实际插件入口

- `wp-super-cache/wp-cache.php`：WP Super Cache；版本 `3.1.3`

## 业务特征及定位

下列次数是源码文本匹配次数，包含测试、翻译或第三方依赖，不能作为已实现功能计数。

- `gift_credit_rewards`：12 次；定位：
- `seo`：9 次；定位：`wp-super-cache/readme.txt`、`wp-super-cache/wp-cache-phase2.php`
- `performance_media`：3 次；定位：`wp-super-cache/partials/easy.php`、`wp-super-cache/readme.txt`、`wp-super-cache/wp-cache-phase2.php`
- `forms_leads_chat`：2 次；定位：`wp-super-cache/SECURITY.md`、`wp-super-cache/src/device-detection/class-user-agent-info.php`
- `builder`：1 次；定位：`wp-super-cache/js/admin.js`

## 接口与持久化索引

- `hooks`：94 个不同字面量/标识符；示例 `admin_bar_menu`、`admin_enqueue_scripts`、`admin_footer`、`admin_init`、`admin_menu`、`admin_notices`、`after_plugin_row`、`all_supercache_filenames`、`cached_mobile_browsers`、`cached_mobile_groups`、`cached_mobile_prefixes`、`clean_post_cache`、`comment_form`、`comment_post`、`dashmenu`、`delete_post`、`do_createsupercache`、`edit_comment`、`edit_post`、`edit_user_profile_update`
- `routes`：0 个不同字面量/标识符；示例 
- `classes`：18 个不同字面量/标识符；示例 `Device_Detection`、`User_Agent_Info`、`WP_Super_Cache_Rest_Delete_Cache`、`WP_Super_Cache_Rest_Get_Cache`、`WP_Super_Cache_Rest_Get_Plugins`、`WP_Super_Cache_Rest_Get_Settings`、`WP_Super_Cache_Rest_Get_Stats`、`WP_Super_Cache_Rest_Get_Status`、`WP_Super_Cache_Rest_Preload`、`WP_Super_Cache_Rest_Test_Cache`、`WP_Super_Cache_Rest_Update_Plugins`、`WP_Super_Cache_Rest_Update_Settings`、`WP_Super_Cache_Router`、`WP_Super_Cache_Settings_Map`、`constants`、`definition`、`is`、`providing`
- `functions`：411 个不同字面量/标识符；示例 `RecursiveFolderDelete`、`__construct`、`add_action`、`add_cache_disabled_status`、`add_cacheaction`、`add_compression_status`、`add_mod_rewrite_rules`、`add_php_mod_rewrite_status`、`add_preload_status`、`add_rewrite_status`、`awaitingmoderation_action`、`awaitingmoderation_actions`、`callback`、`check_up_on_preloading`、`clear_post_supercache`、`comment_form_lockdown_message`、`create_item_permissions_check`、`delete_cache_dashboard`、`delete_item_permissions_check`、`detect_blackberry_browser_version`
- `options`：29 个不同字面量/标识符；示例 `admin_email`、`blog_charset`、`category_base`、`gmt_offset`、`gzipcompression`、`home`、`html_type`、`ossdl_cname`、`ossdl_https`、`ossdl_off_blog_url`、`ossdl_off_cdn_url`、`ossdl_off_exclude`、`ossdl_off_include_dirs`、`page_for_posts`、`page_on_front`、`permalink_structure`、`preload_cache_counter`、`show_on_front`、`siteurl`、`super_cache_meta`
- `tables`：1 个不同字面量/标识符；示例 `the`

完整列表与每个标识符所属文件在逐文件 JSONL 证据中；不记录选项值、SQL 业务行或支付配置。

## 说明与补丁入口

- `wp-super-cache/LICENSE.txt`
- `wp-super-cache/SECURITY.md`
- `wp-super-cache/readme.txt`

## 异常与限制

归档展开与文件读取未报告异常。静态规则不解析动态生成的名称，不执行运行时分支，也不判断许可证或支付商户配置是否可用。

## 迁入判定

以 go_wp 现有消费者和实际调用链为准。电商、流量与构建器的人工语义分析分别见同目录专项报告；本文件只证明资料已被展开、校验并静态扫描。
