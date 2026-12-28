(function (global: WBUITemplatesHost) {
    'use strict';
    // 详情已核实订单归属后才加载片段。切换订单、退出或重新确认会话时断开原读写目标。
    global.orderTools = function (root, orderID) {
        const section = root.querySelector<HTMLElement>('[data-order-tools]');
        if (!section || global.WPSitePreview?.active) return;
        const previous = section.querySelector<HTMLElement>('[data-order-tools-result]');
        const previousButton = section.querySelector<HTMLButtonElement>('[data-order-tools-load]');
        if (!previous || !previousButton) return;
        const host = previous.cloneNode(false) as HTMLElement;
        const button = previousButton.cloneNode(true) as HTMLButtonElement;
        host.removeAttribute('aria-busy');
        button.removeAttribute('aria-busy');
        previous.replaceWith(host);
        previousButton.replaceWith(button);
        section.hidden = !orderID;
        if (!orderID) return;
        const url = new URL(button.dataset.readSrc!, document.baseURI);
        url.searchParams.set('orderId', orderID);
        button.dataset.readSrc = url.pathname + url.search;
        button.disabled = false;
        button.click();
    };
})(window as WBUITemplatesHost);
