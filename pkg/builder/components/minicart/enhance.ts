/* Mini-Cart 侧滑抽屉：加购成功后自动滑出，Esc / 关闭按钮 / 外部点击收起。 */
function initMiniCarts() {
  function getRoots(): HTMLElement[] {
    return Array.prototype.slice.call(document.querySelectorAll<HTMLElement>('[data-mini-cart]'));
  }
  function panelOf(root: HTMLElement): HTMLDetailsElement | null {
    return root.querySelector<HTMLDetailsElement>('details[data-mini-cart-panel]');
  }
  function open(root: HTMLElement) {
    var panel = panelOf(root);
    if (panel && !panel.open) panel.open = true;
  }
  function close(root: HTMLElement, focus: boolean) {
    var panel = panelOf(root);
    if (panel && panel.open) panel.open = false;
    if (focus) {
      var trigger = root.querySelector<HTMLElement>('summary');
      if (trigger) trigger.focus();
    }
  }
  getRoots().forEach(function(root: HTMLElement) {
    if (root.dataset.miniCartBound === '1') return;
    root.dataset.miniCartBound = '1';
    root.addEventListener('click', function(event: MouseEvent) {
      var target = event.target as HTMLElement | null;
      var closeBtn = target && target.closest ? target.closest<HTMLElement>('[data-cart-close]') : null;
      if (closeBtn && root.contains(closeBtn)) close(root, true);
    });
    var panel = panelOf(root);
    if (panel) {
      panel.addEventListener('click', function(event: MouseEvent) {
        if (event.target === panel) close(root, false);
      });
    }
  });
  document.addEventListener('write:success', function(event: Event) {
    var form = event.target as HTMLElement | null;
    if (!form || typeof form.matches !== 'function' || !form.matches('form[data-cart-operation="add"]')) return;
    if (!form.querySelector('[data-cart-receipt="add"]')) return;
    getRoots().forEach(function(root: HTMLElement) {
      if (root.getAttribute('data-mini-cart-auto-open') === 'false') return;
      open(root);
    });
  });
  document.addEventListener('click', function(event: MouseEvent) {
    var target = event.target as HTMLElement | null;
    getRoots().forEach(function(root: HTMLElement) {
      var panel = panelOf(root);
      if (!panel || !panel.open) return;
      if (!root.contains(target)) close(root, false);
    });
  });
  document.addEventListener('keydown', function(event: KeyboardEvent) {
    if (event.key !== 'Escape' && event.key !== 'Esc') return;
    if (document.querySelector('dialog[open], [data-lightbox-dialog]')) return;
    getRoots().forEach(function(root: HTMLElement) {
      var panel = panelOf(root);
      if (panel && panel.open) close(root, root.contains(document.activeElement));
    });
  });
}
