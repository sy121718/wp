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
        diff?: Record<string, unknown>;
    }

    interface PreviewCard {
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
        id: string;
        goal: string;
        status: string;
        planVersion: number;
        sessionId?: number;
        sourceEntry?: string;
        stopReason?: string;
    }

    interface TaskCountsResp {
        running?: number;
        waitingConfirm?: number;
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
        var projectNameMap: Record<string, string> = {};

        var prefs = loadPrefs();
        var selectedProvider = prefs.providerKey || '';
        var selectedModel = prefs.model || '';
        var selectedEffort = prefs.reasoningEffort || 'auto';
        var selectedMode = prefs.executionMode || 'confirm';
        var autoCompact = prefs.autoCompact !== false;
        var selectedSkillKey = '';
        var selectedSkillName = '';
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

        function setStreaming(active: boolean) {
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
                    telCacheEl.textContent = labelCache + ' ' + hit.toFixed(hit >= 10 || hit === 0 ? 0 : 1) + '%';
                } else {
                    telCacheEl.textContent = labelCache + ' —';
                }
            }
        }

        function closePopovers() {
            openPopover = '';
            host.querySelectorAll<HTMLElement>('[data-wb-popover]').forEach(function (el) { el.hidden = true; });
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
            if (pop) { pop.hidden = false; }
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
                    projectId = '';
                    siteId = '';
                    if (projectSelect) { projectSelect.value = ''; }
                    renderAttachedChips();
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
                if (payload && payload.data) { applyContextStatus(payload.data); }
            } catch { /* ignore */ }
        }

        async function loadBootstrap() {
            try {
                var url = new URL(bootstrapURL, global.location.origin);
                if (projectId) { url.searchParams.set('projectId', projectId); }
                var resp = await fetch(url.toString(), { credentials: 'same-origin' });
                if (!resp.ok) { return; }
                var payload = await resp.json() as { data?: BootstrapResp };
                var data = payload && payload.data ? payload.data : {};
                bootstrapLoaded = true;
                providersData = Array.isArray(data.providers) ? data.providers : [];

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
                projectId = projectSelect!.value;
                if (!projectId) { siteId = ''; }
                renderAttachedChips();
            });
        }
        if (refreshBootBtn) {
            refreshBootBtn.addEventListener('click', function () { void loadBootstrap(); });
        }

        function appendImages(files: FileList | null) {
            if (!files) { return; }
            for (var i = 0; i < files.length && attachedImages.length < 4; i++) {
                (function (file: File) {
                    if (!file.type || file.type.indexOf('image/') !== 0) { return; }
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

        // ── 对话渲染（全走 textContent，零 innerHTML 注入风险）──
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

        function appendConfirmCard(parent: HTMLElement, card: ActionConfirmCard) {
            var box = document.createElement('div');
            box.className = 'ai-wb-confirm-card';
            var head = document.createElement('div');
            head.className = 'ai-wb-confirm-head';
            head.textContent = card.summary || ((card.method || '') + ' ' + (card.path || ''));
            box.appendChild(head);

            if (card.diff) {
                var pre = document.createElement('pre');
                pre.className = 'ai-wb-confirm-diff';
                pre.textContent = JSON.stringify(card.diff, null, 2);
                box.appendChild(pre);
            }

            var actions = document.createElement('div');
            actions.className = 'ai-wb-confirm-actions';
            var okBtn = document.createElement('button');
            okBtn.type = 'button';
            okBtn.className = 'btn btn-sm btn-primary';
            okBtn.textContent = '确认执行';
            var cancelBtn = document.createElement('button');
            cancelBtn.type = 'button';
            cancelBtn.className = 'btn btn-sm btn-ghost';
            cancelBtn.textContent = '取消';
            var stateEl = document.createElement('span');
            stateEl.className = 'text-mute text-sm';

            async function sendDecision(verb: string) {
                okBtn.disabled = true;
                cancelBtn.disabled = true;
                try {
                    var resp = await fetch(actionBase + '/' + encodeURIComponent(card.actionId) + '/' + verb, {
                        method: 'POST',
                        credentials: 'same-origin',
                        headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrfToken() },
                    });
                    stateEl.textContent = resp.ok ? (verb === 'confirm' ? '已执行' : '已取消') : ('HTTP ' + resp.status);
                    void refreshTaskList();
                } catch {
                    stateEl.textContent = 'error';
                    okBtn.disabled = false;
                    cancelBtn.disabled = false;
                }
            }
            okBtn.addEventListener('click', function () { void sendDecision('confirm'); });
            cancelBtn.addEventListener('click', function () { void sendDecision('cancel'); });

            actions.appendChild(okBtn);
            actions.appendChild(cancelBtn);
            actions.appendChild(stateEl);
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
                    t.answerEl.textContent = ev.content;
                } else if (ev.kind === 'tool' && ev.content) {
                    var pill = document.createElement('div');
                    pill.className = 'ai-wb-tool-pill';
                    pill.textContent = ev.content.slice(0, 140);
                    turnsBox!.appendChild(pill);
                }
            });
            scrollStreamToBottom();
        }

        // ── 右侧任务栏 ──
        function syncActiveTaskButtons() {
            if (!listBox) { return; }
            listBox.querySelectorAll<HTMLButtonElement>('.ai-wb-task-item').forEach(function (el) {
                el.classList.toggle('is-active', el.getAttribute('data-task-id') === activeTaskID);
            });
        }

        function renderEmptyTasks() {
            if (!listBox) { return; }
            if (initialEmptyHTML) { listBox.innerHTML = initialEmptyHTML; return; }
            var wrap = document.createElement('div');
            wrap.className = 'ai-wb-empty';
            var empty = document.createElement('p');
            empty.className = 'text-mute text-sm';
            empty.textContent = host.getAttribute('data-empty-tasks') || '暂无任务';
            wrap.appendChild(empty);
            listBox.appendChild(wrap);
        }

        async function refreshTaskList() {
            if (!listBox) { return; }
            try {
                var url = new URL(tasksURL, global.location.origin);
                var resp = await fetch(url.toString(), { credentials: 'same-origin' });
                if (!resp.ok) { return; }
                var payload = await resp.json() as { data?: TaskCountsResp };
                var data = payload && payload.data ? payload.data : {};
                if (countRunning) { countRunning.textContent = String(data.running || 0); }
                if (countConfirm) { countConfirm.textContent = String(data.waitingConfirm || 0); }

                listBox.textContent = '';
                var rows = Array.isArray(data.tasks) ? data.tasks : [];
                if (!rows.length) { renderEmptyTasks(); return; }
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
                var resp = await fetch(tasksURL + '/' + encodeURIComponent(id) + '/turns', { credentials: 'same-origin' });
                if (!resp.ok) { return; }
                var payload = await resp.json() as { data?: { task?: TaskRow; sessionId?: number; items?: SessionEventRow[]; context?: ContextStatus; telemetry?: TelemetryResp } };
                var data = payload && payload.data;
                if (!data || !data.task) { return; }
                var t = data.task;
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
                if (streamAbort) { streamAbort.abort(); streamAbort = null; }
                setStreaming(false);
                return;
            }
            if (!taskInput) { return; }
            var goal = taskInput.value.trim();
            if (!goal) { return; }
            closePopovers();
            taskInput.value = '';
            setStageTask(true);
            appendUserBubble(goal);

            var turn = createAssistantTurn();
            var rawAnswer = '';
            var rawThink = '';
            var liveToolSteps = 0;
            var streamStartedAt = Date.now();
            var sentImages = attachedImages.map(function (im) { return im.data; });
            var sentLabels = attachedImages.map(function (im) { return im.name; });
            var sentSkill = selectedSkillKey;
            var sentNote = ctxNoteInput ? ctxNoteInput.value.trim() : '';

            attachedImages = [];
            selectedSkillKey = '';
            selectedSkillName = '';
            if (ctxNoteInput) { ctxNoteInput.value = ''; }
            renderAttachedChips();

            streamAbort = new AbortController();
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

                        if (chunk.kind === 'reasoning' && chunk.text) {
                            rawThink += chunk.text;
                            turn.thinkWrap.hidden = false;
                            turn.thinkBody.textContent = rawThink;
                        } else if (chunk.kind === 'text' && chunk.text) {
                            rawAnswer += chunk.text;
                            turn.answerEl.textContent = rawAnswer;
                        } else if (chunk.kind === 'tool' && chunk.text) {
                            liveToolSteps++;
                            var pill = document.createElement('div');
                            pill.className = 'ai-wb-tool-pill';
                            pill.textContent = chunk.text;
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
                            if (!rawAnswer && chunk.text) { turn.answerEl.textContent = chunk.text; }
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
                streamAbort = null;
                setStreaming(false);
            }
        }

        if (newTaskBtn) {
            newTaskBtn.addEventListener('click', function () {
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
