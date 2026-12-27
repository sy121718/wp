# 插件/revslider-7.2.7.zip

本文件由只读静态解析器生成。特征是定位依据，不能替代业务语义、隔离、并发或运行时验证。

- 实际解析输入 SHA-256：`45ac439ae061888ed1ac0ecbe0ab9b9653c9e152c6c0e75dfba2021a64d1aa0e`
- 原始资料整包 SHA-256：`45ac439ae061888ed1ac0ecbe0ab9b9653c9e152c6c0e75dfba2021a64d1aa0e`
- 输入来源核验：`original`
- 分类：zip
- 业务域（文件名初筛，需专项按源码核实）：`traffic-builder`
- 临时展开目录：`/tmp/gowp-plugin-research/sources/revslider-7.2.7.zip-45ac439ae061`
- 逐文件证据：`/tmp/gowp-plugin-research/evidence/revslider-7.2.7.zip-45ac439ae061.jsonl`
- 解析状态：解析完成

## 覆盖

本级 2210 个文件，25,858,083 字节；文本 1844 个，14,235,366 字节，118,797 行；二进制 366 个。嵌套归档单独登记，不把二进制字节称为源码。

## 实际插件入口

- `revslider/revslider.php`：Slider Revolution；版本 `7.2.7`

## 业务特征及定位

下列次数是源码文本匹配次数，包含测试、翻译或第三方依赖，不能作为已实现功能计数。

- `builder`：7978 次；定位：`revslider/core/admin/assets/css/base-rtl.css`、`revslider/core/admin/assets/css/base.css`、`revslider/core/admin/assets/js/dashboard.js`、`revslider/core/admin/assets/js/editor/editor.js`、`revslider/core/admin/assets/js/library/lib.js`
- `performance_media`：1075 次；定位：`revslider/core/admin/assets/css/base.css`、`revslider/core/admin/assets/css/editor.css`、`revslider/core/admin/assets/css/imgeditor.css`、`revslider/core/admin/assets/css/library.css`、`revslider/core/admin/assets/js/dashboard.js`
- `subscription_membership`：78 次；定位：`revslider/core/admin/assets/js/tools/motionpathhelper.js`、`revslider/core/admin/assets/js/tools/wavesurfer.min.js`、`revslider/core/admin/views/popups.php`、`revslider/core/public/css/fonts/material/MaterialIcons-Regular.ijmap.txt`、`revslider/core/public/css/fonts/material/MaterialIcons-Regular.svg`
- `security`：23 次；定位：`revslider/core/src/Core/Ai.php`、`revslider/core/src/Core/Api.php`、`revslider/core/src/Core/External/Facebook.php`、`revslider/core/src/Core/License.php`、`revslider/core/src/Core/LoadBalancer.php`
- `gift_credit_rewards`：17 次；定位：`revslider/core/public/css/fonts/material/MaterialIcons-Regular.ijmap.txt`、`revslider/core/public/css/fonts/material/MaterialIcons-Regular.svg`、`revslider/core/public/css/fonts/material/codepoints`、`revslider/core/public/css/fonts/material/codepoints.json`、`revslider/core/public/css/fonts/material/codepoints.scss`
- `seo`：12 次；定位：`revslider/core/admin/includes/alias-lexicon.json`、`revslider/core/public/css/fonts/font-awesome/css/font-awesome.css`、`revslider/core/public/css/fonts/font-awesome/fonts/fontawesome-webfont.svg`、`revslider/core/src/Core/Registry.php`、`revslider/wordpress/admin/includes/shortcode_generator/shortcode_generator.class.php`

## 接口与持久化索引

- `hooks`：365 个不同字面量/标识符；示例 `RCB/Blocker/InlineScript/IsBlocked`、`activated_plugin`、`added_post_meta`、`admin_body_class`、`admin_enqueue_scripts`、`admin_footer`、`admin_head`、`admin_init`、`admin_menu`、`admin_notices`、`after_plugin_row_`、`after_setup_theme`、`all_plugins`、`autoptimize_filter_compatibility_revslider_remover_active`、`autoptimize_filter_js_exclude`、`before_woocommerce_init`、`betheme_slug`、`block_categories`、`block_categories_all`、`block_editor_settings_all`
- `routes`：4 个不同字面量/标识符；示例 `rev_slider`、`revslider/v1`、`revslider_divi`、`sr7`
- `classes`：185 个不同字面量/标识符；示例 `Addons`、`Ai`、`Ajax`、`Api`、`Assets`、`Autoloader`、`Base`、`BuilderApi`、`Cache`、`ColorEasing`、`Colorpicker`、`Common`、`ContentSource`、`Context`、`Data`、`Database`、`Dialect`、`E86E`、`EditorEnvironment`、`Environment`
- `functions`：2653 个不同字面量/标识符；示例 `Ae`、`Ah`、`Am`、`An`、`Ap`、`At`、`Be`、`Bf`、`BidiSpan`、`Bm`、`BranchChunk`、`Bt`、`Cm`、`CodeMirror`、`Context`、`Cp`、`De`、`Df`、`Display`、`Dm`
- `options`：60 个不同字面量/标识符；示例 `active_plugins`、`addons`、`blog_charset`、`date_format`、`library`、`page_for_posts`、`page_on_front`、`revslider-additions`、`revslider-addons`、`revslider-code`、`revslider-connection`、`revslider-deregister-popup`、`revslider-global-settings`、`revslider-latest-version`、`revslider-library-check`、`revslider-library-hash`、`revslider-nav-preset-default`、`revslider-notices`、`revslider-notices-dc`、`revslider-stable-version`
- `tables`：4 个不同字面量/标识符；示例 `definition`、`on`、`statement`、`wp_posts`

完整列表与每个标识符所属文件在逐文件 JSONL 证据中；不记录选项值、SQL 业务行或支付配置。

## 说明与补丁入口

- `revslider/core/src/Core/License.php`

## 异常与限制

归档展开与文件读取未报告异常。静态规则不解析动态生成的名称，不执行运行时分支，也不判断许可证或支付商户配置是否可用。

## 迁入判定

以 go_wp 现有消费者和实际调用链为准。电商、流量与构建器的人工语义分析分别见同目录专项报告；本文件只证明资料已被展开、校验并静态扫描。
