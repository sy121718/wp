import { bindPublicSearch, documentTools, readAttachment, FileReadError } from './resources';
import { bindSkills } from './skills';
import { bindWorkflows } from './workflow';
import { bindReports, type Workflow } from './reports';
import { prepareManager } from './manage';
import { bindSessionRail } from './session-rail';
import { isSafeHref, renderMarkdownInto } from './markdown';

import { isBootstrap, isChunk, isSummary, isTurns, responseData, type ActionCard as ActionConfirmCard, type EventRow as SessionEventRow } from './protocol';
import type { WorkbenchWorkflowStep, WorkbenchProjectItem, WorkbenchSiteItem, WorkbenchProvider, SessionContextStatusResp as ContextStatus, SessionTelemetryResp as TelemetryResp } from '../ui/browser-contracts.generated';
import type { PreviewCardResp as PreviewCard, WorkbenchStreamReq } from '../ui/application-json.generated';

(function (global: WBUIGlobalHost) {
    'use strict';
    const { pageToken } = global.WBUI as WBUIRuntime;

    interface WorkbenchPrefs {
        providerKey?: string;
        model?: string;
        reasoningEffort?: string;
        executionMode?: string;
        autoCompact?: boolean;
    }

    var PREFS_KEY = 'gowp.ai.wb.prefs.v1';
    var RING_CIRCUMFERENCE = 2 * Math.PI * 9;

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

    function initWorkbench(root: Element) {
        var host = root as HTMLElement;
        if (host.dataset.homeTabsBound === '1') { return; }
        host.dataset.homeTabsBound = '1';

        var projectId = host.getAttribute('data-project-id') || '';
        var siteId = host.getAttribute('data-site-id') || '';
        var activeTaskID = host.getAttribute('data-initial-task-id') || '';
        var activeSessionID = 0;

        var shell = host.querySelector<HTMLElement>('[data-wb-bootstrap-url]');
        const historyAllowed = !shell?.hasAttribute('data-wb-no-history');
        const statusAllowed = !shell?.hasAttribute('data-wb-no-status');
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
        var labelTurns = (shell && shell.getAttribute('data-wb-label-turns')) || '轮';
        var labelSteps = (shell && shell.getAttribute('data-wb-label-steps')) || '次工具调用';
        var labelCache = (shell && shell.getAttribute('data-wb-label-cache')) || '缓存命中';
        var labelCsv = (shell && shell.getAttribute('data-wb-label-csv')) || 'CSV';
        var labelPreview = (shell && shell.getAttribute('data-wb-label-preview')) || '';
        var labelFileErr = (shell && shell.getAttribute('data-wb-label-fileerr')) || '';
        var labelCacheMiss = (shell && shell.getAttribute('data-wb-label-cache-miss')) || '';
        var labelFailed = (shell && shell.getAttribute('data-wb-label-failed')) || '';
        var labelTeam = (shell && shell.getAttribute('data-wb-label-team')) || '团队协作';

        var prefs = loadPrefs();
        var selectedProvider = prefs.providerKey || '';
        var selectedModel = prefs.model || '';
        var selectedEffort = prefs.reasoningEffort || 'auto';
        var selectedMode = prefs.executionMode === 'full' ? 'confirm' : prefs.executionMode || 'confirm';
        var autoCompact = prefs.autoCompact !== false;
        var attachment: {name:string; content:string} | null = null;
        var fileError = host.querySelector<HTMLElement>('[data-wb-file-error]');
        var jump = host.querySelector<HTMLElement>('[data-wb-jump]');
        var attachedImages: Array<{ data: string; name: string }> = [];
        var bootstrapLoaded = false;
        var providersData: WorkbenchProvider[] = [];
        var streamAbort: AbortController | null = null;
        var taskStreamAbort: AbortController | null = null;
        var isStreaming = false;
        var openPopover = '';
        let canSend = !activeTaskID;
        let taskStatus = '';
        let followTimer: number | undefined;
        let followRequest: AbortController | undefined;
        let stopping = false;
        let decisionPending = false;
        let taskVersion = 0;
        const drafts = new Map<string, {input:string; workflow?:Workflow}>();
        const isActive = () => host.isConnected && host.dataset.activeTab === 'ai' && !document.hidden;
        const bootstrapError = host.querySelector<HTMLElement>('[data-wb-bootstrap-error]');
        const refreshTaskBtn = host.querySelector<HTMLButtonElement>('[data-wb-refresh-task]');
        const goalEl = host.querySelector<HTMLElement>('[data-wb-task-goal]');
        const stateEl = host.querySelector<HTMLElement>('[data-wb-task-state]');
        const noteEl = host.querySelector<HTMLElement>('[data-wb-task-note]');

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

        // ── AI 工作台 DOM 引用 ──
        var stage = host.querySelector<HTMLElement>('[data-wb-stage]');
        var newTaskBtn = host.querySelector<HTMLButtonElement>('[data-wb-new-task]');
        var exportJsonBtn = host.querySelector<HTMLButtonElement>('[data-wb-export-json]');
        var rewindBtn = host.querySelector<HTMLButtonElement>('[data-wb-rewind]');
        var telTurnsEl = host.querySelector<HTMLElement>('[data-wb-tel-turns]');
        var telSpeedEl = host.querySelector<HTMLElement>('[data-wb-tel-speed]');
        var telTokensEl = host.querySelector<HTMLElement>('[data-wb-tel-tokens]');
        var telCacheEl = host.querySelector<HTMLElement>('[data-wb-tel-cache]');
        var detailBox = host.querySelector<HTMLElement>('[data-wb-task-detail]');
        var turnsBox = host.querySelector<HTMLElement>('[data-wb-turns]');
        var eventsOut = host.querySelector<HTMLElement>('[data-wb-events]');
        var taskInput = host.querySelector<HTMLTextAreaElement>('[data-wb-task-input]');
        var taskCreateBtn = host.querySelector<HTMLButtonElement>('[data-wb-task-create]');
        var sendLabel = host.querySelector<HTMLElement>('[data-wb-send-label]');
        var attachedBox = host.querySelector<HTMLElement>('[data-wb-attached]');
        var fileInput = host.querySelector<HTMLInputElement>('[data-wb-file-input]');
        var pickImagesBtn = host.querySelector<HTMLButtonElement>('[data-wb-pick-images]');
        const projectSelect = host.querySelector<HTMLSelectElement>('[data-wb-project-select]');
        const siteSelect = host.querySelector<HTMLSelectElement>('[data-wb-site-select]');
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

        if (autoCompactCheck) {
            autoCompactCheck.checked = autoCompact;
            autoCompactCheck.addEventListener('change', function () {
                autoCompact = autoCompactCheck!.checked;
                persistPrefs();
            });
        }

        function setStageTask(hasTask: boolean) {
            if (detailBox) { detailBox.hidden = !hasTask; detailBox.removeAttribute('aria-busy'); }
            if (stage) { stage.setAttribute('data-wb-has-task', hasTask ? '1' : '0'); }
            if (newTaskBtn) { newTaskBtn.hidden = !hasTask; }
            if (exportJsonBtn) { exportJsonBtn.hidden = !hasTask; }
            if (rewindBtn) { rewindBtn.hidden = !hasTask; }
        }

        var selectedAssist: 'standard' | 'team' = 'standard';
        var assistBtns = host.querySelectorAll<HTMLButtonElement>('[data-wb-assist]');
        var help = host.querySelector<HTMLElement>('[data-wb-help]');
        function setAssist(next: 'standard' | 'team') {
            selectedAssist = next === 'team' ? 'team' : 'standard';
            var activeHelp = '';
            assistBtns.forEach(function (btn) {
                var isAct = btn.getAttribute('data-wb-assist') === selectedAssist;
                btn.classList.toggle('is-active', isAct);
                btn.setAttribute('aria-checked', isAct ? 'true' : 'false');
                if (isAct) { activeHelp = btn.getAttribute('data-help') || ''; }
            });
            if (help) { help.textContent = activeHelp; }
        }
        assistBtns.forEach(function (btn) {
            btn.addEventListener('click', function () {
                if (isStreaming) { return; }
                setAssist(btn.getAttribute('data-wb-assist') === 'team' ? 'team' : 'standard');
                taskInput?.focus();
            });
        });
        setAssist('standard');

        const workflows = bindWorkflows(host, taskInput, projectSelect, {
            chooseProject: () => {
                if (openPopover !== 'attach') togglePopover('attach');
                projectSelect?.focus();
            },
            pickImage: () => fileInput?.click(),
            modeChanged: syncControlLabels,
        });

        const skills = bindSkills(host, taskInput, {
            changed() {
                if (skills.audit()) {
                    workflows.select();
                    setAssist('standard');
                }
                renderAttachedChips();
                syncControlLabels();
                syncSendButton();
            },
            choose() {
                if (openPopover !== 'attach') togglePopover('attach');
                if (!projectId) projectSelect?.focus();
                else skillListBox?.querySelector('button')?.focus();
            },
            closePopovers,
        });

        // 公共抽屉在 document 的捕获阶段解析入口。先在 window 捕获范围，问题正文仅存于当前页面。
        const schedules = new WeakMap<HTMLButtonElement, {input:string; workflow:Workflow}>();
        global.addEventListener('click', event => {
            const button = event.target instanceof Element && event.target.closest<HTMLButtonElement>('[data-wb-manage]');
            if (!button || button.disabled || !host.contains(button)) return;
            const draft = schedules.get(button);
            if (!document.querySelector('[data-wb-manager-style]')) {
                const link = document.createElement('link');
                link.rel = 'stylesheet';
                link.dataset.wbManagerStyle = '';
                link.href = (global.WBUI as WBUIRuntime).assetURL('/static/css/ai-manage.css');
                document.head.append(link);
            }
            const ready = bootstrapLoaded && !bootstrapPending && hasModel();
            prepareManager(button, {
                projectId, siteId, providerKey: ready ? selectedProvider : '', model: ready ? selectedModel : '',
                workflow: draft?.workflow || workflows.current(),
                input: draft?.input ?? (taskInput?.value.trim() || ''),
            });
        }, true);

        const reports = bindReports(host, {
            csv: labelCsv,
            name: workflows.name,
            schedule: (button, input, workflow) => schedules.set(button, {input, workflow}),
            project: () => {
                if (!bootstrapLoaded || bootstrapPending || !projectId || siteId || siteSelect?.value || !activeTaskID || projectSelect?.value !== projectId) return;
                return {id: projectId, name: projectSelect.selectedOptions[0]?.textContent || projectId, task: activeTaskID, version: taskVersion};
            },
            prepare(input: string, retry?: Workflow) {
                if (!taskInput || taskInput.value.trim() && taskInput.value.trim() !== input) return false;
                if (!canSend && retry && !followingRun()) clearCurrentStage();
                if (!retry) {
                    selectedMode = 'confirm';
                    persistPrefs();
                }
                workflows.select(retry);
                taskInput.value = input;
                taskInput.dispatchEvent(new Event('input', { bubbles: true }));
                taskInput.focus();
                return true;
            },
        });

        const cacheDetail = host.querySelector<HTMLElement>('[data-wb-cache-detail]');
        const cacheIn = host.querySelector<HTMLElement>('[data-wb-cache-hit]');
        const cacheOut = host.querySelector<HTMLElement>('[data-wb-cache-miss]');
        const cacheEmpty = host.querySelector<HTMLElement>('[data-wb-cache-empty]');
        function setStreaming(active: boolean) {
            isStreaming = active;
            syncSendButton();
        }

        function resetTelemetry() {
            if (cacheDetail) cacheDetail.hidden = true;
            if (telTurnsEl) { telTurnsEl.textContent = '0 ' + labelTurns + ' 0 ' + labelSteps; }
            if (telSpeedEl) { telSpeedEl.textContent = '— tok/s'; }
            if (telTokensEl) { telTokensEl.textContent = '0 tok'; }
            if (telCacheEl) { telCacheEl.removeAttribute('title'); telCacheEl.textContent = labelCache + ' —'; }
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
            if (cacheDetail) cacheDetail.hidden = false;
            if (cacheEmpty) cacheEmpty.hidden = tel.hasCacheStats;
            if (cacheIn) cacheIn.textContent = tel.hasCacheStats ? tel.cachedTokens.toLocaleString() + ' tok' : '—';
            if (cacheOut) cacheOut.textContent = tel.hasCacheStats ? tel.uncachedTokens.toLocaleString() + ' tok' : '—';
            if (telCacheEl) {
                if (tel.hasCacheStats) {
                    var hit = typeof tel.cacheHitPct === 'number' ? tel.cacheHitPct : 0;
                    telCacheEl.title = labelCacheMiss + ' ' + fmtTokens(tel.uncachedTokens || 0);
                    telCacheEl.textContent = labelCache + ' ' + hit.toFixed(hit >= 10 || hit === 0 ? 0 : 1) + '%';
                } else {
                    telCacheEl.removeAttribute('title');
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
            host.querySelectorAll('[data-wb-pop-trigger="' + name + '"]').forEach(button => button.setAttribute('aria-expanded', 'true'));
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
                const provider = providersData.find(p => p.providerKey === selectedProvider);
                const model = provider?.models?.find(m => m.id === selectedModel);
                modelLabelEl.textContent = selectedModel ? [provider?.displayName || selectedProvider, model?.displayName || selectedModel].join(' / ') : labelModelEmpty;
                modelLabelEl.title = selectedModel ? [selectedProvider, selectedModel].join(' / ') : labelModelEmpty;
            }
            if (effortLabelEl) {
                effortLabelEl.textContent = labelForEffort(selectedEffort);
            }
            if (modeLabelEl) {
                modeLabelEl.textContent = labelForMode(workflows.current() || skills.native() ? 'readonly' : selectedMode);
                const modeBtn = modeLabelEl.closest('button');
                if (modeBtn) modeBtn.disabled = !!workflows.current() || skills.native();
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
            const scopeLabelEl = host.querySelector<HTMLElement>('[data-wb-scope-label]');
            if (scopeLabelEl) scopeLabelEl.textContent = projectId ? projectSelect?.selectedOptions[0]?.textContent || projectId : scopeLabelEl.dataset.choose || '';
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
            function scopeLabel(select: HTMLSelectElement | null, id: string) {
                const name = select?.value === id ? select.selectedOptions[0]?.textContent : '';
                return [select?.getAttribute('aria-label'), name || id].filter(Boolean).join(' · ');
            }
            if (projectId) addChip(scopeLabel(projectSelect, projectId), () => changeScope('', ''));
            if (siteId) addChip(scopeLabel(siteSelect, siteId), () => changeScope(projectId, ''));
            if (skills.key()) addChip('/' + skills.title(), skills.clear);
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
                            syncBootstrapState();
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

        let contextRequest = 0;
        async function refreshContextStatus() {
            if (!historyAllowed) return;
            const version = ++contextRequest;
            try {
                var url = new URL(contextURL, global.location.origin);
                if (activeSessionID > 0) { url.searchParams.set('sessionId', String(activeSessionID)); }
                if (selectedProvider) { url.searchParams.set('providerKey', selectedProvider); }
                if (selectedModel) { url.searchParams.set('model', selectedModel); }
                var resp = await fetch(url.toString(), { credentials: 'same-origin' });
                if (!resp.ok) { return; }
                var payload = await resp.json() as { data?: ContextStatus };
                if (version !== contextRequest) return;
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
        function renderSuggestedChips(prompts: string[]) {
            const suggestions = host.querySelector<HTMLDetailsElement>('[data-wb-suggestions]');
            if (!chipsBox || !suggestions) return;
            suggestions.open = false;
            suggestions.hidden = !prompts.length;
            chipsBox.replaceChildren();
            prompts.forEach(prompt => {
                const button = document.createElement('button');
                button.type = 'button';
                button.className = 'ai-wb-chip';
                button.textContent = button.title = prompt;
                button.addEventListener('click', () => {
                    if (!taskInput) return;
                    taskInput.setRangeText(prompt, taskInput.selectionStart, taskInput.selectionEnd, 'end');
                    taskInput.dispatchEvent(new Event('input', {bubbles:true}));
                    suggestions.open = false;
                    taskInput.focus();
                });
                chipsBox!.append(button);
            });
        }

        let bootstrapRequest = 0;
        let bootstrapPending = false;
        function hasModel() {
            return providersData.some(p => p.providerKey === selectedProvider && p.models?.some(m => m.id === selectedModel));
        }

        function syncBootstrapState() {
            if (bootstrapError) {
                bootstrapError.hidden = bootstrapPending || (bootstrapLoaded && hasModel());
                const failed = bootstrapError.querySelector<HTMLElement>('[data-wb-load-failed]');
                const noModel = bootstrapError.querySelector<HTMLElement>('[data-wb-bad-model]');
                if (failed) failed.hidden = bootstrapLoaded;
                const first = bootstrapError.querySelector<HTMLElement>('[data-wb-first-model]');
                const empty = !providersData.some(provider => provider.models?.length);
                if (first) first.hidden = !bootstrapLoaded || !empty;
                if (noModel) noModel.hidden = !bootstrapLoaded || empty;
            }
            syncSendButton();
        }

        function renderScope(select: HTMLSelectElement | null, items: (WorkbenchProjectItem | WorkbenchSiteItem)[], id: string) {
            if (!select) return;
            select.length = 1;
            items.forEach(item => select.add(new Option(item.name, item.id)));
            select.value = id;
        }

        async function loadBootstrap() {
            const version = ++bootstrapRequest;
            bootstrapPending = true;
            syncBootstrapState();
            try {
                var url = new URL(bootstrapURL, global.location.origin);
                if (projectId) { url.searchParams.set('projectId', projectId); }
                if (siteId) { url.searchParams.set('siteId', siteId); }
                const data = await responseData(await fetch(url, { credentials: 'same-origin', redirect: 'error', cache: 'no-store' }));
                if (version !== bootstrapRequest) return;
                if (!isBootstrap(data) || (projectId && !data.projects?.some(p => p.id === projectId)) ||
                    (siteId && (!projectId || !data.sites?.some(site => site.id === siteId)))) throw new Error('bootstrap');
                bootstrapLoaded = true;
                providersData = data.providers || [];
                renderSuggestedChips(data.suggestedPrompts || []);

                // 曾经选定的模型消失时只能由用户重选，不能把上下文改发其他供应商。
                if (!selectedProvider && !selectedModel) {
                    selectedProvider = data.defaultProvider || '';
                    selectedModel = data.defaultModel || '';
                }
                syncControlLabels();
                renderModelList();

                renderScope(projectSelect, data.projects || [], projectId);
                renderScope(siteSelect, data.sites || [], siteId);
                renderAttachedChips();

                skills.render(data.skills || [], projectId, siteId);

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
            } catch {
                if (version !== bootstrapRequest) return;
                bootstrapLoaded = false;
                providersData = [];
                skillListBox?.replaceChildren();
                toolListBox?.replaceChildren();
                renderAttachedChips();
                renderSuggestedChips([]);
                renderModelList();
            } finally {
                if (version === bootstrapRequest) {
                    bootstrapPending = false;
                    syncBootstrapState();
                }
            }
        }

        function setScope(project: string, site: string) {
            if (projectId !== project && siteSelect) siteSelect.length = 1;
            projectId = project;
            siteId = site;
            if (projectSelect) projectSelect.value = project;
            if (siteSelect) siteSelect.value = site;
            skillListBox?.replaceChildren();
            toolListBox?.replaceChildren();
            if (toolsCountEl) toolsCountEl.textContent = '0';
            renderAttachedChips();
            void loadBootstrap();
        }

        function changeScope(project: string, site: string) {
            if (isStreaming || stopping || decisionPending || followingRun()) return;
            if (activeTaskID || taskStreamAbort) clearCurrentStage();
            else clearAttachments();
            setScope(project, site);
        }
        projectSelect?.addEventListener('change', () => changeScope(projectSelect.value, ''));
        siteSelect?.addEventListener('change', () => changeScope(projectId, siteSelect.value));
        host.querySelector('[data-wb-reload]')?.addEventListener('click', () => void loadBootstrap());
        if (refreshBootBtn) {
            refreshBootBtn.addEventListener('click', function () { void loadBootstrap(); });
        }

        // 切换会话或发出本轮后，不再接收上一轮的异步附件。
        let draftVersion = 0;
        let pendingFiles = 0;
        let documentRequest:AbortController|undefined;
        const clearSearch = bindPublicSearch(host,closePopovers,content => {
            if (attachment || documentRequest || new TextEncoder().encode(content).length > 65536) return false;
            attachment = {name:'sources.txt',content};
            renderAttachedChips();
            taskInput?.focus();
            return true;
        });
        function followingRun() {
            return taskStatus === 'running' || taskStatus === 'queued';
        }

        function syncSendButton() {
            const running = isStreaming || followingRun();
            const blocked = !!taskStreamAbort || stopping || decisionPending;
            const ready = !bootstrapPending && bootstrapLoaded && hasModel();
            if (taskCreateBtn) {
                taskCreateBtn.disabled = blocked || (running ? !activeTaskID : !canSend || !ready || pendingFiles > 0 || !skills.available());
                taskCreateBtn.classList.toggle('is-streaming', running);
            }
            if (sendLabel) sendLabel.textContent = running ? labelStop : labelSend;
            if (refreshTaskBtn) refreshTaskBtn.disabled = blocked || isStreaming || !activeTaskID;
            if (rewindBtn) rewindBtn.disabled = blocked || running || !canSend || !ready || !activeSessionID;
            if (compactNowBtn) compactNowBtn.disabled = blocked || running || !canSend || !ready || !activeSessionID;
            if (btwBtn) btwBtn.disabled = blocked || !activeTaskID || !ready;
            if (projectSelect) projectSelect.disabled = blocked || running;
            if (siteSelect) {
                siteSelect.hidden = !projectId;
                siteSelect.disabled = !projectId || blocked || running || siteSelect.length < 2;
            }
            assistBtns.forEach(btn => { btn.disabled = running || blocked || (skills.audit() && btn.dataset.wbAssist === 'team'); });
            host.querySelectorAll<HTMLButtonElement>('[data-wb-skill-open],[data-wb-skill-edit-btn],[data-skill-key]').forEach(btn => {
                btn.disabled = running || blocked || bootstrapPending;
            });
            host.querySelectorAll<HTMLButtonElement>('[data-wb-next],[data-wb-retry-flow],[data-wb-manage="schedule"]').forEach(btn => {
                btn.disabled = running || blocked || !ready || (btn.hasAttribute('data-wb-next') && !canSend);
            });
            host.querySelectorAll<HTMLButtonElement>('[data-wb-workflow]').forEach(btn => {
                btn.disabled = running || blocked || bootstrapPending || skills.audit();
            });
            turnsBox?.querySelectorAll<HTMLButtonElement>('[data-ok], [data-cancel]').forEach(btn => {
                btn.disabled = blocked || running;
            });
        }

        function clearAttachments(keepSkill = false) {
            draftVersion++;
            documentRequest?.abort();
            documentRequest = undefined;
            clearSearch();
            pendingFiles = 0;
            attachment = null;
            attachedImages = [];
            if (!keepSkill) skills.clear();
            if (ctxNoteInput) ctxNoteInput.value = '';
            if (fileError) fileError.hidden = true;
            renderAttachedChips();
            syncSendButton();
        }
        function resetSessionInputs() {
            clearAttachments();
            if (jump) jump.hidden = true;
            if (btwInput) btwInput.value = '';
            if (btwOut) btwOut.textContent = '';
            setAssist('standard');
            workflows.select();
        }

        function appendImages(files: FileList | null) {
            if (!files) { return; }
            const version = draftVersion;
            function finish() {
                if (version !== draftVersion) return;
                pendingFiles--;
                syncSendButton();
            }
            for (var i = 0; i < files.length; i++) {
                (function (file: File) {
                    if (!file.type || file.type.indexOf('image/') !== 0) {
                        if (fileError) { fileError.hidden = true; }
                        const reject = (message=labelFileErr) => {
                            if (fileError) { fileError.hidden = false; fileError.textContent = message; }
                        };
                        if (attachment || documentRequest) {reject(); return;}
                        const job = documentRequest = new AbortController();
                        pendingFiles++;
                        syncSendButton();
                        void readAttachment(file,shell?.dataset.wbImportUrl || '',job.signal).then(value=>{
                            if (version !== draftVersion) return;
                            attachment = value;
                            renderAttachedChips();
                        }).catch(error => {
                            if (version === draftVersion) reject(error instanceof FileReadError ? error.message : labelFileErr);
                        }).finally(()=>{
                            if (documentRequest===job) documentRequest=undefined;
                            finish();
                        });
                        return;
                    }
                    if (attachedImages.length >= 4) return;
                    pendingFiles++;
                    syncSendButton();
                    var reader = new FileReader();
                    reader.onloadend = finish;
                    reader.onload = function () {
                        if (version === draftVersion && attachedImages.length < 4 && typeof reader.result === 'string') {
                            attachedImages.push({ data: reader.result, name: file.name });
                            renderAttachedChips();
                        }
                    };
                    reader.readAsDataURL(file);
                })(files[i]);
            }
        }
        if (fileInput) {
            pickImagesBtn?.addEventListener('click', function () { fileInput!.click(); });
            fileInput.addEventListener('change', function () {
                appendImages(fileInput!.files);
                fileInput!.value = '';
            });
        }

        if (compactNowBtn) {
            compactNowBtn.addEventListener('click', async function () {
                const version = taskVersion;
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
                        headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': pageToken() },
                        body: JSON.stringify({
                            sessionId: activeSessionID,
                            providerKey: selectedProvider,
                            model: selectedModel,
                        }),
                    });
                    var payload = await resp.json() as { data?: { compacted?: boolean; savedTokens?: number; reason?: string; context?: ContextStatus } };
                    if (version !== taskVersion) return;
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
                    if (version === taskVersion && compactMsgEl) compactMsgEl.textContent = labelFailed;
                } finally {
                    if (version === taskVersion) syncSendButton();
                }
            });
        }

        const { refreshTaskList, syncActiveTaskButtons, taskStatusLabel, cancel: cancelTaskList } =
            bindSessionRail(host, tasksURL, {
                isActive,
                selectedID: () => activeTaskID,
                openTask: id => void openTask(id, true), clearCurrentStage, csrfToken: pageToken,
            });

        function appendToolPill(parent: HTMLElement, raw: string) {
            const pill = document.createElement('div');
            pill.className = 'ai-wb-tool-pill';
            pill.textContent = formatToolPillText(raw);
            parent.appendChild(pill);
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
                } catch { /* 参数不完整时仍只显示工具名 */ }
                return toolName;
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
            thinkSum.textContent = shell?.dataset.wbLabelThink || '';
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
            if (card.warnings?.length) {
                const warnings = document.createElement('p');
                warnings.textContent = card.warnings.join(' · ');
                box.append(warnings);
            }
            if (card.expiresAt && Number.isFinite(Date.parse(card.expiresAt))) {
                const expiry = document.createElement('time');
                expiry.dateTime = card.expiresAt;
                expiry.textContent = (shell?.dataset.wbLabelExpires || '') + ' ' + new Date(card.expiresAt).toLocaleString(document.documentElement.lang || undefined);
                box.append(expiry);
            }
            if (card.previewUrl) appendPreviewCard(box, {previewUrl: card.previewUrl});
            const decision = host.querySelector<HTMLTemplateElement>('template[data-wb-decision]')!;
            const actions = decision.content.cloneNode(true) as DocumentFragment;
            const okBtn = actions.querySelector<HTMLButtonElement>('[data-ok]')!;
            const cancelBtn = actions.querySelector<HTMLButtonElement>('[data-cancel]')!;
            const stateEl = actions.querySelector<HTMLElement>('[role=status]')!;

            async function sendDecision(verb: 'confirm' | 'cancel') {
                if (decisionPending || !box.isConnected || !activeTaskID || isStreaming || taskStreamAbort) return;
                const version = taskVersion;
                decisionPending = true;
                syncSendButton();
                try {
                    const result = await responseData(await fetch(actionBase + '/' + encodeURIComponent(card.actionId) + '/' + verb, {
                        method: 'POST', credentials: 'same-origin', redirect: 'error',
                        headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': pageToken() },
                    }));
                    if (version !== taskVersion) return;
                    if (!result || typeof result !== 'object' || !('actionId' in result) || result.actionId !== card.actionId ||
                        !('status' in result) || result.status !== (verb === 'confirm' ? 'executed' : 'cancelled')) {
                        throw new Error('decision');
                    }
                    stateEl.textContent = (verb === 'confirm' ? stateEl.dataset.executed : stateEl.dataset.cancelled) || '';
                    okBtn.remove();
                    cancelBtn.remove();
                    if (historyAllowed) void openTask(activeTaskID, false, true);
                    else finishLiveTask();
                } catch {
                    if (version === taskVersion) stateEl.textContent = shell?.dataset.wbLabelRetry || labelFailed;
                } finally {
                    if (version === taskVersion) {
                        decisionPending = false;
                        syncSendButton();
                    }
                    void refreshTaskList();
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
            title.textContent = pv.title || labelPreview;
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

        function renderHistoricalEvents(items: SessionEventRow[], steps: WorkbenchWorkflowStep[] = []) {
            if (!turnsBox) { return; }
            reports.close();
            turnsBox.textContent = '';
            const byTurn = new Map<number, WorkbenchWorkflowStep[]>();
            steps.forEach(step => {
                const rows = byTurn.get(step.turnSeq) || [];
                rows.push(step);
                byTurn.set(step.turnSeq, rows);
            });
            let report: ReturnType<typeof reports.start> | undefined;
            items.forEach(function (ev) {
                if (ev.kind === 'user') {
                    report?.finish(turnsBox!, '', true);
                    appendUserBubble(ev.content);
                    report = reports.start(turnsBox!, ev.content);
                    byTurn.get(ev.seq)?.forEach(report.update);
                } else if (ev.kind === 'compact_summary') {
                    appendCompactBanner(ev.content);
                } else if (ev.kind === 'assistant') {
                    var t = createAssistantTurn();
                    if (ev.meta && typeof ev.meta.reasoning === 'string' && ev.meta.reasoning.trim()) {
                        t.thinkWrap.hidden = false;
                        t.thinkBody.textContent = ev.meta.reasoning;
                    }
                    renderMarkdownInto(t.answerEl, ev.content, labelCsv);
                    documentTools(host,t.answerEl,ev.content);
                    report?.finish(t.wrap, ev.content);
                    report = undefined;
                } else if (ev.kind === 'tool' && ev.meta?.phase !== 'result' && ev.content) {
                    appendToolPill(turnsBox!, ev.content);
                }
            });
            if (!followingRun()) report?.finish(turnsBox, '', true);
            scrollStreamToBottom();
        }

        function syncHistory(push: boolean) {
            if (!historyAllowed || host.dataset.activeTab !== 'ai') return;
            const url = new URL(global.location.href);
            url.searchParams.set('tab', 'ai');
            if (activeTaskID) url.searchParams.set('task', activeTaskID);
            else url.searchParams.delete('task');
            if (url.href === global.location.href) return;
            global.history[push ? 'pushState' : 'replaceState']({homeTab: 'ai', task: activeTaskID}, '', url);
        }

        function stopFollowing() {
            global.clearTimeout(followTimer);
            followRequest?.abort();
            followRequest = undefined;
        }

        function setTaskState(status: string, note?: string) {
            taskStatus = status;
            if (detailBox) detailBox.dataset.status = status;
            if (stateEl) stateEl.textContent = taskStatusLabel(status);
            if (noteEl) {
                noteEl.textContent = note ?? (followingRun() ? shell?.dataset.wbLabelSwitch :
                    status === 'waiting_confirm' ? shell?.dataset.wbLabelPending : '') ?? '';
                noteEl.hidden = !noteEl.textContent;
            }
            syncSendButton();
        }

        // 切换会话只停止接收旧数据。只有显式停止按钮可以向服务端取消任务。
        function leaveTask(nextID: string) {
            reports.close();
            taskVersion++;
            contextRequest++;
            stopFollowing();
            streamAbort?.abort();
            streamAbort = null;
            taskStreamAbort?.abort();
            taskStreamAbort = null;
            stopping = decisionPending = false;
            if (taskInput) {
                if (taskInput.value) drafts.set(activeTaskID, {input:taskInput.value, workflow:workflows.current()});
                else drafts.delete(activeTaskID);
                taskInput.value = drafts.get(nextID)?.input || '';
            }
            host.dataset.currentTask = activeTaskID = nextID;
            activeSessionID = 0;
            canSend = !nextID;
            if (goalEl) goalEl.textContent = '';
            if (turnsBox) turnsBox.replaceChildren();
            if (eventsOut) eventsOut.textContent = '';
            if (compactMsgEl) compactMsgEl.textContent = '';
            closePopovers();
            setStreaming(false);
            setTaskState('');
            resetSessionInputs();
            const draft = drafts.get(nextID);
            if (draft?.workflow) workflows.select(draft.workflow);
            syncActiveTaskButtons();
            setStageTask(!!nextID);
            resetTelemetry();
        }

        function clearCurrentStage(updateHistory = true) {
            leaveTask('');
            if (updateHistory) syncHistory(true);
        }

        // 运行中只取单条任务状态。结束后再取对话、遥测和待确认操作，避免轮询长对话。
        function followTask() {
            stopFollowing();
            if (!historyAllowed || !isActive() || !followingRun() || !activeTaskID || isStreaming || taskStreamAbort || stopping) return;
            const id = activeTaskID;
            followTimer = global.setTimeout(async () => {
                if (!isActive() || id !== activeTaskID) return;
                if (!statusAllowed) {
                    void openTask(id);
                    return;
                }
                const request = followRequest = new AbortController();
                try {
                    const data = await responseData(await fetch(tasksURL + '/' + encodeURIComponent(id), {
                        credentials: 'same-origin', cache: 'no-store', redirect: 'error', signal: request.signal,
                    }));
                    if (request.signal.aborted || !isActive()) return;
                    if (!isSummary(data) || data.id !== id) throw new Error('task');
                    if (data.status !== 'running' && data.status !== 'queued') {
                        void openTask(id);
                        void refreshTaskList();
                        return;
                    }
                    setTaskState(data.status);
                    followTask();
                } catch {
                    if (!request.signal.aborted) setTaskState(taskStatus, taskStatusLabel('load-error'));
                }
            }, 2500);
        }

        async function openTask(id: string, push = false, keepTranscript = false) {
            if (!detailBox || !id || (id === activeTaskID && push && (isStreaming || decisionPending))) return;
            const switched = id !== activeTaskID;
            if (switched) leaveTask(id);
            stopFollowing();
            taskStreamAbort?.abort();
            const request = taskStreamAbort = new AbortController();
            canSend = false;
            setStageTask(true);
            if (push) syncHistory(true);
            syncSendButton();
            detailBox.setAttribute('aria-busy', 'true');
            try {
                const data = await responseData(await fetch(tasksURL + '/' + encodeURIComponent(id) + '/turns', {
                    credentials: 'same-origin', signal: request.signal, cache: 'no-store', redirect: 'error',
                }));
                if (request.signal.aborted) return;
                if (!isTurns(data, id)) throw new Error('turns');
                const task = data.task;
                contextRequest++;
                const scopeChanged = projectId !== task.projectId || siteId !== task.siteId;
                if (scopeChanged) setScope(task.projectId, task.siteId);
                else if (!bootstrapLoaded && !bootstrapPending) void loadBootstrap();
                activeSessionID = data.sessionId;
                canSend = data.canSend;
                if (goalEl) goalEl.textContent = task.goal;
                setTaskState(task.status);
                if (!keepTranscript || scopeChanged) renderHistoricalEvents(data.items || [], data.workflowSteps);
                if (turnsBox) {
                    turnsBox.querySelectorAll('.ai-wb-confirm-card:has([data-ok])').forEach(el => el.remove());
                    data.pendingActions?.forEach(card => appendConfirmCard(turnsBox!, card));
                    if (data.pendingActions?.length) scrollStreamToBottom();
                }
                if (data.context) applyContextStatus(data.context);
                else void refreshContextStatus();
                if (data.telemetry) applyTelemetry(data.telemetry);
                else resetTelemetry();
            } catch {
                if (!request.signal.aborted) {
                    canSend = false;
                    setTaskState('', taskStatusLabel('load-error'));
                }
            } finally {
                if (taskStreamAbort === request) {
                    detailBox.removeAttribute('aria-busy');
                    taskStreamAbort = null;
                    syncSendButton();
                    followTask();
                }
            }
        }

        refreshTaskBtn?.addEventListener('click', () => void openTask(activeTaskID));

        async function stopTask() {
            if (stopping || !activeTaskID) return;
            const version = taskVersion;
            stopping = true;
            stopFollowing();
            syncSendButton();
            try {
                const result = await responseData(await fetch(tasksURL + '/' + encodeURIComponent(activeTaskID) + '/control', {
                    method: 'POST', credentials: 'same-origin', redirect: 'error',
                    headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': pageToken() },
                    body: JSON.stringify({action: 'cancel'}),
                }));
                if (version !== taskVersion) return;
                if (!isSummary(result) || result.id !== activeTaskID || result.status !== 'cancelled') throw new Error('cancel');
                streamAbort?.abort();
                streamAbort = null;
                canSend = false;
                setStreaming(false);
                if (turnsBox) reports.interrupt(turnsBox);
                setTaskState(result.status);
                if (historyAllowed) void openTask(activeTaskID);
                void refreshTaskList();
            } catch {
                if (version === taskVersion) setTaskState(taskStatus, shell?.dataset.wbLabelRetry || labelFailed);
            } finally {
                if (version === taskVersion) {
                    stopping = false;
                    syncSendButton();
                    followTask();
                }
            }
        }

        function finishLiveTask() {
            canSend = !turnsBox?.querySelector('[data-ok]');
            setTaskState(canSend ? 'completed' : 'waiting_confirm');
        }

        async function submitTask() {
            if (taskCreateBtn?.disabled || isStreaming || followingRun() || !canSend || !hasModel()) return;
            if (!taskInput || pendingFiles || taskStreamAbort) { return; }
            const workflow = workflows.current();
            const assistMode = selectedAssist;
            var goal = taskInput.value.trim();
            if (!workflows.validate(goal, attachedImages.length > 0)) return;
            const skillInput = skills.input(goal, attachment?.content);
            if (skillInput === null) return;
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
            if (goalEl && !goalEl.textContent) goalEl.textContent = goal;
            drafts.delete(activeTaskID);
            appendUserBubble(goal);

            var turn = createAssistantTurn();
            const report = reports.start(turn.toolsWrap, goal);
            var rawAnswer = '';
            var rawThink = '';
            var answerRaf = 0;
            function flushAnswer() {
                if (!rawAnswer) return;
                if (answerRaf) { cancelAnimationFrame(answerRaf); answerRaf = 0; }
                renderMarkdownInto(turn.answerEl, rawAnswer, labelCsv);
            }
            function scheduleAnswer() {
                if (answerRaf) { return; }
                answerRaf = requestAnimationFrame(function () {
                    answerRaf = 0;
                    if (streamAbort !== controller) return;
                    renderMarkdownInto(turn.answerEl, rawAnswer, labelCsv);
                    scrollStreamToBottom();
                });
            }
            var sentFile = attachment;

            var sentImages = attachedImages.map(function (im) { return im.data; });
            var sentLabels = attachedImages.map(function (im) { return im.name; });
            var sentSkill = skills.key();
            var sentNote = ctxNoteInput ? ctxNoteInput.value.trim() : '';

            clearAttachments(true);

            var controller = new AbortController();
            streamAbort = controller;
            let accepted = false;
            let done = false;
            let failed = false;
            setStreaming(true);
            setTaskState('running');

            try {
                const request: RequestInit = {
                    method: 'POST',
                    credentials: 'same-origin',
                    signal: streamAbort.signal, redirect: 'error',
                    headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': pageToken() },
                    body: JSON.stringify({
                        taskId: activeTaskID,
                        sessionId: activeSessionID,
                        providerKey: selectedProvider,
                        model: selectedModel,
                        reasoningEffort: selectedEffort,
                        executionMode: workflow || skillInput ? 'readonly' : selectedMode,
                        assistMode,
                        workflow,
                        fileText: sentFile?.content || '',
                        fileName: sentFile?.name || '',
                        dailyAt: '',
                        autoCompact: autoCompact,
                        compactThresholdPct: 80,
                        projectId: projectId,
                        siteId: siteId,
                        skillKey: sentSkill,
                        skillInput,
                        contextNote: sentNote,
                        input: goal,
                        images: sentImages,
                        imageLabels: sentLabels,
                    } satisfies WorkbenchStreamReq),
                };
                const url = (global.WBUI as WBUIRuntime).assetURL('/static/js/ui/ai-stream.js');
                const { readEvents }: typeof import('../ui/ai-stream.js') = await import(url);
                if (streamAbort !== controller || controller.signal.aborted) return;
                const resp = await fetch(streamURL, request);
                if (!resp.ok || !resp.body || resp.headers.get('Content-Type')?.split(';')[0].trim() !== 'text/event-stream') {
                    throw new Error('stream');
                }
                await readEvents(resp.body, controller.signal, chunk => {
                    if (streamAbort !== controller || failed || done) return;
                    if (!isChunk(chunk) || (chunk.taskId && activeTaskID && chunk.taskId !== activeTaskID)) throw new Error('chunk');
                    if (chunk.kind === 'meta' && chunk.taskId) {
                        accepted = true;
                        host.dataset.currentTask = activeTaskID = chunk.taskId;
                        syncHistory(false);
                        syncActiveTaskButtons();
                        syncSendButton();
                        void refreshTaskList();
                    }
                    if (chunk.sessionId && chunk.sessionId > 0) { activeSessionID = chunk.sessionId; }

                    if (chunk.kind === 'workflow_step' && chunk.workflowStep) {
                        report.update(chunk.workflowStep);
                    } else if (chunk.kind === 'advice' && chunk.text) {
                        const details = document.createElement('details');
                        const summary = document.createElement('summary');
                        summary.textContent = labelTeam;
                        const body = document.createElement('div');
                        body.className = 'ai-wb-note';
                        body.textContent = chunk.text;
                        details.append(summary, body);
                        turn.toolsWrap.append(details);
                    } else if (chunk.kind === 'assist_error' || chunk.kind === 'error') {
                        failed = true;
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
                        appendToolPill(turn.toolsWrap, chunk.text);
                    } else if (chunk.kind === 'compact' && chunk.text) {
                        appendCompactBanner(chunk.text);
                    } else if (chunk.kind === 'action_confirm' && chunk.actionConfirm) {
                        appendConfirmCard(turn.wrap, chunk.actionConfirm);
                        syncSendButton();
                    } else if (chunk.kind === 'preview' && chunk.preview) {
                        appendPreviewCard(turn.wrap, chunk.preview);
                    } else if (chunk.kind === 'context' && chunk.context) {
                        applyContextStatus(chunk.context);
                    } else if (chunk.kind === 'done') {
                        done = true;
                        if (chunk.text) rawAnswer = chunk.text;
                        flushAnswer();
                        documentTools(host,turn.answerEl,rawAnswer);
                        report.finish(turn.wrap, rawAnswer);
                        if (chunk.context) { applyContextStatus(chunk.context); }
                        if (chunk.telemetry) applyTelemetry(chunk.telemetry);
                    }
                    scrollStreamToBottom();
                });
                if (!done && !failed && streamAbort === controller) throw new Error('interrupted');
            } catch {
                if (streamAbort === controller && !controller.signal.aborted) {
                    failed = true;
                    turn.answerEl.textContent = labelFailed;
                    if (!accepted && taskInput && !taskInput.value) taskInput.value = goal;
                }
            } finally {
                if (answerRaf) cancelAnimationFrame(answerRaf);
                if (streamAbort !== controller) return;
                streamAbort = null;
                if (failed) report.finish(turn.wrap, '', true);
                else skills.clear();
                setAssist('standard');
                workflows.select(failed && taskInput.value === goal ? workflow : undefined);
                setStreaming(false);
                if (!historyAllowed) {
                    if (done) finishLiveTask();
                    else setTaskState('failed');
                } else if (accepted || activeTaskID) {
                    void openTask(activeTaskID, false, done || failed);
                } else {
                    setTaskState('failed');
                }
                void refreshTaskList();
            }
        }

        if (newTaskBtn) {
            newTaskBtn.addEventListener('click', function () {
                clearCurrentStage();
                void loadBootstrap();
                taskInput?.focus();
            });
        }

        if (rewindBtn) {
            rewindBtn.addEventListener('click', async function () {
                if (rewindBtn!.disabled || !activeSessionID) return;
                const version = taskVersion;
                rewindBtn!.disabled = true;
                try {
                    var resp = await fetch(rewindURL, {
                        method: 'POST',
                        credentials: 'same-origin',
                        headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': pageToken() },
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
                    if (version !== taskVersion || !d || !d.rewound) { return; }
                    var nextItems = Array.isArray(d.items) ? d.items : [];
                    renderHistoricalEvents(nextItems);
                    if (historyAllowed && nextItems.length > 0) void openTask(activeTaskID);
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
                    if (version === taskVersion) syncSendButton();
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
            taskCreateBtn.addEventListener('click', function (event) {
                event.stopPropagation();
                if (isStreaming || followingRun()) void stopTask();
                else void submitTask();
            });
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
                if (!activeTaskID || bBtn.disabled) return;
                const version = draftVersion;
                var q = bIn.value.trim();
                if (!q) { return; }
                try {
                    var resp = await fetch(tasksURL + '/' + encodeURIComponent(activeTaskID) + '/btw', {
                        method: 'POST',
                        credentials: 'same-origin',
                        headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': pageToken() },
                        body: JSON.stringify({ question: q, providerKey: selectedProvider, model: selectedModel }),
                    });
                    if (!resp.ok) { return; }
                    var payload = await resp.json() as { data?: { answer?: string } };
                    if (version !== draftVersion || bIn.value.trim() !== q) return;
                    renderMarkdownInto(bOut, (payload && payload.data && payload.data.answer) || '', labelCsv);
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
        let initialTask = activeTaskID;
        function activate(event?: Event) {
            if (!isActive()) {
                stopFollowing();
                cancelTaskList();
                closePopovers();
                return;
            }
            if (event instanceof CustomEvent && event.detail?.restoring) {
                const task = new URL(global.location.href).searchParams.get('task') || '';
                if (task !== activeTaskID || taskStreamAbort) {
                    initialTask = task;
                    if (!task) clearCurrentStage(false);
                }
            }
            if (!bootstrapLoaded && !bootstrapPending && !initialTask) void loadBootstrap();
            void refreshTaskList();
            if (initialTask) {
                void openTask(initialTask);
                initialTask = '';
            } else followTask();
        }
        document.addEventListener('visibilitychange', activate);
        host.addEventListener('dashboard:activate', activate);
        activate();

        global.addEventListener('beforeunload', function () {
            stopFollowing();
            cancelTaskList();
            if (streamAbort) { streamAbort.abort(); }
            if (taskStreamAbort) { taskStreamAbort.abort(); }
        });
    }

    if (global.WBUI && global.WBUI.register) {
        global.WBUI.register(function (root: ParentNode) {
            root.querySelectorAll('[data-home-tabs]').forEach(initWorkbench);
        });
    }
})(window as WBUIGlobalHost);
