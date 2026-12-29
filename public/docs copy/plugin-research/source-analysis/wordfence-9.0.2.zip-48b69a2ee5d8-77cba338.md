# 插件/wordfence-9.0.2.zip

本文件由只读静态解析器生成。特征是定位依据，不能替代业务语义、隔离、并发或运行时验证。

- 实际解析输入 SHA-256：`48b69a2ee5d8cffebb8c312f8a2910dafd4ce2b4cdc17bdb39f88e34e62d61df`
- 原始资料整包 SHA-256：`48b69a2ee5d8cffebb8c312f8a2910dafd4ce2b4cdc17bdb39f88e34e62d61df`
- 输入来源核验：`original`
- 分类：zip
- 业务域（文件名初筛，需专项按源码核实）：`traffic-builder`
- 临时展开目录：`/tmp/gowp-plugin-research/sources/wordfence-9.0.2.zip-48b69a2ee5d8`
- 逐文件证据：`/tmp/gowp-plugin-research/evidence/wordfence-9.0.2.zip-48b69a2ee5d8.jsonl`
- 解析状态：解析完成

## 覆盖

本级 631 个文件，20,774,851 字节；文本 564 个，11,514,759 字节，175,087 行；二进制 67 个。嵌套归档单独登记，不把二进制字节称为源码。

## 实际插件入口

- `wordfence/wordfence.php`：Wordfence Security；版本 `9.0.2`

## 业务特征及定位

下列次数是源码文本匹配次数，包含测试、翻译或第三方依赖，不能作为已实现功能计数。

- `security`：14278 次；定位：`wordfence/css/activity-report-widget.1790780879.css`、`wordfence/css/diff.1790780879.css`、`wordfence/css/fullLog.1790780879.css`、`wordfence/css/iptraf.1790780879.css`、`wordfence/css/license/care-global.1790780879.css`
- `builder`：157 次；定位：`wordfence/lib/wfDateLocalization.php`
- `seo`：55 次；定位：`wordfence/crypto/vendor/paragonie/sodium_compat/src/Compat.php`、`wordfence/crypto/vendor/paragonie/sodium_compat/src/Core/Ristretto255.php`、`wordfence/css/wf-font-awesome.1790780879.css`、`wordfence/js/wordfence.1790780879.js`、`wordfence/lib/wfCrawl.php`
- `subscription_membership`：27 次；定位：`wordfence/css/wf-onboarding.1790780879.css`、`wordfence/js/wordfence.1790780879.js`、`wordfence/lib/wfJavascriptBridge.php`、`wordfence/views/common/unsubscribe.php`
- `performance_media`：12 次；定位：`wordfence/css/wf-adminbar.1790780879.css`、`wordfence/js/admin.ajaxWatcher.1790780879.js`、`wordfence/js/wfpopover.1790780879.js`、`wordfence/lib/wfCache.php`、`wordfence/models/block/wfBlock.php`
- `forms_leads_chat`：2 次；定位：`wordfence/modules/login-security/classes/controller/ajax.php`
- `shipping_tracking`：1 次；定位：`wordfence/license.txt`

## 接口与持久化索引

- `hooks`：228 个不同字面量/标识符；示例 `activated_plugin`、`admin_bar_menu`、`admin_body_class`、`admin_enqueue_scripts`、`admin_head`、`admin_init`、`admin_menu`、`admin_notices`、`admin_print_scripts`、`admin_url`、`all_admin_notices`、`application_password_did_authenticate`、`attribute_escape`、`auth_cookie_expiration`、`authenticate`、`automatic_updates_complete`、`clean_url`、`cron_schedules`、`deleted_user`、`determine_current_user`
- `routes`：1 个不同字面量/标识符；示例 `wordfence/v1`
- `classes`：522 个不同字面量/标识符；示例 `BLAKE2b`、`Bs`、`Cached`、`ChaCha20`、`Class`、`ClassLoader`、`Compat`、`ComposerAutoloaderInit736008d0fa54169b3444ae0f3fc20155`、`ComposerAutoloaderInite213e65b2dafae4ad799b13fe0d36f8e`、`ComposerStaticInit736008d0fa54169b3444ae0f3fc20155`、`ComposerStaticInite213e65b2dafae4ad799b13fe0d36f8e`、`ControlByte`、`Controller_AJAX`、`Controller_CAPTCHA`、`Controller_CLI`、`Controller_CLI_Command`、`Controller_CLI_Grace_Period`、`Controller_CLI_Login_Security_Namespace`、`Controller_CLI_Passkey_Roles`、`Controller_CLI_Passkeys`
- `functions`：4483 个不同字面量/标识符；示例 `A_`、`Aa`、`Ae`、`Af`、`Ai`、`Ak`、`Al`、`An`、`Ao`、`Ar`、`As`、`At`、`Au`、`BA`、`Ba`、`Bc`、`Be`、`Bf`、`Bi`、`Bk`
- `options`：18 个不同字面量/标识符；示例 `active_plugins`、`admin_email`、`blog_charset`、`date_format`、`gmt_offset`、`home`、`iwp_client_action_message_id`、`iwp_client_public_key`、`limit_login_retries`、`rewrite_rules`、`time_format`、`timezone_string`、`wf_plugin_act_error`、`wfls_`、`woocommerce_enable_checkout_login_reminder`、`woocommerce_myaccount_page_id`、`wordfenceActivated`、`wordfence_version`
- `tables`：2 个不同字面量/标识符；示例 `IF`、`schema`

完整列表与每个标识符所属文件在逐文件 JSONL 证据中；不记录选项值、SQL 业务行或支付配置。

## 说明与补丁入口

- `wordfence/crypto/vendor/composer/LICENSE`
- `wordfence/crypto/vendor/paragonie/random_compat/LICENSE`
- `wordfence/crypto/vendor/paragonie/sodium_compat/LICENSE`
- `wordfence/license.txt`
- `wordfence/readme.txt`
- `wordfence/vendor/composer/LICENSE`
- `wordfence/views/common/license.php`

## 异常与限制

归档展开与文件读取未报告异常。静态规则不解析动态生成的名称，不执行运行时分支，也不判断许可证或支付商户配置是否可用。

## 迁入判定

以 go_wp 现有消费者和实际调用链为准。电商、流量与构建器的人工语义分析分别见同目录专项报告；本文件只证明资料已被展开、校验并静态扫描。
