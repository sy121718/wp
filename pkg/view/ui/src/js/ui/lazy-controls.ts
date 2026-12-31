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

    WBUI.lazy({ url: '/static/js/ui/password-toggle.js', selector: '[data-password-toggle]' });
    WBUI.lazy({ url: '/static/js/ui/work-area.js', selector: '[data-work-area]' });
    // 首屏或抽屉片段出现对应控件时加载。
    WBUI.lazy({ url: '/static/js/ui/colorfield.js', selector: 'input[data-color-field]' });
    WBUI.lazy({ url: '/static/js/ui/iconfield.js', selector: '[data-icon-name], [data-icon-field]' });
    WBUI.lazy({ url: '/static/js/ui/count_ring.js', selector: '[data-wb-count-ring]' });
    WBUI.lazy({ url: '/static/js/ui/swipe_check.js', selector: 'table[data-selectable], [data-swipe-check]' });
    WBUI.lazy({ url: '/static/js/ui/segmented.js', selector: '.wb-seg, [data-wb-seg="1"]' });
    WBUI.lazy({ url: '/static/js/ui/hovercard.js', selector: '[data-wb-hover]' });
    WBUI.lazy({ url: '/static/js/ui/guarded_switch.js', selector: '[data-wb-guarded-switch], [data-wb-opt-switch]' });
    WBUI.lazy({ url: '/static/js/ui/inline_edit.js', selector: '[data-wb-inline-edit], [data-wb-dismiss-chip]' });
    WBUI.lazy({ url: '/static/js/ui/split_button.js', selector: '[data-wb-split-btn]' });
    WBUI.lazy({ url: '/static/js/ui/privacy_mask.js', selector: '[data-wb-private], [data-wb-dropzone]' });
    WBUI.lazy({ url: '/static/js/ui/aspect_lock.js', selector: '[data-wb-aspect-lock]' });
    WBUI.lazy({ url: '/static/js/ui/push_range.js', selector: '[data-wb-push-range]' });
    // 注：daterange.js 已在 ui_scripts.html 随 select.js 同步加载，彻底消除首屏双 date 框闪烁。
    WBUI.lazy({ url: '/static/js/ui/priority_toolbar.js', selector: '[data-wb-priority-bar], [data-wb-cmd-trigger]' });
    WBUI.lazy({ url: '/static/js/ui/preview-thumb.js', selector: '[data-preview-thumb]' });
    WBUI.lazy({ url: '/static/js/ui/preview-zoom.js', selector: '[data-preview-zoom]' });
    WBUI.lazy({ url: '/static/js/ui/table-labels.js', selector: 'table.data-table, table[data-list-view-table]' });
    WBUI.lazy({
        url: '/static/js/ui/list-export.js', selector: '[data-list-export]', events: ['click'],
        onLoaded(target) { if (target instanceof HTMLButtonElement) target.click(); }
    });
    WBUI.lazy({ url: '/static/js/ui/list-view.js', selector: '.list-card, .filter-card, form.filter-fields, form[data-auto-filter], form.page-context:has(+ form.page-context), table.data-table:not([data-table-labels-only] *), td.col-actions > details, [data-list-view-toggle], [data-list-refresh]' });
    WBUI.lazy({ url: '/static/js/ui/tree-table.js', selector: '[data-tree-table]' });
    WBUI.lazy({ url: '/static/js/ui/token_search.js', selector: '[data-wb-token-search], [data-wb-ghost-complete]' });
    WBUI.lazy({ url: '/static/js/ui/sse_zone.js', selector: '[data-sse-zone]' });
    WBUI.lazy({ url: MEDIA_FIELD_URL, selector: '[data-media-field]' });
    WBUI.lazy({ url: '/static/js/ui/media-gallery.js', selector: '[data-media-gallery], [data-gallery-grid]' });
    WBUI.lazy({ url: '/static/js/ui/attachment_pick.js', selector: '[data-attach-pick]' });
    WBUI.lazy({ url: '/static/js/ui/upload_queue.js', selector: '[data-upload-queue]' });
    WBUI.lazy({ url: '/static/js/ui/micro_charts.js', selector: '[data-wb-gauge], [data-wb-donut], [data-wb-dot-bars], [data-wb-forecast], [data-wb-scan-ring], [data-wb-sparkline]' });
    WBUI.lazy({ url: '/static/js/ui/ai-trend.js', selector: '[data-trend-svg]' });
    // 商品概览的销售趋势折线图（时间序列模式由 data-compare-order="time" 声明）。
    WBUI.lazy({ url: '/static/js/ui/compare-chart.js', selector: '[data-compare-chart]' });
    // 富文本：rich_editor.html 只出结构，资源（trix 样式/vendor/扩展入口）由 boot 装配。
    WBUI.lazy({ url: '/static/js/ui/rich-editor-boot.js', selector: '[data-rich-editor]' });
    WBUI.lazy({ url: '/static/js/ui/table_sort.js', selector: '[data-wb-sort-btn]' });
    WBUI.lazy({ url: '/static/js/ui/tree_select.js', selector: 'select[data-wb-tree-select]' });
    WBUI.lazy({ url: '/static/js/ui/sortable.js', selector: '[data-wb-sortable]' });
    WBUI.lazy({ url: '/static/js/ui/sse_timeline.js', selector: '[data-sse-timeline]' });
})(window as WBUIGlobalHost);
