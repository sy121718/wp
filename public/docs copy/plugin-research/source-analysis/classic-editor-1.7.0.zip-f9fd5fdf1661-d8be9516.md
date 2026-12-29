# 插件/classic-editor-1.7.0.zip

本文件由只读静态解析器生成。特征是定位依据，不能替代业务语义、隔离、并发或运行时验证。

- 实际解析输入 SHA-256：`f9fd5fdf166186c5345bb5a84164abf83194968a746498658b44e2d41bf894fe`
- 原始资料整包 SHA-256：`f9fd5fdf166186c5345bb5a84164abf83194968a746498658b44e2d41bf894fe`
- 输入来源核验：`original`
- 分类：zip
- 业务域（文件名初筛，需专项按源码核实）：`traffic-builder`
- 临时展开目录：`/tmp/gowp-plugin-research/sources/classic-editor-1.7.0.zip-f9fd5fdf1661`
- 逐文件证据：`/tmp/gowp-plugin-research/evidence/classic-editor-1.7.0.zip-f9fd5fdf1661.jsonl`
- 解析状态：解析完成

## 覆盖

本级 6 个文件，125,600 字节；文本 6 个，125,600 字节，3,004 行；二进制 0 个。嵌套归档单独登记，不把二进制字节称为源码。

## 实际插件入口

- `classic-editor/classic-editor.php`：Classic Editor；版本 `1.7.0`

## 业务特征及定位

下列次数是源码文本匹配次数，包含测试、翻译或第三方依赖，不能作为已实现功能计数。

- `builder`：164 次；定位：`classic-editor/classic-editor.php`、`classic-editor/readme.txt`
- `forms_leads_chat`：1 次；定位：`classic-editor/scripts/post.js`

## 接口与持久化索引

- `hooks`：32 个不同字面量/标识符；示例 `add_meta_boxes`、`admin_head-edit.php`、`admin_init`、`admin_print_styles`、`block_editor_settings`、`block_editor_settings_all`、`classic_editor_enabled_editors_for_post`、`classic_editor_enabled_editors_for_post_type`、`classic_editor_network_default_settings`、`classic_editor_plugin_settings`、`display_post_states`、`edit_form_after_title`、`edit_form_top`、`edit_user_profile`、`edit_user_profile_update`、`enqueue_block_editor_assets`、`get_edit_post_link`、`gutenberg_can_edit_post`、`gutenberg_can_edit_post_type`、`network_admin_plugin_action_links`
- `routes`：0 个不同字面量/标识符；示例 
- `classes`：3 个不同字面量/标识符；示例 `Classic_Editor`、`definition`、`to`
- `functions`：45 个不同字面量/标识符；示例 `__construct`、`activate`、`add_edit_links`、`add_edit_php_inline_style`、`add_meta_box`、`add_post_state`、`add_redirect_helper`、`add_settings_link`、`can_edit_post_type`、`choose_editor`、`do_meta_box`、`dragging`、`editPermalink`、`endDrag`、`enqueue_block_editor_scripts`、`get_edit_post_link`、`get_edited_post_id`、`get_enabled_editors_for_post`、`get_enabled_editors_for_post_type`、`get_settings`
- `options`：3 个不同字面量/标识符；示例 `classic-editor-allow-users`、`classic-editor-replace`、`writing`
- `tables`：0 个不同字面量/标识符；示例 

完整列表与每个标识符所属文件在逐文件 JSONL 证据中；不记录选项值、SQL 业务行或支付配置。

## 说明与补丁入口

- `classic-editor/LICENSE.md`
- `classic-editor/readme.txt`

## 异常与限制

归档展开与文件读取未报告异常。静态规则不解析动态生成的名称，不执行运行时分支，也不判断许可证或支付商户配置是否可用。

## 迁入判定

以 go_wp 现有消费者和实际调用链为准。电商、流量与构建器的人工语义分析分别见同目录专项报告；本文件只证明资料已被展开、校验并静态扫描。
