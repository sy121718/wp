# 插件/autoptimize-3.1.15.1.zip

本文件由只读静态解析器生成。特征是定位依据，不能替代业务语义、隔离、并发或运行时验证。

- 实际解析输入 SHA-256：`c72271afbea3dacddade3b3ba21544b96b33d017db04d09a40775e6c7e1e5cdc`
- 原始资料整包 SHA-256：`c72271afbea3dacddade3b3ba21544b96b33d017db04d09a40775e6c7e1e5cdc`
- 输入来源核验：`original`
- 分类：zip
- 业务域（文件名初筛，需专项按源码核实）：`traffic-builder`
- 临时展开目录：`/tmp/gowp-plugin-research/sources/autoptimize-3.1.15.1.zip-c72271afbea3`
- 逐文件证据：`/tmp/gowp-plugin-research/evidence/autoptimize-3.1.15.1.zip-c72271afbea3.jsonl`
- 解析状态：解析完成

## 覆盖

本级 80 个文件，932,758 字节；文本 75 个，918,361 字节，20,129 行；二进制 5 个。嵌套归档单独登记，不把二进制字节称为源码。

## 实际插件入口

- `autoptimize/autoptimize.php`：Autoptimize；版本 `3.1.15.1`

## 业务特征及定位

下列次数是源码文本匹配次数，包含测试、翻译或第三方依赖，不能作为已实现功能计数。

- `performance_media`：777 次；定位：`autoptimize/classes/autoptimizeCache.php`、`autoptimize/classes/autoptimizeCacheChecker.php`、`autoptimize/classes/autoptimizeConfig.php`、`autoptimize/classes/autoptimizeCriticalCSSBase.php`、`autoptimize/classes/autoptimizeCriticalCSSCore.php`
- `builder`：27 次；定位：`autoptimize/classes/autoptimizeCompatibility.php`、`autoptimize/classes/autoptimizeConfig.php`、`autoptimize/classes/autoptimizeExtra.php`、`autoptimize/classes/autoptimizeHTML.php`、`autoptimize/classes/autoptimizeMain.php`
- `affiliate_funnel`：16 次；定位：`autoptimize/classes/autoptimizeImages.php`、`autoptimize/classes/autoptimizePartners.php`、`autoptimize/classes/autoptimizeProTab.php`
- `subscription_membership`：5 次；定位：`autoptimize/classes/autoptimizeCriticalCSSCore.php`、`autoptimize/classes/autoptimizeProTab.php`、`autoptimize/classes/autoptimizeVersionUpdatesHandler.php`、`autoptimize/classes/critcss-inc/admin_settings_explain.php`、`autoptimize/readme.txt`
- `seo`：4 次；定位：`autoptimize/classes/autoptimizeBase.php`、`autoptimize/classes/autoptimizeUtils.php`
- `security`：2 次；定位：`autoptimize/readme.txt`

## 接口与持久化索引

- `hooks`：305 个不同字面量/标识符；示例 `add_meta_boxes`、`admin_bar_menu`、`admin_enqueue_scripts`、`admin_footer`、`admin_init`、`admin_menu`、`admin_notices`、`admin_print_scripts-`、`admin_print_styles-`、`ao_ccss_keychecker`、`ao_ccss_maintenance`、`ao_ccss_queue`、`ao_ccss_queue_schedule`、`autoptimize_action_cache_file_created`、`autoptimize_action_cachepurged`、`autoptimize_action_ccss_ajax_all_css_removed`、`autoptimize_action_ccss_ajax_css_changed`、`autoptimize_action_ccss_ajax_css_removed`、`autoptimize_action_ccss_cron_rule_saved`、`autoptimize_action_ccss_cron_rule_updated`
- `routes`：0 个不同字面量/标识符；示例 
- `classes`：47 个不同字面量/标识符；示例 `AO_Minify_HTML`、`Colors`、`JSMin`、`JSMin_UnterminatedCommentException`、`JSMin_UnterminatedRegExpException`、`JSMin_UnterminatedStringException`、`Minifier`、`PAnD`、`Utils`、`and`、`autoptimizeBase`、`autoptimizeCLI`、`autoptimizeCSSmin`、`autoptimizeCache`、`autoptimizeCacheChecker`、`autoptimizeCompatibility`、`autoptimizeConfig`、`autoptimizeCriticalCSSBase`、`autoptimizeCriticalCSSCore`、`autoptimizeCriticalCSSCron`
- `functions`：477 个不同字面量/标识符；示例 `EpochToDate`、`__construct`、`_commentCB`、`_needsCdata`、`_outsideTagCB`、`_removeCdata`、`_removeDataURICB`、`_removePreCB`、`_removeScriptCB`、`_removeStyleCB`、`_removeTextareaCB`、`_reservePlace`、`action`、`addEditRow`、`add_admin_menu`、`add_critcss_admin_menu`、`add_critcss_tabs`、`add_extra_tab`、`add_hooks`、`add_imgopt_tab`
- `options`：90 个不同字面量/标识符；示例 `WpFastestCache`、`additional`、`admin_email`、`ao_ccss_options_group`、`autoptimize`、`autoptimize_cache_clean`、`autoptimize_cache_fallback`、`autoptimize_cache_nogzip`、`autoptimize_cachesize_notice`、`autoptimize_ccss_`、`autoptimize_ccss_additional`、`autoptimize_ccss_debug`、`autoptimize_ccss_deferjquery`、`autoptimize_ccss_domain`、`autoptimize_ccss_finclude`、`autoptimize_ccss_forcepath`、`autoptimize_ccss_key`、`autoptimize_ccss_keyst`、`autoptimize_ccss_loggedin`、`autoptimize_ccss_noptimize`
- `tables`：0 个不同字面量/标识符；示例 

完整列表与每个标识符所属文件在逐文件 JSONL 证据中；不记录选项值、SQL 业务行或支付配置。

## 说明与补丁入口

- `autoptimize/LICENSE`
- `autoptimize/classes/external/php/persist-admin-notices-dismissal/README.md`
- `autoptimize/readme.txt`

## 异常与限制

归档展开与文件读取未报告异常。静态规则不解析动态生成的名称，不执行运行时分支，也不判断许可证或支付商户配置是否可用。

## 迁入判定

以 go_wp 现有消费者和实际调用链为准。电商、流量与构建器的人工语义分析分别见同目录专项报告；本文件只证明资料已被展开、校验并静态扫描。
