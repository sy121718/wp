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
    if (imgEl) {
      if (image) imgEl.src = image;
      else imgEl.removeAttribute('src');
      imgEl.hidden = !image;
    }
    var titleEl = dialog.querySelector<HTMLElement>('[data-quick-view-title]');
    if (titleEl) titleEl.textContent = title;
    var priceEl = dialog.querySelector<HTMLElement>('[data-quick-view-price]');
    if (priceEl) { priceEl.textContent = price; priceEl.hidden = !price; }
    var compareEl = dialog.querySelector<HTMLElement>('[data-quick-view-compare]');
    if (compareEl) { compareEl.textContent = compare; compareEl.hidden = !compare; }
    var linkAt = dialog.querySelector<HTMLAnchorElement>('[data-quick-view-link]');
    if (linkAt) { linkAt.href = url || '#'; linkAt.hidden = !url; }
  }
  // 商品卡片可由异步目录替换，保留事件委托，关闭与焦点归还复用站点对话框。
  if (document.documentElement.dataset.productQuickViewBound === '1') return;
  document.documentElement.dataset.productQuickViewBound = '1';
  document.addEventListener('click', event => {
    if (!(event.target instanceof Element) || event.defaultPrevented || event.button !== 0 ||
        event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
    const hit = event.target.closest('[data-quick-view], .sky-product-list-media');
    const card = hit?.closest<HTMLElement>('[data-quick-view-card]');
    const trigger = card?.querySelector<HTMLButtonElement>('[data-quick-view]');
    const dialog = card?.closest('[data-sky-product-list]')?.querySelector<HTMLDialogElement>('dialog[data-quick-view-dialog]');
    if (!trigger || !card || !dialog) return;
    event.preventDefault();
    // 搭配清单有对应商品时接管同一次快览，否则仍可查看基础资料。
    const url = valueOf(card, 'url') || card.querySelector<HTMLAnchorElement>('a[href]')?.href;
    if (url && !trigger.dispatchEvent(new CustomEvent('sky:product-preview', {
      bubbles: true, cancelable: true, detail: { url }
    }))) return;
    if (!dialog.dataset.quickViewBound) {
      skyBindDialog(dialog, { closeSelector: '[data-quick-view-close]' });
      dialog.dataset.quickViewBound = '1';
    }
    fill(dialog, card);
    skyOpenDialog(dialog, trigger);
  });
}
