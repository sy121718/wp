/* home-workbench.ts — 首页双标签（经营概览 / AI 工作台）、供应商/模型/思考力度/权限档位、上下文压缩与真实 SSE 流式执行。 */
(function (global: WBUIGlobalHost) {
    'use strict';

    interface ModelEntry {
        id: string;
        displayName?: string;
        contextWindow?: number;
    }

    interface ProviderEntry {
        providerKey: string;
        displayName: string;
        status: number;
        models?: ModelEntry[];
    }

    interface ToolEntry {
        name: string;
        description: string;
    }

    interface SkillEntry {
        key: string;
        name: string;
        description?: string;
    }

    interface ProjectEntry {
        id: string;
        name: string;
    }

    interface BootstrapResp {
        providers?: ProviderEntry[];
        defaultProvider?: string;
        defaultModel?: string;
        tools?: ToolEntry[];
        skills?: SkillEntry[];
        projects?: ProjectEntry[];
        suggestedPrompts?: string[];
    }

    interface ContextStatus {
        sessionId?: number;
        providerKey?: string;
        model?: string;
        contextWindow?: number;
        systemToolsTokens?: number;
        conversationTokens?: number;
        usedTokens?: number;
        availableTokens?: number;
        usedPct?: number;
        compactCount?: number;
        canCompact?: boolean;
        estimatedSave?: number;
        reason?: string;
    }

    interface ActionConfirmCard {
        actionId: string;
        summary?: string;
        method?: string;
        path?: string;
        diffPreview?: unknown;
    }

    interface PreviewCard {
        previewUrl?: string;
        title?: string;
        summary?: string;
        path?: string;
    }

    interface TelemetryResp {
        turns?: number;
        toolSteps?: number;
        callCount?: number;
        totalInputTokens?: number;
        totalOutputTokens?: number;
        totalTokens?: number;
        cachedTokens?: number;
        cacheHitPct?: number;
        uncachedTokens?: number;
        hasCacheStats?: boolean;
        tokensPerSec?: number;
        totalLatencyMs?: number;
        compactCount?: number;
    }

    interface StreamChunk {
        kind: string;
        taskId?: string;
        sessionId?: number;
        providerKey?: string;
        model?: string;
        text?: string;
        actionConfirm?: ActionConfirmCard;
        preview?: PreviewCard;
        context?: ContextStatus;
        telemetry?: TelemetryResp;
    }

    interface TaskRow {
        projectId?: string;
        siteId?: string;
        id: string;
        goal: string;
        status: string;
        planVersion: number;
        sessionId?: number;
        sourceEntry?: string;
        stopReason?: string;
        archived?: boolean;
    }

    interface TaskCountsResp {
        running?: number;
        waitingConfirm?: number;
        archivedCount?: number;
        tasks?: TaskRow[];
    }

    interface SessionEventRow {
        seq: number;
        kind: string;
        content: string;
        meta?: Record<string, unknown>;
    }

    interface WorkbenchPrefs {
        providerKey?: string;
        model?: string;
        reasoningEffort?: string;
        executionMode?: string;
        autoCompact?: boolean;
    }

    var PREFS_KEY = 'gowp.ai.wb.prefs.v1';
    var RAIL_PREF_KEY = 'gowp.ai.wb.railCollapsed';
    var RING_CIRCUMFERENCE = 2 * Math.PI * 9;

    function csrfToken(): string {
        var meta = document.querySelector<HTMLMetaElement>('meta[name="csrf-token"]');
        return meta && meta.content ? meta.content : '';
    }

    function fmtTokens(n: number): string {
        if (!n || n <= 0) { return '0'; }
        if (n >= 1000000) { return (n / 1000000).toFixed(1).replace(/\.0$/, '') + 'M'; }
        if (n >= 1000) { return (n / 1000).toFixed(1).replace(/\.0$/, '') + 'K'; }
        return String(Math.round(n));
    }

    function loadPrefs(): WorkbenchPrefs {
        try {
            var raw = global.localStorage.getItem(PREFS_KEY);
            if (!raw) { return {}; }
            var parsed = JSON.parse(raw) as WorkbenchPrefs;
            return parsed && typeof parsed === 'object' ? parsed : {};
        } catch {
            return {};
        }
    }

    function savePrefs(prefs: WorkbenchPrefs) {
        try {
            global.localStorage.setItem(PREFS_KEY, JSON.stringify(prefs));
        } catch { /* ignore quota / private mode */ }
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
        var activeTaskID = host.getAttribute('data-initial-task-id') || '';
        var activeSessionID = 0;

        var shell = host.querySelector<HTMLElement>('[data-wb-bootstrap-url]');
        var bootstrapURL = (shell && shell.getAttribute('data-wb-bootstrap-url')) || '/admin/ai/workbench/bootstrap';
        var streamURL = (shell && shell.getAttribute('data-wb-stream-url')) || '/admin/ai/workbench/stream';
        var contextURL = (shell && shell.getAttribute('data-wb-context-url')) || '/admin/ai/workbench/context';
        var compactURL = (shell && shell.getAttribute('data-wb-compact-url')) || '/admin/ai/workbench/compact';
        var rewindURL = (shell && shell.getAttribute('data-wb-rewind-url')) || '/admin/ai/workbench/rewind';
        var exportURL = (shell && shell.getAttribute('data-wb-export-url')) || '/admin/ai/workbench/export';
        var actionBase = (shell && shell.getAttribute('data-wb-action-base')) || '/admin/ai/actions';
        var tasksURL = host.getAttribute('data-tasks-url') || '/admin/ai/workbench/tasks';

        var labelModelEmpty = (shell && shell.getAttribute('data-wb-label-model-empty')) || '未配置模型';
        var labelStop = (shell && shell.getAttribute('data-wb-label-stop')) || '停止';
        var labelSend = (shell && shell.getAttribute('data-wb-label-send')) || '创建任务';
        var labelScopeAll = (shell && shell.getAttribute('data-wb-label-scope-all')) || '全局（全部站点）';
        var labelTurns = (shell && shell.getAttribute('data-wb-label-turns')) || '轮';
        var labelSteps = (shell && shell.getAttribute('data-wb-label-steps')) || '步';
        var labelCache = (shell && shell.getAttribute('data-wb-label-cache')) || '缓存命中';
        var labelCsv = (shell && shell.getAttribute('data-wb-label-csv')) || 'CSV';
        var labelPreview = (shell && shell.getAttribute('data-wb-label-preview')) || '';
        var labelFileErr = (shell && shell.getAttribute('data-wb-label-fileerr')) || '';
        var labelCacheMiss = (shell && shell.getAttribute('data-wb-label-cache-miss')) || '';
        var labelFailed = (shell && shell.getAttribute('data-wb-label-failed')) || '';
        var labelTeam = (shell && shell.getAttribute('data-wb-label-team')) || '团队协作';
        var labelArchive = (shell && shell.getAttribute('data-wb-label-archive')) || '归档';
        var labelUnarchive = (shell && shell.getAttribute('data-wb-label-unarchive')) || '恢复';
        var labelEmptySessions = (shell && shell.getAttribute('data-wb-label-empty-sessions')) || '暂无会话';
        var labelEmptyArchived = (shell && shell.getAttribute('data-wb-label-empty-archived')) || '暂无已归档会话';
        var labelShowRail = (shell && shell.getAttribute('data-wb-label-show-rail')) || '展开会话栏';
        var labelHideRail = (shell && shell.getAttribute('data-wb-label-hide-rail')) || '收起会话栏';
        var projectNameMap: Record<string, string> = {};
        var railFilter: 'active' | 'archived' = 'active';

        var prefs = loadPrefs();
        var selectedProvider = prefs.providerKey || '';
        var selectedModel = prefs.model || '';
        var selectedEffort = prefs.reasoningEffort || 'auto';
        var selectedMode = prefs.executionMode || 'confirm';
        var autoCompact = prefs.autoCompact !== false;
        var selectedSkillKey = '';
        var selectedSkillName = '';
        var attachment: {name:string; content:string} | null = null;
        var fileError = host.querySelector<HTMLElement>('[data-wb-file-error]');
        var jump = host.querySelector<HTMLElement>('[data-wb-jump]');
        var attachedImages: Array<{ data: string; name: string }> = [];
        var bootstrapLoaded = false;
        var providersData: ProviderEntry[] = [];
        var streamAbort: AbortController | null = null;
        var taskStreamAbort: AbortController | null = null;
        var isStreaming = false;
        var openPopover = '';

        function labelForEffort(eff: string): string {
            var attr = 'data-wb-label-effort-' + eff;
            return (shell && shell.getAttribute(attr)) || eff;
        }

        function labelForMode(mode: string): string {
            var attr = 'data-wb-label-mode-' + mode;
            return (shell && shell.getAttribute(attr)) || mode;
        }

        function persistPrefs() {
            savePrefs({
                providerKey: selectedProvider,
                model: selectedModel,
                reasoningEffort: selectedEffort,
                executionMode: selectedMode,
                autoCompact: autoCompact,
            });
        }

        function persistLastTab(tab: string) {
            if (!prefURL) { return; }
            try {
                void fetch(prefURL, {
                    method: 'POST',
                    credentials: 'same-origin',
                    headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrfToken() },
                    body: JSON.stringify({ projectId: projectId, siteId: siteId, lastTab: tab }),
                });
            } catch { /* ignore */ }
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
                panel.hidden = panel.getAttribute('data-home-panel') !== tab;
            });

            if (opts && opts.push) {
                try {
                    var url = new URL(global.location.href);
                    url.searchParams.set('tab', tab);
                    if (activeTaskID && tab === 'ai') {
                        url.searchParams.set('task', activeTaskID);
                    } else if (tab === 'overview') {
                        url.searchParams.delete('task');
                    }
                    global.history.pushState({ homeTab: tab, task: activeTaskID }, '', url.toString());
                } catch { /* ignore */ }
            }
            if (opts && opts.persist) { persistLastTab(tab); }
            window.scrollTo(0, scrollByTab[tab] || 0);
            if (tab === 'ai') {
                if (!bootstrapLoaded) { void loadBootstrap(); }
                void refreshTaskList();
            }
        }

        tabs.forEach(function (btn, idx) {
            btn.addEventListener('click', function () {
                setTab(btn.getAttribute('data-home-tab') || 'overview', { push: true, persist: true });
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

        // ── AI 工作台 DOM 引用 ──
        var stage = host.querySelector<HTMLElement>('[data-wb-stage]');
        var newTaskBtn = host.querySelector<HTMLButtonElement>('[data-wb-new-task]');
        var exportJsonBtn = host.querySelector<HTMLButtonElement>('[data-wb-export-json]');
        var rewindBtn = host.querySelector<HTMLButtonElement>('[data-wb-rewind]');
        var telTurnsEl = host.querySelector<HTMLElement>('[data-wb-tel-turns]');
        var telSpeedEl = host.querySelector<HTMLElement>('[data-wb-tel-speed]');
        var telTokensEl = host.querySelector<HTMLElement>('[data-wb-tel-tokens]');
        var telCacheEl = host.querySelector<HTMLElement>('[data-wb-tel-cache]');
        var listBox = host.querySelector<HTMLElement>('[data-wb-task-list]');
        var railToggleBtn = host.querySelector<HTMLButtonElement>('[data-wb-rail-toggle]');
        var railCloseBtn = host.querySelector<HTMLButtonElement>('[data-wb-rail-close]');
        var railFilterBtns = Array.prototype.slice.call(host.querySelectorAll<HTMLButtonElement>('[data-wb-rail-filter]')) as HTMLButtonElement[];
        var countArchived = host.querySelector<HTMLElement>('[data-wb-count="archived"]');
        var detailBox = host.querySelector<HTMLElement>('[data-wb-task-detail]');
        var turnsBox = host.querySelector<HTMLElement>('[data-wb-turns]');
        var eventsOut = host.querySelector<HTMLElement>('[data-wb-events]');
        var countRunning = host.querySelector<HTMLElement>('[data-wb-count="running"]');
        var countConfirm = host.querySelector<HTMLElement>('[data-wb-count="confirm"]');
        var taskInput = host.querySelector<HTMLTextAreaElement>('[data-wb-task-input]');
        var taskCreateBtn = host.querySelector<HTMLButtonElement>('[data-wb-task-create]');
        var sendLabel = host.querySelector<HTMLElement>('[data-wb-send-label]');
        var attachedBox = host.querySelector<HTMLElement>('[data-wb-attached]');
        var fileInput = host.querySelector<HTMLInputElement>('[data-wb-file-input]');
        var pickImagesBtn = host.querySelector<HTMLButtonElement>('[data-wb-pick-images]');
        var projectSelect = host.querySelector<HTMLSelectElement>('[data-wb-project-select]');
        var ctxNoteInput = host.querySelector<HTMLInputElement>('[data-wb-ctx-note]');
        var skillListBox = host.querySelector<HTMLElement>('[data-wb-skill-list]');
        var toolListBox = host.querySelector<HTMLElement>('[data-wb-tool-list]');
        var toolsCountEl = host.querySelector<HTMLElement>('[data-wb-tools-count]');
        var modelListBox = host.querySelector<HTMLElement>('[data-wb-model-list]');
        var modelLabelEl = host.querySelector<HTMLElement>('[data-wb-model-label]');
        var effortLabelEl = host.querySelector<HTMLElement>('[data-wb-effort-label]');
        var modeLabelEl = host.querySelector<HTMLElement>('[data-wb-mode-label]');
        var refreshBootBtn = host.querySelector<HTMLButtonElement>('[data-wb-refresh-bootstrap]');
        var ctxRing = host.querySelector<SVGCircleElement>('[data-wb-ctx-ring]');
        var ctxRingPct = host.querySelector<HTMLElement>('[data-wb-ctx-ring-pct]');
        var ctxPctEl = host.querySelector<HTMLElement>('[data-wb-ctx-pct]');
        var ctxRatioEl = host.querySelector<HTMLElement>('[data-wb-ctx-ratio]');
        var ctxBarSys = host.querySelector<HTMLElement>('[data-wb-ctx-bar-sys]');
        var ctxBarConv = host.querySelector<HTMLElement>('[data-wb-ctx-bar-conv]');
        var ctxSysEl = host.querySelector<HTMLElement>('[data-wb-ctx-sys]');
        var ctxConvEl = host.querySelector<HTMLElement>('[data-wb-ctx-conv]');
        var ctxAvailEl = host.querySelector<HTMLElement>('[data-wb-ctx-avail]');
        var autoCompactCheck = host.querySelector<HTMLInputElement>('[data-wb-auto-compact]');
        var compactNowBtn = host.querySelector<HTMLButtonElement>('[data-wb-compact-now]');
        var compactMsgEl = host.querySelector<HTMLElement>('[data-wb-compact-msg]');
        var btwInput = host.querySelector<HTMLInputElement>('[data-wb-btw-input]');
        var btwBtn = host.querySelector<HTMLButtonElement>('[data-wb-btw-send]');
        var btwOut = host.querySelector<HTMLElement>('[data-wb-btw-out]');
        var initialEmptyHTML = listBox ? listBox.innerHTML : '';

        if (autoCompactCheck) {
            autoCompactCheck.checked = autoCompact;
            autoCompactCheck.addEventListener('change', function () {
                autoCompact = autoCompactCheck!.checked;
                persistPrefs();
            });
        }

        function setStageTask(hasTask: boolean) {
            if (stage) { stage.setAttribute('data-wb-has-task', hasTask ? '1' : '0'); }
            if (newTaskBtn) { newTaskBtn.hidden = !hasTask; }
            if (exportJsonBtn) { exportJsonBtn.hidden = !hasTask; }
            if (rewindBtn) { rewindBtn.hidden = !hasTask; }
        }

        var selectedWorkflow: 'standard' | 'team' = 'standard';
        var workflowBtns = host.querySelectorAll<HTMLButtonElement>('[data-wb-workflow]');
        var help = host.querySelector<HTMLElement>('[data-wb-help]');
        function setWorkflow(next: 'standard' | 'team') {
            selectedWorkflow = next === 'team' ? 'team' : 'standard';
            var activeHelp = '';
            workflowBtns.forEach(function (btn) {
                var isAct = btn.getAttribute('data-wb-workflow') === selectedWorkflow;
                btn.classList.toggle('is-active', isAct);
                btn.setAttribute('aria-checked', isAct ? 'true' : 'false');
                if (isAct) { activeHelp = btn.getAttribute('data-help') || ''; }
            });
            if (help) { help.textContent = activeHelp; }
        }
        workflowBtns.forEach(function (btn) {
            btn.addEventListener('click', function () {
                if (isStreaming) { return; }
                setWorkflow(btn.getAttribute('data-wb-workflow') === 'team' ? 'team' : 'standard');
                taskInput?.focus();
            });
        });
        setWorkflow('standard');

        function setStreaming(active: boolean) {
            workflowBtns.forEach(function (btn) { btn.disabled = active; });
            if (projectSelect) { projectSelect.disabled = active; }
            isStreaming = active;
            if (taskCreateBtn) {
                taskCreateBtn.classList.toggle('is-streaming', active);
            }
            if (rewindBtn) {
                rewindBtn.disabled = active;
            }
            if (sendLabel) {
                sendLabel.textContent = active ? labelStop : labelSend;
            }
        }

        function resetTelemetry() {
            if (telTurnsEl) { telTurnsEl.textContent = '0 ' + labelTurns + ' 0 ' + labelSteps; }
            if (telSpeedEl) { telSpeedEl.textContent = '— tok/s'; }
            if (telTokensEl) { telTokensEl.textContent = '0 tok'; }
            if (telCacheEl) { telCacheEl.textContent = labelCache + ' —'; }
        }

        function applyTelemetry(tel: TelemetryResp | undefined) {
            if (!tel) { return; }
            var turns = tel.turns || 0;
            var steps = tel.toolSteps || 0;
            if (telTurnsEl) { telTurnsEl.textContent = turns + ' ' + labelTurns + ' ' + steps + ' ' + labelSteps; }
            if (telSpeedEl) {
                telSpeedEl.textContent = tel.tokensPerSec && tel.tokensPerSec > 0 ? (tel.tokensPerSec.toFixed(1).replace(/\.0$/, '') + ' tok/s') : '— tok/s';
            }
            if (telTokensEl) { telTokensEl.textContent = fmtTokens(tel.totalTokens || 0) + ' tok'; }
            if (telCacheEl) {
                if (tel.hasCacheStats) {
                    var hit = typeof tel.cacheHitPct === 'number' ? tel.cacheHitPct : 0;
                    telCacheEl.title = labelCacheMiss + ' ' + fmtTokens(tel.uncachedTokens || 0);
                    telCacheEl.textContent = labelCache + ' ' + hit.toFixed(hit >= 10 || hit === 0 ? 0 : 1) + '%';
                } else {
                    telCacheEl.textContent = labelCache + ' —';
                }
            }
        }

        function popoverApi(): WBUIPopoverApi | null {
            var api = global.WBUI && global.WBUI.popover;
            if (typeof api === 'object' && api !== null && 'open' in api && 'close' in api && 'reposition' in api &&
                typeof (api as WBUIPopoverApi).open === 'function' &&
                typeof (api as WBUIPopoverApi).close === 'function' &&
                typeof (api as WBUIPopoverApi).reposition === 'function') {
                return api as WBUIPopoverApi;
            }
            return null;
        }

        function popoverOptsFor(name: string): WBUIPopoverOptions {
            return { align: name === 'context' ? 'end' : 'start', gap: 8, preferSide: 'top' };
        }

        function closePopovers() {
            openPopover = '';
            var api = popoverApi();
            host.querySelectorAll<HTMLElement>('[data-wb-popover]').forEach(function (el) {
                if (api) { api.close(el); } else { el.hidden = true; }
            });
            host.querySelectorAll<HTMLButtonElement>('[data-wb-pop-trigger]').forEach(function (btn) {
                btn.setAttribute('aria-expanded', 'false');
            });
        }

        function togglePopover(name: string) {
            if (openPopover === name) {
                closePopovers();
                return;
            }
            closePopovers();
            var pop = host.querySelector<HTMLElement>('[data-wb-popover="' + name + '"]');
            var trig = host.querySelector<HTMLButtonElement>('[data-wb-pop-trigger="' + name + '"]');
            var api = popoverApi();
            if (pop && trig && api) {
                api.open(trig, pop, popoverOptsFor(name));
            } else if (pop) {
                pop.hidden = false;
            }
            if (trig) { trig.setAttribute('aria-expanded', 'true'); }
            openPopover = name;
            if (name === 'context') { void refreshContextStatus(); }
        }

        host.querySelectorAll<HTMLButtonElement>('[data-wb-pop-trigger]').forEach(function (btn) {
            btn.addEventListener('click', function (e) {
                e.stopPropagation();
                togglePopover(btn.getAttribute('data-wb-pop-trigger') || '');
            });
        });

        host.querySelectorAll<HTMLElement>('[data-wb-popover]').forEach(function (pop) {
            pop.addEventListener('click', function (e) { e.stopPropagation(); });
        });

        document.addEventListener('click', function () {
            if (openPopover) { closePopovers(); }
        });

        document.addEventListener('keydown', function (e: KeyboardEvent) {
            if (e.key === 'Escape' && openPopover) { closePopovers(); }
        });

        function syncControlLabels() {
            if (modelLabelEl) {
                modelLabelEl.textContent = selectedModel ? selectedModel : labelModelEmpty;
            }
            if (effortLabelEl) {
                effortLabelEl.textContent = labelForEffort(selectedEffort);
            }
            if (modeLabelEl) {
                modeLabelEl.textContent = labelForMode(selectedMode);
            }
            host.querySelectorAll<HTMLButtonElement>('[data-wb-effort]').forEach(function (btn) {
                var active = btn.getAttribute('data-wb-effort') === selectedEffort;
                btn.classList.toggle('is-active', active);
                btn.setAttribute('aria-pressed', active ? 'true' : 'false');
            });
            host.querySelectorAll<HTMLButtonElement>('[data-wb-mode]').forEach(function (btn) {
                var active = btn.getAttribute('data-wb-mode') === selectedMode;
                btn.classList.toggle('is-active', active);
                btn.setAttribute('aria-pressed', active ? 'true' : 'false');
            });
        }

        function renderAttachedChips() {
            if (!attachedBox) { return; }
            attachedBox.textContent = '';
            function addChip(label: string, onRemove: () => void) {
                var chip = document.createElement('span');
                chip.className = 'ai-wb-attach-chip';
                var txt = document.createElement('span');
                txt.textContent = label;
                var rm = document.createElement('button');
                rm.type = 'button';
                rm.className = 'ai-wb-attach-rm';
                rm.textContent = '×';
                rm.addEventListener('click', onRemove);
                chip.appendChild(txt);
                chip.appendChild(rm);
                attachedBox!.appendChild(chip);
            }
            if (projectId) {
                addChip(projectNameMap[projectId] || projectId, function () {
                    if (isStreaming) return;
                    if (activeTaskID) clearCurrentStage();
                    projectId = '';
                    siteId = '';
                    if (projectSelect) { projectSelect.value = ''; }
                    renderAttachedChips();
                    void loadBootstrap();
                });
            }
            if (selectedSkillKey) {
                addChip('/' + (selectedSkillName || selectedSkillKey), function () {
                    selectedSkillKey = '';
                    selectedSkillName = '';
                    renderAttachedChips();
                });
            }
            if (ctxNoteInput && ctxNoteInput.value.trim()) {
                addChip(ctxNoteInput.value.trim().slice(0, 24), function () {
                    ctxNoteInput!.value = '';
                    renderAttachedChips();
                });
            }
            if (attachment) { addChip(attachment.name, function () { attachment = null; renderAttachedChips(); }); }
            attachedImages.forEach(function (img, idx) {
                addChip(img.name || ('image-' + (idx + 1)), function () {
                    attachedImages.splice(idx, 1);
                    renderAttachedChips();
                });
            });
        }

        if (ctxNoteInput) {
            ctxNoteInput.addEventListener('change', renderAttachedChips);
        }

        function renderModelList() {
            if (!modelListBox) { return; }
            modelListBox.textContent = '';
            if (!providersData.length) {
                var empty = document.createElement('p');
                empty.className = 'text-mute text-sm ai-wb-pop-empty';
                empty.textContent = labelModelEmpty;
                modelListBox.appendChild(empty);
                return;
            }
            providersData.forEach(function (prov) {
                var grp = document.createElement('div');
                grp.className = 'ai-wb-model-group';
                var title = document.createElement('div');
                title.className = 'ai-wb-model-group-title';
                title.textContent = prov.displayName + ' (' + prov.providerKey + ')';
                grp.appendChild(title);

                var models = Array.isArray(prov.models) ? prov.models : [];
                if (!models.length) {
                    var noM = document.createElement('p');
                    noM.className = 'text-mute text-sm';
                    noM.textContent = labelModelEmpty;
                    grp.appendChild(noM);
                } else {
                    models.forEach(function (m) {
                        var btn = document.createElement('button');
                        btn.type = 'button';
                        var isCur = prov.providerKey === selectedProvider && m.id === selectedModel;
                        btn.className = 'ai-wb-model-item' + (isCur ? ' is-active' : '');
                        var nameEl = document.createElement('span');
                        nameEl.className = 'ai-wb-model-name';
                        nameEl.textContent = m.displayName || m.id;
                        btn.appendChild(nameEl);
                        if (m.contextWindow && m.contextWindow > 0) {
                            var winEl = document.createElement('span');
                            winEl.className = 'ai-wb-model-win';
                            winEl.textContent = fmtTokens(m.contextWindow);
                            btn.appendChild(winEl);
                        }
                        btn.addEventListener('click', function () {
                            selectedProvider = prov.providerKey;
                            selectedModel = m.id;
                            persistPrefs();
                            syncControlLabels();
                            renderModelList();
                            void refreshContextStatus();
                            closePopovers();
                        });
                        grp.appendChild(btn);
                    });
                }
                modelListBox!.appendChild(grp);
            });
        }

        host.querySelectorAll<HTMLButtonElement>('[data-wb-effort]').forEach(function (btn) {
            btn.addEventListener('click', function () {
                selectedEffort = btn.getAttribute('data-wb-effort') || 'auto';
                persistPrefs();
                syncControlLabels();
            });
        });

        host.querySelectorAll<HTMLButtonElement>('[data-wb-mode]').forEach(function (btn) {
            btn.addEventListener('click', function () {
                selectedMode = btn.getAttribute('data-wb-mode') || 'confirm';
                persistPrefs();
                syncControlLabels();
                closePopovers();
            });
        });

        function applyContextStatus(cs: ContextStatus | undefined) {
            if (!cs) { return; }
            var pct = typeof cs.usedPct === 'number' ? Math.max(0, Math.min(100, cs.usedPct)) : 0;
            var win = cs.contextWindow || 128000;
            var sys = cs.systemToolsTokens || 0;
            var conv = cs.conversationTokens || 0;
            var used = cs.usedTokens || (sys + conv);
            var avail = cs.availableTokens !== undefined ? cs.availableTokens : Math.max(0, win - used);

            if (ctxRing) {
                ctxRing.style.strokeDasharray = String(RING_CIRCUMFERENCE);
                ctxRing.style.strokeDashoffset = String(RING_CIRCUMFERENCE * (1 - pct / 100));
                ctxRing.classList.toggle('is-warn', pct >= 75 && pct < 90);
                ctxRing.classList.toggle('is-danger', pct >= 90);
            }
            var pctText = pct.toFixed(pct >= 10 || pct === 0 ? 0 : 1) + '%';
            if (ctxRingPct) { ctxRingPct.textContent = pctText; }
            if (ctxPctEl) { ctxPctEl.textContent = pctText; }
            if (ctxRatioEl) { ctxRatioEl.textContent = fmtTokens(used) + ' / ' + fmtTokens(win); }
            if (ctxBarSys) { ctxBarSys.style.width = Math.min(100, (sys * 100) / win).toFixed(1) + '%'; }
            if (ctxBarConv) { ctxBarConv.style.width = Math.min(100, (conv * 100) / win).toFixed(1) + '%'; }
            if (ctxSysEl) { ctxSysEl.textContent = fmtTokens(sys); }
            if (ctxConvEl) { ctxConvEl.textContent = fmtTokens(conv); }
            if (ctxAvailEl) { ctxAvailEl.textContent = fmtTokens(avail); }
        }

        async function refreshContextStatus() {
            try {
                var url = new URL(contextURL, global.location.origin);
                if (activeSessionID > 0) { url.searchParams.set('sessionId', String(activeSessionID)); }
                if (selectedProvider) { url.searchParams.set('providerKey', selectedProvider); }
                if (selectedModel) { url.searchParams.set('model', selectedModel); }
                var resp = await fetch(url.toString(), { credentials: 'same-origin' });
                if (!resp.ok) { return; }
                var payload = await resp.json() as { data?: ContextStatus };
                if (payload && payload.data) {
                    applyContextStatus(payload.data);
                    var ctxApi = popoverApi();
                    if (openPopover === 'context' && ctxApi) {
                        var ctxPop = host.querySelector<HTMLElement>('[data-wb-popover="context"]');
                        var ctxTrig = host.querySelector<HTMLButtonElement>('[data-wb-pop-trigger="context"]');
                        if (ctxPop && ctxTrig) {
                            ctxApi.reposition(ctxTrig, ctxPop, popoverOptsFor('context'));
                        }
                    }
                }
            } catch { /* ignore */ }
        }

        var chipsBox = host.querySelector<HTMLElement>('.ai-wb-chips');
        var defaultChips: Array<{ prompt: string; label: string }> = [];
        if (chipsBox) {
            chipsBox.querySelectorAll<HTMLButtonElement>('[data-wb-prompt]').forEach(function (chip) {
                var p = (chip.getAttribute('data-wb-prompt') || chip.textContent || '').trim();
                var l = (chip.textContent || p).trim();
                if (p) { defaultChips.push({ prompt: p, label: l }); }
            });
        }
        function bindPromptChip(chip: HTMLButtonElement) {
            chip.addEventListener('click', function () {
                if (!taskInput) { return; }
                taskInput.value = chip.getAttribute('data-wb-prompt') || chip.textContent || '';
                taskInput.focus();
            });
        }
        function renderSuggestedChips(prompts: string[]) {
            if (!chipsBox) { return; }
            var merged: Array<{ prompt: string; label: string }> = [];
            var seen: Record<string, boolean> = {};
            prompts.forEach(function (raw) {
                var p = typeof raw === 'string' ? raw.trim() : '';
                var k = p.toLowerCase();
                if (!p || seen[k] || merged.length >= 4) { return; }
                seen[k] = true;
                merged.push({ prompt: p, label: p });
            });
            defaultChips.forEach(function (d) {
                var k = d.prompt.toLowerCase();
                if (seen[k] || merged.length >= 4) { return; }
                seen[k] = true;
                merged.push(d);
            });
            chipsBox.textContent = '';
            merged.forEach(function (item) {
                var btn = document.createElement('button');
                btn.type = 'button';
                btn.className = 'ai-wb-chip';
                btn.setAttribute('data-wb-prompt', item.prompt);
                btn.title = item.prompt;
                btn.textContent = item.label;
                bindPromptChip(btn);
                chipsBox!.appendChild(btn);
            });
        }

        async function loadBootstrap() {
            try {
                var url = new URL(bootstrapURL, global.location.origin);
                if (projectId) { url.searchParams.set('projectId', projectId); }
                if (siteId) { url.searchParams.set('siteId', siteId); }
                var resp = await fetch(url.toString(), { credentials: 'same-origin' });
                if (!resp.ok) { return; }
                var payload = await resp.json() as { data?: BootstrapResp };
                var data = payload && payload.data ? payload.data : {};
                bootstrapLoaded = true;
                providersData = Array.isArray(data.providers) ? data.providers : [];
                renderSuggestedChips(Array.isArray(data.suggestedPrompts) ? data.suggestedPrompts : []);

                var validSelection = false;
                if (selectedProvider && selectedModel) {
                    validSelection = providersData.some(function (p) {
                        return p.providerKey === selectedProvider && Array.isArray(p.models) && p.models.some(function (m) {
                            return m.id === selectedModel;
                        });
                    });
                }
                if (!validSelection) {
                    selectedProvider = data.defaultProvider || '';
                    selectedModel = data.defaultModel || '';
                    if (!selectedProvider && providersData.length > 0) {
                        selectedProvider = providersData[0].providerKey;
                        if (providersData[0].models && providersData[0].models.length > 0) {
                            selectedModel = providersData[0].models[0].id;
                        }
                    }
                }
                syncControlLabels();
                renderModelList();

                if (projectSelect && Array.isArray(data.projects)) {
                    var keepVal = projectId;
                    projectNameMap = {};
                    projectSelect.textContent = '';
                    var allOpt = document.createElement('option');
                    allOpt.value = '';
                    allOpt.textContent = labelScopeAll;
                    projectSelect.appendChild(allOpt);
                    data.projects.forEach(function (pr) {
                        projectNameMap[pr.id] = pr.name;
                        var opt = document.createElement('option');
                        opt.value = pr.id;
                        opt.textContent = pr.name;
                        projectSelect!.appendChild(opt);
                    });
                    // 默认保持全局（不强制绑定首个默认站点），仅在用户或深链显式指定时回填。
                    if (keepVal && !projectNameMap[keepVal]) {
                        keepVal = '';
                        projectId = '';
                    }
                    projectSelect.value = keepVal;
                    renderAttachedChips();
                }

                if (skillListBox) {
                    skillListBox.textContent = '';
                    var sks = Array.isArray(data.skills) ? data.skills : [];
                    sks.forEach(function (sk) {
                        var sb = document.createElement('button');
                        sb.type = 'button';
                        sb.className = 'ai-wb-skill-item';
                        var sName = document.createElement('strong');
                        sName.textContent = sk.name;
                        var sKey = document.createElement('span');
                        sKey.className = 'text-mute text-sm';
                        sKey.textContent = '/' + sk.key;
                        sb.appendChild(sName);
                        sb.appendChild(sKey);
                        sb.addEventListener('click', function () {
                            selectedSkillKey = sk.key;
                            selectedSkillName = sk.name;
                            renderAttachedChips();
                            closePopovers();
                            if (taskInput && taskInput.value.trim() === '/') { taskInput.value = ''; }
                            if (taskInput) { taskInput.focus(); }
                        });
                        skillListBox!.appendChild(sb);
                    });
                }

                if (toolListBox) {
                    toolListBox.textContent = '';
                    var tls = Array.isArray(data.tools) ? data.tools : [];
                    if (toolsCountEl) { toolsCountEl.textContent = String(tls.length) + ' tools'; }
                    tls.forEach(function (tl) {
                        var row = document.createElement('div');
                        row.className = 'ai-wb-tool-cat-row';
                        var nm = document.createElement('code');
                        nm.textContent = tl.name;
                        row.appendChild(nm);
                        toolListBox!.appendChild(row);
                    });
                }

                void refreshContextStatus();
            } catch { /* ignore */ }
        }

        if (projectSelect) {
            projectSelect.addEventListener('change', function () {
                if (activeTaskID) clearCurrentStage();
                projectId = projectSelect!.value;
                siteId = '';
                renderAttachedChips();
                void loadBootstrap();
            });
        }
        if (refreshBootBtn) {
            refreshBootBtn.addEventListener('click', function () { void loadBootstrap(); });
        }

        function appendImages(files: FileList | null) {
            if (!files) { return; }
            for (var i = 0; i < files.length && attachedImages.length < 4; i++) {
                (function (file: File) {
                    if (!file.type || file.type.indexOf('image/') !== 0) {
                        if (fileError) { fileError.hidden = true; }
                        var reject = function () {
                            if (fileError) { fileError.hidden = false; fileError.textContent = labelFileErr; }
                        };
                        if (!/\.(txt|md|csv|json)$/i.test(file.name) || file.size > 65536 || attachment) { reject(); return; }
                        void file.arrayBuffer().then(function (data) {
                            var content = new TextDecoder('utf-8', {fatal:true}).decode(data);
                            if (!content.trim() || content.includes('\0') || attachment) { reject(); return; }
                            attachment = { name: file.name, content:content };
                            renderAttachedChips();
                        }).catch(reject);
                        return;
                    }
                    var reader = new FileReader();
                    reader.onload = function () {
                        if (typeof reader.result === 'string') {
                            attachedImages.push({ data: reader.result, name: file.name });
                            renderAttachedChips();
                        }
                    };
                    reader.readAsDataURL(file);
                })(files[i]);
            }
        }
        if (pickImagesBtn && fileInput) {
            pickImagesBtn.addEventListener('click', function () { fileInput!.click(); });
            fileInput.addEventListener('change', function () {
                appendImages(fileInput!.files);
                fileInput!.value = '';
            });
        }

        if (compactNowBtn) {
            compactNowBtn.addEventListener('click', async function () {
                if (!activeSessionID) {
                    if (compactMsgEl) { compactMsgEl.textContent = 'No active session'; }
                    return;
                }
                compactNowBtn!.disabled = true;
                if (compactMsgEl) { compactMsgEl.textContent = '…'; }
                try {
                    var resp = await fetch(compactURL, {
                        method: 'POST',
                        credentials: 'same-origin',
                        headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrfToken() },
                        body: JSON.stringify({
                            sessionId: activeSessionID,
                            providerKey: selectedProvider,
                            model: selectedModel,
                        }),
                    });
                    var payload = await resp.json() as { data?: { compacted?: boolean; savedTokens?: number; reason?: string; context?: ContextStatus } };
                    var d = payload && payload.data;
                    if (d && d.context) { applyContextStatus(d.context); }
                    if (compactMsgEl) {
                        if (d && d.compacted) {
                            compactMsgEl.textContent = '-' + fmtTokens(d.savedTokens || 0) + ' tokens';
                            appendCompactBanner('已主动压缩上下文，释放约 ' + fmtTokens(d.savedTokens || 0) + ' token');
                        } else {
                            compactMsgEl.textContent = (d && d.reason) || 'skip';
                        }
                    }
                } catch {
                    if (compactMsgEl) { compactMsgEl.textContent = 'error'; }
                } finally {
                    compactNowBtn!.disabled = false;
                }
            });
        }

        // ── 安全 DOM Markdown 渲染（零 innerHTML，防止 XSS）──
        function isSafeHref(url: string): boolean {
            var s = url.trim();
            return s.indexOf('https://') === 0 || s.indexOf('http://') === 0 || s.indexOf('/') === 0;
        }

        function setRailCollapsed(collapsed: boolean, persist: boolean) {
            if (shell) { shell.setAttribute('data-wb-rail-collapsed', collapsed ? '1' : '0'); }
            if (railToggleBtn) {
                railToggleBtn.setAttribute('aria-expanded', collapsed ? 'false' : 'true');
                railToggleBtn.classList.toggle('is-active', !collapsed);
                railToggleBtn.title = collapsed ? labelShowRail : labelHideRail;
            }
            if (persist) {
                try { global.localStorage.setItem(RAIL_PREF_KEY, collapsed ? '1' : '0'); } catch { /* ignore */ }
            }
        }

        function initRailState() {
            var collapsed = true;
            try {
                var saved = global.localStorage.getItem(RAIL_PREF_KEY);
                if (saved === '0') { collapsed = false; }
            } catch { /* ignore */ }
            setRailCollapsed(collapsed, false);
        }

        if (railToggleBtn) {
            railToggleBtn.addEventListener('click', function () {
                var currentlyCollapsed = !shell || shell.getAttribute('data-wb-rail-collapsed') !== '0';
                setRailCollapsed(!currentlyCollapsed, true);
                if (currentlyCollapsed) { void refreshTaskList(); }
            });
        }
        if (railCloseBtn) {
            railCloseBtn.addEventListener('click', function () {
                setRailCollapsed(true, true);
            });
        }
        railFilterBtns.forEach(function (btn) {
            btn.addEventListener('click', function () {
                var next: 'active' | 'archived' = btn.getAttribute('data-wb-rail-filter') === 'archived' ? 'archived' : 'active';
                railFilter = next;
                railFilterBtns.forEach(function (b) {
                    var on = (b.getAttribute('data-wb-rail-filter') === next);
                    b.classList.toggle('is-active', on);
                    b.setAttribute('aria-selected', on ? 'true' : 'false');
                });
                void refreshTaskList();
            });
        });
        initRailState();

        function appendInlineMarkdown(parent: Node, text: string) {
            var re = /(\*\*[^*]+\*\*|`[^`]+`|\[[^\]]+\]\([^)\s]+\))/g;
            var last = 0;
            var m: RegExpExecArray | null;
            while ((m = re.exec(text)) !== null) {
                if (m.index > last) {
                    parent.appendChild(document.createTextNode(text.slice(last, m.index)));
                }
                var tok = m[0];
                if (tok.indexOf('**') === 0 && tok.lastIndexOf('**') === tok.length - 2 && tok.length > 4) {
                    var strong = document.createElement('strong');
                    var inner = tok.slice(2, -2);
                    if (inner.indexOf('`') >= 0) {
                        var codeRe = /`([^`]+)`/g;
                        var ci = 0;
                        var cm: RegExpExecArray | null;
                        while ((cm = codeRe.exec(inner)) !== null) {
                            if (cm.index > ci) { strong.appendChild(document.createTextNode(inner.slice(ci, cm.index))); }
                            var sc = document.createElement('code');
                            sc.textContent = cm[1];
                            strong.appendChild(sc);
                            ci = cm.index + cm[0].length;
                        }
                        if (ci < inner.length) { strong.appendChild(document.createTextNode(inner.slice(ci))); }
                    } else {
                        strong.textContent = inner;
                    }
                    parent.appendChild(strong);
                } else if (tok.charAt(0) === '`' && tok.charAt(tok.length - 1) === '`' && tok.length > 2) {
                    var code = document.createElement('code');
                    code.textContent = tok.slice(1, -1);
                    parent.appendChild(code);
                } else if (tok.charAt(0) === '[') {
                    var sep = tok.indexOf('](');
                    var label = sep > 1 ? tok.slice(1, sep) : tok;
                    var href = sep > 1 ? tok.slice(sep + 2, -1) : '';
                    if (href && isSafeHref(href)) {
                        var a = document.createElement('a');
                        a.href = href;
                        a.textContent = label;
                        a.target = '_blank';
                        a.rel = 'noopener noreferrer';
                        parent.appendChild(a);
                    } else {
                        parent.appendChild(document.createTextNode(tok));
                    }
                } else {
                    parent.appendChild(document.createTextNode(tok));
                }
                last = m.index + tok.length;
            }
            if (last < text.length) {
                parent.appendChild(document.createTextNode(text.slice(last)));
            }
        }

        function splitTableRow(line: string): string[] {
            var trimmed = line.trim();
            if (trimmed.charAt(0) === '|') { trimmed = trimmed.slice(1); }
            if (trimmed.charAt(trimmed.length - 1) === '|') { trimmed = trimmed.slice(0, -1); }
            return trimmed.split('|').map(function (c) { return c.trim(); });
        }

        function isTableSepLine(line: string): boolean {
            var t = line.trim();
            if (t.indexOf('|') < 0 && t.indexOf('-') < 0) { return false; }
            var cells = splitTableRow(t);
            return cells.length > 0 && cells.every(function (c) { return /^:?-{3,}:?$/.test(c); });
        }

        function renderMarkdownInto(container: HTMLElement, text: string) {
            container.textContent = '';
            if (!text) { return; }
            var lines = text.replace(/\r\n/g, '\n').split('\n');
            var i = 0;

            while (i < lines.length) {
                var line = lines[i];
                var trimmed = line.trim();
                if (!trimmed) { i++; continue; }

                // 围栏代码块
                if (trimmed.indexOf('```') === 0) {
                    var codeLines: string[] = [];
                    i++;
                    while (i < lines.length && lines[i].trim().indexOf('```') !== 0) {
                        codeLines.push(lines[i]);
                        i++;
                    }
                    if (i < lines.length) { i++; }
                    var pre = document.createElement('pre');
                    pre.className = 'ai-md-pre';
                    var codeEl = document.createElement('code');
                    codeEl.textContent = codeLines.join('\n');
                    pre.appendChild(codeEl);
                    container.appendChild(pre);
                    continue;
                }

                // 分割线
                if (/^(-{3,}|\*{3,})$/.test(trimmed)) {
                    var hr = document.createElement('hr');
                    hr.className = 'ai-md-hr';
                    container.appendChild(hr);
                    i++;
                    continue;
                }

                // 标题 (# ~ ####)
                var hMatch = /^(#{1,4})\s+(.+)$/.exec(trimmed);
                if (hMatch) {
                    var lvl = hMatch[1].length;
                    var tag = lvl <= 1 ? 'h3' : (lvl === 2 ? 'h4' : 'h5');
                    var heading = document.createElement(tag);
                    appendInlineMarkdown(heading, hMatch[2].trim());
                    container.appendChild(heading);
                    i++;
                    continue;
                }

                // 管道表格
                if (trimmed.indexOf('|') >= 0 && i + 1 < lines.length && isTableSepLine(lines[i + 1])) {
                    var headers = splitTableRow(line);
                    i += 2;
                    var wrap = document.createElement('div');
                    wrap.className = 'ai-md-table-wrap';
                    var tbl = document.createElement('table');
                    tbl.className = 'ai-md-table';
                    var thead = document.createElement('thead');
                    var htr = document.createElement('tr');
                    headers.forEach(function (h) {
                        var th = document.createElement('th');
                        appendInlineMarkdown(th, h);
                        htr.appendChild(th);
                    });
                    thead.appendChild(htr);
                    tbl.appendChild(thead);
                    var tbody = document.createElement('tbody');
                    while (i < lines.length && lines[i].trim() && lines[i].indexOf('|') >= 0) {
                        var rowCells = splitTableRow(lines[i]);
                        var tr = document.createElement('tr');
                        for (var cIdx = 0; cIdx < Math.max(headers.length, rowCells.length); cIdx++) {
                            var td = document.createElement('td');
                            appendInlineMarkdown(td, rowCells[cIdx] || '');
                            tr.appendChild(td);
                        }
                        tbody.appendChild(tr);
                        i++;
                    }
                    tbl.appendChild(tbody);
                    wrap.appendChild(tbl);
                    var csv = document.createElement('button');
                    csv.type = 'button';
                    csv.className = 'btn btn-sm btn-ghost';
                    csv.textContent = labelCsv;
                    csv.addEventListener('click', function () {
                        var table = this.previousElementSibling;
                        if (!(table instanceof HTMLTableElement)) { return; }
                        var rows = Array.from(table.rows, function (row) {
                            return Array.from(row.cells, function (cell) {
                                var value = cell.textContent || '';
                                if (/^\s*[=+@-]/.test(value)) { value = "'" + value; }
                                return '"' + value.replace(/"/g, '""') + '"';
                            }).join(',');
                        });
                        var dl = URL.createObjectURL(new Blob(['\uFEFF' + rows.join('\r\n')], { type:'text/csv;charset=utf-8' }));
                        var a = document.createElement('a');
                        a.download = 'report.csv';
                        a.href = dl;
                        a.click();
                        setTimeout(function () { URL.revokeObjectURL(dl); }, 1000);
                    });
                    wrap.appendChild(csv);
                    container.appendChild(wrap);
                    continue;
                }

                // 引用块
                if (trimmed.indexOf('>') === 0) {
                    var qLines: string[] = [];
                    while (i < lines.length && lines[i].trim().indexOf('>') === 0) {
                        qLines.push(lines[i].trim().replace(/^>\s?/, ''));
                        i++;
                    }
                    var bq = document.createElement('blockquote');
                    bq.className = 'ai-md-quote';
                    qLines.forEach(function (ql, idx) {
                        if (idx > 0) { bq.appendChild(document.createElement('br')); }
                        appendInlineMarkdown(bq, ql);
                    });
                    container.appendChild(bq);
                    continue;
                }

                // 无序列表
                if (/^[-*]\s+/.test(trimmed)) {
                    var ul = document.createElement('ul');
                    while (i < lines.length && /^[-*]\s+/.test(lines[i].trim())) {
                        var uli = document.createElement('li');
                        appendInlineMarkdown(uli, lines[i].trim().replace(/^[-*]\s+/, ''));
                        ul.appendChild(uli);
                        i++;
                    }
                    container.appendChild(ul);
                    continue;
                }

                // 有序列表
                if (/^\d+\.\s+/.test(trimmed)) {
                    var ol = document.createElement('ol');
                    while (i < lines.length && /^\d+\.\s+/.test(lines[i].trim())) {
                        var oli = document.createElement('li');
                        appendInlineMarkdown(oli, lines[i].trim().replace(/^\d+\.\s+/, ''));
                        ol.appendChild(oli);
                        i++;
                    }
                    container.appendChild(ol);
                    continue;
                }

                // 普通段落（段内单换行保留 <br>）
                var pLines: string[] = [];
                while (i < lines.length) {
                    var cur = lines[i];
                    var curTrim = cur.trim();
                    if (!curTrim) { break; }
                    if (curTrim.indexOf('```') === 0 || /^(#{1,4})\s+/.test(curTrim) || /^(-{3,}|\*{3,})$/.test(curTrim) ||
                        curTrim.indexOf('>') === 0 || /^[-*]\s+/.test(curTrim) || /^\d+\.\s+/.test(curTrim) ||
                        (curTrim.indexOf('|') >= 0 && i + 1 < lines.length && isTableSepLine(lines[i + 1]))) {
                        break;
                    }
                    pLines.push(cur);
                    i++;
                }
                var p = document.createElement('p');
                pLines.forEach(function (pl, idx) {
                    if (idx > 0) { p.appendChild(document.createElement('br')); }
                    appendInlineMarkdown(p, pl);
                });
                container.appendChild(p);
            }
        }

        function formatToolPillText(raw: string): string {
            var s = (raw || '').trim();
            if (!s) { return ''; }
            var callMatch = /^(?:调用\s+)?([a-zA-Z0-9_]+)[：:]\s*(\{[\s\S]*\})$/.exec(s);
            if (callMatch) {
                var toolName = callMatch[1];
                try {
                    var obj = JSON.parse(callMatch[2]) as Record<string, unknown>;
                    if (toolName === 'call_api' && typeof obj.method === 'string' && typeof obj.path === 'string') {
                        var shortPath = obj.path.replace(/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/gi, '{id}');
                        return obj.method.toUpperCase() + ' ' + shortPath;
                    }
                    if (toolName === 'discover_capabilities') {
                        var dom = typeof obj.domain === 'string' && obj.domain.trim() ? obj.domain.trim() : 'all';
                        return 'discover_capabilities · ' + dom;
                    }
                    if (toolName === 'get_domain_guide' && typeof obj.topic === 'string' && obj.topic.trim()) {
                        return 'get_domain_guide · ' + obj.topic.trim();
                    }
                } catch { /* fall through */ }
            }
            var cleaned = s
                .replace(/"projectId"\s*:\s*"[0-9a-f-]{36}"\s*,?\s*/gi, '')
                .replace(/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/gi, '{id}')
                .replace(/\s+/g, ' ')
                .trim();
            return cleaned.length > 72 ? cleaned.slice(0, 72) + '…' : cleaned;
        }

        // ── 对话渲染（全走安全 DOM，零 innerHTML 注入风险）──
        function scrollStreamToBottom() {
            var stream = host.querySelector<HTMLElement>('.ai-wb-stream');
            if (stream) { stream.scrollTop = stream.scrollHeight; }
        }

        function appendUserBubble(text: string) {
            if (!turnsBox) { return; }
            var el = document.createElement('div');
            el.className = 'ai-wb-msg ai-wb-msg--user';
            el.textContent = text;
            turnsBox.appendChild(el);
            scrollStreamToBottom();
        }

        function appendCompactBanner(text: string) {
            if (!turnsBox) { return; }
            var el = document.createElement('div');
            el.className = 'ai-wb-compact-note';
            el.textContent = text;
            turnsBox.appendChild(el);
            scrollStreamToBottom();
        }

        function createAssistantTurn(): {
            wrap: HTMLElement;
            thinkWrap: HTMLDetailsElement;
            thinkBody: HTMLElement;
            toolsWrap: HTMLElement;
            answerEl: HTMLElement;
        } {
            var wrap = document.createElement('div');
            wrap.className = 'ai-wb-msg ai-wb-msg--ai';

            var thinkWrap = document.createElement('details');
            thinkWrap.className = 'ai-wb-think';
            thinkWrap.hidden = true;
            var thinkSum = document.createElement('summary');
            thinkSum.textContent = '思考过程';
            var thinkBody = document.createElement('div');
            thinkBody.className = 'ai-wb-think-body';
            thinkWrap.appendChild(thinkSum);
            thinkWrap.appendChild(thinkBody);

            var toolsWrap = document.createElement('div');
            toolsWrap.className = 'ai-wb-tool-trace';

            var answerEl = document.createElement('div');
            answerEl.className = 'ai-wb-answer';

            wrap.appendChild(thinkWrap);
            wrap.appendChild(toolsWrap);
            wrap.appendChild(answerEl);
            if (turnsBox) { turnsBox.appendChild(wrap); }
            return { wrap: wrap, thinkWrap: thinkWrap, thinkBody: thinkBody, toolsWrap: toolsWrap, answerEl: answerEl };
        }

        // 仅处理预演协议中的两类明细。未知结构保留可检查的原文。
        function appendBatchTable(box: HTMLElement, card: ActionConfirmCard): boolean {
            const template = host.querySelector<HTMLTemplateElement>('template[data-wb-batch]');
            const diff = card.diffPreview;
            if (!template || !diff || typeof diff !== 'object') return false;
            const importing = card.path === '/api/v1/products/import-drafts';
            const pricing = card.path === '/api/v1/products/variants/bulk-price';
            const rows: unknown = importing && 'rows' in diff ? diff.rows :
                pricing && 'prices' in diff ? diff.prices : null;
            if (!Array.isArray(rows) || !rows.length || rows.length > 100) return false;
            const fragment = template.content.cloneNode(true) as DocumentFragment;
            fragment.querySelectorAll(importing ? '[data-pricing]' : '[data-import]').forEach(el => el.remove());
            const table = fragment.querySelector('table')!;
            const title = fragment.querySelector('strong')!.textContent || '';
            table.setAttribute('aria-label', title);
            fragment.querySelector('.ai-wb-batch-count')!.textContent = String(rows.length);
            const body = table.tBodies[0];
            for (const item of rows as unknown[]) {
                if (!item || typeof item !== 'object' || !('sku' in item) || typeof item.sku !== 'string' ||
                    !('price' in item) || typeof item.price !== 'string') return false;
                const tr = body.insertRow();
                if (importing) {
                    if (!('name' in item) || typeof item.name !== 'string' ||
                        !('slug' in item) || typeof item.slug !== 'string') return false;
                    tr.insertCell().textContent = item.name;
                    tr.insertCell().textContent = item.sku;
                    tr.insertCell().textContent = item.slug;
                } else {
                    if (!('expected' in item) || typeof item.expected !== 'string') return false;
                    tr.insertCell().textContent = item.sku;
                    const old = tr.insertCell();
                    old.className = 'money';
                    old.textContent = '¥' + item.expected;
                }
                const price = tr.insertCell();
                price.className = 'money';
                price.textContent = '¥' + item.price;
            }
            box.classList.add('ai-wb-batch');
            box.append(fragment);
            return true;
        }

        function appendConfirmCard(parent: HTMLElement, card: ActionConfirmCard) {
            const box = document.createElement('div');
            box.className = 'ai-wb-confirm-card';
            if (!appendBatchTable(box, card)) {
                const head = document.createElement('div');
                head.className = 'ai-wb-confirm-head';
                head.textContent = card.summary || ((card.method || '') + ' ' + (card.path || ''));
                box.appendChild(head);
                if (card.diffPreview) {
                    const pre = document.createElement('pre');
                    pre.className = 'ai-wb-confirm-diff';
                    pre.textContent = JSON.stringify(card.diffPreview, null, 2);
                    box.appendChild(pre);
                }
            }
            const decision = host.querySelector<HTMLTemplateElement>('template[data-wb-decision]')!;
            const actions = decision.content.cloneNode(true) as DocumentFragment;
            const okBtn = actions.querySelector<HTMLButtonElement>('[data-ok]')!;
            const cancelBtn = actions.querySelector<HTMLButtonElement>('[data-cancel]')!;
            const stateEl = actions.querySelector<HTMLElement>('[role=status]')!;

            async function sendDecision(verb: string) {
                okBtn.disabled = true;
                cancelBtn.disabled = true;
                try {
                    var resp = await fetch(actionBase + '/' + encodeURIComponent(card.actionId) + '/' + verb, {
                        method: 'POST',
                        credentials: 'same-origin',
                        headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrfToken() },
                    });
                    const reply:unknown=await resp.json();
                    const result=reply&&typeof reply==='object'&&'data' in reply?reply.data:null;
                    const valid=resp.ok && result && typeof result==='object' && 'actionId' in result && result.actionId===card.actionId && 'status' in result;
                    if(valid && result.status===(verb==='confirm'?'executed':'cancelled')){
                        stateEl.textContent = (verb === 'confirm' ? stateEl.dataset.executed : stateEl.dataset.cancelled) || '';
                        okBtn.remove();
                        cancelBtn.remove();
                    }else{
                        stateEl.textContent=valid && 'statusCode' in result && typeof result.statusCode==='number' && result.statusCode>=400?
                            'HTTP '+result.statusCode:resp.ok?'error':'HTTP '+resp.status;
                    }
                    void refreshTaskList();
                } catch {
                    stateEl.textContent = 'error';
                    okBtn.disabled = false;
                    cancelBtn.disabled = false;
                }
            }
            okBtn.addEventListener('click', function () { void sendDecision('confirm'); });
            cancelBtn.addEventListener('click', function () { void sendDecision('cancel'); });

            box.appendChild(actions);
            parent.appendChild(box);
        }

        function appendPreviewCard(parent: HTMLElement, pv: PreviewCard) {
            var box = document.createElement('div');
            box.className = 'ai-wb-preview-card';
            var title = document.createElement('strong');
            title.textContent = pv.title || pv.path || 'Preview';
            box.appendChild(title);
            if (pv.summary) {
                var p = document.createElement('p');
                p.className = 'text-mute text-sm';
                p.textContent = pv.summary;
                box.appendChild(p);
            }
            if (pv.previewUrl && pv.previewUrl.startsWith('/') && isSafeHref(pv.previewUrl) && new URL(pv.previewUrl, global.location.origin).origin === global.location.origin) {
                var link = document.createElement('a');
                link.href = pv.previewUrl;
                link.target = '_blank';
                link.rel = 'noopener noreferrer';
                link.textContent = labelPreview;
                box.appendChild(link);
            }
            parent.appendChild(box);
        }

        function renderHistoricalEvents(items: SessionEventRow[]) {
            if (!turnsBox) { return; }
            turnsBox.textContent = '';
            items.forEach(function (ev) {
                if (ev.kind === 'user') {
                    appendUserBubble(ev.content);
                } else if (ev.kind === 'compact_summary') {
                    appendCompactBanner(ev.content);
                } else if (ev.kind === 'assistant') {
                    var t = createAssistantTurn();
                    if (ev.meta && typeof ev.meta.reasoning === 'string' && ev.meta.reasoning.trim()) {
                        t.thinkWrap.hidden = false;
                        t.thinkBody.textContent = ev.meta.reasoning;
                    }
                    renderMarkdownInto(t.answerEl, ev.content);
                } else if (ev.kind === 'tool' && ev.content) {
                    var pill = document.createElement('div');
                    pill.className = 'ai-wb-tool-pill';
                    pill.textContent = formatToolPillText(ev.content);
                    pill.title = ev.content;
                    turnsBox!.appendChild(pill);
                }
            });
            scrollStreamToBottom();
        }

        // ── 右侧会话栏 ──
        function makeArchiveSvg(archived: boolean): SVGSVGElement {
            var ns = 'http://www.w3.org/2000/svg';
            var svg = document.createElementNS(ns, 'svg') as SVGSVGElement;
            svg.setAttribute('viewBox', '0 0 24 24');
            svg.setAttribute('fill', 'none');
            svg.setAttribute('stroke', 'currentColor');
            svg.setAttribute('stroke-width', '2');
            svg.setAttribute('stroke-linecap', 'round');
            svg.setAttribute('stroke-linejoin', 'round');
            svg.setAttribute('aria-hidden', 'true');
            var rect = document.createElementNS(ns, 'rect');
            rect.setAttribute('width', '20');
            rect.setAttribute('height', '5');
            rect.setAttribute('x', '2');
            rect.setAttribute('y', '3');
            rect.setAttribute('rx', '1');
            svg.appendChild(rect);
            var p1 = document.createElementNS(ns, 'path');
            p1.setAttribute('d', 'M4 8v11a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8');
            svg.appendChild(p1);
            var p2 = document.createElementNS(ns, 'path');
            p2.setAttribute('d', archived ? 'M12 17v-6m-3 3 3-3 3 3' : 'M10 12h4');
            svg.appendChild(p2);
            return svg;
        }

        function syncActiveTaskButtons() {
            if (!listBox) { return; }
            listBox.querySelectorAll<HTMLElement>('.ai-wb-task-row').forEach(function (row) {
                row.classList.toggle('is-active', row.getAttribute('data-task-id') === activeTaskID);
            });
            listBox.querySelectorAll<HTMLButtonElement>('.ai-wb-task-item').forEach(function (el) {
                el.classList.toggle('is-active', el.getAttribute('data-task-id') === activeTaskID);
            });
        }

        function renderEmptyTasks() {
            if (!listBox) { return; }
            if (railFilter === 'active' && initialEmptyHTML) { listBox.innerHTML = initialEmptyHTML; return; }
            var wrap = document.createElement('div');
            wrap.className = 'ai-wb-empty';
            var empty = document.createElement('p');
            empty.className = 'text-mute text-sm';
            empty.textContent = railFilter === 'archived' ? labelEmptyArchived : labelEmptySessions;
            wrap.appendChild(empty);
            listBox.appendChild(wrap);
        }

        function clearCurrentStage() {
            if (streamAbort) { streamAbort.abort(); streamAbort = null; }
            if (taskStreamAbort) { taskStreamAbort.abort(); taskStreamAbort = null; }
            setStreaming(false);
            activeTaskID = '';
            activeSessionID = 0;
            if (detailBox) { detailBox.textContent = ''; }
            if (turnsBox) { turnsBox.textContent = ''; }
            if (eventsOut) { eventsOut.textContent = ''; }
            if (btwOut) { btwOut.textContent = ''; }
            syncActiveTaskButtons();
            setStageTask(false);
            resetTelemetry();
            void refreshContextStatus();
            try {
                var url = new URL(global.location.href);
                url.searchParams.delete('task');
                global.history.pushState({ homeTab: activeTab, task: '' }, '', url.toString());
            } catch { /* ignore */ }
        }

        async function refreshTaskList() {
            if (!listBox) { return; }
            try {
                var url = new URL(tasksURL, global.location.origin);
                url.searchParams.set('archived', railFilter === 'archived' ? '1' : '0');
                var resp = await fetch(url.toString(), { credentials: 'same-origin' });
                if (!resp.ok) { return; }
                var payload = await resp.json() as { data?: TaskCountsResp };
                var data = payload && payload.data ? payload.data : {};
                if (countRunning) { countRunning.textContent = String(data.running || 0); }
                if (countConfirm) { countConfirm.textContent = String(data.waitingConfirm || 0); }
                if (countArchived) { countArchived.textContent = String(data.archivedCount || 0); }

                listBox.textContent = '';
                var rows = Array.isArray(data.tasks) ? data.tasks : [];
                if (!rows.length) { renderEmptyTasks(); return; }
                rows.forEach(function (t) {
                    var row = document.createElement('div');
                    row.className = 'ai-wb-task-row' + (t.id === activeTaskID ? ' is-active' : '');
                    row.setAttribute('data-task-id', t.id);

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

                    var isArch = Boolean(t.archived);
                    var archBtn = document.createElement('button');
                    archBtn.type = 'button';
                    archBtn.className = 'ai-wb-task-archive-btn';
                    archBtn.setAttribute('data-task-archive', t.id);
                    archBtn.title = isArch ? labelUnarchive : labelArchive;
                    archBtn.setAttribute('aria-label', isArch ? labelUnarchive : labelArchive);
                    archBtn.appendChild(makeArchiveSvg(isArch));
                    archBtn.addEventListener('click', async function (ev) {
                        ev.stopPropagation();
                        archBtn.disabled = true;
                        try {
                            var ar = await fetch(tasksURL + '/' + encodeURIComponent(t.id) + '/archive', {
                                method: 'POST',
                                credentials: 'same-origin',
                                headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrfToken() },
                                body: JSON.stringify({ archived: !isArch }),
                            });
                            if (!ar.ok) { archBtn.disabled = false; return; }
                            if (!isArch && activeTaskID === t.id) {
                                clearCurrentStage();
                            }
                            void refreshTaskList();
                        } catch {
                            archBtn.disabled = false;
                        }
                    });

                    row.appendChild(item);
                    row.appendChild(archBtn);
                    listBox!.appendChild(row);
                });
            } catch { /* ignore */ }
        }

        async function openTask(id: string) {
            if (taskStreamAbort) { taskStreamAbort.abort(); taskStreamAbort = null; }
            if (!detailBox || !id) { return; }
            if (streamAbort) { streamAbort.abort(); streamAbort = null; setStreaming(false); }
            activeSessionID = 0;
            activeTaskID = id;
            const request = taskStreamAbort = new AbortController();
            try {
                var resp = await fetch(tasksURL + '/' + encodeURIComponent(id) + '/turns', { credentials: 'same-origin', signal: request.signal });
                if (!resp.ok) { return; }
                var payload = await resp.json() as { data?: { task?: TaskRow; sessionId?: number; items?: SessionEventRow[]; context?: ContextStatus; telemetry?: TelemetryResp } };
                var data = payload && payload.data;
                if (!data || !data.task || data.task.id !== id || request.signal.aborted || activeTaskID !== id) { return; }
                var t = data.task;
                projectId = typeof t.projectId === 'string' ? t.projectId : '';
                siteId = typeof t.siteId === 'string' ? t.siteId : '';
                if (projectSelect) projectSelect.value = projectId;
                renderAttachedChips();
                activeSessionID = data.sessionId || t.sessionId || 0;
                setStageTask(true);
                syncActiveTaskButtons();

                detailBox.textContent = '';
                var h = document.createElement('strong');
                h.textContent = t.goal;
                var meta = document.createElement('p');
                meta.className = 'text-mute text-sm';
                meta.textContent = 'ID: ' + t.id.slice(0, 8) + ' · v' + t.planVersion + ' · ' + t.status;
                detailBox.appendChild(h);
                detailBox.appendChild(meta);

                if (eventsOut) { eventsOut.textContent = ''; }
                renderHistoricalEvents(Array.isArray(data.items) ? data.items : []);
                if (data.context) { applyContextStatus(data.context); }
                else { void refreshContextStatus(); }
                if (data.telemetry) { applyTelemetry(data.telemetry); }
                else { resetTelemetry(); }
            } catch { /* ignore */ }
        }

        // ── 真实流式发消息（对接 /admin/ai/workbench/stream SSE）──
        async function submitTask() {
            if (isStreaming) {
                if (activeTaskID) {
                    void fetch(tasksURL + '/' + encodeURIComponent(activeTaskID) + '/control', {
                        method: 'POST', credentials:'same-origin', headers:{ 'Content-Type':'application/json', 'X-CSRF-Token':csrfToken() },
                        body:JSON.stringify({action:'cancel'})
                    }).then(function () { void refreshTaskList(); });
                }
                if (streamAbort) { streamAbort.abort(); streamAbort = null; }
                setStreaming(false);
                return;
            }
            if (!taskInput) { return; }
            var workflow = selectedWorkflow;
            var goal = taskInput.value.trim();
            if (!goal) { return; }
            closePopovers();
            taskInput.value = '';
            if (jump) {
                var found = false;
                jump.querySelectorAll<HTMLAnchorElement>('a').forEach(function (a) {
                    var name = (a.textContent || '').trim().replace(/管理$|分析$/, '');
                    a.hidden = !name || !goal.toLowerCase().includes(name.toLowerCase());
                    if (!a.hidden) { found = true; }
                });
                jump.hidden = !found;
            }
            setStageTask(true);
            appendUserBubble(goal);

            var turn = createAssistantTurn();
            var rawAnswer = '';
            var rawThink = '';
            var answerRaf = 0;
            function flushAnswer() {
                if (!rawAnswer) return;
                if (answerRaf) { cancelAnimationFrame(answerRaf); answerRaf = 0; }
                renderMarkdownInto(turn.answerEl, rawAnswer);
            }
            function scheduleAnswer() {
                if (answerRaf) { return; }
                answerRaf = requestAnimationFrame(function () {
                    answerRaf = 0;
                    renderMarkdownInto(turn.answerEl, rawAnswer);
                    scrollStreamToBottom();
                });
            }
            var liveToolSteps = 0;
            var streamStartedAt = Date.now();
            var sentFile = attachment;
            if (sentFile) { attachment = null; }
            var sentImages = attachedImages.map(function (im) { return im.data; });
            var sentLabels = attachedImages.map(function (im) { return im.name; });
            var sentSkill = selectedSkillKey;
            var sentNote = ctxNoteInput ? ctxNoteInput.value.trim() : '';

            attachedImages = [];
            selectedSkillKey = '';
            selectedSkillName = '';
            if (ctxNoteInput) { ctxNoteInput.value = ''; }
            renderAttachedChips();

            var controller = new AbortController();
            streamAbort = controller;
            setStreaming(true);

            try {
                var resp = await fetch(streamURL, {
                    method: 'POST',
                    credentials: 'same-origin',
                    signal: streamAbort.signal,
                    headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrfToken() },
                    body: JSON.stringify({
                        taskId: activeTaskID,
                        sessionId: activeSessionID,
                        providerKey: selectedProvider,
                        model: selectedModel,
                        reasoningEffort: selectedEffort,
                        executionMode: selectedMode,
                        assistMode: workflow,
                        fileText: sentFile?.content,
                        fileName: sentFile?.name,
                        autoCompact: autoCompact,
                        compactThresholdPct: 80,
                        projectId: projectId,
                        siteId: siteId,
                        skillKey: sentSkill,
                        contextNote: sentNote,
                        input: goal,
                        images: sentImages,
                        imageLabels: sentLabels,
                    }),
                });
                if (!resp.ok || !resp.body) {
                    turn.answerEl.textContent = 'HTTP ' + resp.status;
                    return;
                }
                var reader = resp.body.getReader();
                var decoder = new TextDecoder();
                var buffer = '';

                while (true) {
                    var step = await reader.read();
                    if (streamAbort !== controller) { return; }
                    if (step.done) { break; }
                    buffer += decoder.decode(step.value, { stream: true });
                    var parts = buffer.split('\n\n');
                    buffer = parts.pop() || '';
                    parts.forEach(function (frame) {
                        var line = frame.trim();
                        if (line.indexOf('data:') !== 0) { return; }
                        var jsonStr = line.slice(5).trim();
                        if (!jsonStr) { return; }
                        var chunk: StreamChunk;
                        try { chunk = JSON.parse(jsonStr) as StreamChunk; } catch { return; }

                        if (chunk.taskId && !activeTaskID) { activeTaskID = chunk.taskId; }
                        if (chunk.sessionId && chunk.sessionId > 0) { activeSessionID = chunk.sessionId; }

                        if (chunk.kind === 'advice' && chunk.text) {
                            const details = document.createElement('details');
                            const summary = document.createElement('summary');
                            summary.textContent = labelTeam;
                            const body = document.createElement('div');
                            body.className = 'ai-wb-note';
                            body.textContent = chunk.text;
                            details.append(summary, body);
                            turn.toolsWrap.append(details);
                        } else if (chunk.kind === 'assist_error') {
                            turn.answerEl.textContent = chunk.text || labelFailed;
                            turn.answerEl.classList.add('ai-wb-note');
                            if (taskInput && !taskInput.value) { taskInput.value = goal; }
                        } else if (chunk.kind === 'reasoning' && chunk.text) {
                            rawThink += chunk.text;
                            turn.thinkWrap.hidden = false;
                            turn.thinkBody.textContent = rawThink;
                        } else if (chunk.kind === 'text' && chunk.text) {
                            rawAnswer += chunk.text;
                            scheduleAnswer();
                        } else if (chunk.kind === 'tool' && chunk.text) {
                            liveToolSteps++;
                            var pill = document.createElement('div');
                            pill.className = 'ai-wb-tool-pill';
                            pill.textContent = formatToolPillText(chunk.text);
                            pill.title = chunk.text;
                            turn.toolsWrap.appendChild(pill);
                            if (telTurnsEl) {
                                var curTurns = turnsBox ? turnsBox.querySelectorAll('.ai-wb-msg--user').length : 1;
                                telTurnsEl.textContent = curTurns + ' ' + labelTurns + ' ' + liveToolSteps + ' ' + labelSteps;
                            }
                        } else if (chunk.kind === 'compact' && chunk.text) {
                            appendCompactBanner(chunk.text);
                        } else if (chunk.kind === 'action_confirm' && chunk.actionConfirm) {
                            appendConfirmCard(turn.wrap, chunk.actionConfirm);
                        } else if (chunk.kind === 'preview' && chunk.preview) {
                            appendPreviewCard(turn.wrap, chunk.preview);
                        } else if (chunk.kind === 'context' && chunk.context) {
                            applyContextStatus(chunk.context);
                        } else if (chunk.kind === 'done') {
                            if (!rawAnswer && chunk.text) { rawAnswer = chunk.text; }
                            flushAnswer();
                            if (chunk.context) { applyContextStatus(chunk.context); }
                            if (chunk.telemetry) {
                                applyTelemetry(chunk.telemetry);
                            } else {
                                var elapsedSec = Math.max(0.2, (Date.now() - streamStartedAt) / 1000);
                                var estOut = Math.round((rawAnswer.length + rawThink.length) / 2);
                                if (telSpeedEl && estOut > 0) {
                                    telSpeedEl.textContent = (estOut / elapsedSec).toFixed(1).replace(/\.0$/, '') + ' tok/s';
                                }
                            }
                        } else if (chunk.kind === 'error') {
                            turn.answerEl.textContent = chunk.text || 'Error';
                        }
                        scrollStreamToBottom();
                    });
                }
                void refreshTaskList();
            } catch (err) {
                var e = err as { name?: string };
                if (e && e.name !== 'AbortError') {
                    turn.answerEl.textContent = 'Connection interrupted';
                }
            } finally {
                if (streamAbort !== controller) { return; }
                streamAbort = null;
                setWorkflow('standard');
                setStreaming(false);
            }
        }

        if (newTaskBtn) {
            newTaskBtn.addEventListener('click', function () {
                if (streamAbort) { streamAbort.abort(); streamAbort = null; }
                if (taskStreamAbort) { taskStreamAbort.abort(); taskStreamAbort = null; }
                setStreaming(false);
                activeTaskID = '';
                if (jump) { jump.hidden = true; }
                attachment = null;
                setWorkflow('standard');
                activeSessionID = 0;
                if (detailBox) { detailBox.textContent = ''; }
                if (turnsBox) { turnsBox.textContent = ''; }
                if (eventsOut) { eventsOut.textContent = ''; }
                if (btwOut) { btwOut.textContent = ''; }
                syncActiveTaskButtons();
                setStageTask(false);
                resetTelemetry();
                void refreshContextStatus();
                void loadBootstrap();
                try {
                    var url = new URL(global.location.href);
                    url.searchParams.delete('task');
                    global.history.pushState({ homeTab: activeTab, task: '' }, '', url.toString());
                } catch { /* ignore */ }
                if (taskInput) { taskInput.focus(); }
            });
        }

        host.querySelectorAll<HTMLButtonElement>('[data-wb-prompt]').forEach(bindPromptChip);

        if (rewindBtn) {
            rewindBtn.addEventListener('click', async function () {
                if (isStreaming || (!activeSessionID && !activeTaskID)) { return; }
                rewindBtn!.disabled = true;
                try {
                    var resp = await fetch(rewindURL, {
                        method: 'POST',
                        credentials: 'same-origin',
                        headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrfToken() },
                        body: JSON.stringify({
                            sessionId: activeSessionID,
                            taskId: activeTaskID,
                            providerKey: selectedProvider,
                            model: selectedModel,
                        }),
                    });
                    if (!resp.ok) { return; }
                    var payload = await resp.json() as { data?: { rewound?: boolean; restoredInput?: string; items?: SessionEventRow[]; context?: ContextStatus; telemetry?: TelemetryResp } };
                    var d = payload && payload.data;
                    if (!d || !d.rewound) { return; }
                    var nextItems = Array.isArray(d.items) ? d.items : [];
                    renderHistoricalEvents(nextItems);
                    if (nextItems.length === 0) {
                        setStageTask(false);
                    }
                    if (d.context) { applyContextStatus(d.context); }
                    if (d.telemetry) { applyTelemetry(d.telemetry); }
                    if (taskInput && d.restoredInput) {
                        taskInput.value = d.restoredInput;
                        taskInput.focus();
                    }
                    void refreshTaskList();
                } catch { /* ignore */ } finally {
                    rewindBtn!.disabled = isStreaming;
                }
            });
        }

        if (exportJsonBtn) {
            exportJsonBtn.addEventListener('click', async function () {
                if (!activeSessionID && !activeTaskID) { return; }
                try {
                    var url = new URL(exportURL, global.location.origin);
                    if (activeSessionID > 0) { url.searchParams.set('sessionId', String(activeSessionID)); }
                    if (activeTaskID) { url.searchParams.set('taskId', activeTaskID); }
                    var resp = await fetch(url.toString(), { credentials: 'same-origin' });
                    if (!resp.ok) { return; }
                    var blob = await resp.blob();
                    var dl = URL.createObjectURL(blob);
                    var a = document.createElement('a');
                    a.href = dl;
                    a.download = 'ai-session-' + (activeSessionID || activeTaskID.slice(0, 8)) + '.json';
                    document.body.appendChild(a);
                    a.click();
                    document.body.removeChild(a);
                    setTimeout(function () { URL.revokeObjectURL(dl); }, 1000);
                } catch { /* ignore */ }
            });
        }

        if (taskCreateBtn) {
            taskCreateBtn.addEventListener('click', function () { void submitTask(); });
        }
        if (taskInput) {
            taskInput.addEventListener('input', function () {
                if (taskInput!.value === '/') {
                    togglePopover('attach');
                }
            });
            taskInput.addEventListener('paste', function (e: ClipboardEvent) {
                if (e.clipboardData && e.clipboardData.files && e.clipboardData.files.length > 0) {
                    appendImages(e.clipboardData.files);
                }
            });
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
                    renderMarkdownInto(bOut, (payload && payload.data && payload.data.answer) || '');
                    bIn.value = '';
                } catch { /* ignore */ }
            });
            bIn.addEventListener('keydown', function (e: KeyboardEvent) {
                if (e.key !== 'Enter' || e.isComposing || e.keyCode === 229) { return; }
                e.preventDefault();
                bBtn.click();
            });
        }

        syncControlLabels();
        setStageTask(activeTaskID !== '');
        if (activeTab === 'ai') {
            void loadBootstrap();
            void refreshTaskList();
            if (activeTaskID) { void openTask(activeTaskID); }
        }

        global.addEventListener('beforeunload', function () {
            if (streamAbort) { streamAbort.abort(); }
            if (taskStreamAbort) { taskStreamAbort.abort(); }
        });
    }

    if (global.WBUI && global.WBUI.register) {
        global.WBUI.register(function (root: ParentNode) {
            root.querySelectorAll('[data-home-tabs]').forEach(initHomeTabs);
        });
    }
})(window as WBUIGlobalHost);
