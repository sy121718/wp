# 主题/astra/astra-addon.zip

本文件由只读静态解析器生成。特征是定位依据，不能替代业务语义、隔离、并发或运行时验证。

- 实际解析输入 SHA-256：`c254a5fea73cc042149d872fc7d33b26d884c8c1421df82cf58c02ac92c041fe`
- 原始资料整包 SHA-256：`c254a5fea73cc042149d872fc7d33b26d884c8c1421df82cf58c02ac92c041fe`
- 输入来源核验：`original`
- 分类：zip
- 业务域（文件名初筛，需专项按源码核实）：`traffic-builder`
- 临时展开目录：`/tmp/gowp-plugin-research/sources/astra-addon.zip-c254a5fea73c`
- 逐文件证据：`/tmp/gowp-plugin-research/evidence/astra-addon.zip-c254a5fea73c.jsonl`
- 解析状态：解析完成

## 覆盖

本级 1105 个文件，17,515,753 字节；文本 1037 个，16,500,974 字节，244,842 行；二进制 68 个。嵌套归档单独登记，不把二进制字节称为源码。

## 实际插件入口

- `astra-addon/admin/bsf-core/index.php`：Brainstorm Core；版本 `1.0`
- `astra-addon/astra-addon.php`：Astra Pro；版本 `4.13.7`

## 业务特征及定位

下列次数是源码文本匹配次数，包含测试、翻译或第三方依赖，不能作为已实现功能计数。

- `builder`：442 次；定位：`astra-addon/addons/advanced-headers/classes/dynamic.css.php`、`astra-addon/addons/advanced-hooks/assets/css/minified/astra-advanced-hooks-admin-edit-rtl.min.css`、`astra-addon/addons/advanced-hooks/assets/css/minified/astra-advanced-hooks-admin-edit.min.css`、`astra-addon/addons/advanced-hooks/assets/css/minified/astra-hooks-sticky-header-footer-rtl.min.css`、`astra-addon/addons/advanced-hooks/assets/css/minified/astra-hooks-sticky-header-footer.min.css`
- `performance_media`：285 次；定位：`astra-addon/addons/advanced-hooks/react/package-lock.json`、`astra-addon/addons/advanced-hooks/react/webpack.config.js`、`astra-addon/addons/nav-menu/react/package-lock.json`、`astra-addon/addons/woocommerce/assets/js/minified/tinyslider.min.js`、`astra-addon/addons/woocommerce/assets/js/unminified/tinyslider.js`
- `affiliate_funnel`：225 次；定位：`astra-addon/addons/nav-menu/react/build/index.js`、`astra-addon/addons/woocommerce/assets/css/minified/related-upsell-list-style-grid-rtl.min.css`、`astra-addon/addons/woocommerce/assets/css/minified/related-upsell-list-style-grid.min.css`、`astra-addon/addons/woocommerce/assets/css/minified/related-upsell-list-style-rtl.min.css`、`astra-addon/addons/woocommerce/assets/css/minified/related-upsell-list-style.min.css`
- `subscription_membership`：70 次；定位：`astra-addon/addons/advanced-hooks/theme-builder/build/index.js`、`astra-addon/addons/lifterlms/classes/sections/class-astra-customizer-lifterlms-general-configs.php`、`astra-addon/addons/woocommerce/classes/class-astra-ext-woocommerce-markup.php`、`astra-addon/admin/bsf-analytics/class-bsf-analytics-events.php`、`astra-addon/admin/core/assets/build/dashboard-app.js`
- `seo`：42 次；定位：`astra-addon/addons/advanced-headers/classes/astra-breadcrumbs.php`、`astra-addon/addons/advanced-hooks/classes/class-astra-ext-advanced-hooks-markup.php`、`astra-addon/addons/advanced-hooks/react/package-lock.json`、`astra-addon/addons/blog-pro/template/author-info.php`、`astra-addon/addons/edd/templates/checkout-footer.php`
- `payment`：16 次；定位：`astra-addon/addons/nav-menu/react/build/index.js`、`astra-addon/addons/woocommerce/classes/dynamic.css.php`、`astra-addon/changelog.txt`
- `bundles_options`：12 次；定位：`astra-addon/admin/bsf-analytics/class-bsf-analytics.php`、`astra-addon/admin/bsf-core/auto-update/admin-functions.php`、`astra-addon/admin/bsf-core/class-bsf-envato-activate.php`、`astra-addon/admin/bsf-core/class-bsf-license-manager.php`、`astra-addon/admin/bsf-core/class-bsf-update-manager.php`
- `cart_recovery`：1 次；定位：`astra-addon/admin/bsf-analytics/modules/utm-analytics.php`
- `forms_leads_chat`：1 次；定位：`astra-addon/classes/helper-functions.php`

