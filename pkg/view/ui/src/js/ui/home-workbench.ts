/* home-workbench.ts — 首页双标签（经营概览 / AI 工作台）、偏好同步与跨入口任务续看（H01–H08）。 */
(function (global: WBUIGlobalHost) {
    'use strict';

    interface TaskCountsResp {
        running?: number;
        waitingConfirm?: number;
        waitingInput?: number;
        paused?: number;
        reconciling?: number;
        completed?: number;
        failed?: number;
        tasks?: Array<{
            id: string;
            goal: string;
            status: string;
            planVersion: number;
            sourceEntry?: string;
            updateTime?: string;
        }>;
    }

    function csrfToken(): string {
        var meta = document.querySelector<HTMLMetaElement>('meta[name="csrf-token"]');
        return meta && meta.content ? meta.content : '';
    }

    function initHomeTabs(root: Element) {
        var host = root as HTMLElement;
        if (host.dataset.homeTabsBound === '1') { return; }
        host.dataset.homeTabsBound = '1';

        var tabs = Array.prototype.slice.call(host.querySelectorAll<HTMLButtonElement>('[data-home-tab]')) as HTMLButtonElement[];
        var panels = Array.prototype.slice.call(host.querySelectorAll<HTMLElement>('[data-home-panel]')) as HTMLElement[];
        if (!tabs.length || !panels.length) { return; }

        var projectId = host.getAttribute('data-project-id') || '';
        var siteId = host.getAttribute('data-site-id') || '';
        var prefURL = host.getAttribute('data-pref-url') || '';
        var scrollByTab: Record<string, number> = {};
        var activeTab = host.getAttribute('data-active-tab') || 'overview';
        var taskStreamAbort: AbortController | null = null;
        var activeTaskID = host.getAttribute('data-initial-task-id') || '';

        function persistLastTab(tab: string) {
            if (!prefURL) { return; }
            try {
                void fetch(prefURL, {
                    method: 'POST',
                    credentials: 'same-origin',
                    headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrfToken() },
                    body: JSON.stringify({ projectId: projectId, siteId: siteId, lastTab: tab }),
                });
            } catch { /* ignore transient network failure */ }
        }

        function setTab(tab: string, opts?: { push?: boolean; persist?: boolean }) {
            if (tab !== 'overview' && tab !== 'ai') { return; }
            if (tab === 'ai' && !host.querySelector('[data-home-tab="ai"]')) { tab = 'overview'; }
            scrollByTab[activeTab] = window.scrollY || 0;
            activeTab = tab;
            host.setAttribute('data-active-tab', tab);

            tabs.forEach(function (btn) {
                var selected = btn.getAttribute('data-home-tab') === tab;
                btn.setAttribute('aria-selected', selected ? 'true' : 'false');
                btn.setAttribute('tabindex', selected ? '0' : '-1');
                btn.classList.toggle('is-active', selected);
            });
            panels.forEach(function (panel) {
                var visible = panel.getAttribute('data-home-panel') === tab;
                panel.hidden = !visible;
            });

            if (opts && opts.push) {
                try {
                    var url = new URL(global.location.href);
                    url.searchParams.set('tab', tab);
                    if (activeTaskID && tab === 'ai') {
                        url.searchParams.set('task', activeTaskID);
                    }
                    global.history.pushState({ homeTab: tab, task: activeTaskID }, '', url.toString());
                } catch { /* ignore */ }
            }
            if (opts && opts.persist) { persistLastTab(tab); }
            window.scrollTo(0, scrollByTab[tab] || 0);
            if (tab === 'ai') { void refreshTaskList(); }
        }

        tabs.forEach(function (btn, idx) {
            btn.addEventListener('click', function () {
                var next = btn.getAttribute('data-home-tab') || 'overview';
                setTab(next, { push: true, persist: true });
            });
            btn.addEventListener('keydown', function (e: KeyboardEvent) {
                if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') { return; }
                e.preventDefault();
                var dir = e.key === 'ArrowRight' ? 1 : -1;
                var target = tabs[(idx + dir + tabs.length) % tabs.length];
                target.focus();
                setTab(target.getAttribute('data-home-tab') || 'overview', { push: true, persist: true });
            });
        });

        global.addEventListener('popstate', function () {
            try {
                var url = new URL(global.location.href);
                var tab = url.searchParams.get('tab') || host.getAttribute('data-active-tab') || 'overview';
                activeTaskID = url.searchParams.get('task') || '';
                setTab(tab, { push: false, persist: false });
            } catch { /* ignore */ }
        });

        // ── AI 工作台任务列表 / 创建 / 旁问 / 断点事件流 ──
        var tasksURL = host.getAttribute('data-tasks-url') || '/admin/ai/workbench/tasks';
        var stage = host.querySelector<HTMLElement>('[data-wb-stage]');
        var newTaskBtn = host.querySelector<HTMLButtonElement>('[data-wb-new-task]');
        var listBox = host.querySelector<HTMLElement>('[data-wb-task-list]');
        var detailBox = host.querySelector<HTMLElement>('[data-wb-task-detail]');
        var countRunning = host.querySelector<HTMLElement>('[data-wb-count="running"]');
        var countConfirm = host.querySelector<HTMLElement>('[data-wb-count="confirm"]');
        var taskInput = host.querySelector<HTMLTextAreaElement>('[data-wb-task-input]');
        var taskCreateBtn = host.querySelector<HTMLButtonElement>('[data-wb-task-create]');
        var btwInput = host.querySelector<HTMLInputElement>('[data-wb-btw-input]');
        var btwBtn = host.querySelector<HTMLButtonElement>('[data-wb-btw-send]');
        var btwOut = host.querySelector<HTMLElement>('[data-wb-btw-out]');
        var eventsOut = host.querySelector<HTMLElement>('[data-wb-events]');
        var initialEmptyHTML = listBox ? listBox.innerHTML : '';

        function setStageTask(hasTask: boolean) {
            if (stage) {
                stage.setAttribute('data-wb-has-task', hasTask ? '1' : '0');
            }
            if (newTaskBtn) {
                newTaskBtn.hidden = !hasTask;
            }
        }

        function syncActiveTaskButtons() {
            if (!listBox) { return; }
            listBox.querySelectorAll<HTMLButtonElement>('.ai-wb-task-item').forEach(function (el) {
                el.classList.toggle('is-active', el.getAttribute('data-task-id') === activeTaskID);
            });
        }

        function renderEmptyTasks() {
            if (!listBox) { return; }
            if (initialEmptyHTML) {
                listBox.innerHTML = initialEmptyHTML;
                return;
            }
            var wrap = document.createElement('div');
            wrap.className = 'ai-wb-empty';
            var empty = document.createElement('p');
            empty.className = 'text-mute text-sm';
            empty.textContent = host.getAttribute('data-empty-tasks') || '暂无任务';
            wrap.appendChild(empty);
            listBox.appendChild(wrap);
        }

        async function refreshTaskList(filterStatus?: string) {
            if (!listBox) { return; }
            try {
                var url = new URL(tasksURL, global.location.origin);
                if (projectId) { url.searchParams.set('projectId', projectId); }
                if (siteId) { url.searchParams.set('siteId', siteId); }
                if (filterStatus) { url.searchParams.set('status', filterStatus); }
                var resp = await fetch(url.toString(), { credentials: 'same-origin' });
                if (!resp.ok) { return; }
                var payload = await resp.json() as { data?: TaskCountsResp };
                var data = payload && payload.data ? payload.data : {};
                if (countRunning) { countRunning.textContent = String(data.running || 0); }
                if (countConfirm) { countConfirm.textContent = String(data.waitingConfirm || 0); }

                listBox.textContent = '';
                var rows = Array.isArray(data.tasks) ? data.tasks : [];
                if (!rows.length) {
                    renderEmptyTasks();
                    return;
                }
                rows.forEach(function (t) {
                    var item = document.createElement('button');
                    item.type = 'button';
                    item.className = 'ai-wb-task-item' + (t.id === activeTaskID ? ' is-active' : '');
                    item.setAttribute('data-task-id', t.id);

                    var goalSpan = document.createElement('span');
                    goalSpan.className = 'ai-wb-task-goal';
                    goalSpan.textContent = t.goal;

                    var statusSpan = document.createElement('span');
                    statusSpan.className = 'ai-wb-task-status';
                    statusSpan.textContent = t.status;

                    item.appendChild(goalSpan);
                    item.appendChild(statusSpan);
                    item.addEventListener('click', function () {
                        activeTaskID = t.id;
                        syncActiveTaskButtons();
                        void openTask(t.id);
                    });
                    listBox!.appendChild(item);
                });
            } catch { /* ignore */ }
        }

        async function openTask(id: string) {
            if (taskStreamAbort) { taskStreamAbort.abort(); taskStreamAbort = null; }
            if (!detailBox || !id) { return; }
            activeTaskID = id;
            try {
                var resp = await fetch(tasksURL + '/' + encodeURIComponent(id), { credentials: 'same-origin' });
                if (!resp.ok) { return; }
                var payload = await resp.json() as { data?: { id: string; goal: string; status: string; planVersion: number; stopReason?: string } };
                var t = payload && payload.data;
                if (!t) { return; }
                setStageTask(true);
                syncActiveTaskButtons();
                detailBox.textContent = '';
                var h = document.createElement('strong');
                h.textContent = t.goal;
                var meta = document.createElement('p');
                meta.className = 'text-mute text-sm';
                meta.textContent = 'ID: ' + t.id + ' · v' + t.planVersion + ' · ' + t.status + (t.stopReason ? ' (' + t.stopReason + ')' : '');
                detailBox.appendChild(h);
                detailBox.appendChild(meta);

                var evURL = tasksURL + '/' + encodeURIComponent(id) + '/events';
                taskStreamAbort = new AbortController();
                var evResp = await fetch(evURL, { credentials: 'same-origin', signal: taskStreamAbort.signal });
                if (evResp.ok && eventsOut) {
                    var txt = await evResp.text();
                    eventsOut.textContent = txt || '';
                }
            } catch { /* aborted or offline */ }
        }

        async function submitTask() {
            if (!taskInput) { return; }
            var goal = taskInput.value.trim();
            if (!goal) { return; }
            try {
                var resp = await fetch(tasksURL, {
                    method: 'POST',
                    credentials: 'same-origin',
                    headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrfToken() },
                    body: JSON.stringify({
                        projectId: projectId,
                        siteId: siteId,
                        sourceEntry: 'home_workbench',
                        goal: goal,
                    }),
                });
                if (!resp.ok) { return; }
                var payload = await resp.json() as { data?: { id: string } };
                taskInput.value = '';
                if (payload && payload.data && payload.data.id) {
                    activeTaskID = payload.data.id;
                    await refreshTaskList();
                    await openTask(activeTaskID);
                }
            } catch { /* keep unsent input on failure */ }
        }

        if (newTaskBtn) {
            newTaskBtn.addEventListener('click', function () {
                if (taskStreamAbort) { taskStreamAbort.abort(); taskStreamAbort = null; }
                activeTaskID = '';
                if (detailBox) { detailBox.textContent = ''; }
                if (eventsOut) { eventsOut.textContent = ''; }
                if (btwOut) { btwOut.textContent = ''; }
                syncActiveTaskButtons();
                setStageTask(false);
                try {
                    var url = new URL(global.location.href);
                    url.searchParams.delete('task');
                    global.history.pushState({ homeTab: activeTab, task: '' }, '', url.toString());
                } catch { /* ignore */ }
                if (taskInput) { taskInput.focus(); }
            });
        }

        host.querySelectorAll<HTMLButtonElement>('[data-wb-prompt]').forEach(function (chip) {
            chip.addEventListener('click', function () {
                if (!taskInput) { return; }
                taskInput.value = chip.getAttribute('data-wb-prompt') || chip.textContent || '';
                taskInput.focus();
            });
        });

        if (taskCreateBtn) {
            taskCreateBtn.addEventListener('click', function () { void submitTask(); });
        }
        if (taskInput) {
            // H08: IME 组合输入期间回车不得误发任务。
            taskInput.addEventListener('keydown', function (e: KeyboardEvent) {
                if (e.key !== 'Enter' || e.shiftKey || e.isComposing || e.keyCode === 229) { return; }
                e.preventDefault();
                void submitTask();
            });
        }
        if (btwBtn && btwInput && btwOut) {
            const bIn = btwInput;
            const bOut = btwOut;
            const bBtn = btwBtn;
            bBtn.addEventListener('click', async function () {
                if (!activeTaskID) { return; }
                var q = bIn.value.trim();
                if (!q) { return; }
                try {
                    var resp = await fetch(tasksURL + '/' + encodeURIComponent(activeTaskID) + '/btw', {
                        method: 'POST',
                        credentials: 'same-origin',
                        headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrfToken() },
                        body: JSON.stringify({ question: q }),
                    });
                    if (!resp.ok) { return; }
                    var payload = await resp.json() as { data?: { answer?: string } };
                    bOut.textContent = (payload && payload.data && payload.data.answer) || '';
                    bIn.value = '';
                } catch { /* ignore */ }
            });
            bIn.addEventListener('keydown', function (e: KeyboardEvent) {
                if (e.key !== 'Enter' || e.isComposing || e.keyCode === 229) { return; }
                e.preventDefault();
                bBtn.click();
            });
        }

        setStageTask(activeTaskID !== '');
        if (activeTab === 'ai') {
            void refreshTaskList();
            if (activeTaskID) { void openTask(activeTaskID); }
        }

        // 卸载/页面离开时清理在途 SSE。
        global.addEventListener('beforeunload', function () {
            if (taskStreamAbort) { taskStreamAbort.abort(); }
        });
    }

    if (global.WBUI && global.WBUI.register) {
        global.WBUI.register(function (root: ParentNode) {
            root.querySelectorAll('[data-home-tabs]').forEach(initHomeTabs);
        });
    }
})(window as WBUIGlobalHost);
