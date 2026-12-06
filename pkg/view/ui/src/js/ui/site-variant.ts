/* 通用组件的商品规格联动：绑定商品价格/划线价/SKU/主图的任意通用组件（文本、标题、徽章、图片、按钮、评分）
   在买家切换 productSelector 规格后原地更新。事件源只有 productSelector，展示格式由服务端给的显示串决定。 */
(function (global: WBUIGlobalHost) {
    'use strict';

    interface VariantDetail {
        variantId?: string;
        image?: string;
        sku?: string;
        price?: string;
        comparePrice?: string;
    }

    var selector = '[data-sky-variant-field]';

    function name(el: Element): string { return el.getAttribute('data-sky-variant-field') || ''; }

    /** 绑定面板里写的前后缀装饰要跟着值一起换，否则显示形态与静态渲染不一致。 */
    function decorate(el: Element, value: string): string {
        return (el.getAttribute('data-sky-variant-before') || '') + value + (el.getAttribute('data-sky-variant-after') || '');
    }

    function toggle(el: HTMLElement, on: boolean) {
        if (on) { el.style.removeProperty('display'); } else { el.style.display = 'none'; }
    }

    /** 主图替换：清掉 srcset/sizes，否则浏览器仍会按旧候选集挑图。 */
    function setImage(el: Element, src: string) {
        var img = el instanceof HTMLImageElement ? el : el.querySelector<HTMLImageElement>('img');
        if (!img) { return; }
        img.removeAttribute('srcset');
        img.removeAttribute('sizes');
        var picture = img.closest('picture');
        if (picture) {
            Array.from(picture.querySelectorAll('source')).forEach(function (source) {
                source.removeAttribute('srcset');
                source.removeAttribute('sizes');
            });
        }
        img.src = src;
    }

    function apply(el: Element, detail: VariantDetail) {
        var key = name(el), value = '';
        if (key === 'image') { value = detail.image || ''; }
        else if (key === 'price') { value = detail.price || ''; }
        else if (key === 'comparePrice') { value = detail.comparePrice || ''; }
        else if (key === 'sku') { value = detail.sku || ''; }
        else { return; }
        if (key === 'image') {
            if (value) { setImage(el, value); }
        } else {
            el.textContent = value ? decorate(el, value) : '';
        }
        if (el instanceof HTMLElement) { toggle(el, !!value); }
    }

    global.document.addEventListener('sky:variant-change', function (event) {
        var detail = (event as CustomEvent).detail as VariantDetail | undefined;
        if (!detail) { return; }
        Array.from(global.document.querySelectorAll(selector)).forEach(function (el) { apply(el, detail); });
    });
})(window as unknown as WBUIGlobalHost);
