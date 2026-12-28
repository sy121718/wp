(function (global: WBUITemplatesHost) {
    'use strict';
    // 仅组件显式勾选的结账表单可附加储值渠道，不能影响同一页面上的其他结账实例。
    global.extendPaymentMethods = (choices, query) => {
        const label = choices.dataset.giftPay;
        if (!label) return;
        type Input = WPBrowserEndpoints['GET /api/site/checkout/payment-methods']['input'];
        const field = 'giftCard' satisfies keyof Input;
        query.set(field, 'true' satisfies Input[typeof field]);
        return channel => channel.driver === 'giftcard'
            ? [label, channel.title, channel.code.slice(-6)].join(' · ')
            : channel.title;
    };
})(window as WBUITemplatesHost);
