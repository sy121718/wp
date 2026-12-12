function initImageLightboxes() {
    var links = document.querySelectorAll<HTMLAnchorElement>('[data-sky-lightbox-open]');
    if (!links.length) return;
    var active: HTMLElement | null = null;
    var opener: HTMLAnchorElement | null = null;
    var scrollLocked = false;
    var previousURL = location.href;
    if (Array.from(links).some(function(a) { return a.getAttribute('href') === location.hash; })) {
        previousURL = location.href.slice(0, location.href.indexOf('#'));
    }
    var previousState: unknown = history.state;

    function lockBodyScroll() {
        if (scrollLocked) return;
        scrollLocked = true;
        var rootEl = document.documentElement;
        var count = parseInt(rootEl.dataset.skyScrollLock || '0', 10) || 0;
        if (count === 0) rootEl.dataset.skyPrevOverflow = document.body.style.overflow;
        rootEl.dataset.skyScrollLock = String(count + 1);
        document.body.style.overflow = 'hidden';
    }

    function unlockBodyScroll() {
        if (!scrollLocked) return;
        scrollLocked = false;
        var rootEl = document.documentElement;
        var next = Math.max(0, (parseInt(rootEl.dataset.skyScrollLock || '0', 10) || 0) - 1);
        if (next === 0) {
            document.body.style.overflow = rootEl.dataset.skyPrevOverflow || '';
            delete rootEl.dataset.skyScrollLock;
            delete rootEl.dataset.skyPrevOverflow;
        } else {
            rootEl.dataset.skyScrollLock = String(next);
        }
    }

    function release() {
        if (!active) return;
        active = null;
        document.removeEventListener('keydown', onKey);
        unlockBodyScroll();
        if (opener) opener.focus();
        opener = null;
    }

    function close() {
        if (!active) return;
        var ownHash = '#' + active.id;
        release();
        if (location.hash === ownHash) {
            // 原生 fragment 导航更新 :target；随后原样保留页面已有 state。
            location.replace(previousURL.indexOf('#') === -1 ? previousURL + '#' : previousURL);
            history.replaceState(previousState, '', previousURL);
        }
    }

    function onKey(e: KeyboardEvent) {
        if (!active) return;
        if (e.key === 'Escape' || e.key === 'Esc') { e.preventDefault(); close(); return; }
        if (e.key !== 'Tab') return;
        var focusable = active.querySelectorAll<HTMLElement>('[data-sky-lightbox-close], [data-sky-lightbox-image]');
        if (!focusable.length) return;
        var first = focusable[0], last = focusable[focusable.length - 1];
        if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus(); }
        else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus(); }
    }

    function activate(a: HTMLAnchorElement, target: HTMLElement) {
        if (active !== target) {
            release();
            opener = a;
            active = target;
            lockBodyScroll();
            document.addEventListener('keydown', onKey);
        }
        var closeButton = target.querySelector<HTMLElement>('[data-sky-lightbox-close]');
        if (closeButton) closeButton.focus(); else target.focus();
    }

    function syncHash() {
        var matching: HTMLAnchorElement | null = null;
        links.forEach(function(a) { if (a.getAttribute('href') === location.hash) matching = a; });
        if (!matching) { release(); return; }
        var target = document.getElementById(location.hash.slice(1));
        if (target) activate(matching, target);
    }

    links.forEach(function(a) {
        var href = a.getAttribute('href');
        var target = href && href.charAt(0) === '#' ? document.getElementById(href.slice(1)) : null;
        if (!target || a.dataset.skyImageBound) return;
        a.dataset.skyImageBound = '1';
        target.setAttribute('role', 'dialog');
        target.setAttribute('aria-modal', 'true');
        target.setAttribute('aria-label', a.querySelector('img')?.alt || '图片预览');
        target.tabIndex = -1;
        var image = target.querySelector<HTMLImageElement>('img');
        if (image) { image.setAttribute('data-sky-lightbox-image', ''); image.tabIndex = 0; }
        target.querySelector('[data-sky-lightbox-close]')?.addEventListener('click', function(e) { e.preventDefault(); close(); });
        a.addEventListener('click', function(e) {
            if (e.ctrlKey || e.metaKey || e.shiftKey || e.altKey || e.button !== 0) return;
            e.preventDefault();
            if (active) close();
            previousURL = location.href;
            previousState = history.state;
            location.hash = href!;
            history.replaceState(previousState, '', location.href);
            activate(a, target!);
        });
    });
    if (document.documentElement.dataset.skyImgLightboxDocBound !== '1') {
        document.documentElement.dataset.skyImgLightboxDocBound = '1';
        window.addEventListener('popstate', syncHash);
        window.addEventListener('hashchange', syncHash);
    }
    syncHash();
}
