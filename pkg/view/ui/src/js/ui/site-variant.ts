/* 通用组件的商品规格联动：绑定商品价格/划线价/SKU/主图的任意通用组件（文本、标题、徽章、图片、按钮、评分）
   在买家切换 productSelector 规格后原地更新。事件源只有 productSelector，展示格式由服务端给的显示串决定。 */
(function (global: WBUIGlobalHost) {
    'use strict';

    interface VariantDetail {
        variantId?: string;
        image?: string;
        imageAlt?: string;
        sku?: string;
        price?: string;
        priceRaw?: string;
        comparePrice?: string;
        comparePriceRaw?: string;
    }

    var selector = '[data-sky-variant-field]';

    function name(el: Element): string { return el.getAttribute('data-sky-variant-field') || ''; }

    /** 绑定面板里写的前后缀装饰要跟着值一起换，否则显示形态与静态渲染不一致。 */
    function decorate(el: Element, value: string): string {
        return (el.getAttribute('data-sky-variant-before') || '') + value + (el.getAttribute('data-sky-variant-after') || '');
    }

    /** 绑定为空时服务端会加 sky-hidden-empty（display:none !important）；有值时撤掉它。 */
    function toggle(el: HTMLElement, on: boolean) {
        el.classList.toggle('sky-hidden-empty', !on);
        if (on) { el.style.removeProperty('display'); } else { el.style.display = 'none'; }
    }

    /** 主图替换：清掉 srcset/sizes，否则浏览器仍会按旧候选集挑图。 */
    /** 文本宿主：组件把 data-sky-variant-* 放在外层壳上时，真正的文本节点在壳内。 */
    function textHost(el: Element): Element {
        return el.querySelector('[data-sky-variant-text]') || el;
    }

    function setImage(el: Element, src: string, alt: string) {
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
        if (alt) { img.alt = alt; }
    }

    function comparePriceVisible(detail: VariantDetail, value: string): boolean {
        if (!value) { return false; }
        var cmpNum = parseFloat(detail.comparePriceRaw || detail.comparePrice || '');
        var priceNum = parseFloat(detail.priceRaw || detail.price || '');
        if (Number.isFinite(cmpNum) && Number.isFinite(priceNum) && cmpNum <= priceNum) {
            return false;
        }
        return true;
    }

    /** 优先用数据库原始数值配绑定面板的前后缀：规格行的显示串已带币种，再装饰会重复。 */
    function apply(el: Element, detail: VariantDetail) {
        var key = name(el), value = '', raw = '';
        if (key === 'image') { value = detail.image || ''; }
        else if (key === 'price') { value = detail.price || ''; raw = detail.priceRaw || ''; }
        else if (key === 'comparePrice') { value = detail.comparePrice || ''; raw = detail.comparePriceRaw || ''; }
        else if (key === 'sku') { value = detail.sku || ''; }
        else { return; }
        var visible = key === 'comparePrice' ? comparePriceVisible(detail, value) : !!value;
        if (key === 'image') {
            if (value) { setImage(el, value, detail.imageAlt || ''); }
        } else if (visible) {
            textHost(el).textContent = raw ? decorate(el, raw) : value;
        }
        if (el instanceof HTMLElement) { toggle(el, visible); }
    }

    global.document.addEventListener('sky:variant-change', function (event) {
        var detail = (event as CustomEvent).detail as VariantDetail | undefined;
        if (!detail) { return; }
        var payload = detail;
        Array.from(global.document.querySelectorAll(selector)).forEach(function (el) { apply(el, payload); });
    });
})(window as unknown as WBUIGlobalHost);
