# 插件/rapidchat-1.0.0.zip

本文件由只读静态解析器生成。特征是定位依据，不能替代业务语义、隔离、并发或运行时验证。

- 实际解析输入 SHA-256：`f45ff20db1b6742c71d9639d891c4c557f5b518335469c8edb1c6f5c1153a765`
- 原始资料整包 SHA-256：`f45ff20db1b6742c71d9639d891c4c557f5b518335469c8edb1c6f5c1153a765`
- 输入来源核验：`original`
- 分类：zip
- 业务域（文件名初筛，需专项按源码核实）：`traffic-builder`
- 临时展开目录：`/tmp/gowp-plugin-research/sources/rapidchat-1.0.0.zip-f45ff20db1b6`
- 逐文件证据：`/tmp/gowp-plugin-research/evidence/rapidchat-1.0.0.zip-f45ff20db1b6.jsonl`
- 解析状态：解析完成

## 覆盖

本级 286 个文件，537,143 字节；文本 32 个，450,766 字节，14,637 行；二进制 254 个。嵌套归档单独登记，不把二进制字节称为源码。

## 实际插件入口

- `rapidchat/rapidchat.php`：RapidChat；版本 `1.0.0`

## 业务特征及定位

下列次数是源码文本匹配次数，包含测试、翻译或第三方依赖，不能作为已实现功能计数。

- `forms_leads_chat`：2577 次；定位：`rapidchat/css/admin.css`、`rapidchat/css/style.css`、`rapidchat/init.php`、`rapidchat/js/admin.js`、`rapidchat/js/chat-widget.js`
- `security`：15 次；定位：`rapidchat/main/auth.php`、`rapidchat/main/engine/attachment.php`、`rapidchat/main/engine/conversation.php`、`rapidchat/main/engine/customer.php`、`rapidchat/main/engine/message.php`
- `performance_media`：2 次；定位：`rapidchat/main/engine/attachment.php`

## 接口与持久化索引

- `hooks`：102 个不同字面量/标识符；示例 `add_user_role`、`admin_enqueue_scripts`、`admin_init`、`admin_menu`、`admin_notices`、`delete_user`、`plugin_action_links_`、`plugins_loaded`、`rapidchat_`、`rapidchat_admin_menu`、`rapidchat_admin_menu_pages`、`rapidchat_admin_script_data`、`rapidchat_after_widget_render`、`rapidchat_ajax_map`、`rapidchat_attachment_mimes`、`rapidchat_before_conversation_deleted`、`rapidchat_before_guest_logout`、`rapidchat_before_widget_render`、`rapidchat_conversation_before_messages`、`rapidchat_conversation_claim_actions`
- `routes`：1 个不同字面量/标识符；示例 `rapid_chat`
- `classes`：2 个不同字面量/标识符；示例 `RapidChat_Guest_Controller`、`RapidChat_Operator_Controller`
- `functions`：294 个不同字面量/标识符；示例 `activate`、`addTagToDOM`、`adjustBrightness`、`appendMessage`、`appendPendingMessage`、`appendPendingNote`、`applyDetailsState`、`autogrow`、`chatAction`、`check_cap`、`check_delete_auth`、`check_flows_auth`、`check_guest_auth`、`check_guest_nonce`、`check_operator_auth`、`clearAttachmentPreview`、`closeLightbox`、`closeWidget`、`close_conversation`、`continuesRun`
- `options`：23 个不同字面量/标识符；示例 `date_format`、`rapidchat_auto_display`、`rapidchat_brand_title`、`rapidchat_caps_version`、`rapidchat_db_version`、`rapidchat_geolocate`、`rapidchat_greeting_desc`、`rapidchat_greeting_title`、`rapidchat_home_action_sub`、`rapidchat_home_action_title`、`rapidchat_offline_message`、`rapidchat_operator_roles`、`rapidchat_prechat_intro_text`、`rapidchat_prechat_intro_title`、`rapidchat_prechat_require_message`、`rapidchat_prechat_show_message`、`rapidchat_primary_color`、`rapidchat_schema_missing`、`rapidchat_show_home_tab`、`rapidchat_trust_proxy`
- `tables`：0 个不同字面量/标识符；示例 

完整列表与每个标识符所属文件在逐文件 JSONL 证据中；不记录选项值、SQL 业务行或支付配置。

## 说明与补丁入口

- `rapidchat/license.txt`
- `rapidchat/readme.txt`

## 异常与限制

归档展开与文件读取未报告异常。静态规则不解析动态生成的名称，不执行运行时分支，也不判断许可证或支付商户配置是否可用。

## 迁入判定

以 go_wp 现有消费者和实际调用链为准。电商、流量与构建器的人工语义分析分别见同目录专项报告；本文件只证明资料已被展开、校验并静态扫描。
