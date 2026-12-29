/* 后台长页面的分区目录。正文沿用后台内容区滚动，宽屏侧栏独立滚动。 */
(function (global: WBUIGlobalHost) {
    const ui = global.WBUI as WBUIRuntime;
    ui.registerControl('[data-work-area]', 'WorkArea', (area, signal) => {
        const main = area.closest<HTMLElement>('.admin-content');
        const nav = area.querySelector<HTMLElement>(':scope > .work-nav');
        const body = area.querySelector<HTMLElement>(':scope > .work-body');
        const side = area.querySelector<HTMLElement>(':scope > .work-side');
        if (!main || !nav || !body || !side) return;
        const actions = side.querySelector<HTMLElement>('.work-actions');
        const toggle = nav.querySelector<HTMLButtonElement>('[data-work-toggle]');
        const links = Array.from(nav.querySelectorAll<HTMLAnchorElement>(':scope > a[href^="#"]'));
        const targetOf = (link: HTMLAnchorElement) => {
            const el = document.getElementById(link.hash.slice(1));
            return el && (body.contains(el) || side.contains(el)) &&
                !el.closest('[data-authz-hidden], [data-permission-hidden]') ? el : null;
        };
        const horizontal = () => getComputedStyle(nav).flexDirection === 'row';
        const docked = () => getComputedStyle(side).position === 'sticky';
        const offset = (root: HTMLElement) => (root === side ? actions?.offsetHeight || 0 : horizontal() ? nav.offsetHeight : 0) + 12;
        // 把滚动目录与操作入口分开，窄屏上不会有被固定按钮部分遮住的链接。
        const actionLink = links.find(link => targetOf(link) === actions);
        const menu = document.createElement('div');
        menu.className = 'work-nav-list';
        nav.append(menu);
        for (const item of links) if (item !== actionLink) menu.append(item);
        if (actionLink) nav.append(actionLink);
        actionLink?.classList.add('work-jump');
        let selected: HTMLAnchorElement | undefined;
        const select = (link?: HTMLAnchorElement) => {
            if (!link) return;
            if (selected !== link) {
                selected?.removeAttribute('aria-current');
                selected = link;
                selected.setAttribute('aria-current', 'location');
            }
            if (link === actionLink || !link.getClientRects().length) return;
            const box = link.getBoundingClientRect();
            const frame = menu.getBoundingClientRect();
            if (horizontal()) {
                if (box.right > frame.right) menu.scrollLeft += box.right - frame.right + 6;
                else if (box.left < frame.left) menu.scrollLeft += box.left - frame.left - 6;
            } else if (box.top < frame.top || box.bottom > frame.bottom) {
                menu.scrollTop += box.top - frame.top - 12;
            }
        };

        // 同一滚动位置可能容纳多个尾部小节。点击时保持所选项，继续滚动后再按位置选中。
        let pinned: number[] | undefined;
        let frame = 0;
        const follow = (root: HTMLElement) => {
            cancelAnimationFrame(frame);
            frame = requestAnimationFrame(() => {
                if (pinned && pinned[0] === main.scrollTop && pinned[1] === side.scrollTop) return;
                pinned = undefined;
                const split = docked();
                const top = root.getBoundingClientRect().top + offset(root) + 6;
                const end = root.scrollTop > 0 && root.scrollTop + root.clientHeight >= root.scrollHeight - 2;
                let best: HTMLAnchorElement | undefined;
                let previous = -Infinity;
                let first = Infinity;
                for (const link of links) {
                    const target = targetOf(link);
                    if (!target || !target.getClientRects().length || (split && side.contains(target) !== (root === side))) continue;
                    const y = target.getBoundingClientRect().top;
                    if ((end || y <= top) && y >= previous) {
                        best = link;
                        previous = y;
                    } else if (previous === -Infinity && y < first) {
                        best = link;
                        first = y;
                    }
                }
                select(best);
            });
        };
        main.addEventListener('scroll', () => follow(main), {signal, passive: true});
        side.addEventListener('scroll', () => { if (docked()) follow(side); }, {signal, passive: true});
        toggle?.addEventListener('click', () => {
            const collapsed = nav.classList.toggle('is-collapsed');
            toggle.setAttribute('aria-expanded', String(!collapsed));
            if (!collapsed) select(selected);
        }, {signal});

        function expand(target: HTMLElement) {
            for (let el: HTMLElement | null = target; el && el !== area; el = el.parentElement) {
                if (el instanceof HTMLDetailsElement) el.open = true;
            }
        }
        const align = (target: HTMLElement, onlyIfCovered = false) => {
            expand(target);
            const root = docked() && side.contains(target) ? side : main;
            const y = target.getBoundingClientRect().top - root.getBoundingClientRect().top;
            if (onlyIfCovered && y >= offset(root) && y + target.offsetHeight <= root.clientHeight) return;
            if (root === side && actions?.contains(target)) side.scrollTop = 0;
            else root.scrollTop += y - offset(root);
        };
        const jump = (link: HTMLAnchorElement, push = false) => {
            const target = targetOf(link);
            if (!target) return;
            if (push && location.hash !== link.hash) history.pushState(history.state, '', link.hash);
            align(target);
            if (push) {
                if (!target.hasAttribute('tabindex')) target.tabIndex = -1;
                target.focus({preventScroll:true});
            }
            pinned = [main.scrollTop, side.scrollTop];
            select(link);
        };
        area.addEventListener('click', event => {
            if (event.defaultPrevented || event.button || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
            const anchor = event.target instanceof Element ? event.target.closest<HTMLAnchorElement>('a[href^="#"]') : null;
            if (!anchor || anchor.target || anchor.hasAttribute('download')) return;
            const link = links.find(item => item.hash === anchor.hash);
            if (!link || !targetOf(link)) return;
            event.preventDefault();
            jump(link, true);
        }, {signal});
        const restore = () => {
            const link = links.find(item => item.hash === location.hash);
            const scroll = history.state?.workScroll;
            if (Array.isArray(scroll)) {
                const {workScroll, ...state} = history.state;
                history.replaceState(state, '');
                main.scrollTop = scroll[0];
                side.scrollTop = scroll[1];
                follow(main);
            } else if (link) jump(link);
            else follow(main);
        };
        window.addEventListener('hashchange', restore, {signal});
        window.addEventListener('resize', () => { pinned = undefined; follow(main); }, {signal});
        restore();

        // 先展开原生校验字段所在折叠区，待浏览器及公共错误摘要聚焦后再避开吸顶目录。
        let invalid: HTMLElement | null = null;
        area.addEventListener('invalid', event => {
            if (invalid || !(event.target instanceof HTMLElement) || event.target.closest('[inert], [data-authz-hidden], [data-permission-hidden]')) return;
            invalid = event.target;
            expand(invalid);
            requestAnimationFrame(() => {
                if (invalid?.isConnected) align(invalid, true);
                invalid = null;
            });
        }, {signal, capture:true});
        area.addEventListener('write:error', event => {
            const form = event.target;
            if (!(form instanceof HTMLFormElement)) return;
            requestAnimationFrame(() => {
                const field = Array.from(form.elements).find(el => el.matches('[aria-invalid="true"]'));
                const error = field || form.querySelector('[data-write-status][data-tone="error"]');
                if (error instanceof HTMLElement && error.isConnected && !error.closest('[inert], [data-authz-hidden], [data-permission-hidden]')) align(error, true);
            });
        }, {signal});
        area.addEventListener('submit', event => {
            if (event.target instanceof HTMLFormElement && event.target.closest('[data-work-freeze-area][inert], [data-work-freeze][inert]')) event.preventDefault();
        }, {signal, capture:true});

        const pending = side.querySelector<HTMLElement>('[data-work-pending]');
        const list = pending?.querySelector('[data-work-links]');
        const refresh = () => {
            const changed = new Set<string>();
            for (const form of [area, ...area.querySelectorAll<HTMLElement>('form[data-work-dirty]')]) {
                if (form.dataset.workDirty) form.dataset.workDirty.split(' ').forEach(id => changed.add(id));
            }
            list?.replaceChildren();
            for (const link of links) {
                const dirty = changed.has(link.hash.slice(1));
                link.toggleAttribute('data-work-changed', dirty);
                if (!dirty || !list) continue;
                const item = document.createElement('a');
                item.href = link.hash;
                item.textContent = link.textContent;
                list.append(item);
            }
            if (pending) pending.hidden = !list?.childElementCount;
            if (area.hasAttribute('data-work-reload') && actions && !actions.querySelector('[data-work-notice]')) {
                const notice = document.createElement('p');
                notice.setAttribute('data-work-notice', '');
                notice.setAttribute('role', 'status');
                notice.textContent = nav.querySelector<HTMLElement>('[data-work-deferred]')?.dataset.workDeferred || '';
                actions.prepend(notice);
            }
        };
        const observer = new MutationObserver(refresh);
        observer.observe(area, {subtree:true, attributes:true, attributeFilter:['data-work-dirty','data-work-reload']});
        signal.addEventListener('abort', () => {
            observer.disconnect();
            cancelAnimationFrame(frame);
            for (const item of links) nav.append(item);
            menu.remove();
        });
        refresh();
    });
})(window as WBUIGlobalHost);
