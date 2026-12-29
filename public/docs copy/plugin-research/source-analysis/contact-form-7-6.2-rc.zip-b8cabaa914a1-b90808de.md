# 插件/contact-form-7-6.2-rc.zip

本文件由只读静态解析器生成。特征是定位依据，不能替代业务语义、隔离、并发或运行时验证。

- 实际解析输入 SHA-256：`b8cabaa914a1319fec20d0e1328f6aadb26324b6b2aba68564197122ebcc7f14`
- 原始资料整包 SHA-256：`b8cabaa914a1319fec20d0e1328f6aadb26324b6b2aba68564197122ebcc7f14`
- 输入来源核验：`original`
- 分类：zip
- 业务域（文件名初筛，需专项按源码核实）：`traffic-builder`
- 临时展开目录：`/tmp/gowp-plugin-research/sources/contact-form-7-6.2-rc.zip-b8cabaa914a1`
- 逐文件证据：`/tmp/gowp-plugin-research/evidence/contact-form-7-6.2-rc.zip-b8cabaa914a1.jsonl`
- 解析状态：解析完成

## 覆盖

本级 205 个文件，1,066,103 字节；文本 193 个，1,003,700 字节，36,202 行；二进制 12 个。嵌套归档单独登记，不把二进制字节称为源码。

## 实际插件入口

- `contact-form-7/wp-contact-form-7.php`：Contact Form 7；版本 `6.2-rc`

## 业务特征及定位

下列次数是源码文本匹配次数，包含测试、翻译或第三方依赖，不能作为已实现功能计数。

- `forms_leads_chat`：1498 次；定位：`contact-form-7/admin/admin.php`、`contact-form-7/admin/contact-forms.php`、`contact-form-7/admin/dashboard.php`、`contact-form-7/admin/edit-contact-form.php`、`contact-form-7/admin/includes/admin-functions.php`
- `payment`：51 次；定位：`contact-form-7/modules/stripe/api.php`、`contact-form-7/modules/stripe/index.js`、`contact-form-7/modules/stripe/stripe.php`
- `seo`：25 次；定位：`contact-form-7/admin/admin.php`、`contact-form-7/includes/file.php`、`contact-form-7/includes/formatting.php`、`contact-form-7/includes/pipe.php`、`contact-form-7/includes/swv/swv.php`
- `builder`：10 次；定位：`contact-form-7/admin/edit-contact-form.php`、`contact-form-7/includes/block-editor/block-editor.php`、`contact-form-7/includes/block-editor/block.json`、`contact-form-7/includes/block-editor/index.asset.php`、`contact-form-7/includes/block-editor/index.js`
- `performance_media`：8 次；定位：`contact-form-7/includes/swv/js/index.js`、`contact-form-7/vendor/rocklobsterinc/swv/src/Rules/FileRule.php`

## 接口与持久化索引

- `hooks`：148 个不同字面量/标识符；示例 `activate_`、`admin_enqueue_scripts`、`admin_init`、`admin_menu`、`deprecated_hook_trigger_error`、`doihelper_init`、`init`、`load-`、`map_meta_cap`、`parse_request`、`phpmailer_init`、`plugin_action_links`、`plugins_loaded`、`rest_api_init`、`set_screen_option_wpcf7_contact_forms_per_page`、`shutdown`、`wp_ajax_wpcf7-dashboard-widgets`、`wp_ajax_wpcf7-sendinblue-contact-lists`、`wp_ajax_wpcf7-sendinblue-email-template`、`wp_enqueue_scripts`
- `routes`：2 个不同字面量/标识符；示例 `contact-form`、`contact-form-7`
- `classes`：126 个不同字面量/标识符；示例 `AbstractRule`、`AllRule`、`AllRuleTest`、`AnyRule`、`AnyRuleTest`、`ClassLoader`、`ComposerAutoloaderInitf850b4a531317914b9045752ab7ba3f8`、`ComposerStaticInitf850b4a531317914b9045752ab7ba3f8`、`CompositeRule`、`DateRule`、`DateRuleTest`、`DayofweekRule`、`DayofweekRuleTest`、`EmailRule`、`EmailRuleTest`、`EnumRule`、`EnumRuleTest`、`File`、`FileInterface`、`FileMock`
- `functions`：703 个不同字面量/标识符；示例 `__construct`、`__destruct`、`__get`、`accepted`、`add`、`addClassMap`、`addPsr4`、`addRule`、`add_category`、`add_consent`、`add_error`、`add_extra_attachments`、`add_panel`、`add_pipe`、`add_result_props`、`add_rule`、`add_service`、`add_spam_log`、`add_uploaded_file`、`additional_headers`
- `options`：40 个不同字面量/标识符；示例 `action`、`admin_email`、`akismet`、`amount`、`appearance`、`autocomplete`、`blog_charset`、`bulk_validate`、`capture`、`class`、`cols`、`currency`、`data`、`date_format`、`default`、`disallowed_keys`、`do_not_heat`、`filetypes`、`format`、`html_type`
- `tables`：0 个不同字面量/标识符；示例 

完整列表与每个标识符所属文件在逐文件 JSONL 证据中；不记录选项值、SQL 业务行或支付配置。

## 说明与补丁入口

- `contact-form-7/languages/readme.txt`
- `contact-form-7/license.txt`
- `contact-form-7/readme.txt`

## 异常与限制

归档展开与文件读取未报告异常。静态规则不解析动态生成的名称，不执行运行时分支，也不判断许可证或支付商户配置是否可用。

## 迁入判定

以 go_wp 现有消费者和实际调用链为准。电商、流量与构建器的人工语义分析分别见同目录专项报告；本文件只证明资料已被展开、校验并静态扫描。
