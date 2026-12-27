# 插件/advanced-custom-fields-6.8.10.zip

本文件由只读静态解析器生成。特征是定位依据，不能替代业务语义、隔离、并发或运行时验证。

- 实际解析输入 SHA-256：`7ffd410175d2ad642b80dabc8752c771b2d94f33abc73f95d97f1306fde23760`
- 原始资料整包 SHA-256：`7ffd410175d2ad642b80dabc8752c771b2d94f33abc73f95d97f1306fde23760`
- 输入来源核验：`original`
- 分类：zip
- 业务域（文件名初筛，需专项按源码核实）：`traffic-builder`
- 临时展开目录：`/tmp/gowp-plugin-research/sources/advanced-custom-fields-6.8.10.zip-7ffd410175d2`
- 逐文件证据：`/tmp/gowp-plugin-research/evidence/advanced-custom-fields-6.8.10.zip-7ffd410175d2.jsonl`
- 解析状态：解析完成

## 覆盖

本级 624 个文件，28,938,815 字节；文本 524 个，20,750,241 字节，503,663 行；二进制 100 个。嵌套归档单独登记，不把二进制字节称为源码。

## 实际插件入口

- `advanced-custom-fields/acf.php`：Advanced Custom Fields；版本 `6.8.10`

## 业务特征及定位

下列次数是源码文本匹配次数，包含测试、翻译或第三方依赖，不能作为已实现功能计数。

- `seo`：558 次；定位：`advanced-custom-fields/assets/build/js/acf-field-group.min.js`、`advanced-custom-fields/lang/acf-bn_BD.l10n.php`、`advanced-custom-fields/lang/acf-cs_CZ.l10n.php`、`advanced-custom-fields/lang/acf-de_DE.l10n.php`、`advanced-custom-fields/lang/acf-de_DE_formal.l10n.php`
- `bundles_options`：547 次；定位：`advanced-custom-fields/assets/build/css/acf-field-group.min.css`、`advanced-custom-fields/assets/build/css/acf-input.min.css`、`advanced-custom-fields/assets/build/js/acf-field-group.min.js`、`advanced-custom-fields/assets/build/js/acf-input.min.js`、`advanced-custom-fields/includes/acf-field-functions.php`
- `builder`：397 次；定位：`advanced-custom-fields/acf.php`、`advanced-custom-fields/assets/build/css/acf-global.min.css`、`advanced-custom-fields/assets/build/css/acf-input.min.css`、`advanced-custom-fields/assets/build/js/acf-input.min.js`、`advanced-custom-fields/assets/build/js/acf.min.js`
- `affiliate_funnel`：160 次；定位：`advanced-custom-fields/acf.php`、`advanced-custom-fields/assets/build/css/acf-global.min.css`、`advanced-custom-fields/includes/admin/admin.php`、`advanced-custom-fields/includes/admin/views/acf-field-group/pro-features.php`、`advanced-custom-fields/includes/admin/views/global/navigation.php`
- `performance_media`：154 次；定位：`advanced-custom-fields/includes/fields/class-acf-field-link.php`、`advanced-custom-fields/includes/fields/class-acf-field-select.php`、`advanced-custom-fields/includes/rest-api/class-acf-rest-api.php`、`advanced-custom-fields/lang/acf-bn_BD.l10n.php`、`advanced-custom-fields/lang/acf-ca.l10n.php`
- `subscription_membership`：148 次；定位：`advanced-custom-fields/assets/build/css/acf-global.min.css`、`advanced-custom-fields/includes/admin/views/acf-field-group/pro-features.php`、`advanced-custom-fields/includes/admin/views/global/navigation.php`、`advanced-custom-fields/lang/acf-cs_CZ.l10n.php`、`advanced-custom-fields/lang/acf-da_DK.l10n.php`
- `shipping_tracking`：8 次；定位：`advanced-custom-fields/src/AI/GEO/data/compatible-properties.php`、`advanced-custom-fields/src/AI/GEO/data/property-domains.php`、`advanced-custom-fields/src/AI/GEO/data/property-ranges.php`、`advanced-custom-fields/src/AI/GEO/data/type-hierarchy.php`
- `forms_leads_chat`：3 次；定位：`advanced-custom-fields/includes/forms/form-front.php`、`advanced-custom-fields/includes/forms/form-user.php`、`advanced-custom-fields/readme.txt`
- `security`：1 次；定位：`advanced-custom-fields/readme.txt`

