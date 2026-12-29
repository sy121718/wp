// 图集共用一份惰性模板，脚本只同步本次选中的图片。无增强时保留原图链接。
function initLightboxes() {
    document.querySelectorAll<HTMLElement>('[data-gallery-lightbox]').forEach(host => {
        const template = host.querySelector<HTMLTemplateElement>(':scope > template[data-gallery-preview]');
        if (!template || host.dataset.lightboxBound) return;
        host.dataset.lightboxBound = '1';
        host.addEventListener('click', event => {
            if (!(event.target instanceof Element) || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
            const link = event.target.closest<HTMLAnchorElement>('a[data-lightbox]');
            if (!link || !link.getAttribute('href') || link.closest('[data-gallery-lightbox]') !== host) return;
            const dialog = template.content.firstElementChild?.cloneNode(true);
            if (!(dialog instanceof HTMLDialogElement)) return;
            const image = dialog.querySelector<HTMLImageElement>('[data-lightbox-image]');
            if (!image) return;
            event.preventDefault();
            image.src = link.href;
            image.alt = link.querySelector('img')?.alt || '';
            host.append(dialog);
            skyLightboxDialog(dialog, { onClose: () => dialog.remove() }).open(link);
        });
    });
}
