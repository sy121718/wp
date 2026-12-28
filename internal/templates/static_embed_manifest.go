// 由 go run ./cmd/assetbuild 生成；请勿手改。
// 显式清单排除 *.test.cjs、*-test-env.cjs 与 *.map 进入生产二进制。
package templates

import "embed"

//go:embed static/brand/placeholder.png static/css/ai-fab.css static/css/ai-manage.css static/css/ai-providers.css static/css/ai-skill.css static/css/ai-workbench.css static/css/automation.css static/css/canvas-ai.css
//go:embed static/css/charts.css static/css/dashboard.css static/css/data-rules.css static/css/login-visual.css static/css/login.css static/css/mail-canvas.css static/css/masterdata.css static/css/media-lib.css
//go:embed static/css/navigation.css static/css/payment-channels.css static/css/permissions.css static/css/preview_notice.css static/css/pricing.css static/css/product-edit.css static/css/product-launch.css static/css/purchase.css
//go:embed static/css/rich-editor.css static/css/security-waf.css static/css/site-domains.css static/css/system-audit.css static/css/system-settings.css static/css/taxonomy-media.css static/css/template-binding.css static/css/template_editor.css
//go:embed static/css/theme-preview.css static/css/translations.css static/data/security-world.svg static/download/go-wp-browser.zip static/img/arc-sample-1.svg static/img/arc-sample-2.svg static/img/arc-sample-3.svg static/img/arc-sample-4.svg
//go:embed static/img/arc-sample-5.svg static/img/aspect-sample.svg static/img/compare-after.svg static/img/compare-before.svg static/img/placeholder-card.svg static/img/qr-sample.svg static/js/admin.js static/js/automation/graph.js
//go:embed static/js/automation/index.js static/js/automation/layout.js static/js/automation/menu.js static/js/automation/render.js static/js/automation/state.js static/js/editor-app/block-assistant.js static/js/editor-app/bundle.min.js static/js/editor-app/business-presets.js
//go:embed static/js/editor-app/entity-switcher.js static/js/editor-app/exit.js static/js/editor-app/generated-contracts.js static/js/editor-app/host.js static/js/editor-app/index.js static/js/editor-app/instance-actions.js static/js/editor-app/methods/app-panels.js static/js/editor-app/methods/controls/addtocart.js
//go:embed static/js/editor-app/methods/controls/product.js static/js/editor-app/methods/history.js static/js/editor-app/methods/media.js static/js/editor-app/page-writer.js static/js/editor-app/panel-requests.js static/js/editor-app/promote-template.js static/js/enhance.js static/js/icons.js
//go:embed static/js/media-admin.js static/js/media-lib.js static/js/product-create-form.js static/js/rich-editor/accordion.js static/js/rich-editor/attachment.js static/js/rich-editor/block-level.js static/js/rich-editor/dialog.js static/js/rich-editor/horizontal-rule.js
//go:embed static/js/rich-editor/image.js static/js/rich-editor/index.js static/js/rich-editor/table.js static/js/rich-editor/toolbar.js static/js/rich-editor/util.js static/js/template/attrs.js static/js/template/index.js static/js/template/state.js
//go:embed static/js/template/tree.js static/js/track.js static/js/ui/admin-command-palette.js static/js/ui/admin-lazy.js static/js/ui/admin-ui.bundle.min.js static/js/ui/ai-fab-guide.js static/js/ui/ai-fab-launch.js static/js/ui/ai-fab.js
//go:embed static/js/ui/ai-model-choice.js static/js/ui/ai-models.js static/js/ui/ai-role.js static/js/ui/ai-skill.js static/js/ui/ai-stream.js static/js/ui/ai-target.js static/js/ui/analytics-view.js static/js/ui/customer_pick.js
//go:embed static/js/ui/dashboard-counters.js static/js/ui/dashboard-home.js static/js/ui/datarule-editor.js static/js/ui/discount-rows.js static/js/ui/home-workbench.bundle.js static/js/ui/inventory_batch_adjust.js static/js/ui/inventory_outbound_ship.js static/js/ui/inventory_stock_import.js
//go:embed static/js/ui/inventory_transfer.js static/js/ui/livechat_inbox.js static/js/ui/login-dither.js static/js/ui/login.js static/js/ui/mail-canvas.js static/js/ui/menu-parent.js static/js/ui/navigation-preview.js static/js/ui/order_import.js
//go:embed static/js/ui/order_items_adjust.js static/js/ui/order_lines.js static/js/ui/order_list_prefs.js static/js/ui/order_variant_picker.js static/js/ui/perm-picker.js static/js/ui/perm-tree.js static/js/ui/product-attribute-values.js static/js/ui/product-category-tree.js
//go:embed static/js/ui/product-display.js static/js/ui/product-edit.js static/js/ui/product-preview.js static/js/ui/product-tag-hits.js static/js/ui/product_variant_write.js static/js/ui/purchase_lines.js static/js/ui/security-waf.js static/js/ui/segment_builder.js
//go:embed static/js/ui/site-chat-widget.js static/js/ui/site-commerce.js static/js/ui/site-orders.js static/js/ui/site-user.js static/js/ui/system-appearance.js static/js/ui/theme-boot.js static/js/ui/theme-settings.js static/js/ui/transfer_lines.js
//go:embed static/js/ui/translation-slots.js static/js/ui/workbench_lang.js static/js/ui/write-contracts.json static/js/ui/write-object-providers.json static/js/workbench/editor_bridge.js static/vendor/idiomorph/LICENSE static/vendor/idiomorph/VERSION static/vendor/idiomorph/idiomorph.min.js
//go:embed static/vendor/trix/LICENSE static/vendor/trix/VERSION static/vendor/trix/trix.css static/vendor/trix/trix.umd.js static/vendor/trix/trix.umd.min.js
var staticAssetsFS embed.FS
