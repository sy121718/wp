/* ui/sse_timeline.ts — AI 工作台与异步任务 SSE 结构化执行时间线。
 *
 * 契约：
 *   - 支持 step / tool / delta / done / error 五类结构化帧（EventSource 或编程式 WBUI.sseTimeline.apply）；
 *   - 全部帧字段走 textContent 渲染，杜绝模型输出或工具回执引发 XSS；
 *   - 原地更新已有步骤和 <details> 工具块，保留用户手动展开/折叠状态；
 *   - 高频 delta 通过 requestAnimationFrame 合并写入，仅当滚动条已在底部附近时才自动贴底；
 *   - 阶段变更更新单一 role="status" 节点，避免逐 token 触发读屏风暴。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = ((global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime)) as WBUIRuntime;
    global.WBUI = WBUI;

    interface TimelineController {
        apply(frame: WBSseTimelineFrame): void;
        connect(): void;
        stop(userTriggered: boolean): void;
        reset(): void;
    }

    var controllers = new WeakMap<HTMLElement, TimelineController>();
    var userToggledTools = new WeakSet<HTMLDetailsElement>();

    function isNearBottom(sc: HTMLElement): boolean {
        if (sc.scrollHeight <= sc.clientHeight) { return true; }
        return (sc.scrollHeight - sc.scrollTop - sc.clientHeight) <= 32;
    }

    function badgeClassForState(state: string): string {
        switch (state) {
        case 'live': return 'badge badge-info';
        case 'done': return 'badge badge-success';
        case 'stopped': return 'badge badge-warning';
        case 'error': return 'badge badge-danger';
        default: return 'badge badge-mute';
        }
    }

    function labelForState(host: HTMLElement, state: string): string {
        switch (state) {
        case 'live': return host.getAttribute('data-tl-lbl-live') || '执行中';
        case 'done': return host.getAttribute('data-tl-lbl-done') || '已完成';
        case 'stopped': return host.getAttribute('data-tl-lbl-stop') || '已中断';
        case 'error': return host.getAttribute('data-tl-lbl-err') || '执行失败';
        default: return host.getAttribute('data-tl-lbl-idle') || '就绪';
        }
    }

    function mountTimeline(host: HTMLElement, signal: AbortSignal): void {
        var listEl = host.querySelector<HTMLOListElement>('[data-tl-list]');
        var streamEl = host.querySelector<HTMLPreElement>('[data-tl-stream]');
        var badgeEl = host.querySelector<HTMLElement>('[data-tl-badge]');
        var metaEl = host.querySelector<HTMLElement>('[data-tl-meta]');
        var statusEl = host.querySelector<HTMLElement>('[data-tl-status]');
        var stopBtn = host.querySelector<HTMLButtonElement>('[data-tl-stop]');
        var reconnectBtn = host.querySelector<HTMLButtonElement>('[data-tl-reconnect]');

        if (!listEl) {
            listEl = document.createElement('ol');
            listEl.className = 'wb-tl-list';
            listEl.setAttribute('data-tl-list', '');
            host.appendChild(listEl);
        }
        var stepsRoot: HTMLOListElement = listEl;

        var source: EventSource | null = null;
        var lastStepId = '';
        var pendingDeltas = new Map<string, string>();
        var rafHandle: number | null = null;

        // 记录初始已有步骤的最后一个 ID。
        var initSteps = stepsRoot.querySelectorAll<HTMLElement>('[data-tl-step]');
        if (initSteps.length > 0) {
            lastStepId = initSteps[initSteps.length - 1].getAttribute('data-tl-step') || '';
        }

        function announce(text: string): void {
            if (!statusEl || !text) { return; }
            statusEl.textContent = text;
        }

        function setState(state: 'idle' | 'live' | 'done' | 'stopped' | 'error', metaText?: string, announceMsg?: string): void {
            host.setAttribute('data-tl-state', state);
            var lbl = labelForState(host, state);
            if (badgeEl) {
                badgeEl.className = badgeClassForState(state);
                badgeEl.textContent = lbl;
            }
            if (metaText !== undefined && metaEl) {
                metaEl.textContent = metaText;
            }
            if (stopBtn) {
                stopBtn.hidden = state !== 'live';
            }
            if (reconnectBtn) {
                reconnectBtn.disabled = state === 'live';
            }
            if (announceMsg) {
                announce(announceMsg);
            }
        }

        function findOrCreateStep(stepId: string, title?: string): HTMLElement {
            var safeId = stepId || ('step-' + (stepsRoot.children.length + 1));
            var existing: HTMLElement | null = null;
            var children = stepsRoot.children;
            for (var i = 0; i < children.length; i++) {
                var c = children[i];
                if (c instanceof HTMLElement && c.getAttribute('data-tl-step') === safeId) {
                    existing = c;
                    break;
                }
            }
            if (existing) {
                if (title !== undefined) {
                    var tEl = existing.querySelector<HTMLElement>('[data-tl-step-title]');
                    if (tEl) { tEl.textContent = title; }
                }
                lastStepId = safeId;
                return existing;
            }

            var stick = isNearBottom(host);
            var li = document.createElement('li');
            li.className = 'wb-tl-step';
            li.setAttribute('data-tl-step', safeId);
            li.setAttribute('data-tl-step-status', 'running');

            var head = document.createElement('div');
            head.className = 'wb-tl-step-head';
            var dot = document.createElement('span');
            dot.className = 'wb-tl-dot';
            dot.setAttribute('aria-hidden', 'true');
            var titleSpan = document.createElement('span');
            titleSpan.className = 'wb-tl-step-title';
            titleSpan.setAttribute('data-tl-step-title', '');
            titleSpan.textContent = title || safeId;
            var metaSpan = document.createElement('span');
            metaSpan.className = 'wb-tl-step-meta';
            metaSpan.setAttribute('data-tl-step-meta', '');
            head.appendChild(dot);
            head.appendChild(titleSpan);
            head.appendChild(metaSpan);

            var toolsWrap = document.createElement('div');
            toolsWrap.className = 'wb-tl-tools';
            toolsWrap.setAttribute('data-tl-step-tools', '');

            var outPre = document.createElement('pre');
            outPre.className = 'wb-tl-step-out';
            outPre.setAttribute('data-tl-step-output', '');
            outPre.hidden = true;

            li.appendChild(head);
            li.appendChild(toolsWrap);
            li.appendChild(outPre);
            stepsRoot.appendChild(li);
            lastStepId = safeId;
            if (stick) { host.scrollTop = host.scrollHeight; }
            return li;
        }

        function flushDeltas(): void {
            rafHandle = null;
            if (!pendingDeltas.size) { return; }
            var stickHost = isNearBottom(host);
            pendingDeltas.forEach(function (chunk, targetKey) {
                if (!chunk) { return; }
                if (targetKey === '__root__') {
                    if (streamEl) {
                        var stickStream = isNearBottom(streamEl);
                        streamEl.hidden = false;
                        streamEl.textContent = (streamEl.textContent || '') + chunk;
                        if (stickStream) { streamEl.scrollTop = streamEl.scrollHeight; }
                    }
                    return;
                }
                var stepEl = findOrCreateStep(targetKey);
                var pre = stepEl.querySelector<HTMLPreElement>('[data-tl-step-output]');
                if (pre) {
                    var stickPre = isNearBottom(pre);
                    pre.hidden = false;
                    pre.textContent = (pre.textContent || '') + chunk;
                    if (stickPre) { pre.scrollTop = pre.scrollHeight; }
                }
            });
            pendingDeltas.clear();
            if (stickHost) { host.scrollTop = host.scrollHeight; }
        }

        function scheduleDelta(stepId: string | undefined, chunk: string): void {
            if (!chunk) { return; }
            var key = stepId ? stepId : (lastStepId && !streamEl ? lastStepId : '__root__');
            if (key === '__root__' && !streamEl && lastStepId) {
                key = lastStepId;
            }
            pendingDeltas.set(key, (pendingDeltas.get(key) || '') + chunk);
            if (rafHandle === null) {
                if (typeof global.requestAnimationFrame === 'function') {
                    rafHandle = global.requestAnimationFrame(flushDeltas);
                } else {
                    flushDeltas();
                }
            }
        }

        function applyFrame(frame: WBSseTimelineFrame): void {
            if (!frame || typeof frame !== 'object') { return; }
            var fType = (frame.type || 'delta').trim().toLowerCase();

            if (fType === 'step') {
                if (host.getAttribute('data-tl-state') === 'idle') {
                    setState('live');
                }
                var stepNode = findOrCreateStep(frame.id || '', frame.title);
                var st = (frame.status || 'running').trim().toLowerCase();
                stepNode.setAttribute('data-tl-step-status', st);
                if (frame.meta !== undefined) {
                    var sm = stepNode.querySelector<HTMLElement>('[data-tl-step-meta]');
                    if (sm) { sm.textContent = String(frame.meta); }
                }
                if (frame.title) {
                    announce(frame.title + (frame.meta ? ' (' + frame.meta + ')' : ''));
                }
                return;
            }

            if (fType === 'tool') {
                if (host.getAttribute('data-tl-state') === 'idle') {
                    setState('live');
                }
                var ownerStep = findOrCreateStep(frame.stepId || lastStepId || 'step-1');
                var toolsHost = ownerStep.querySelector<HTMLElement>('[data-tl-step-tools]') || ownerStep;
                var toolId = frame.id || ('tool-' + (toolsHost.children.length + 1));
                var det: HTMLDetailsElement | null = null;
                var toolKids = toolsHost.querySelectorAll<HTMLDetailsElement>('details[data-tl-tool]');
                for (var t = 0; t < toolKids.length; t++) {
                    if (toolKids[t].getAttribute('data-tl-tool') === toolId) {
                        det = toolKids[t];
                        break;
                    }
                }
                if (!det) {
                    det = document.createElement('details');
                    det.className = 'wb-tl-tool';
                    det.setAttribute('data-tl-tool', toolId);
                    if (frame.open) { det.open = true; }
                    var sum = document.createElement('summary');
                    sum.className = 'wb-tl-tool-sum';
                    var codeEl = document.createElement('code');
                    codeEl.className = 'wb-tl-tool-name';
                    codeEl.setAttribute('data-tl-tool-name', '');
                    var noteEl = document.createElement('span');
                    noteEl.className = 'wb-tl-tool-note';
                    noteEl.setAttribute('data-tl-tool-summary', '');
                    sum.appendChild(codeEl);
                    sum.appendChild(noteEl);
                    var bodyPre = document.createElement('pre');
                    bodyPre.className = 'wb-tl-tool-body';
                    bodyPre.setAttribute('data-tl-tool-detail', '');
                    det.appendChild(sum);
                    det.appendChild(bodyPre);
                    const createdDet = det;
                    createdDet.addEventListener('toggle', function () {
                        userToggledTools.add(createdDet);
                    });
                    toolsHost.appendChild(det);
                } else if (frame.open !== undefined && !userToggledTools.has(det)) {
                    det.open = Boolean(frame.open);
                }

                if (frame.name !== undefined) {
                    var nEl = det.querySelector<HTMLElement>('[data-tl-tool-name]');
                    if (nEl) { nEl.textContent = String(frame.name); }
                }
                if (frame.summary !== undefined) {
                    var sEl = det.querySelector<HTMLElement>('[data-tl-tool-summary]');
                    if (sEl) { sEl.textContent = String(frame.summary); }
                }
                if (frame.detail !== undefined) {
                    var dEl = det.querySelector<HTMLElement>('[data-tl-tool-detail]');
                    if (dEl) { dEl.textContent = String(frame.detail); }
                }
                return;
            }

            if (fType === 'delta') {
                if (host.getAttribute('data-tl-state') === 'idle') {
                    setState('live');
                }
                scheduleDelta(frame.stepId, frame.text !== undefined ? String(frame.text) : '');
                return;
            }

            if (fType === 'done') {
                flushDeltas();
                closeSource();
                var doneSummary = frame.summary || frame.meta || '';
                setState('done', doneSummary, labelForState(host, 'done') + (doneSummary ? '：' + doneSummary : ''));
                return;
            }

            if (fType === 'error') {
                flushDeltas();
                closeSource();
                var errMsg = frame.message || frame.summary || '';
                setState('error', errMsg, labelForState(host, 'error') + (errMsg ? '：' + errMsg : ''));
            }
        }

        function closeSource(): void {
            if (source) {
                try { source.close(); } catch (_) { /* ignore */ }
                source = null;
            }
            if (rafHandle !== null && typeof global.cancelAnimationFrame === 'function') {
                global.cancelAnimationFrame(rafHandle);
                rafHandle = null;
            }
        }

        function resetTimeline(): void {
            closeSource();
            pendingDeltas.clear();
            stepsRoot.innerHTML = '';
            lastStepId = '';
            if (streamEl) {
                streamEl.textContent = '';
                streamEl.hidden = true;
            }
            setState('idle', '');
        }

        function stopTimeline(userTriggered: boolean): void {
            flushDeltas();
            closeSource();
            if (userTriggered) {
                setState('stopped', undefined, labelForState(host, 'stopped'));
                host.dispatchEvent(new CustomEvent('wb:tlstop', { bubbles: true }));
            }
        }

        function parseAndApply(rawData: string, fallbackType?: string): void {
            if (!rawData) { return; }
            try {
                var parsed = JSON.parse(rawData) as WBSseTimelineFrame;
                if (parsed && typeof parsed === 'object') {
                    if (!parsed.type && fallbackType && fallbackType !== 'message') {
                        parsed.type = fallbackType;
                    }
                    applyFrame(parsed);
                    return;
                }
            } catch (_) {
                // 纯文本帧按 delta 追加。
            }
            applyFrame({ type: fallbackType && fallbackType !== 'message' ? fallbackType : 'delta', text: rawData });
        }

        function connectSource(): void {
            var url = (host.getAttribute('data-sse-timeline') || '').trim();
            if (!url || source || typeof EventSource === 'undefined') { return; }
            if (host.getAttribute('data-tl-reset-on-replay') === '1' &&
                host.getAttribute('data-tl-state') !== 'idle') {
                resetTimeline();
            }
            var es = new EventSource(url);
            source = es;
            setState('live', undefined, labelForState(host, 'live'));

            es.onmessage = function (ev: MessageEvent) {
                if (source !== es) { return; }
                parseAndApply(typeof ev.data === 'string' ? ev.data : String(ev.data || ''), 'message');
            };
            ['step', 'tool', 'delta', 'done', 'error'].forEach(function (evtName) {
                es.addEventListener(evtName, function (ev: Event) {
                    if (source !== es) { return; }
                    var me = ev as MessageEvent;
                    if (me && typeof me.data === 'string' && me.data.length > 0) {
                        parseAndApply(me.data, evtName);
                    } else if (evtName === 'error' && es.readyState === 2) {
                        closeSource();
                        setState('error', undefined, labelForState(host, 'error'));
                    }
                });
            });
            es.onerror = function () {
                if (source !== es) { return; }
                if (es.readyState === 2) {
                    closeSource();
                    if (host.getAttribute('data-tl-state') === 'live') {
                        setState('error', undefined, labelForState(host, 'error'));
                    }
                }
            };
        }

        if (stopBtn) {
            stopBtn.addEventListener('click', function (e: MouseEvent) {
                e.preventDefault();
                stopTimeline(true);
            }, { signal: signal });
        }

        if (reconnectBtn) {
            reconnectBtn.addEventListener('click', function (e: MouseEvent) {
                e.preventDefault();
                var url = (host.getAttribute('data-sse-timeline') || '').trim();
                if (url) {
                    closeSource();
                    connectSource();
                } else {
                    host.dispatchEvent(new CustomEvent('wb:tlreplay', { bubbles: true }));
                }
            }, { signal: signal });
        }

        // 记录初始 SSR <details> 的手动切换。
        WBUI.each(host.querySelectorAll<HTMLDetailsElement>('details[data-tl-tool]'), function (d) {
            d.addEventListener('toggle', function () {
                userToggledTools.add(d);
            }, { signal: signal });
        });

        var ctrl: TimelineController = {
            apply: applyFrame,
            connect: connectSource,
            stop: stopTimeline,
            reset: resetTimeline
        };
        controllers.set(host, ctrl);

        if (host.getAttribute('data-tl-manual') !== '1' && (host.getAttribute('data-sse-timeline') || '').trim()) {
            connectSource();
        }

        signal.addEventListener('abort', function () {
            flushDeltas();
            closeSource();
            controllers.delete(host);
        }, { once: true });
    }

    WBUI.sseTimeline = {
        apply: function (host: HTMLElement, frame: WBSseTimelineFrame): void {
            controllers.get(host)?.apply(frame);
        },
        connect: function (host: HTMLElement): void {
            controllers.get(host)?.connect();
        },
        stop: function (host: HTMLElement): void {
            controllers.get(host)?.stop(true);
        },
        reset: function (host: HTMLElement): void {
            controllers.get(host)?.reset();
        }
    };

    if (WBUI.registerControl) {
        WBUI.registerControl<HTMLElement>('[data-sse-timeline]', 'SseTimeline', mountTimeline);
    }
})(window as WBUIGlobalHost);
