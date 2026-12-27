# 插件/kadence-pro-1.1.7.zip

本文件由只读静态解析器生成。特征是定位依据，不能替代业务语义、隔离、并发或运行时验证。

- 实际解析输入 SHA-256：`27ec778215e067e899c93c850654d5d3863a165f1c4d3f4037787a57df8da77b`
- 原始资料整包 SHA-256：`27ec778215e067e899c93c850654d5d3863a165f1c4d3f4037787a57df8da77b`
- 输入来源核验：`original`
- 分类：zip
- 业务域（文件名初筛，需专项按源码核实）：`traffic-builder`
- 临时展开目录：`/tmp/gowp-plugin-research/sources/kadence-pro-1.1.7.zip-27ec778215e0`
- 逐文件证据：`/tmp/gowp-plugin-research/evidence/kadence-pro-1.1.7.zip-27ec778215e0.jsonl`
- 解析状态：解析完成

## 覆盖

本级 279 个文件，6,501,435 字节；文本 277 个，6,458,493 字节，56,713 行；二进制 2 个。嵌套归档单独登记，不把二进制字节称为源码。

## 实际插件入口

- `kadence-pro/kadence-pro.php`：Kadence Pro - Premium addon for the Kadence Theme；版本 `1.1.7`

## 业务特征及定位

下列次数是源码文本匹配次数，包含测试、翻译或第三方依赖，不能作为已实现功能计数。

- `builder`：70 次；定位：`kadence-pro/build/ace-html.js`、`kadence-pro/build/adv-page-meta.js`、`kadence-pro/build/dashboard.js`、`kadence-pro/build/mega-menu.js`、`kadence-pro/build/meta.asset.php`
- `bundles_options`：23 次；定位：
- `seo`：19 次；定位：`kadence-pro/build/mega-menu.js`、`kadence-pro/build/meta.js`、`kadence-pro/dist/advanced-pages/advanced-pages-init.php`、`kadence-pro/dist/advanced-pages/templates/kadence-adv-page-single.php`、`kadence-pro/dist/build/advanced-page-meta-controls.css`
- `subscription_membership`：19 次；定位：`kadence-pro/changelog.txt`、`kadence-pro/dist/woocommerce-addons/hooks.php`、`kadence-pro/dist/woocommerce-addons/src/single-ajax-add-to-cart.js`、`kadence-pro/dist/woocommerce-addons.php`、`kadence-pro/readme.txt`
- `payment`：6 次；定位：`kadence-pro/build/mega-menu.js`、`kadence-pro/dist/mega-menu/fa-icons.php`
- `performance_media`：4 次；定位：`kadence-pro/build/ace-html.js`、`kadence-pro/dist/advanced-pages/templates/kadence-adv-page-single.php`、`kadence-pro/dist/infinite-scroll/src/infinite-scroll.js`
- `affiliate_funnel`：3 次；定位：`kadence-pro/build/mega-menu.js`、`kadence-pro/dist/mega-menu/fa-icons.php`

## 接口与持久化索引

- `hooks`：262 个不同字面量/标识符；示例 `add_meta_boxes`、`admin_action_kadence_duplicate_{$slug}`、`admin_bar_menu`、`admin_enqueue_scripts`、`admin_footer`、`admin_head`、`admin_init`、`admin_notices`、`after_setup_theme`、`before_kadence_logo_output`、`before_kadence_mobile_logo_output`、`body_class`、`brizy_content`、`content_save_pre`、`create_term`、`current_screen`、`customize_controls_enqueue_scripts`、`customize_register`、`customizer_widgets_section_args`、`delete_gravatars_folder`
- `routes`：3 个不同字面量/标识符；示例 `kadence-pro/ace-html`、`kadence_breadcrumbs`、`kadence_dark_mode`
- `classes`：179 个不同字面量/标识符；示例 `API`、`Abstract_Provider`、`Action_Manager`、`Advanced_Pages_Controller`、`Ai`、`Ajax`、`App`、`Archive_Meta`、`Auth_Url`、`Auth_Url_Builder`、`Auth_Url_Cache_Decorator`、`Authorize_Button_Controller`、`Authorizer`、`BinProxyWrapper`、`BuilderInterface`、`CallableBuilder`、`Checks`、`ClassBuilder`、`ClassLoader`、`Client`
- `functions`：1214 个不同字面量/标识符；示例 `Ae`、`Background`、`Be`、`Bn`、`Br`、`CDATA`、`Ce`、`CharacterBuffer`、`Characters`、`Cn`、`Co`、`Combinator`、`Comment`、`Cr`、`Ct`、`DTD`、`De`、`Dl`、`Document`、`DocumentFragment`
- `options`：22 个不同字面量/标识符；示例 `blog_charset`、`blog_public`、`elementor_cpt_support`、`gmt_offset`、`kadence-theme-pro-license-updated`、`kadence_build_child_defaults_activation`、`kadence_pro_theme_config`、`kadence_theme_pro_no_theme_notice`、`kadence_woocommerce_elementor_pro_activation`、`kt_api_manager_kadence_amp_activated`、`kt_api_manager_kadence_pricing_table_activated`、`kt_api_manager_kadence_woo_template_builder_activated`、`ktp_api_manager`、`siteurl`、`stellarwp_uplink_license_key_kadence-conversions`、`stellarwp_uplink_license_key_kadence-galleries`、`stellarwp_uplink_license_key_kadence-pattern-hub`、`stellarwp_uplink_license_key_kadence-shop-kit`、`stellarwp_uplink_license_key_kadence-theme-pro`、`time_format`
- `tables`：2 个不同字面量/标识符；示例 `Element`、`Maintenance`

完整列表与每个标识符所属文件在逐文件 JSONL 证据中；不记录选项值、SQL 业务行或支付配置。

## 说明与补丁入口

- `kadence-pro/changelog.txt`
- `kadence-pro/includes/uplink/admin-views/license-admin.css`
- `kadence-pro/includes/uplink/admin-views/license-admin.js`
- `kadence-pro/readme.txt`
- `kadence-pro/vendor/composer/LICENSE`
- `kadence-pro/vendor/vendor-prefixed/stellarwp/uplink/src/Uplink/Admin/License_Field.php`
- `kadence-pro/vendor/vendor-prefixed/stellarwp/uplink/src/Uplink/Auth/License/License_Manager.php`
- `kadence-pro/vendor/vendor-prefixed/stellarwp/uplink/src/Uplink/Resources/License.php`

## 异常与限制

归档展开与文件读取未报告异常。静态规则不解析动态生成的名称，不执行运行时分支，也不判断许可证或支付商户配置是否可用。

## 迁入判定

以 go_wp 现有消费者和实际调用链为准。电商、流量与构建器的人工语义分析分别见同目录专项报告；本文件只证明资料已被展开、校验并静态扫描。
