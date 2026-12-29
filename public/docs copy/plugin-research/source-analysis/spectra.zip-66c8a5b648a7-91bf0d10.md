# 插件/spectra.zip

本文件由只读静态解析器生成。特征是定位依据，不能替代业务语义、隔离、并发或运行时验证。

- 实际解析输入 SHA-256：`66c8a5b648a7c684a4e3584ea6a17e74539d562ff69faea84d04ec8f9ea6bc8a`
- 原始资料整包 SHA-256：`66c8a5b648a7c684a4e3584ea6a17e74539d562ff69faea84d04ec8f9ea6bc8a`
- 输入来源核验：`original`
- 分类：zip
- 业务域（文件名初筛，需专项按源码核实）：`traffic-builder`
- 临时展开目录：`/tmp/gowp-plugin-research/sources/spectra.zip-66c8a5b648a7`
- 逐文件证据：`/tmp/gowp-plugin-research/evidence/spectra.zip-66c8a5b648a7.jsonl`
- 解析状态：解析完成

## 覆盖

本级 712 个文件，24,227,416 字节；文本 682 个，22,824,762 字节，149,232 行；二进制 30 个。嵌套归档单独登记，不把二进制字节称为源码。

## 实际插件入口

- `ultimate-addons-for-gutenberg/lib/gutenberg-templates/ast-block-templates.php`：Gutenberg Starter Templates；版本 `2.4.8`
- `ultimate-addons-for-gutenberg/lib/nps-survey/nps-survey.php`：NPS Survey；版本 `1.0.11`
- `ultimate-addons-for-gutenberg/lib/one-onboarding/one-onboarding.php`：One Onboarding；版本 `1.0.7`
- `ultimate-addons-for-gutenberg/lib/utm-analytics/bsf-utm-analytics.php`：BSF UTM Analytics；版本 `0.0.3`
- `ultimate-addons-for-gutenberg/lib/zip-ai/zip-ai.php`：Zip AI Assistant；版本 `2.0.10`
- `ultimate-addons-for-gutenberg/lib/zipwp-images/zipwp-images.php`：ZipWP Images；版本 `1.0.28`
- `ultimate-addons-for-gutenberg/ultimate-addons-for-gutenberg.php`：Spectra Legacy；版本 `2.20.3`

## 业务特征及定位

下列次数是源码文本匹配次数，包含测试、翻译或第三方依赖，不能作为已实现功能计数。

- `builder`：11109 次；定位：`ultimate-addons-for-gutenberg/admin-core/ajax/ajax-errors.php`、`ultimate-addons-for-gutenberg/admin-core/ajax/common-settings.php`、`ultimate-addons-for-gutenberg/admin-core/api/common-settings.php`、`ultimate-addons-for-gutenberg/admin-core/assets/build/dashboard-app.js`、`ultimate-addons-for-gutenberg/admin-core/inc/admin-learn.php`
- `performance_media`：284 次；定位：`ultimate-addons-for-gutenberg/admin-core/assets/build/dashboard-app.js`、`ultimate-addons-for-gutenberg/assets/js/slick.min.js`、`ultimate-addons-for-gutenberg/assets/js/swiper-bundle.min.js`、`ultimate-addons-for-gutenberg/blocks-config/image-gallery/class-spectra-image-gallery.php`、`ultimate-addons-for-gutenberg/classes/class-uagb-admin.php`
- `subscription_membership`：97 次；定位：`ultimate-addons-for-gutenberg/admin-core/assets/build/dashboard-app.js`、`ultimate-addons-for-gutenberg/dist/blocks.min.js`、`ultimate-addons-for-gutenberg/lib/bsf-analytics/class-bsf-analytics-events.php`、`ultimate-addons-for-gutenberg/lib/gutenberg-templates/dist/main.js`、`ultimate-addons-for-gutenberg/lib/one-onboarding/build/main.js`
- `forms_leads_chat`：67 次；定位：`ultimate-addons-for-gutenberg/admin-core/inc/admin-menu.php`、`ultimate-addons-for-gutenberg/blocks-config/cf7-styler/class-uagb-cf7-styler.php`、`ultimate-addons-for-gutenberg/blocks-config/forms/class-uagb-forms.php`、`ultimate-addons-for-gutenberg/blocks-config/gf-styler/class-uagb-gf-styler.php`、`ultimate-addons-for-gutenberg/classes/class-uagb-init-blocks.php`
- `affiliate_funnel`：45 次；定位：`ultimate-addons-for-gutenberg/admin/assets/admin-notice-spectra-pro-upgrade-pro.css`、`ultimate-addons-for-gutenberg/admin-core/assets/build/dashboard-app.js`、`ultimate-addons-for-gutenberg/admin-core/inc/admin-menu.php`、`ultimate-addons-for-gutenberg/blocks-config/uagb-controls/spectra-icons-v6-0.php`、`ultimate-addons-for-gutenberg/classes/class-uagb-admin.php`
- `seo`：23 次；定位：`ultimate-addons-for-gutenberg/blocks-config/faq/class-uagb-faq.php`、`ultimate-addons-for-gutenberg/blocks-config/post/class-uagb-post.php`、`ultimate-addons-for-gutenberg/blocks-config/uagb-controls/spectra-icons-v6-3.php`、`ultimate-addons-for-gutenberg/classes/analytics/class-uagb-analytics-event-tracker.php`、`ultimate-addons-for-gutenberg/dist/blocks.min.js`
- `payment`：9 次；定位：`ultimate-addons-for-gutenberg/blocks-config/uagb-controls/spectra-icons-v6-0.php`、`ultimate-addons-for-gutenberg/blocks-config/uagb-controls/spectra-icons-v6-1.php`
- `shipping_tracking`：5 次；定位：`ultimate-addons-for-gutenberg/lib/gutenberg-templates/dist/main.js`
- `security`：5 次；定位：`ultimate-addons-for-gutenberg/readme.txt`
- `cart_recovery`：2 次；定位：`ultimate-addons-for-gutenberg/lib/bsf-analytics/modules/utm-analytics.php`、`ultimate-addons-for-gutenberg/lib/utm-analytics/inc/utils.php`
- `bundles_options`：1 次；定位：`ultimate-addons-for-gutenberg/lib/bsf-analytics/class-bsf-analytics.php`

