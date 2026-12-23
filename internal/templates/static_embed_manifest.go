// 由 go run ./cmd/assetbuild 生成；请勿手改。
// 显式清单排除 *.test.cjs 与 *.map 进入生产二进制。
package templates

import "embed"

//go:embed static/brand/placeholder.png static/css/automation.css static/css/media-lib.css static/css/preview_notice.css static/css/rich-editor.css static/css/template_editor.css static/img/arc-sample-1.svg static/img/arc-sample-2.svg
//go:embed static/img/arc-sample-3.svg static/img/arc-sample-4.svg static/img/arc-sample-5.svg static/img/aspect-sample.svg static/img/compare-after.svg static/img/compare-before.svg static/img/placeholder-card.svg static/img/qr-sample.svg
//go:embed static/js/admin.js static/js/automation/graph.js static/js/automation/index.js static/js/automation/layout.js static/js/automation/menu.js static/js/automation/render.js static/js/automation/state.js static/js/editor-app/bundle.min.js
//go:embed static/js/editor-app/business-presets.js static/js/editor-app/entity-switcher.js static/js/editor-app/generated-contracts.js static/js/editor-app/host.js static/js/editor-app/index.js static/js/editor-app/instance-actions.js static/js/editor-app/methods/app-panels.js static/js/editor-app/methods/controls/addtocart.js
//go:embed static/js/editor-app/methods/controls/product.js static/js/editor-app/methods/history.js static/js/editor-app/methods/media.js static/js/editor-app/panel-requests.js static/js/editor-app/promote-template.js static/js/enhance.js static/js/icons.js static/js/media-admin.js
//go:embed static/js/media-lib.js static/js/product-create-form.js static/js/rich-editor/accordion.js static/js/rich-editor/attachment.js static/js/rich-editor/block-level.js static/js/rich-editor/dialog.js static/js/rich-editor/horizontal-rule.js static/js/rich-editor/image.js
//go:embed static/js/rich-editor/index.js static/js/rich-editor/table.js static/js/rich-editor/toolbar.js static/js/rich-editor/util.js static/js/template/attrs.js static/js/template/index.js static/js/template/state.js static/js/template/tree.js
//go:embed static/js/track.js static/js/ui/admin-ui.bundle.min.js static/js/ui/htmx.LICENSE.txt static/js/ui/htmx.VERSION static/js/ui/inventory_stock_import.js static/js/ui/inventory_transfer.js static/js/ui/livechat_inbox.js static/js/ui/login-dither.js
//go:embed static/js/ui/login.js static/js/ui/media_upload.js static/js/ui/product-edit.js static/js/ui/product_variant_write.js static/js/ui/site-chat-widget.js static/js/ui/site-commerce.js static/js/ui/site-orders.js static/js/ui/site-user.js
//go:embed static/js/ui/system-appearance.js static/js/ui/theme-boot.js static/js/ui/theme-settings.js static/js/ui/workbench_lang.js static/js/ui/write-base-test-env.cjs static/js/ui/write-contracts.json static/js/ui/write-object-providers.json static/js/workbench/editor_bridge.js
//go:embed static/vendor/idiomorph/LICENSE static/vendor/idiomorph/VERSION static/vendor/idiomorph/idiomorph.min.js static/vendor/trix/LICENSE static/vendor/trix/VERSION static/vendor/trix/trix.css static/vendor/trix/trix.umd.js static/vendor/trix/trix.umd.min.js
var staticAssetsFS embed.FS
