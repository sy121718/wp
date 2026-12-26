// 选择、键盘和面板显隐归公共 Tabs。首页只管理路由、偏好和当前面板的依赖。
(function (ui: WBUIRuntime) {
    ui.registerControl('[data-home-tabs]', 'DashboardHome', (host, signal) => {
        const initial = host.dataset.activeTab || 'overview';
        const ai = host.querySelector<HTMLElement>('[data-home-panel="ai"]');
        const shell = ai?.querySelector<HTMLElement>('[data-wb-bootstrap-url]');
        const failure = host.querySelector<HTMLElement>('[data-home-load-error]');
        const scroll = new Map<string, number>();
        let restoring = false;

        function activate(tab: string) {
            if (tab === 'ai' && ai) {
                if (!host.dataset.homeTabsBound) {
                    if (shell) shell.inert = true;
                    ai.setAttribute('aria-busy', 'true');
                    if (failure) failure.hidden = true;
                    const css = document.querySelector('link[data-home-ai-style]') ? undefined : '/static/css/ai-workbench.css';
                    void ui.loadModule('/static/js/ui/home-workbench.bundle.js', css).then(() => {
                        if (!signal.aborted && shell) shell.inert = false;
                    }).catch(() => {
                        if (!signal.aborted && failure) failure.hidden = false;
                    }).finally(() => {
                        if (!signal.aborted) ai.removeAttribute('aria-busy');
                    });
                }
            } else {
                if (!document.querySelector('link[data-home-chart-style]')) {
                    void ui.loadStylesheet('/static/css/charts.css').catch(() => { /* 保留图表的文本数据 */ });
                }
                if (host.querySelector('[data-dash-count]')) {
                    void ui.loadModule('/static/js/ui/dashboard-counters.js').catch(() => { /* 保留服务端原始数值 */ });
                }
            }
            host.dispatchEvent(new CustomEvent('dashboard:activate', {detail: {restoring}}));
        }

        host.addEventListener('wbui:tabs-change', event => {
            if (!(event.target instanceof HTMLElement)) return;
            const tab = event.target.dataset.homeTab;
            if (!tab || event.target.closest('[data-tabs]') !== host) return;
            const previous = host.dataset.activeTab || initial;
            if (tab === previous && !restoring) return;
            const scroller = host.closest('#adminMainContent') || document.scrollingElement;
            scroll.set(previous, scroller?.scrollTop || 0);
            host.dataset.activeTab = tab;
            if (!restoring) {
                const url = new URL(location.href);
                url.searchParams.set('tab', tab);
                const task = host.dataset.currentTask ?? host.dataset.initialTaskId ?? '';
                if (task && tab === 'ai') url.searchParams.set('task', task);
                else url.searchParams.delete('task');
                history.pushState({homeTab: tab, task}, '', url);
                if (host.dataset.prefUrl) {
                    const token = ui.pageToken();
                    void fetch(host.dataset.prefUrl, {
                        method: 'POST', credentials: 'same-origin', redirect: 'error',
                        headers: {'Content-Type': 'application/json', 'X-CSRF-Token': token},
                        body: JSON.stringify({projectId: host.dataset.projectId || '', siteId: host.dataset.siteId || '', lastTab: tab})
                    }).catch(() => { /* 偏好写入失败不阻止本次切换 */ });
                }
            }
            activate(tab);
            if (scroller) scroller.scrollTop = scroll.get(tab) || 0;
        }, { signal });
        window.addEventListener('popstate', () => {
            const url = new URL(location.href);
            const tab = url.searchParams.get('tab') || initial;
            const target = tab === 'ai' && ai ? 'ai' : 'overview';
            restoring = true;
            try {
                host.querySelector<HTMLButtonElement>('[data-home-tab="' + target + '"]')?.click();
            } finally { restoring = false; }
        }, { signal });
        // 公共 Tabs 可在本模块下载期间先完成切换。
        const selected = host.querySelector<HTMLButtonElement>('[data-home-tab][aria-selected="true"]');
        if (selected && selected.dataset.homeTab !== initial) selected.click();
        else activate(initial);
    });
})(window.WBUI!);