## 接口与持久化索引

- `hooks`：344 个不同字面量/标识符；示例 `activated_plugin`、`add_option_`、`add_option_spectra_global_block_styles`、`add_option_spectra_usage_optin`、`admin_bar_menu`、`admin_body_class`、`admin_enqueue_scripts`、`admin_footer`、`admin_footer_text`、`admin_init`、`admin_menu`、`admin_notices`、`admin_post_uag_download_log`、`admin_post_uag_rollback`、`after_setup_theme`、`aist/replace_content`、`ast_block_template_capability_additional_roles`、`ast_block_templates_api_args`、`ast_block_templates_api_params`、`ast_block_templates_authorization_url_param`
- `routes`：20 个不同字面量/标识符；示例 `one-onboarding/v1`、`spectra-popup`、`spectra/v1`、`spectra_popup`、`uagb/buttons-child`、`uagb/cf7-styler`、`uagb/faq`、`uagb/faq-child`、`uagb/gf-styler`、`uagb/google-map`、`uagb/icon`、`uagb/image`、`uagb/image-gallery`、`uagb/lottie`、`uagb/post-carousel`、`uagb/post-grid`、`uagb/post-masonry`、`uagb/post-timeline`、`uagb/table-of-contents`、`uagb/taxonomy-list`
- `classes`：268 个不同字面量/标识符；示例 `ASTCustomizer`、`Admin`、`Admin_Configurations`、`Admin_Helper`、`Admin_Learn`、`Admin_Loader`、`Admin_Menu`、`Ai_Content`、`Ajax`、`Ajax_Base`、`Ajax_Errors`、`Ajax_Init`、`Ap`、`Api`、`Api_Base`、`Api_Init`、`Ast_Block_Plugin_Loader`、`Ast_Block_Templates`、`Ast_Block_Templates_Notices`、`Ast_Block_Templates_Zipwp_Api`
- `functions`：2253 个不同字面量/标识符；示例 `AE`、`AL`、`AO`、`AP`、`AU`、`A_`、`Aa`、`Ab`、`Ac`、`Ad`、`Ae`、`Af`、`Ah`、`Ai`、`Al`、`An`、`AngleEffect`、`Ar`、`As`、`At`
- `options`：100 个不同字面量/标识符；示例 `__spectra_blocks_do_redirect`、`__srfm_do_redirect`、`__uagb_activated_before`、`__uagb_asset_version`、`__uagb_do_redirect`、`_uagb_allow_file_generation`、`_uagb_fse_uniqids`、`admin_email`、`allowed_astra_notices`、`ast-block-templates-last-export-checksums-latest`、`ast-block-templates-last-export-checksums-time`、`ast-block-templates-new-user`、`ast-block-templates-show-onboarding`、`ast-block-templates-spectra-common-styles`、`ast-block-templates-version`、`ast-block-templates_data-`、`ast-show-pages-onboarding`、`ast-templates-ai-content`、`ast-templates-business-details`、`ast-templates-business-details-synced`
- `tables`：0 个不同字面量/标识符；示例 

完整列表与每个标识符所属文件在逐文件 JSONL 证据中；不记录选项值、SQL 业务行或支付配置。

## 说明与补丁入口

- `ultimate-addons-for-gutenberg/lib/bsf-analytics/changelog.txt`
- `ultimate-addons-for-gutenberg/lib/gutenberg-templates/changelog.txt`
- `ultimate-addons-for-gutenberg/lib/nps-survey/changelog.txt`
- `ultimate-addons-for-gutenberg/lib/one-onboarding/changelog.txt`
- `ultimate-addons-for-gutenberg/lib/one-onboarding/readme.txt`
- `ultimate-addons-for-gutenberg/lib/zip-ai/assets/fonts/LICENSE-CourierPrime.txt`
- `ultimate-addons-for-gutenberg/lib/zip-ai/assets/fonts/LICENSE-Inter.txt`
- `ultimate-addons-for-gutenberg/lib/zip-ai/changelog.txt`
- `ultimate-addons-for-gutenberg/lib/zipwp-images/assets/fonts/LICENSE-Figtree.txt`
- `ultimate-addons-for-gutenberg/lib/zipwp-images/changelog.txt`
- `ultimate-addons-for-gutenberg/readme.txt`

## 异常与限制

归档展开与文件读取未报告异常。静态规则不解析动态生成的名称，不执行运行时分支，也不判断许可证或支付商户配置是否可用。

## 迁入判定

以 go_wp 现有消费者和实际调用链为准。电商、流量与构建器的人工语义分析分别见同目录专项报告；本文件只证明资料已被展开、校验并静态扫描。