## 接口与持久化索引

- `hooks`：550 个不同字面量/标识符；示例 `_wp_post_revision_field_{$name}`、`_wp_post_revision_fields`、`_wp_put_post_revision`、`acf/acf_get_posts/args`、`acf/acf_get_posts/results`、`acf/activated_pro`、`acf/add_meta_boxes`、`acf/admin/acf_url_utm_parameters`、`acf/admin/prevent_escaped_html_notice`、`acf/admin/show_email_opt_in_banner`、`acf/admin/toolbar`、`acf/admin_enqueue_scripts`、`acf/admin_footer`、`acf/admin_head`、`acf/admin_print_footer_scripts`、`acf/admin_print_scripts`、`acf/admin_print_uploader_scripts`、`acf/ajax/check_screen/response`、`acf/ajax/query_users/args`、`acf/ajax/query_users/init`
- `routes`：7 个不同字面量/标识符；示例 `acf`、`acf-field`、`acf-field-group`、`acf-post-type`、`acf-taxonomy`、`{$post_type_key}`、`{$taxonomy_key}`
- `classes`：186 个不同字面量/标识符；示例 `ACF`、`ACF_Admin`、`ACF_Admin_Email_Opt_In_Banner`、`ACF_Admin_Field_Groups`、`ACF_Admin_Internal_Post_Type`、`ACF_Admin_Internal_Post_Type_List`、`ACF_Admin_Notice`、`ACF_Admin_Options_Preview`、`ACF_Admin_Post_Types`、`ACF_Admin_Post_type`、`ACF_Admin_Taxonomies`、`ACF_Admin_Taxonomy`、`ACF_Admin_Tool`、`ACF_Admin_Tool_Export`、`ACF_Admin_Tool_Import`、`ACF_Admin_Upgrade`、`ACF_Ajax`、`ACF_Ajax_Check_Screen`、`ACF_Ajax_Local_JSON_Diff`、`ACF_Ajax_Query`
- `functions`：1270 个不同字面量/标识符；示例 `AjaxAdapter`、`AllowClear`、`ArrayAdapter`、`AttachBody`、`AttachContainer`、`BaseAdapter`、`BaseConstructor`、`BaseSelection`、`CloseOnSelect`、`ContainerCSS`、`DecoratedClass`、`Defaults`、`Dropdown`、`DropdownCSS`、`EventRelay`、`HidePlaceholder`、`InfiniteScroll`、`InitSelection`、`InputData`、`MaximumInputLength`
- `options`：17 个不同字面量/标识符；示例 `acf_escaped_html_log`、`acf_escaped_html_notice_dismissed`、`acf_first_activated_version`、`acf_version`、`acf_will_escape_html_log`、`active_plugins`、`cptui_post_types`、`cptui_taxonomies`、`date_format`、`db_version`、`default_role`、`page_for_posts`、`page_on_front`、`time_format`、`{$prefix}{$id}_{$name}`、`{$s}_size_h`、`{$s}_size_w`
- `tables`：2 个不同字面量/标识符；示例 `Media`、`post`

完整列表与每个标识符所属文件在逐文件 JSONL 证据中；不记录选项值、SQL 业务行或支付配置。

## 说明与补丁入口

- `advanced-custom-fields/README.md`
- `advanced-custom-fields/readme.txt`
- `advanced-custom-fields/vendor/composer/LICENSE`

## 异常与限制

归档展开与文件读取未报告异常。静态规则不解析动态生成的名称，不执行运行时分支，也不判断许可证或支付商户配置是否可用。

## 迁入判定

以 go_wp 现有消费者和实际调用链为准。电商、流量与构建器的人工语义分析分别见同目录专项报告；本文件只证明资料已被展开、校验并静态扫描。
