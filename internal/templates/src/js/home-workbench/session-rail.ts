import { isSummary, responseData, type Summary } from './protocol';

export function bindSessionRail(host: HTMLElement, tasksURL: string, options: {
    isActive(): boolean;
    selectedID(): string;
    operationGoal(text: string, fromAction: boolean): string;
    openTask(id: string): void;
    clearCurrentStage(): void;
    csrfToken(): string;
}) {
    const shell = host.querySelector<HTMLElement>('[data-wb-bootstrap-url]');
    const rowTemplate = host.querySelector<HTMLTemplateElement>('[data-wb-task-template]');
    const RAIL_PREF_KEY = 'gowp.ai.wb.railCollapsed';
    const compact = window.matchMedia('(max-width: 960px)');
    const labelArchive = (shell && shell.getAttribute('data-wb-label-archive')) || '归档';
    const labelUnarchive = (shell && shell.getAttribute('data-wb-label-unarchive')) || '恢复';
    const labelEmptySessions = (shell && shell.getAttribute('data-wb-label-empty-sessions')) || '暂无会话';
    const labelEmptyArchived = (shell && shell.getAttribute('data-wb-label-empty-archived')) || '暂无已归档会话';
    const labelShowRail = (shell && shell.getAttribute('data-wb-label-show-rail')) || '展开会话栏';
    const labelHideRail = (shell && shell.getAttribute('data-wb-label-hide-rail')) || '收起会话栏';
    let railFilter = 'active';
    let refreshTimer: number | undefined;
    let previousRows: Summary[] | undefined;
    const errorBox = host.querySelector<HTMLElement>('[data-wb-rail-error]');
    const rail = host.querySelector<HTMLElement>('#ai-wb-rail-panel');
    let listRequest: AbortController | undefined;
    const listBox = host.querySelector<HTMLElement>('[data-wb-task-list]');
    const railToggleBtn = host.querySelector<HTMLButtonElement>('[data-wb-rail-toggle]');
    const railCloseBtn = host.querySelector<HTMLButtonElement>('[data-wb-rail-close]');
    const railFilterBtns = host.querySelectorAll<HTMLButtonElement>('[data-wb-rail-filter]');
    const countArchived = host.querySelector<HTMLElement>('[data-wb-count="archived"]');
    const countRunning = host.querySelector<HTMLElement>('[data-wb-count="running"]');
    const countConfirm = host.querySelector<HTMLElement>('[data-wb-count="confirm"]');

    const emptyState = listBox?.querySelector('.ai-wb-empty');
    function cancel() {
        window.clearTimeout(refreshTimer);
        listRequest?.abort();
    }
    function setRailCollapsed(collapsed: boolean, persist: boolean) {
        if (rail) { rail.hidden = collapsed; }
        if (collapsed) cancel();
        if (railToggleBtn) {
            railToggleBtn.setAttribute('aria-expanded', collapsed ? 'false' : 'true');
            railToggleBtn.title = collapsed ? labelShowRail : labelHideRail;
        }
        if (persist && !compact.matches) {
            try { window.localStorage.setItem(RAIL_PREF_KEY, collapsed ? '1' : '0'); } catch { /* ignore */ }
        }
    }

    function initRailState() {
        let collapsed = true;
        try {
            const saved = window.localStorage.getItem(RAIL_PREF_KEY);
            if (saved === '0' && !compact.matches) { collapsed = false; }
        } catch { /* ignore */ }
        setRailCollapsed(collapsed, false);
    }

    if (railToggleBtn) {
        railToggleBtn.addEventListener('click', function () {
            if (!rail) { return; }
            const currentlyCollapsed = rail.hidden;
            setRailCollapsed(!currentlyCollapsed, true);
            if (currentlyCollapsed) { void refreshTaskList(); }
        });
    }
    if (railCloseBtn) {
        railCloseBtn.addEventListener('click', function () {
            setRailCollapsed(true, true);
            railToggleBtn?.focus();
        });
    }
    railFilterBtns.forEach(function (btn) {
        btn.addEventListener('click', function () {
            const next = btn.dataset.wbRailFilter || 'active';
            if (railFilter === next) { return; }
            railFilter = next;
            previousRows = undefined;
            listBox?.replaceChildren();
            railFilterBtns.forEach(function (b) {
                const on = (b.getAttribute('data-wb-rail-filter') === next);
                b.setAttribute('aria-pressed', on ? 'true' : 'false');
            });
            void refreshTaskList();
        });
    });
    initRailState();
    compact.addEventListener('change', () => {
        initRailState();
        if (!rail?.hidden) void refreshTaskList();
    });

    function syncActiveTaskButtons() {
        listBox?.querySelectorAll('button[data-task-id]').forEach(item => {
            item.setAttribute('aria-current', String(item.getAttribute('data-task-id') === options.selectedID()));
        });
    }

    function taskStatusLabel(status: string) {
        return shell?.getAttribute('data-status-' + status) || status;
    }

    async function refreshTaskList() {
        if (!listBox || !rail || rail.hidden || !options.isActive()) { return; }
        cancel();
        const request = new AbortController();
        listRequest = request;
        listBox.setAttribute('aria-busy', 'true');
        try {
            const url = new URL(tasksURL, window.location.origin);
            url.searchParams.set('archived', railFilter === 'archived' ? '1' : '0');
            if (railFilter === 'running') url.searchParams.set('status', 'active_run');
            if (railFilter === 'waiting_confirm') url.searchParams.set('status', railFilter);
            const raw = await responseData(await fetch(url, {
                credentials: 'same-origin', signal: request.signal, redirect: 'error', cache: 'no-store'
            }));
            if (request.signal.aborted || !options.isActive()) return;
            const counts = raw as Partial<import('../ui/browser-contracts.generated.d.ts').TaskListCountsResp> | null;
            if (!counts || typeof counts !== 'object' ||
                typeof counts.running !== 'number' ||
                typeof counts.waitingConfirm !== 'number' ||
                typeof counts.archivedCount !== 'number' ||
                !('tasks' in counts) || !rowTemplate) { throw new Error('data'); }
            const data = counts as import('../ui/browser-contracts.generated.d.ts').TaskListCountsResp;
            const rows: unknown = data.tasks ?? [];
            if (!Array.isArray(rows) || !rows.every(isSummary)) { throw new Error('tasks'); }
            if (countRunning) { countRunning.textContent = String(data.running || 0); }
            if (countConfirm) { countConfirm.textContent = String(data.waitingConfirm || 0); }
            if (countArchived) { countArchived.textContent = String(data.archivedCount || 0); }

            // 自动跟进只在有后台任务时进行。不变的列表保留焦点、滚动和正在提交的按钮。
            if (data.running > 0) refreshTimer = window.setTimeout(refreshTaskList, 5000);
            if (errorBox) errorBox.hidden = true;
            if (previousRows && rows.length === previousRows.length && rows.every((row, index) => {
                const last = previousRows?.[index];
                return last && row.id === last.id && row.goal === last.goal && row.sourceEntry === last.sourceEntry && row.status === last.status && row.archived === last.archived;
            })) return;
            previousRows = rows;
            const fragment = document.createDocumentFragment();
            if (!rows.length && emptyState) {
                const empty = emptyState.cloneNode(true) as Element;
                empty.querySelector('p')!.textContent = rail.querySelector<HTMLElement>('[aria-pressed="true"][data-wb-rail-filter]')?.dataset.empty ||
                    (railFilter === 'archived' ? labelEmptyArchived : labelEmptySessions);
                fragment.append(empty);
            }
            for (const t of rows) {
                const row = rowTemplate.content.cloneNode(true) as DocumentFragment;
                const item = row.querySelector<HTMLButtonElement>('.ai-wb-task-item')!;
                item.dataset.taskId = t.id;
                item.dataset.status = t.status;
                item.querySelector('.ai-wb-task-goal')!.textContent = options.operationGoal(t.goal, t.sourceEntry === 'operation');
                item.querySelector('.ai-wb-task-status')!.textContent = taskStatusLabel(t.status);
                item.addEventListener('click', () => {
                    options.openTask(t.id);
                    if (compact.matches) {
                        setRailCollapsed(true, false);
                        host.querySelector<HTMLElement>('[data-wb-task-detail]')?.focus();
                    }
                });
                const isArch = t.archived;
                const archBtn = row.querySelector<HTMLButtonElement>('.ai-wb-task-archive-btn')!;
                archBtn.querySelector(isArch ? '[data-archive]' : '[data-restore]')!.remove();
                archBtn.setAttribute('data-task-archive', t.id);
                archBtn.title = isArch ? labelUnarchive : labelArchive;
                archBtn.setAttribute('aria-label', isArch ? labelUnarchive : labelArchive);
                archBtn.addEventListener('click', async function (ev) {
                    ev.stopPropagation();
                    archBtn.disabled = true;
                    try {
                        const ar = await fetch(tasksURL + '/' + encodeURIComponent(t.id) + '/archive', {
                            method: 'POST',
                            credentials: 'same-origin',
                            redirect: 'error',
                            headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': options.csrfToken() },
                            body: JSON.stringify({ archived: !isArch }),
                        });
                        const updated = await responseData(ar);
                        if (!isSummary(updated) || updated.id !== t.id || updated.archived !== !isArch) throw new Error('archive');
                        if (!isArch && options.selectedID() === t.id) {
                            options.clearCurrentStage();
                        }
                        void refreshTaskList();
                    } catch {
                        archBtn.disabled = false;
                        if (errorBox && archBtn.isConnected) errorBox.hidden = false;
                    }
                });

                fragment.append(row);
            }
            listBox.replaceChildren(fragment);
            syncActiveTaskButtons();
        } catch {
            if (!request.signal.aborted) {
                previousRows = undefined;
                listBox.textContent = taskStatusLabel('load-error');
            }
        } finally {
            if (listRequest === request) {
                listRequest = undefined;
                listBox.removeAttribute('aria-busy');
            }
        }
    }

    return { refreshTaskList, syncActiveTaskButtons, taskStatusLabel, cancel };
}
