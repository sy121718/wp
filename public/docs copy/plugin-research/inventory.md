# 插件资料全量解析清单

架构判据见 [AGENTS.md](../../../AGENTS.md)。人工迁入结论见本目录电商、流量及构建器专项报告。

原始资料 78 个文件；含嵌套归档共 92 条记录；按 SHA-256 去重后 91 份内容。

去重后展开/独立文件共 64,152 个，1,334,035,063 字节；实际全文扫描文本 60,273 个，1,117,666,444 字节，17,840,209 行。其余为已校验的二进制或另行展开的归档。

去重单位是整份归档或独立资料；不同版本中的相同源码分别计入各版本覆盖，不是逐文件内容去重后的数量。原件整包摘要与本地成员对账来源的区别见 [入口说明](README.md)。

这是可复现的全量资料解析与结构索引，不代表逐行人工代码审计或全部功能已经迁入。动态钩子、运行时加载、远程服务和浏览器效果仍需专项验证。

复跑：

```bash
python3 scripts/plugin-research/analyze.py --source /home/sky/115open/资料备份/wp插件/
```

临时源码与逐文件证据在 `/tmp/gowp-plugin-research/`；源码不进入 go_wp 分发。`inventory.json` 保留完整结构特征和来源映射。

| 资料 | 层级 | 状态 | 本级文本文件 | 分析 |
|---|---:|---|---:|---|
| 主题/astra/astra-4.14.2.zip | 0 | 解析完成 | 724 | [明细](source-analysis/astra-4.14.2.zip-2b0455f0603e-1c6c2858.md) |
| 主题/astra/astra-addon.zip | 0 | 解析完成 | 1037 | [明细](source-analysis/astra-addon.zip-c254a5fea73c-17944335.md) |
| 主题/astra/astra-pro-sites_4.7.4.zip | 0 | 解析完成 | 0 | [明细](source-analysis/astra-pro-sites_4.7.4.zip-5d1c38bf0ff9-27266d2a.md) |
| 主题/astra/astra-pro-sites_4.7.4.zip!astra-pro-sites-4.7.4_nulled.zip | 1 | 解析完成 | 881 | [明细](source-analysis/astra-pro-sites-4.7.4_nulled.zip-c4abe84d3ca3-9429931d.md) |
| 主题/astra/astra-pro-sites_4.7.4.zip!ultimate-elementor-1.45.3_nulled.zip | 1 | 解析完成 | 679 | [明细](source-analysis/ultimate-elementor-1.45.3_nulled.zip-83cc036d9473-447c0656.md) |
| 主题/astra/astra-pro-sites_4.7.4.zip!ultimate-elementor-1.45.3_nulled.zip!ultimate-elementor/lib/nps-survey/nps-survey.zip | 2 | 解析完成 | 9 | [明细](source-analysis/nps-survey.zip-fd509e280b52-d7b61c9f.md) |
| 主题/woodmart/woodmart-child.zip | 0 | 解析完成 | 2 | [明细](source-analysis/woodmart-child.zip-a6d2c575b348-7e63f087.md) |
| 主题/woodmart/woodmart.zip | 0 | 解析完成 | 6254 | [明细](source-analysis/woodmart.zip-ad308b22896b-3119a03f.md) |
| 主题/woodmart/woodmart.zip!woodmart/inc/plugins/woodmart-core.zip | 1 | 解析完成 | 43 | [明细](source-analysis/woodmart-core.zip-ce6a692d112c-67ccaaf9.md) |
| 插件/Gravity Forms v3.1.2.tar | 0 | 解析完成 | 0 | [明细](source-analysis/Gravity-Forms-v3.1.2.tar-b4f5c12fbf27-5cea1f83.md) |
| 插件/Gravity Forms v3.1.2.tar!Gravity Forms v3.1.2/gravityforms.zip | 1 | 解析完成 | 995 | [明细](source-analysis/gravityforms.zip-4acb8753d321-fa0c6e2a.md) |
| 插件/WooCommerce Cart Abandonment Recovery.zip | 0 | 解析完成 | 56 | [明细](source-analysis/WooCommerce-Cart-Abandonment-Recovery.zip-06acde205726-967f5945.md) |
| 插件/Yoast SEO Premium v28.8-package-unzip.zip.tar | 0 | 解析完成 | 0 | [明细](source-analysis/Yoast-SEO-Premium-v28.8-package-unzip.zip.tar-4d5596b04485-34373e67.md) |
| 插件/Yoast SEO Premium v28.8-package-unzip.zip.tar!Yoast SEO Premium v28.8-package-unzip.zip | 1 | 解析完成 | 0 | [明细](source-analysis/Yoast-SEO-Premium-v28.8-package-unzip.zip-97ab4ececd15-75a21910.md) |
| 插件/Yoast SEO Premium v28.8-package-unzip.zip.tar!Yoast SEO Premium v28.8-package-unzip.zip!wordpress-seo-activated.zip | 2 | 解析完成 | 1939 | [明细](source-analysis/wordpress-seo-activated.zip-d7987a4fd243-29c00513.md) |
| 插件/Yoast SEO Premium v28.8-package-unzip.zip.tar!Yoast SEO Premium v28.8-package-unzip.zip!wordpress-seo-premium.zip | 2 | 解析完成 | 360 | [明细](source-analysis/wordpress-seo-premium.zip-73f2a3d6cb3a-4d1bcf67.md) |
| 插件/_trash/private-motion-20261105.tgz | 0 | 解析完成 | 5 | [明细](source-analysis/private-motion-20261105.tgz-780678da99b0-ccce3182.md) |
| 插件/_trash/product-options-old-versions-20261107/README.md | 0 | 解析完成 | 1 | [明细](source-analysis/README.md-3b9007b85820-daf46383.md) |
| 插件/_trash/product-options-old-versions-20261107/woocommerce-product-options-2.4.0-q3zh-qty6-20260918.zip | 0 | 解析完成 | 1770 | [明细](source-analysis/woocommerce-product-options-2.4.0-q3zh-qty6-20260918.zip-7c640dc627d1-72136943.md) |
| 插件/_trash/product-options-old-versions-20261107/woocommerce-product-options-2.4.0-q3zh-qty6-to-qty7-listtable-empty-footer.patch | 0 | 解析完成 | 1 | [明细](source-analysis/woocommerce-product-options-2.4.0-q3zh-qty6-to-qty7-listtable-empty-footer.patch-6820d0822141-42de7552.md) |
| 插件/_trash/product-options-old-versions-20261107/woocommerce-product-options-2.4.0-q3zh-qty6-vso-patched-20261014.zip | 0 | 解析完成 | 1770 | [明细](source-analysis/woocommerce-product-options-2.4.0-q3zh-qty6-vso-patched-20261014.zip-14b246b3777c-7bad95ed.md) |
| 插件/_trash/product-options-old-versions-20261107/woocommerce-product-options-2.4.0-q3zh-qty7-vso-patched-20261015.zip | 0 | 解析完成 | 1770 | [明细](source-analysis/woocommerce-product-options-2.4.0-q3zh-qty7-vso-patched-20261015.zip-396a981f2667-3cf7084b.md) |
| 插件/_trash/product-options-old-versions-20261107/woocommerce-product-options-2.4.0-q3zh-qty8-to-qty9-sku-alias.patch | 0 | 解析完成 | 1 | [明细](source-analysis/woocommerce-product-options-2.4.0-q3zh-qty8-to-qty9-sku-alias.patch-06c2ce37404c-610f4a79.md) |
| 插件/_trash/product-options-old-versions-20261107/woocommerce-product-options-2.4.0-q3zh-qty8-vso-patched-20261020.zip | 0 | 解析完成 | 1770 | [明细](source-analysis/woocommerce-product-options-2.4.0-q3zh-qty8-vso-patched-20261020.zip-456fae6273d5-4b6f97f9.md) |
| 插件/_trash/product-options-old-versions-20261107/woocommerce-product-options-2.zip | 0 | 解析完成 | 1765 | [明细](source-analysis/woocommerce-product-options-2.zip-afab138ea9e8-f079efbc.md) |
| 插件/advanced-custom-fields-6.8.10.zip | 0 | 解析完成 | 524 | [明细](source-analysis/advanced-custom-fields-6.8.10.zip-7ffd410175d2-dc97e2c9.md) |
| 插件/advanced-custom-fields-pro-6.8.10.zip | 0 | 解析完成 | 618 | [明细](source-analysis/advanced-custom-fields-pro-6.8.10.zip-b77d4b0dc101-ec1df827.md) |
| 插件/affiliate-wp.2.27.3.zip | 0 | 解析完成 | 765 | [明细](source-analysis/affiliate-wp.2.27.3.zip-d1e765d7e966-a8db4e40.md) |
| 插件/autoptimize-3.1.15.1.zip | 0 | 解析完成 | 75 | [明细](source-analysis/autoptimize-3.1.15.1.zip-c72271afbea3-414b18d3.md) |
| 插件/cartflows-pro2.2.3.zip | 0 | 解析完成 | 0 | [明细](source-analysis/cartflows-pro2.2.3.zip-a966db26145a-f03d1f92.md) |
| 插件/cartflows-pro2.2.3.zip!cartflows-2.2.4.zip | 1 | 解析完成 | 779 | [明细](source-analysis/cartflows-2.2.4.zip-4e820083f5b9-31698c90.md) |
| 插件/cartflows-pro2.2.3.zip!cartflows-pro-2.2.3.zip | 1 | 解析完成 | 340 | [明细](source-analysis/cartflows-pro-2.2.3.zip-75dfd253987a-b172fedb.md) |
| 插件/check-wpo-listtable-footer.mjs | 0 | 解析完成 | 1 | [明细](source-analysis/check-wpo-listtable-footer.mjs-233b67388a14-c3e9d9fc.md) |
| 插件/classic-editor-1.7.0.zip | 0 | 解析完成 | 6 | [明细](source-analysis/classic-editor-1.7.0.zip-f9fd5fdf1661-d8be9516.md) |
| 插件/contact-form-7-6.2-rc.zip | 0 | 解析完成 | 193 | [明细](source-analysis/contact-form-7-6.2-rc.zip-b8cabaa914a1-b90808de.md) |
| 插件/elementor-pro-4.1.2_nulled.zip | 0 | 解析完成 | 1310 | [明细](source-analysis/elementor-pro-4.1.2_nulled.zip-d7f723d21d39-9d1e939e.md) |
| 插件/elementor-pro-4.2.2_nulled.zip | 0 | 解析完成 | 1350 | [明细](source-analysis/elementor-pro-4.2.2_nulled.zip-f9f732d46666-a7c79a62.md) |
| 插件/elementor.4.1.4.zip | 0 | 解析完成 | 2828 | [明细](source-analysis/elementor.4.1.4.zip-d038b4aab492-51c9d054.md) |
| 插件/elementor.4.2.3.zip | 0 | 解析完成 | 2884 | [明细](source-analysis/elementor.4.2.3.zip-20d8bf5f8be0-06fb98c9.md) |
| 插件/flamingo-2.6.4.zip | 0 | 解析完成 | 26 | [明细](source-analysis/flamingo-2.6.4.zip-ac2741003edd-cf19b559.md) |
| 插件/generateblocks.zip | 0 | 解析完成 | 132 | [明细](source-analysis/generateblocks.zip-d270935aa819-6eb53e81.md) |
| 插件/ipi-driver-2026-10-28-backup.tgz | 0 | 解析完成 | 398 | [明细](source-analysis/ipi-driver-2026-10-28-backup.tgz-923613aa5732-09724603.md) |
| 插件/ipi-yunexpress-1.1.0.zip | 0 | 解析完成 | 5 | [明细](source-analysis/ipi-yunexpress-1.1.0.zip-63f70dd6276e-6a6dd0c8.md) |
| 插件/kadence-blocks-pro-2.8.20.1.zip | 0 | 解析完成 | 490 | [明细](source-analysis/kadence-blocks-pro-2.8.20.1.zip-7a7d1732cb19-219eaf82.md) |
| 插件/kadence-blocks.3.7.9.1.zip | 0 | 解析完成 | 1889 | [明细](source-analysis/kadence-blocks.3.7.9.1.zip-1434cf1741e5-959da5b3.md) |
| 插件/kadence-pro-1.1.7.zip | 0 | 解析完成 | 277 | [明细](source-analysis/kadence-pro-1.1.7.zip-27ec778215e0-3d12b16e.md) |
| 插件/kadence-starter-templates-2.3.4.zip | 0 | 解析完成 | 920 | [明细](source-analysis/kadence-starter-templates-2.3.4.zip-397e0ea569e0-b4a3e378.md) |
| 插件/kadence-starter-templates-2.3.4.zip!kadence-starter-templates/assets/ld-demo/learndash-demo.zip | 1 | 解析完成 | 21 | [明细](source-analysis/learndash-demo.zip-98b798c910d4-e66a355e.md) |
| 插件/otter-blocks.zip | 0 | 解析完成 | 1019 | [明细](source-analysis/otter-blocks.zip-568373cb0822-2f496d7c.md) |
| 插件/private-motion-2.1.0.zip | 0 | 解析完成 | 7 | [明细](source-analysis/private-motion-2.1.0.zip-5b800014e710-a1188569.md) |
| 插件/private-motion-2.2.0.zip | 0 | 解析完成 | 7 | [明细](source-analysis/private-motion-2.2.0.zip-3328a654cf0f-727990e5.md) |
| 插件/rapidchat-1.0.0.zip | 0 | 解析完成 | 32 | [明细](source-analysis/rapidchat-1.0.0.zip-f45ff20db1b6-6186dd50.md) |
| 插件/revslider-7.2.7.zip | 0 | 解析完成 | 1844 | [明细](source-analysis/revslider-7.2.7.zip-45ac439ae061-d04abc6e.md) |
| 插件/setup-bundle-group.example.json | 0 | 解析完成 | 1 | [明细](source-analysis/setup-bundle-group.example.json-512681b80ed7-311794db.md) |
| 插件/setup-bundle-group.php | 0 | 解析完成 | 1 | [明细](source-analysis/setup-bundle-group.php-366267ed1855-cd12e1a5.md) |
| 插件/spectra.zip | 0 | 解析完成 | 682 | [明细](source-analysis/spectra.zip-66c8a5b648a7-91bf0d10.md) |
| 插件/stackable-premium-3.20.0.zip | 0 | 解析完成 | 555 | [明细](source-analysis/stackable-premium-3.20.0.zip-beb65f80c81b-9be03671.md) |
| 插件/stackable-ultimate-gutenberg-blocks.zip | 0 | 解析完成 | 296 | [明细](source-analysis/stackable-ultimate-gutenberg-blocks.zip-c84ee441899a-cd290b70.md) |
| 插件/tier-pricing-table-9.1.0.zip | 0 | 解析完成 | 533 | [明细](source-analysis/tier-pricing-table-9.1.0.zip-aceaf3236b0a-06eacf67.md) |
| 插件/wintopay-woocommerce安装文档.pdf | 0 | 解析完成 | 1 | [明细](source-analysis/wintopay-woocommerce-.pdf-21bb8ff2fc4e-afcb2b79.md) |
| 插件/woo-advanced-shipment-tracking-4.0.4.zip | 0 | 解析完成 | 155 | [明细](source-analysis/woo-advanced-shipment-tracking-4.0.4.zip-2a8b4cff6f19-2c02a1aa.md) |
| 插件/woo-cart-abandonment-recovery-2.2.2-official.zip | 0 | 解析完成 | 323 | [明细](source-analysis/woo-cart-abandonment-recovery-2.2.2-official.zip-6f358a8c769c-e1cc07d8.md) |
| 插件/woo-cartadicreditopay-google-apple-payment-v4.5.2.zip | 0 | 解析完成 | 28 | [明细](source-analysis/woo-cartadicreditopay-google-apple-payment-v4.5.2.zip-2a5fbf9774b1-50da1d95.md) |
| 插件/woo-cartadicreditopay-payment-v3.4.1.zip | 0 | 解析完成 | 59 | [明细](source-analysis/woo-cartadicreditopay-payment-v3.4.1.zip-2847d188afd3-e03ac68d.md) |
| 插件/woo-cartadicreditopay-payment-v3.4.11.zip | 0 | 解析完成 | 64 | [明细](source-analysis/woo-cartadicreditopay-payment-v3.4.11.zip-8eee072ebc4c-431a0db9.md) |
| 插件/woo-discount-rules-pro-2.6.16.zip | 0 | 解析完成 | 196 | [明细](source-analysis/woo-discount-rules-pro-2.6.16.zip-fac134837d67-7b0bc03e.md) |
| 插件/woocommerce-11.0.1.zip | 0 | 解析完成 | 5594 | [明细](source-analysis/woocommerce-11.0.1.zip-d4b3f3e56e04-c3b0a8de.md) |
| 插件/woocommerce-gift-cards-2.7.4.zip | 0 | 解析完成 | 182 | [明细](source-analysis/woocommerce-gift-cards-2.7.4.zip-a35cb81f801c-049ec60b.md) |
| 插件/woocommerce-memberships-1.29.1.zip | 0 | 解析完成 | 608 | [明细](source-analysis/woocommerce-memberships-1.29.1.zip-1f7c98dfc7af-8d2e079b.md) |
| 插件/woocommerce-points-and-rewards-1.18.21.zip | 0 | 解析完成 | 162 | [明细](source-analysis/woocommerce-points-and-rewards-1.18.21.zip-74960f5adcc4-998dfbbb.md) |
| 插件/woocommerce-product-bundles-8.5.9.zip | 0 | 解析完成 | 178 | [明细](source-analysis/woocommerce-product-bundles-8.5.9.zip-7de8f8697e63-53a90901.md) |
| 插件/woocommerce-product-bundles.zip.tar | 0 | 解析完成 | 0 | [明细](source-analysis/woocommerce-product-bundles.zip.tar-ce06e247981d-db09fdbd.md) |
| 插件/woocommerce-product-bundles.zip.tar!woocommerce-product-bundles.zip | 1 | 解析完成 | 178 | [明细](source-analysis/woocommerce-product-bundles.zip-a71ad2483e32-8ab54ad5.md) |
| 插件/woocommerce-product-options-2-vca-bundle-config-20260914.sql | 0 | 解析完成 | 1 | [明细](source-analysis/woocommerce-product-options-2-vca-bundle-config-20260914.sql-95f736fc2f10-b67fb1b7.md) |
| 插件/woocommerce-product-options-2-vca-bundle-config-20260918.sql | 0 | 解析完成 | 1 | [明细](source-analysis/woocommerce-product-options-2-vca-bundle-config-20260918.sql-2422dfe8bb7a-222bbbf1.md) |
| 插件/woocommerce-product-options-2.4.0-q3zh-qty10-vso-patched-20261110.zip | 0 | 解析完成 | 1770 | [明细](source-analysis/woocommerce-product-options-2.4.0-q3zh-qty10-vso-patched-20261110.zip-ccdde3a3bd0b-2c623cf4.md) |
| 插件/woocommerce-product-options-2.4.0-q3zh-qty9-vso-patched-20261029.zip | 0 | 解析完成 | 1770 | [明细](source-analysis/woocommerce-product-options-2.4.0-q3zh-qty9-vso-patched-20261029.zip-76dbcccb8bce-b22a932b.md) |
| 插件/woocommerce-product-options-VCA定制说明.md | 0 | 解析完成 | 1 | [明细](source-analysis/woocommerce-product-options-VCA-.md-5275e7c92b07-5a37e784.md) |
| 插件/woocommerce-smart-coupons-9.77.0.zip | 0 | 解析完成 | 221 | [明细](source-analysis/woocommerce-smart-coupons-9.77.0.zip-72657f4c4f1c-92f8338e.md) |
| 插件/woocommerce-subscriptions-9.0.0.zip | 0 | 解析完成 | 709 | [明细](source-analysis/woocommerce-subscriptions-9.0.0.zip-2b9622e14ffe-459d36b9.md) |
| 插件/woodmart-child.zip | 0 | 解析完成（重复内容） | 2 | [明细](source-analysis/woodmart-child.zip-a6d2c575b348-d2af6f45.md) |
| 插件/woodmart-core-1.1.8.zip | 0 | 解析完成 | 43 | [明细](source-analysis/woodmart-core-1.1.8.zip-1147b60f4e1f-c5df146c.md) |
| 插件/wordfence-9.0.2.zip | 0 | 解析完成 | 564 | [明细](source-analysis/wordfence-9.0.2.zip-48b69a2ee5d8-77cba338.md) |
| 插件/wordpress-seo-28.3.zip | 0 | 解析完成 | 1943 | [明细](source-analysis/wordpress-seo-28.3.zip-09b89648f357-3b749218.md) |
| 插件/wordpress-seo-premium.zip.tar | 0 | 解析完成 | 0 | [明细](source-analysis/wordpress-seo-premium.zip.tar-281d3e34c464-4c2b460d.md) |
| 插件/wordpress-seo-premium.zip.tar!wordpress-seo-premium.zip | 1 | 解析完成 | 359 | [明细](source-analysis/wordpress-seo-premium.zip-7248831aedc5-a15f7830.md) |
| 插件/wp-rocket.zip | 0 | 解析完成 | 1576 | [明细](source-analysis/wp-rocket.zip-2229d292f68b-6d2d7b44.md) |
| 插件/wp-smush-pro.zip.tar | 0 | 解析完成 | 0 | [明细](source-analysis/wp-smush-pro.zip.tar-bb8d1cc7f998-bad677ce.md) |
| 插件/wp-smush-pro.zip.tar!wp-smush-pro.zip | 1 | 解析完成 | 872 | [明细](source-analysis/wp-smush-pro.zip-619c8cd165b6-94d1b711.md) |
| 插件/wp-super-cache-3.1.3.zip | 0 | 解析完成 | 73 | [明细](source-analysis/wp-super-cache-3.1.3.zip-e8393e204bc9-4bba1833.md) |
| 插件/wpo-settings-page.built-20260914.css | 0 | 解析完成 | 1 | [明细](source-analysis/wpo-settings-page.built-20260914.css-0548f055fb0c-e5e61c10.md) |
| 插件/wpo-settings-page.built-20260914.js | 0 | 解析完成 | 1 | [明细](source-analysis/wpo-settings-page.built-20260914.js-b2abb08f48ad-b76287db.md) |

## 异常汇总

有异常的资料记录：0。


## 能力归组

按实际源码特征初筛，次数不能等同功能数：

| 特征组 | 命中的资料记录 |
|---|---:|
| `builder` | 61 |
| `performance_media` | 60 |
| `subscription_membership` | 55 |
| `seo` | 52 |
| `forms_leads_chat` | 50 |
| `affiliate_funnel` | 48 |
| `shipping_tracking` | 47 |
| `bundles_options` | 46 |
| `payment` | 37 |
| `security` | 33 |
| `discount_pricing` | 23 |
| `gift_credit_rewards` | 18 |
| `cart_recovery` | 15 |
