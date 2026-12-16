/* 商品列表 Quick-View：点击卡片「快速预览」按钮弹出原生 <dialog>。 */
function initProductQuickView() {
  function valueOf(card: Element, key: string): string {
    var raw = card.getAttribute('data-quick-' + key) || '';
    return raw.replace(/^\s+|\s+$/g, '');
  }
  function textOf(card: Element, selector: string): string {
    var el = card.querySelector(selector);
    return el && el.textContent ? el.textContent.replace(/^\s+|\s+$/g, '') : '';
  }
  function fill(dialog: Element, card: Element) {
    var imgs = card.querySelectorAll<HTMLImageElement>('img');
    var image = valueOf(card, 'image') || (imgs.length ? imgs[0].getAttribute('src') || '' : '');
    var title = valueOf(card, 'title') || textOf(card, '.sky-product-list-title');
    var price = valueOf(card, 'price') || textOf(card, '.sky-product-list-price');
    var compare = valueOf(card, 'compare') || textOf(card, '.sky-product-list-compare');
    var linkEl = card.querySelector<HTMLAnchorElement>('a[href]');
    var url = valueOf(card, 'url') || (linkEl ? linkEl.getAttribute('href') || '' : '');
    var imgEl = dialog.querySelector<HTMLImageElement>('[data-quick-view-image]');
    if (imgEl) { imgEl.src = image; imgEl.hidden = !image; }
    var titleEl = dialog.querySelector<HTMLElement>('[data-quick-view-title]');
    if (titleEl) titleEl.textContent = title;
    var priceEl = dialog.querySelector<HTMLElement>('[data-quick-view-price]');
    if (priceEl) { priceEl.textContent = price; priceEl.hidden = !price; }
    var compareEl = dialog.querySelector<HTMLElement>('[data-quick-view-compare]');
    if (compareEl) { compareEl.textContent = compare; compareEl.hidden = !compare; }
    var linkAt = dialog.querySelector<HTMLAnchorElement>('[data-quick-view-link]');
    if (linkAt) { linkAt.href = url || '#'; linkAt.hidden = !url; }
  }
  function closeDialog(dialog: Element) {
    var d = dialog as HTMLDialogElement;
    if (typeof d.close === 'function' && d.open) d.close();
    else dialog.removeAttribute('open');
  }
  if (document.documentElement.dataset.productQuickViewBound === '1') return;
  document.documentElement.dataset.productQuickViewBound = '1';
  document.addEventListener('click', function(event: MouseEvent) {
    var target = event.target as Element | null;
    if (!target || typeof target.closest !== 'function') return;
    var closeBtn = target.closest('[data-quick-view-close]');
    if (closeBtn) {
      var dlg = closeBtn.closest('[data-quick-view-dialog]');
      if (dlg) closeDialog(dlg);
      return;
    }
    var trigger = target.closest('[data-quick-view]');
    if (!trigger) return;
    var card = trigger.closest('[data-quick-view-card]') || trigger.closest('.sky-product-list-item');
    var root = trigger.closest('[data-sky-product-list]');
    var dialog = root ? root.querySelector('[data-quick-view-dialog]') : null;
    if (!card || !dialog) return;
    event.preventDefault();
    fill(dialog, card);
    var nativeDialog = dialog as HTMLDialogElement;
    if (typeof nativeDialog.showModal === 'function') {
      if (!nativeDialog.open) nativeDialog.showModal();
    } else {
      dialog.setAttribute('open', '');
    }
  });
  document.addEventListener('click', function(event: MouseEvent) {
    var target = event.target as Element | null;
    if (target && target.matches && target.matches('[data-quick-view-dialog]')) closeDialog(target);
  });
  document.addEventListener('keydown', function(event: KeyboardEvent) {
    if (event.key !== 'Escape' && event.key !== 'Esc') return;
    document.querySelectorAll('[data-quick-view-dialog][open]').forEach(function(dialog) {
      closeDialog(dialog);
    });
  });
}
