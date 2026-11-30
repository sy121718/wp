/* 原生开合补上视口避让、外点关闭和 Esc 后焦点归还。 */
// 函数自身的幂等标记（原写法挂在函数对象上；为便于类型检查在此补声明）。
declare namespace initCartIconPanels {
  let ready: boolean;
}
function initCartIconPanels() {
  if (initCartIconPanels.ready) return;
  initCartIconPanels.ready = true;
  var roots = document.querySelectorAll<HTMLElement>('[data-cart-icon]');
  function place(root: HTMLElement) {
    var mode = root.getAttribute('data-cart-icon');
    if (mode !== 'dropdown' && mode !== 'hover') return;
    var panel = root.querySelector<HTMLElement>('.sky-cart-icon-panel');
    if (!panel || !panel.getClientRects().length) return;
    panel.style.transform = '';
    panel.style.top = '';
    panel.style.bottom = '';
    panel.style.maxHeight = '';
    var rect = panel.getBoundingClientRect();
    var width = document.documentElement.clientWidth;
    var height = document.documentElement.clientHeight;
    var gap = 16;
    var shift = rect.left < gap ? gap - rect.left : rect.right > width - gap ? width - gap - rect.right : 0;
    panel.style.transform = 'translateX(' + shift + 'px)';
    var anchor = root.getBoundingClientRect();
    var below = height - anchor.bottom - gap - 8;
    var above = anchor.top - gap - 8;
    if (rect.bottom > height - gap && above > below) {
      panel.style.top = 'auto';
      panel.style.bottom = 'calc(100% + 8px)';
      panel.style.maxHeight = Math.max(80, above) + 'px';
    } else {
      panel.style.maxHeight = Math.max(80, below) + 'px';
    }
  }
  function open(root: HTMLElement) {
    var details = root.querySelector<HTMLDetailsElement>('details[data-cart-icon-panel]');
    var toggle = root.querySelector<HTMLInputElement>('.sky-cart-icon-toggle');
    return details && details.hasAttribute('open') || toggle && toggle.checked || root.getAttribute('data-cart-icon') === 'hover' && root.matches(':hover');
  }
  function close(root: HTMLElement, focus: boolean) {
    var details = root.querySelector<HTMLDetailsElement>('details[data-cart-icon-panel]');
    var toggle = root.querySelector<HTMLInputElement>('.sky-cart-icon-toggle');
    if (details) details.removeAttribute('open');
    if (toggle) toggle.checked = false;
    if (focus) {
      var trigger = details ? details.querySelector<HTMLElement>('summary') : toggle;
      if (trigger) trigger.focus();
      if (root.getAttribute('data-cart-icon') === 'hover') root.setAttribute('data-cart-panel-dismissed', '');
    }
  }
  roots.forEach(function(root: HTMLElement) {
    // const 保留判空窄化：toggle 回调里仍读同一个 details。
    const details = root.querySelector<HTMLDetailsElement>('details[data-cart-icon-panel]');
    if (details) details.addEventListener('toggle', function() { if (details.open) place(root); });
    root.addEventListener('mouseenter', function() { root.removeAttribute('data-cart-panel-dismissed'); place(root); });
    root.addEventListener('focusin', function() { root.removeAttribute('data-cart-panel-dismissed'); place(root); });
    root.addEventListener('change', function() { place(root); });
  });
  document.addEventListener('click', function(event: MouseEvent){
    roots.forEach(function(root: HTMLElement) { if (open(root) && !root.contains(event.target as Node | null)) close(root, false); });
  });
  // 页面内的结算动作不会导航；跟随已解析的目标收起发起面板，不抢回结算焦点。
  document.addEventListener('site:action', function(event: Event) {
    // site:action 由站点动作执行器以 CustomEvent 派发，载荷在 detail 上。
    var detail = (event as CustomEvent<{ key?: string; sourceInstanceId?: string }>).detail;
    if (!detail || detail.key !== 'checkout') return;
    roots.forEach(function(root: HTMLElement) {
      if (root.getAttribute('data-component-instance') === detail.sourceInstanceId) close(root, false);
    });
  });
  document.addEventListener('keydown', function(event: KeyboardEvent){
    if (event.key !== 'Escape' && event.key !== 'Esc') return;
    roots.forEach(function(root: HTMLElement) { if (open(root)) close(root, root.contains(document.activeElement)); });
  });
  window.addEventListener('resize', function() { roots.forEach(function(root: HTMLElement) { if (open(root)) place(root); }); });

  // 角标：`data-site-view="cartCount"` 的写入由 site-commerce.js 完成；这里只负责
  // 不把初始的 0 当成真实数量，并在读取失败时给出可见/可访问的状态提示。
  document.addEventListener('site:data', function(event: Event) {
    var count = event.target as HTMLElement | null;
    if (!count || !count.matches('.sky-cart-icon-count')) return;
    count.removeAttribute('data-cart-count-pending');
    count.removeAttribute('data-site-error');
  });
  document.addEventListener('site:data:error', function(event: Event) {
    var count = event.target as HTMLElement | null;
    if (!count || !count.matches('.sky-cart-icon-count')) return;
    count.setAttribute('data-site-error', 'true');
    count.textContent = '—';
  });
}
