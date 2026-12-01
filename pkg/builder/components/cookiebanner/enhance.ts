// Cookie 提示：接受/拒绝写 localStorage，已选择过的访客不再看到浮层。
// 只处理本组件自己声明的 data 属性，不读取任意页面内容。
function initCookieBanners() {
    var banners = document.querySelectorAll<HTMLElement>('[data-cookie-banner]');
    var inEditor = false;
    try {
        inEditor = new URLSearchParams(window.location.search).get('editor') === '1' || !!document.querySelector('[data-sky-id]');
    } catch (e) {
        inEditor = false;
    }
    banners.forEach(function (el) {
        if (el.dataset.cookieBannerBound === '1') return;
        el.dataset.cookieBannerBound = '1';
        var key = el.dataset.storageKey || 'sky-cookie-consent';
        var persist = el.dataset.persist === '1';
        if (!inEditor) {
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
        }
        el.querySelectorAll<HTMLElement>('[data-cookie-choice]').forEach(function (btn) {
            btn.addEventListener('click', function () {
                if (inEditor || el.hasAttribute('data-sky-id')) {
                    // 工作台画布内点按钮只给按压反馈，不写 localStorage 也不移除节点，避免误触后组件在画布上永久消失。
                    return;
                }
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
