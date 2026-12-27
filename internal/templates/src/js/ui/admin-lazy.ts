// 应用页面和远程片段共用框架的按需加载机制。
(function (global: WBUIGlobalHost) {
    const WBUI = global.WBUI as WBUIRuntime;
    // 只有带命令面板的后台布局需要快捷键。菜单解析和结果交互留到首次打开。
    WBUI.registerControl<HTMLDialogElement>('#admin-command-palette', 'CommandShortcut', (dialog, signal) => {
        document.addEventListener('keydown', event => {
            if (event.isComposing || event.defaultPrevented || event.altKey || !(event.ctrlKey || event.metaKey)
                || event.key.toLowerCase() !== 'k') return;
            event.preventDefault();
            if (event.repeat) return;
            if (dialog.open) dialog.close();
            else dialog.dispatchEvent(new Event('command:open', { bubbles: true }));
        }, { signal });
    });
    WBUI.lazy({
        url: '/static/js/ui/admin-command-palette.js', selector: '#admin-command-palette', events: ['command:open'],
        onLoaded: dialog => dialog?.dispatchEvent(new Event('command:open'))
    });
    WBUI.lazy({ url: '/static/js/ui/system-appearance.js', selector: '[data-appearance-panel]' });
    WBUI.lazy({ url: '/static/js/ui/login-dither.js', selector: '[data-appearance-panel] [data-login-visual]' });
    WBUI.lazy({ url: '/static/js/ui/dashboard-home.js', selector: '[data-home-tabs]' });
    WBUI.lazy({ url: '/static/js/ui/analytics-view.js', selector: '[data-view-input]' });
    WBUI.lazy({ url: '/static/js/ui/security-waf.js', selector: '[data-waf-trend], [data-waf-world], [data-waf-screen]' });
    WBUI.lazy({ url: '/static/js/ui/product-category-tree.js', selector: '[data-category-tree-form], [data-category-parent-picker]' });
    WBUI.lazy({ url: '/static/js/ui/product-preview.js', selector: '[data-product-preview], [data-product-preview-form]' });
    WBUI.lazy({ url: '/static/js/ui/product-tag-hits.js', selector: '[data-product-tag-hits], [data-tag-page]' });
    WBUI.lazy({ url: '/static/js/ui/navigation-preview.js', selector: '[data-panel-preview]' });
    WBUI.lazy({ url: '/static/js/ui/product-display.js', selector: '#product-display-data, [data-product-spec], [data-product-rating], [data-variant-opts], [data-write-builder="product-variant-rows"]' });
    // 懒加载完成前点击会折叠页面选区，暂存其边界，供用户稍后明确选择是否引用。
    WBUI.registerControl<HTMLButtonElement>('[data-ai-fab-toggle]', 'FabSelection', (toggle, signal) => {
        // 跳转只带一次性目标、入口偏好与时间。到达后重新核对本页菜单，不重放提问或写操作。
        const guide = toggle.closest('[data-ai-fab]')?.querySelector<HTMLElement>('[data-guide-storage]');
        const key = guide?.dataset.guideStorage;
        const launch = document.querySelector<HTMLElement>('#adminMainContent [data-product-launch]');
        function openLaunch() {
            if (signal.aborted || !toggle.isConnected || !launch?.isConnected) return;
            toggle.dataset.guideResume = 'launch';
            toggle.click();
        }
        launch?.querySelector('[data-launch-open]')?.addEventListener('click', openLaunch, {signal});
        // 即使先保存后首次打开悬浮球，也要重新读取已保存的进度。
        if (launch?.dataset.product) document.addEventListener('write:success', event => {
            const form = event.target;
            if (!(form instanceof HTMLFormElement) || !launch.isConnected) return;
            // 商品表单有 name="id" 的隐藏域，不能通过 form.id 识别表单。
            if (form !== document.getElementById('product-edit-main') && !(form.getAttribute('id') === 'variant-create-form' &&
                form.querySelector<HTMLInputElement>('input[name="productId"]')?.value === launch.dataset.product &&
                form.querySelector<HTMLInputElement>('input[name="projectId"]')?.value === launch.dataset.project)) return;
            launch.dataset.launchStale = '';
            launch.dispatchEvent(new Event('launch:refresh'));
        }, {signal, capture:true});
        if (key) try {
            const raw = sessionStorage.getItem(key);
            if (raw) {
                sessionStorage.removeItem(key);
                const item: unknown = JSON.parse(raw);
                const query = new URLSearchParams(location.search);
                if (item && typeof item === 'object' && 'at' in item && typeof item.at === 'number'
                    && ('owner' in item ? item.owner : undefined) === guide?.dataset.guideOwner
                    && (!('project' in item) || item.project === query.get('project'))
                    && 'path' in item && item.path === location.pathname && Date.now() >= item.at) {
                    if ('product' in item) {
                        if (launch && guide?.dataset.guideOwner && 'project' in item && item.project === launch.dataset.project
                            && item.product === launch.dataset.product && Date.now() - item.at < 30 * 60000) queueMicrotask(openLaunch);
                    } else if (Date.now() - item.at < 30000) {
                        queueMicrotask(() => {
                            if (signal.aborted || !toggle.isConnected || toggle.getAttribute('aria-expanded') === 'true') return;
                            toggle.setAttribute('data-guide-resume', 'create' in item && item.create === true ? 'create' : '');
                            toggle.toggleAttribute('data-guide-check', 'checkScope' in item && item.checkScope === true);
                            toggle.click();
                        });
                    }
                }
            }
        } catch { /* 禁用存储或内容损坏时保持手动开启。 */ }
        toggle.addEventListener('pointerdown', () => {
            const root = toggle.closest<HTMLElement & { __fabSelection?: { range: Range; url: string } }>('[data-ai-fab]');
            if (!root || toggle.getAttribute('aria-expanded') === 'true') return;
            const selection = document.getSelection();
            root.__fabSelection = selection?.rangeCount === 1 && !selection.isCollapsed
                ? { range: selection.getRangeAt(0).cloneRange(), url: location.href } : undefined;
        }, { signal });
    });
    WBUI.lazy({
        url: '/static/js/ui/ai-fab.js',
        stylesheet: '/static/css/ai-fab.css',
        selector: '[data-ai-fab-toggle]',
        events: ['click'],
        onLoaded: function (target) {
            if (target instanceof HTMLElement) { target.click(); }
        }
    });

    WBUI.lazy({ url: '/static/js/ui/datarule-editor.js', selector: '[data-datarule-editor]' });
    WBUI.lazy({ url: '/static/js/ui/perm-tree.js', selector: '[data-perm-tree], [data-perm-node]' });
    WBUI.lazy({ url: '/static/js/ui/perm-picker.js', selector: '[data-perm-picker]' });
    WBUI.lazy({ url: '/static/js/ui/ai-skill.js', selector: '[data-skill-run], [data-repo-import]' });
    WBUI.lazy({ url: '/static/js/ui/ai-models.js', selector: '[data-ai-models-host], [data-write-builder="ai-provider-models"]' });
    WBUI.lazy({ url: '/static/js/ui/product-attribute-values.js', selector: '[data-attribute-value-list], [data-write-builder="product-attribute-values"], [data-write-builder="product-attribute-group"]' });
    WBUI.lazy({ url: '/static/js/ui/product-edit.js', selector: '[data-write-builder="product-edit"], [data-write-builder="product-category"], [data-write-builder="product-tag"], [data-write-builder="product-bulk-pricing"]' });
    WBUI.lazy({ url: '/static/js/ui/product_variant_write.js', selector: '[data-write-builder="product-variant-rows"]' });
    WBUI.lazy({ url: '/static/js/ui/transfer_lines.js', selector: '[data-transfer-lines], [data-transfer-line-add]' });
    WBUI.lazy({ url: '/static/js/ui/inventory_transfer.js', selector: '[data-write-builder="inventory-transfer"]' });
    WBUI.lazy({ url: '/static/js/ui/inventory_outbound_ship.js', selector: '[data-outbound-ship-form]' });
    WBUI.lazy({ url: '/static/js/ui/inventory_batch_adjust.js', selector: '[data-batch-adjust-trigger], [data-batch-adjust-form], [data-write-builder="inventory-batch-adjust"]' });
    WBUI.lazy({ url: '/static/js/ui/inventory_stock_import.js', selector: '[data-import-summary], [data-write-builder="inventory-stock-import"]' });
    WBUI.lazy({ url: '/static/js/ui/purchase_lines.js', selector: '[data-purchase-lines]' });
    // 分群条件构建器：只在分群抽屉里出现，列表页首屏不加载。
    WBUI.lazy({ url: '/static/js/ui/segment_builder.js', selector: '[data-seg-builder]' });
    WBUI.lazy({ url: '/static/js/ui/order_lines.js', selector: '[data-order-lines], [data-order-line-add]' });
    WBUI.lazy({ url: '/static/js/ui/order_list_prefs.js', selector: '[data-order-list-prefs]' });
    WBUI.lazy({ url: '/static/js/ui/order_import.js', selector: '[data-write-builder="order-import"]' });
    WBUI.lazy({ url: '/static/js/ui/order_variant_picker.js', selector: '[data-variant-picker]' });
    WBUI.lazy({ url: '/static/js/ui/order_items_adjust.js', selector: '[data-write-builder="order-items-adjust"]' });
    WBUI.lazy({ url: '/static/js/ui/customer_pick.js', selector: '[data-customer-pick]' });
    WBUI.lazy({ url: '/static/js/ui/menu-parent.js', selector: '#menu-form' });
    WBUI.lazy({ url: '/static/js/ui/translation-slots.js', selector: '[data-l10n-target], [data-l10n-copy-all]' });
    WBUI.lazy({ url: '/static/js/ui/discount-rows.js', selector: '[data-dr-editor]' });
})(window as WBUIGlobalHost);
