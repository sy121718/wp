/* ui/lazy-controls.js — 重型按需控件的统一懒加载登记表。
 *
 * 与 icons-loader.js 同思路：不把只在特定页面、抽屉或点击后才用到的重控件
 * 全塞进每个后台页面的首屏同步 <script>；统一经 WBUI.lazy 按两种粒度动态 import：
 *   1. 交互级（带 events）：例如全局 AI 悬浮球，平时零请求，首次点击才加载并展开；
 *   2. DOM 级（无 events）：首屏或 动态插入对应选择器时才加载，加载后自动重扫。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = global.WBUI as WBUIRuntime | undefined;
    if (!WBUI || typeof WBUI.lazy !== 'function') { return; }

    var MEDIA_FIELD_URL = '/static/js/ui/mediafield.js';

    // 媒体选择器懒代理桩：富文本、图集、附件字段等在用户点击「选择媒体」时才调用
    // WBUI.openMediaPicker / openMediaPickerMulti；首次调用触发按需加载并转发。
    var openMediaPickerStub: WBUIRuntime['openMediaPicker'] = function (onPick, opts) {
        WBUI!.loadModule(MEDIA_FIELD_URL).then(function () {
            if (WBUI!.openMediaPicker && WBUI!.openMediaPicker !== openMediaPickerStub) {
                WBUI!.openMediaPicker(onPick, opts);
            }
        }).catch(function () {});
    };
    var openMediaPickerMultiStub: WBUIRuntime['openMediaPickerMulti'] = function (onPick, opts) {
        WBUI!.loadModule(MEDIA_FIELD_URL).then(function () {
            if (WBUI!.openMediaPickerMulti && WBUI!.openMediaPickerMulti !== openMediaPickerMultiStub) {
                WBUI!.openMediaPickerMulti(onPick, opts);
            }
        }).catch(function () {});
    };
    if (!WBUI.openMediaPicker) { WBUI.openMediaPicker = openMediaPickerStub; }
    if (!WBUI.openMediaPickerMulti) { WBUI.openMediaPickerMulti = openMediaPickerMultiStub; }

    // 1. 交互级懒加载：全局 AI 悬浮球（平时零请求，点击按钮时才加载并展开）。
    WBUI.lazy({ url: '/static/js/ui/password-toggle.js', selector: '[data-password-toggle]' });
WBUI.lazy({
        url: '/static/js/ui/ai-fab.js',
        selector: '[data-ai-fab-toggle], [data-ai-fab-resume]',
        events: ['click'],
        eagerWhen: function () {
            if (document.querySelector('[data-ai-fab-dock]')) { return true; }
            try { return global.sessionStorage.getItem('aiFabContinue') === '1'; } catch (e) { return false; }
        },
        onLoaded: function (target) {
            if (target instanceof HTMLElement) { target.click(); }
        }
    });

    // 2. DOM 出现级懒加载（首屏或 抽屉/局部片段换入时自动触发）。
    // 注：daterange.js 已在 ui_scripts.html 随 select.js 同步加载，彻底消除首屏双 date 框闪烁。
    WBUI.lazy({ url: MEDIA_FIELD_URL, selector: '[data-media-field]' });
    WBUI.lazy({ url: '/static/js/ui/media-gallery.js', selector: '[data-media-gallery], [data-gallery-grid]' });
    WBUI.lazy({ url: '/static/js/ui/attachment_pick.js', selector: '[data-attach-pick]' });
    WBUI.lazy({ url: '/static/js/ui/upload_queue.js', selector: '[data-upload-queue]' });
    WBUI.lazy({ url: '/static/js/ui/datarule-editor.js', selector: '[data-datarule-editor]' });
    WBUI.lazy({ url: '/static/js/ui/perm-tree.js', selector: '[data-perm-tree], [data-perm-node]' });
    WBUI.lazy({ url: '/static/js/ui/perm-picker.js', selector: '[data-perm-picker]' });
    WBUI.lazy({ url: '/static/js/ui/micro_charts.js', selector: '[data-wb-gauge], [data-wb-donut], [data-wb-dot-bars], [data-wb-forecast], [data-wb-scan-ring], [data-wb-live-tasks], [data-wb-sparkline]' });
    WBUI.lazy({ url: '/static/js/ui/ai-trend.js', selector: '[data-trend-svg]' });
    // 商品概览的销售趋势折线图（时间序列模式由 data-compare-order="time" 声明）。
    WBUI.lazy({ url: '/static/js/ui/compare-chart.js', selector: '[data-compare-chart]' });
    WBUI.lazy({ url: '/static/js/ui/ai-models.js', selector: '[data-ai-models-host], [data-write-builder="ai-provider-models"]' });
    WBUI.lazy({ url: '/static/js/ui/product-attribute-values.js', selector: '[data-attribute-value-list], [data-write-builder="product-attribute-values"], [data-write-builder="product-attribute-group"]' });
    WBUI.lazy({ url: '/static/js/ui/product-edit.js', selector: '[data-write-builder="product-edit"], [data-write-builder="product-category"], [data-write-builder="product-tag"], [data-write-builder="product-bulk-pricing"]' });
    WBUI.lazy({ url: '/static/js/ui/product_variant_write.js', selector: '[data-write-builder="product-variant-rows"]' });
    WBUI.lazy({ url: '/static/js/ui/transfer_lines.js', selector: '[data-transfer-lines], [data-transfer-line-add]' });
    WBUI.lazy({ url: '/static/js/ui/inventory_transfer.js', selector: '[data-write-builder="inventory-transfer"]' });
    WBUI.lazy({ url: '/static/js/ui/purchase_lines.js', selector: '[data-purchase-lines]' });
    // 分群条件构建器：只在分群抽屉里出现，列表页首屏不加载。
    WBUI.lazy({ url: '/static/js/ui/segment_builder.js', selector: '[data-seg-builder]' });
    WBUI.lazy({ url: '/static/js/ui/order_lines.js', selector: '[data-order-lines], [data-order-line-add]' });
    WBUI.lazy({ url: '/static/js/ui/customer_pick.js', selector: '[data-customer-pick]' });
    // 富文本：rich_editor.html 只出结构，资源（trix 样式/vendor/扩展入口）由 boot 装配。
    WBUI.lazy({ url: '/static/js/ui/rich-editor-boot.js', selector: '[data-rich-editor]' });
})(window as WBUIGlobalHost);
