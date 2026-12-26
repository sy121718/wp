// 图片灯箱：模板里的 <dialog id="sky-lb-*"> 由共享控制器 showModal 打开/关闭；
// 这里只保留图片特有的 hash 同步与 history 原样恢复。
function initImageLightboxes() {
    var links = document.querySelectorAll<HTMLAnchorElement>('[data-sky-lightbox-open]');
    if (!links.length) return;
    var controllers = new WeakMap<HTMLDialogElement, SkyLightbox>();
    var active: HTMLDialogElement | null = null;
    var hashDriven = false;
    var previousURL = location.href;
    var previousState: unknown = history.state;
    if (Array.from(links).some(function(a) { return a.getAttribute('href') === location.hash; })) {
        previousURL = location.href.slice(0, location.href.indexOf('#'));
    }

    function controllerOf(dialog: HTMLDialogElement): SkyLightbox {
        var ctl = controllers.get(dialog);
        if (ctl) return ctl;
        ctl = skyLightboxDialog(dialog, {
            closeSelector: '[data-sky-lightbox-close]',
            lockScroll: true,
            onClose: function () {
                if (active !== dialog) return;
                active = null;
                if (hashDriven) return;
                var ownHash = '#' + dialog.id;
                if (location.hash !== ownHash) return;
                // 原生 fragment 导航更新 :target；随后原样保留页面已有 state。
                location.replace(previousURL.indexOf('#') === -1 ? previousURL + '#' : previousURL);
                history.replaceState(previousState, '', previousURL);
            },
        });
        controllers.set(dialog, ctl);
        return ctl;
    }

    function closeActive() {
        if (!active) return;
        controllerOf(active).close();
    }

    function open(a: HTMLAnchorElement, dialog: HTMLDialogElement) {
        if (active && active !== dialog) closeActive();
        active = dialog;
        controllerOf(dialog).open(a);
    }

    function syncHash() {
        var matching: HTMLAnchorElement | null = null;
        links.forEach(function(a) { if (a.getAttribute('href') === location.hash) matching = a; });
        if (!matching) {
            if (active) {
                hashDriven = true;
                closeActive();
                hashDriven = false;
            }
            return;
        }
        var target = document.getElementById(location.hash.slice(1));
        if (target && target.tagName === 'DIALOG') open(matching, target as HTMLDialogElement);
    }

    links.forEach(function(a) {
        var href = a.getAttribute('href');
        var target = href && href.charAt(0) === '#' ? document.getElementById(href.slice(1)) : null;
        if (!target || target.tagName !== 'DIALOG' || a.dataset.skyImageBound) return;
        a.dataset.skyImageBound = '1';
        target.setAttribute('aria-label', a.querySelector('img')?.alt || target.getAttribute('aria-label') || '图片预览');
        var image = target.querySelector<HTMLImageElement>('img');
        if (image) { image.setAttribute('data-sky-lightbox-image', ''); image.tabIndex = 0; }
        a.addEventListener('click', function(e) {
            if (e.ctrlKey || e.metaKey || e.shiftKey || e.altKey || e.button !== 0) return;
            e.preventDefault();
            if (active) closeActive();
            previousURL = location.href;
            previousState = history.state;
            location.hash = href!;
            history.replaceState(previousState, '', location.href);
            open(a, target as HTMLDialogElement);
        });
    });
    if (document.documentElement.dataset.skyImgLightboxDocBound !== '1') {
        document.documentElement.dataset.skyImgLightboxDocBound = '1';
        window.addEventListener('popstate', syncHash);
        window.addEventListener('hashchange', syncHash);
    }
    syncHash();
}
