// Cookie 提示：接受/拒绝写 localStorage，已选择过的访客不再看到浮层。
// 只处理本组件自己声明的 data 属性，不读取任意页面内容。
function initCookieBanners() {
    var banners = document.querySelectorAll<HTMLElement>('[data-cookie-banner]');
    banners.forEach(function (el) {
        if (el.dataset.cookieBannerBound === '1') return;
        el.dataset.cookieBannerBound = '1';
        var key = el.dataset.storageKey || 'sky-cookie-consent';
        var persist = el.dataset.persist === '1';
        var stored = '';
        try {
            stored = window.localStorage.getItem(key) || '';
        } catch (e) {
            stored = '';
        }
        if (stored === 'accept' || stored === 'reject') {
            el.remove();
            return;
        }
        el.querySelectorAll<HTMLElement>('[data-cookie-choice]').forEach(function (btn) {
            btn.addEventListener('click', function () {
                var choice = btn.dataset.cookieChoice === 'reject' ? 'reject' : 'accept';
                if (persist) {
                    try {
                        window.localStorage.setItem(key, choice);
                    } catch (e) {
                        // 隐私模式下写入会失败：本次仍然关闭，不阻断浏览。
                    }
                }
                el.remove();
            });
        });
    });
}