## 接口与持久化索引

- `hooks`：769 个不同字面量/标识符；示例 `add_meta_boxes`、`add_option_`、`added_post_meta`、`admin_action_edit`、`admin_bar_menu`、`admin_body_class`、`admin_enqueue_scripts`、`admin_footer`、`admin_footer-widgets.php`、`admin_head`、`admin_init`、`admin_menu`、`admin_notices`、`admin_print_footer_scripts-nav-menus.php`、`admin_print_scripts`、`admin_print_scripts-nav-menus.php`、`admin_print_scripts-widgets.php`、`admin_print_styles-nav-menus.php`、`admin_print_styles-widgets.php`、`after_setup_theme`
- `routes`：11 个不同字面量/标识符；示例 `astra-addon/v1`、`astra_addon/v1`、`astra_adv_header`、`astra_breadcrumb`、`astra_custom_layout`、`astra_edd_mini_cart`、`astra_learndash_profile_link`、`astra_lifterlms_profile_link`、`astra_search`、`astra_woo_mini_cart`、`astra_woo_slide_in_cart`
- `classes`：383 个不同字面量/标识符；示例 `ASTRA_Ext_Edd_Markup`、`ASTRA_Ext_LearnDash_Markup`、`ASTRA_Ext_LifterLMS_Markup`、`ASTRA_Ext_WooCommerce_Markup`、`Addon_Gutenberg_Editor_CSS`、`AstraAdvancedHooks`、`AstraPageTitle`、`AstraPageTitleBarAdminEdit`、`Astra_Above_Header_Colors_Bg_Configs`、`Astra_Above_Header_Configs`、`Astra_Above_Header_Typo_Configs`、`Astra_Addon_AMP_Compatibility`、`Astra_Addon_Admin_Ajax`、`Astra_Addon_Admin_Loader`、`Astra_Addon_BSF_Analytics`、`Astra_Addon_Background_Updater`、`Astra_Addon_Base_Configs`、`Astra_Addon_Base_Dynamic_CSS`、`Astra_Addon_Beaver_Builder_Compatibility`、`Astra_Addon_Brizy_Compatibility`
- `functions`：2934 个不同字面量/标识符；示例 `A0`、`A1`、`AB`、`AD`、`AG`、`AI`、`AJ`、`AK`、`AN`、`AQ`、`AR`、`AW`、`AY`、`Aa`、`Ab`、`AboveMenuNoToggle`、`Ae`、`Ag`、`Ai`、`AjaxAdapter`
- `options`：46 个不同字面量/标识符；示例 `_astra_beta_updates`、`_astra_ext_white_label`、`_astra_file_generation`、`admin_email`、`ast-theme-css-status`、`ast_extension_data`、`astra-addon-js-status`、`astra-color-palettes`、`astra-settings`、`astra_admin_settings`、`astra_get_dynamic_css`、`brainstrom_bundled_products`、`brainstrom_products`、`brainstrom_users`、`bsf-updater-version`、`bsf_force_check_extensions`、`bsf_last_update_check`、`bsf_options`、`bsf_updater_options`、`date_format`
- `tables`：0 个不同字面量/标识符；示例 

完整列表与每个标识符所属文件在逐文件 JSONL 证据中；不记录选项值、SQL 业务行或支付配置。

## 说明与补丁入口

- `astra-addon/SECURITY.md`
- `astra-addon/admin/bsf-analytics/changelog.txt`
- `astra-addon/admin/bsf-core/assets/css/license-form-popup.css`
- `astra-addon/admin/bsf-core/assets/js/license-form-popup.js`
- `astra-addon/admin/bsf-core/changelog.txt`
- `astra-addon/changelog.txt`
- `astra-addon/readme.txt`

## 异常与限制

归档展开与文件读取未报告异常。静态规则不解析动态生成的名称，不执行运行时分支，也不判断许可证或支付商户配置是否可用。

## 迁入判定

以 go_wp 现有消费者和实际调用链为准。电商、流量与构建器的人工语义分析分别见同目录专项报告；本文件只证明资料已被展开、校验并静态扫描。
