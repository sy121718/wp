/* 分页器联动：arrows / dots 变体不生成链接，只把点击转发给同页轮播。
   通过 sky:pager 事件给出目标与页码，由轮播侧监听（不直接改轮播 DOM，
   避免和 imagecarousel 自己的索引状态打架）；事件是增强层，没脚本时按钮仍可见。 */
function initPagerLinkage() {
    var roots = document.querySelectorAll<HTMLElement>('[data-pager-linkage]');
    if (!roots.length) return;
    roots.forEach(function (root: HTMLElement) {
        if (root.dataset.pagerBound === '1') return;
        root.dataset.pagerBound = '1';
        var targetSelector = root.getAttribute('data-pager-target') || '';
        root.addEventListener('click', function (event: MouseEvent) {
            var trigger = (event.target as Element | null)?.closest<HTMLElement>('[data-pager-go]');
            if (!trigger || !root.contains(trigger)) return;
            var page = parseInt(trigger.getAttribute('data-pager-go') || '0', 10);
            var total = parseInt(root.getAttribute('data-pager-total') || '0', 10);
            if (!(page > 0) || page > total) return;
            event.preventDefault();
            var detail: { page: number; target: string } = { page: page, target: targetSelector };
            root.dispatchEvent(new CustomEvent('sky:pager', { bubbles: true, detail: detail }));
            // 未接轮播时的兜底：仅更新当前态，不伪造轮播的视觉状态。
            root.querySelectorAll<HTMLElement>('[data-pager-go].is-current').forEach(function (node) {
                node.classList.remove('is-current');
                node.removeAttribute('aria-current');
            });
            trigger.classList.add('is-current');
            trigger.setAttribute('aria-current', 'page');
        });
        // 轮播自身翻页后同步高亮：事件由轮播侧派发（sky:slide）。
        document.addEventListener('sky:slide', function (event: Event) {
            var slide = (event as CustomEvent<{ index?: number; page?: number; target?: string }>).detail;
            if (!slide || (slide.target && slide.target !== targetSelector)) return;
            var page = slide.page != null ? slide.page : slide.index != null ? slide.index + 1 : 0;
            var total = parseInt(root.getAttribute('data-pager-total') || '0', 10);
            if (!(page > 0) || page > total) return;
            root.querySelectorAll<HTMLElement>('[data-pager-go]').forEach(function (node) {
                var on = parseInt(node.getAttribute('data-pager-go') || '0', 10) === page;
                node.classList.toggle('is-current', on);
                if (on) node.setAttribute('aria-current', 'page');
                else node.removeAttribute('aria-current');
            });
        });
    });
}
