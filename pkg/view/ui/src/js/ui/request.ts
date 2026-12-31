/* 原生表单、抽屉与局部读取共用的请求、响应校验、错误区和成功动作。 */
(function () {
    'use strict';
    const uiWords = globalThis.document?.getElementById?.('words-form')?.dataset;
    var global = window as WBUIGlobalHost;
    var ui = (global.WBUI = (global.WBUI as WBUIRuntime | undefined) || ({} as WBUIRuntime));
    if (ui.writeBase) return;

    interface WriteRequest {
        headers: Record<string, string>;
        body?: BodyInit;
    }

    // 单次写请求的状态：归属、错误区、代数与成功动作。
    interface WriteState {
        trace?: ReturnType<NonNullable<WBUIGlobalHost['interactionDebug']>['begin']>;
        discarded?: boolean;
        owner: Element;
        submitter: Element | null;
        target: Element;
        errorBox: Element | null;
        write?: boolean;
        error?: string;
        visitor?: boolean;
        session?: WBSiteSessionApi | null;
        csrfToken?: string;
        generation?: number;
        statusGeneration?: number;
        statusOwner?(): Element | null;
        regions?: Map<string, {target: Element; generation: number}>;
        isCurrent?(): boolean;
        successDetail?: Record<string, unknown>;
        successMessage?: string;
        onError?(message: string, box: Element | null): void;
        next?: string;
        started?: boolean;
        checkAction?: string;
        intent?: WBWriteIntent;
        blocked?: 'completed' | 'expired' | 'conflict';
        done?: boolean;
        freeze?: HTMLElement;
    }

    var generations = new WeakMap<Element, number>();
    // 独立反馈区（例如多个隐藏表单共享的 data-write-host 状态区）单独分代，
    // 防止旧请求晚到覆盖/清空新提示、误滚动或抢焦点，同时不吞掉各自目标的内容交换。
    var statusGenerations = new WeakMap<Element, number>();
    var active = new WeakMap<Element, number>();
    // 发送后的待核实状态独立于在途锁。仅按当前表单（或独立按钮）和提交地址记录，不存请求正文。
    type Check = Pick<WriteState, 'intent' | 'blocked'>;
    const unverified = new WeakMap<Element, Map<string, Check>>();
    const checkPanels = new WeakMap<Element, HTMLElement>();

    function rememberWrite({owner, intent, blocked}: WriteState, action: string) {
        const actions = unverified.get(owner) || new Map<string, Check>();
        actions.set(action, {intent, blocked});
        unverified.set(owner, actions);
    }

    function checkWrite(state: WriteState, action: string) {
        const message = state.blocked === 'completed'
            ? uiWords?.uiIntentDone || '相同操作已有结果，请先核实记录。如需再次执行，请开始新操作。'
            : state.blocked
            ? uiWords?.uiIntentCheck || '原操作已过期或内容不一致。请核实记录，确认需要再次执行后再开始新操作。'
            : uiWords?.uiSaveUnknown || '暂时无法确认是否保存成功。请先查看最新记录，避免重复提交。';
        // 无固定状态区的旧表单只保留当前核实面板，不抢占宿主的共享状态区。
        checkPanels.get(state.owner)?.remove();
        checkPanels.delete(state.owner);
        let box = state.errorBox;
        if (!box && typeof HTMLElement !== 'undefined' && state.owner instanceof HTMLElement) {
            const anchor = state.submitter || state.owner;
            const panel = document.createElement('div');
            panel.className = 'ui-error-panel';
            checkPanels.set(state.owner, panel);
            if (anchor.getClientRects().length) anchor.after(panel);
            else state.owner.after(panel);
            box = panel;
        }
        if (box) {
            feedback(box, message, [], true);
            const check = document.createElement('a');
            check.className = 'btn btn-sm';
            check.href = location.href;
            check.target = '_blank';
            check.rel = 'noopener';
            check.textContent = uiWords?.uiCheckPage || '在新标签页打开当前页';
            const release = document.createElement('button');
            release.type = 'button';
            release.className = 'btn btn-sm';
            release.textContent = state.blocked
                ? uiWords?.uiIntentNew || '已核实，开始新操作'
                : uiWords?.uiNotSaved || '已核实未保存，解除限制';
            release.addEventListener('click', () => {
                if (!box.isConnected || !box.contains(release)) return;
                if (state.errorBox ? !statusCurrent(state) : checkPanels.get(state.owner) !== box) return;
                if (state.blocked) state.intent?.startNew();
                unverified.get(state.owner)?.delete(action);
                if (!state.errorBox) {
                    checkPanels.delete(state.owner);
                    box.remove();
                    return;
                }
                box.replaceChildren();
                box.removeAttribute('data-tone');
                box.setAttribute('role', 'status');
                (box as HTMLElement).hidden = true;
            });
            box.append(check, release);
            box.scrollIntoView?.({block:'nearest'});
        }
        // 窄屏上的浮动提示会挡住核实链接和解除按钮。已有可见反馈时仅在原位显示。
        if (!box || box.getClientRects?.().length === 0) toast(message);
    }
    // 所有请求共享一次离页监听。只取消离页瞬间仍在途的请求，恢复页面后可继续发起。
    const inFlight = new Set<() => void>();
    window.addEventListener('pagehide', () => {
        for (const discard of [...inFlight]) discard();
    });
    var builders: Record<string, (owner: HTMLFormElement, submitter: Element | null) => unknown> = Object.create(null);

    function attr(state: WriteState, name: string): string {
        if (state.submitter?.hasAttribute(name)) return state.submitter.getAttribute(name) || '';
        return state.owner.getAttribute(name) || '';
    }

    function hasAttr(state: WriteState, name: string): boolean {
        return !!state.submitter?.hasAttribute(name) || state.owner.hasAttribute(name);
    }

    function isHiddenAncestor(el: Element | null | undefined): boolean {
        for (var cur = el; cur; cur = cur.parentElement) {
            if (cur.classList?.contains('hidden-form') || (typeof cur.hasAttribute === 'function' && cur.hasAttribute('hidden'))) {
                return true;
            }
        }
        return false;
    }

    function insideOwnerScope(el: Element, owner: Element): boolean {
        // 从候选节点自身查到 owner 之前，独立子宿主、组件或表单的根节点也归子级。
        for (var cur: Element | null = el; cur && cur !== owner; cur = cur.parentElement) {
            if (cur.tagName === 'FORM' ||
                (typeof cur.hasAttribute === 'function' && (cur.hasAttribute('data-write-host') || cur.hasAttribute('data-widget')))) {
                return false;
            }
        }
        return true;
    }

    function statusOf(owner: Element): Element | null {
        // 隐藏表单或位于隐藏容器内的提示不可见，优先使用所属宿主的外置可见错误区。
        var hostForm = owner.closest?.('form');
        var hidden = owner.classList?.contains('hidden-form') || hostForm?.classList?.contains('hidden-form') ||
            (typeof owner.hasAttribute === 'function' && owner.hasAttribute('hidden')) ||
            isHiddenAncestor(owner.parentElement);
        var own: Element | null = null;
        if (!hidden) {
            var allOwn = typeof owner.querySelectorAll === 'function' ? owner.querySelectorAll('[data-write-status]') : null;
            if (allOwn && allOwn.length) {
                own = Array.from(allOwn).find(function (box) {
                    return insideOwnerScope(box, owner) && !isHiddenAncestor(box.parentElement);
                }) || null;
            } else if (typeof owner.querySelector === 'function') {
                var singleOwn = owner.querySelector('[data-write-status]');
                own = singleOwn && insideOwnerScope(singleOwn, owner) && !isHiddenAncestor(singleOwn.parentElement) ? singleOwn : null;
            }
        }
        if (own) return own;
        var host = owner.closest('[data-write-host]');
        if (!host || isHiddenAncestor(host)) return null;
        // 宿主错误区不能借用其他表单、嵌套宿主、懒加载组件或隐藏容器内的区域；多个候选不猜测归属。
        var boxes = Array.from(host.querySelectorAll('[data-write-status]')).filter(function (box) {
            return !box.closest('form') && !box.closest('[data-widget]') &&
                box.closest('[data-write-host]') === host &&
                !isHiddenAncestor(box.parentElement);
        });
        return boxes.length === 1 ? boxes[0] : null;
    }

    function stale(state: WriteState): boolean {
        const reason = state.discarded ? 'aborted' :
            generations.get(state.target) !== state.generation ? 'superseded' :
            !state.owner.isConnected || !state.target.isConnected ? 'detached' :
            state.isCurrent && !state.isCurrent() ? 'rebound' :
            state.visitor && state.session !== global.WPSiteSession ? 'session' :
            state.regions && Array.from(state.regions).some(([id, region]) =>
                document.getElementById(id) !== region.target || generations.get(region.target) !== region.generation) ? 'region' : '';
        if (reason) state.trace?.('stale', undefined, undefined, reason);
        return !!reason;
    }

    function toast(message: string): void {
        if (typeof ui.toast === 'function') ui.toast(message, { type: 'error', duration: 6000 });
    }

    function focusFirstInvalid(root: ParentNode | null | undefined): void {
        if (!root || typeof (root as Element).querySelector !== 'function') return;
        var invalid = (root as Element).querySelector('[aria-invalid="true"]:not(:disabled)') as HTMLElement | null;
        if (invalid && typeof invalid.focus === 'function') invalid.focus();
    }

    function failureText(state: WriteState, kind: 'error' | 'network' | 'timeout'): string {
        return state.error || attr(state, 'data-msg-failed') ||
            document.querySelector('[data-request-progress]')?.getAttribute('data-msg-' + kind) || (uiWords?.uiRequestFail || '请求失败');
    }

    function statusCurrent(state: WriteState): boolean {
        const box = state.errorBox;
        if (!box) return false;
        if (!box.isConnected) return false;
        if (statusGenerations.get(box) !== state.statusGeneration) return false;
        if (state.statusOwner && state.owner.isConnected && state.statusOwner() !== box) return false;
        return true;
    }

    function workError(state: WriteState) {
        if (!state.write || state.visitor || !state.owner.closest?.('[data-work-area]')) return;
        if (state.freeze) state.freeze.inert = false;
        state.owner.dispatchEvent(new CustomEvent('write:error', {bubbles:true}));
    }

    function rejected(response: Response) {
        return response.status >= 400 && response.status < 500 && response.status !== 408;
    }

    function fail(state: WriteState, reason: string, message: string, fragment?: Element | DocumentFragment | null, response?: Response): void {
        if (state.done || stale(state)) return;
        // 已校验的 4xx 错误片段可以修正。网关异常、5xx 或无法识别的回执不能证明写入已回滚。
        const check = fragment && response && rejected(response) ? undefined : state.checkAction;
        if (check) rememberWrite(state, check);
        state.trace?.('failed', undefined, undefined, reason);
        state.done = true;
        var box = state.errorBox;
        if (box && !statusCurrent(state)) {
            state.trace?.('stale', undefined, undefined, 'status-superseded');
            return;
        }
        workError(state);
        if (check) return checkWrite(state, check);
        if (state.write && state.visitor) {
            // 只有通过同源、代际与错误片段校验的响应才可请求追加验证。
            const challengeKey = response?.status === 428 && fragment ? response.headers.get('X-Gowp-Challenge-Key') : null;
            state.owner.dispatchEvent(new CustomEvent('write:error', {bubbles:true, detail:{status:response?.status, challengeKey}}));
        }
        if (state.onError) {
            state.onError(fragment?.textContent?.trim() || message, box);
            return;
        }
        if (box) {
            const formOwner = typeof HTMLFormElement !== 'undefined' && state.owner instanceof HTMLFormElement ? state.owner : null;
            const fieldEntries: Record<string, string> = Object.create(null);
            const extraDetails: string[] = [];
            let fieldCount = 0;
            if (state.write && fragment && formOwner && typeof fragment.querySelectorAll === 'function') {
                // 按文档顺序同时读取字段错误与通用明细；只把确实能匹配表单控件且未重复的字段键交给 showFields，
                // 其余（实体明细、重复 ID、无 ID 项、未映射键）完整保留名称、顺序与文案。
                const liNodes = Array.from(new Set(Array.from(fragment.querySelectorAll('.form-error-list > li, li[data-error-field]'))));
                for (const li of liNodes) {
                    const key = (li.getAttribute('data-error-field') || '').trim();
                    const label = (li.querySelector('[data-error-label]')?.textContent || '').trim();
                    const msg = (li.querySelector('[data-error-msg]')?.textContent || li.textContent || '').trim();
                    if (!msg) continue;
                    const display = label && !msg.startsWith(label) ? `${label}：${msg}` : msg;
                    if (key && !Object.prototype.hasOwnProperty.call(fieldEntries, key) && resolveIndexedControls(formOwner, key).length > 0) {
                        fieldEntries[key] = msg;
                        fieldCount++;
                    } else {
                        extraDetails.push(display);
                    }
                }
            }
            if (fieldCount > 0 && formOwner) {
                const headline = (fragment!.querySelector('p')?.textContent || message || '').trim();
                const reqId = (((typeof Element !== 'undefined' && fragment instanceof Element) ? fragment.getAttribute('data-request-id') : null) || fragment!.firstElementChild?.getAttribute?.('data-request-id') || fragment!.querySelector('small')?.textContent || '').trim();
                const res = showFields(formOwner, fieldEntries, extraDetails);
                feedback(box, headline, [...extraDetails, ...res.unmapped], true, res.items);
                if (reqId) {
                    const sm = document.createElement('small');
                    sm.textContent = reqId;
                    box.append(sm);
                }
                if (res.focus && revealControl(res.focus)) {
                    res.focus.scrollIntoView?.({ block: 'nearest' });
                    res.focus.focus();
                } else if (typeof (box as HTMLElement).scrollIntoView === 'function') {
                    (box as HTMLElement).scrollIntoView({ behavior: 'smooth', block: 'nearest' });
                }
                return;
            }
            if (fragment) box.replaceChildren(fragment);
            else box.textContent = message;
            (box as HTMLElement).hidden = false;
            box.setAttribute('data-tone', 'error');
            if (box.hasAttribute('data-write-status')) box.setAttribute('role', 'alert');
            if (typeof (box as HTMLElement).scrollIntoView === 'function') {
                (box as HTMLElement).scrollIntoView({ behavior: 'smooth', block: 'nearest' });
            }
        }
        // 服务端已回填 aria-invalid 的字段优先获得焦点，键盘用户可直接修正。
        focusFirstInvalid(state.owner);
        if (fragment) focusFirstInvalid(fragment);
        // 业务错误已有 Jet 错误区；传输/协议异常或缺失错误区才使用通用提示。
        // 没有错误区但拿到了 Jet 错误片段时，片段里的文案才是真实业务错误
        // （如「该分类下还有子分类」），优先于通用的「请求失败，请重试」。
        if (!fragment || !box) {
            var detail = fragment ? ((fragment as Element).textContent || '').trim() : '';
            toast(detail || message);
        }
    }

    function successTextOf(fragment: DocumentFragment): string {
        if (!fragment || typeof fragment.querySelector !== 'function') return '';
        var status = fragment.querySelector('[role="status"]');
        if (status?.closest?.('[data-wb-private]') || status?.querySelector?.('[data-wb-private]')) return '';
        var text = status ? (status.textContent || '').trim() : '';
        return text && text.length <= 120 ? text : '';
    }

    function fragmentOf(text: string | undefined): DocumentFragment | null {
        if (!text?.trim() || /<!doctype\b|<\/?(?:html|head|body)\b/i.test(text)) return null;
        var template = document.createElement('template');
        template.innerHTML = text;
        return template.content;
    }

    function errorOf(fragment: DocumentFragment): Element | null {
        var root = fragment.firstElementChild;
        if (!root || fragment.children.length !== 1 || !root.matches('[data-ui-error][role="alert"]')) return null;
        // 错误模板是静态事实展示，不接受脚本、表单或跨区域交换指令。
        for (var node of [root, ...root.querySelectorAll('*')]) {
            if (/^(SCRIPT|STYLE|LINK|META|IFRAME|OBJECT|EMBED|FORM|INPUT|BUTTON|SELECT|TEXTAREA|TEMPLATE)$/.test(node.tagName) || node.tagName.startsWith('HX-')) return null;
            for (var attribute of node.attributes) {
                if (/^(hx-|data-hx-|on|data-write-oob)/i.test(attribute.name)) return null;
            }
        }
        return root;
    }

    function drawerFragmentOf(fragment: DocumentFragment): boolean {
        var root = fragment.firstElementChild;
        if (!root || fragment.children.length !== 1 || !root.matches('[data-drawer-fragment]')) return false;
        if (!root.matches('[data-drawer-readonly], form') && !root.querySelector('form')) return false;
        // 抽屉只接纳显式声明的单根片段；拒绝活动内容与外站表单/资源。
        for (var node of [root, ...root.querySelectorAll('*')]) {
            if (/^(SCRIPT|STYLE|LINK|META|BASE|IFRAME|OBJECT|EMBED|SVG|MATH|TEMPLATE|NOSCRIPT)$/.test(node.tagName) || node.tagName.startsWith('HX-')) return false;
            for (var attribute of node.attributes) {
                if (/^on/i.test(attribute.name) || /^(srcdoc|formaction|data-write-oob|data-write-auto|is)$/i.test(attribute.name)) return false;
                if (/^(href|src|action|data-drawer-src|xlink:href|(?:data-)?hx-(?:get|post|put|patch|delete))$/i.test(attribute.name)) {
                    var url = new URL(attribute.value, document.baseURI);
                    if (!/^https?:$/.test(url.protocol) || url.origin !== location.origin || url.username || url.password) return false;
                }
            }
        }
        return true;
    }

    // 多区写入只允许模板点名的目标。各目标与主区域共用同一个请求代数表。
    function reserveRegions(state: WriteState): void {
        const ids = state.owner.getAttribute('data-write-regions')?.trim();
        if (!ids) return;
        const targets = new Map<string, Element>();
        for (const id of ids.split(/\s+/)) {
            const target = document.getElementById(id);
            if (!target || targets.has(id) || target === document.body || !document.body.contains(target) ||
                [state.target, ...targets.values()].some(el => el && (el.contains(target) || target.contains(el)))) {
                state.error = (uiWords?.uiBadTarget || '更新区域配置无效，请刷新页面');
                return;
            }
            targets.set(id, target);
        }
        state.regions = new Map();
        for (const [id, target] of targets) {
            const generation = (generations.get(target) || 0) + 1;
            generations.set(target, generation);
            state.regions.set(id, {target, generation});
        }
    }

    // 先在离线片段上验证并拆分整批更新。缺失、重复或嵌套的区域一律拒绝。
    type RegionSwap = {target: Element; swap: 'innerHTML' | 'outerHTML' | 'delete' | 'morph'; fragment: DocumentFragment};
    function planWrite(state: WriteState, fragment: DocumentFragment, swap: RegionSwap['swap']): RegionSwap[] | null {
        const swaps: RegionSwap[] = [{target:state.target, swap, fragment}];
        const regions = state.regions;
        const forbidden = '[data-ui-error], [data-write-auto], hx-partial, [hx-swap-oob], [data-hx-swap-oob]';
        if (fragment.querySelector(regions ? forbidden : forbidden + ', [data-write-oob]')) return null;
        if (regions && swap === 'delete') return null;
        if (swap === 'morph') {
            if (!ui.morphHTML || regions || !fragment.firstElementChild || !safeWriteContent(fragment, true)) return null;
            return swaps;
        }
        if (!regions && swap !== 'delete') {
            if (state.visitor && (!fragment.firstElementChild || !safeWriteContent(fragment))) return null;
            return swaps;
        }
        if (!safeWriteContent(fragment)) return null;
        const updates = regions ? fragment.querySelectorAll<HTMLElement>('[data-write-oob]') : [];
        if (updates.length !== (regions?.size ?? 0)) return null;
        const seen = new Set<string>();
        for (const node of updates) {
            const mode = node.getAttribute('data-write-oob');
            const region = regions?.get(node.id);
            if (node.parentNode !== fragment || !region || seen.has(node.id) ||
                (mode !== 'innerHTML' && mode !== 'outerHTML')) return null;
            seen.add(node.id);
            node.removeAttribute('data-write-oob');
            const part = document.createDocumentFragment();
            if (mode === 'outerHTML') part.append(node);
            else {
                part.append(...Array.from(node.childNodes));
                node.remove();
            }
            swaps.push({target:region.target, swap:mode, fragment:part});
        }
        if (!fragment.firstElementChild) return null;
        return swaps;
    }

    function safeWriteContent(fragment: DocumentFragment, allowData = false): boolean {
        // 编辑器的主题预设用只读 JSON 数据岛，拒绝可执行或外部脚本。
        if (fragment.querySelector(allowData ? 'script:not([type="application/json"]),script[src]' : 'script')) return false;
        if (fragment.querySelector('style,link,meta,base,iframe,object,embed,math,noscript,foreignObject')) return false;
        for (const el of fragment.querySelectorAll('*')) {
            if (el instanceof HTMLTemplateElement && !safeWriteContent(el.content)) return false;
            for (const attr of el.attributes) {
                if (/^(on|hx-|data-hx-|srcdoc$|is$)/i.test(attr.name)) return false;
                if (/^(action|formaction|href|src|xlink:href)$/i.test(attr.name)) {
                    const url = new URL(attr.value, document.baseURI);
                    if (url.origin !== location.origin || url.username || url.password) return false;
                }
            }
        }
        return true;
    }

    // 只有明确标记的操作响应进入此分支。字段名只与表单控件的实际 name 比较。
    type ActionResult = import('./action.generated.d.ts').ActionResponse;

    function record(v: unknown): v is Record<string, unknown> {
        return !!v && typeof v === 'object' && !Array.isArray(v);
    }

    function actionOf(response: Response, text: string): ActionResult | null {
        if (response.headers.get('X-UI-Action') !== '1' ||
            !/^application\/json(?:;|$)/i.test(response.headers.get('Content-Type') || '')) return null;
        let body: unknown;
        try { body = JSON.parse(text); } catch { return null; }
        return isAction(body, response) ? body : null;
    }

    function isAction(body: unknown, response: Response): body is ActionResult {
        const message = (v: unknown) => typeof v === 'string' && !!v.trim();
        if (!record(body) || body.code !== response.status || !message(body.message) ||
            Object.keys(body).some(k => !['code', 'message', 'data'].includes(k))) return false;
        const data = body.data;
        if (data !== undefined) {
            if (!record(data) || Object.keys(data).some(k => k !== 'fields' && k !== 'items')) return false;
            const {fields, items} = data;
            if (fields !== undefined && (!record(fields) || (response.ok && Object.keys(fields).length) ||
                Object.entries(fields).some(([k,v]) => !k.trim() || !message(v)))) return false;
            if (items !== undefined && (!Array.isArray(items) || items.some(item =>
                !record(item) || !message(item.message) || Object.keys(item).some(k =>
                    !['id','name','message'].includes(k) || typeof item[k] !== 'string')))) return false;
        }
        return true;
    }

    interface FieldSummaryItem {
        key: string;
        label: string;
        message: string;
        target?: HTMLElement;
        remove?: () => void;
    }

    interface ShowFieldsResult {
        focus?: HTMLElement;
        items: FieldSummaryItem[];
        unmapped: string[];
    }

    function isAuthzHidden(el: Element): boolean {
        return el.hasAttribute('data-authz-hidden') || el.hasAttribute('data-permission-hidden');
    }

    // 展开目标控件所在的非权限折叠区（<details>）与页签面板（[role="tabpanel"]）。
    // 若祖先标有权限隐藏标记，绝不自动展开。
    function revealControl(el: HTMLElement): boolean {
        const ancestors: HTMLElement[] = [];
        let cur: HTMLElement | null = el;
        while (cur && cur !== document.body) {
            if (isAuthzHidden(cur)) return false;
            ancestors.push(cur);
            cur = cur.parentElement;
        }
        // 从外向内展开，确保嵌套折叠区/页签顺序正确。
        for (let i = ancestors.length - 1; i >= 0; i--) {
            const node = ancestors[i];
            if (node.tagName === 'DETAILS' && !(node as HTMLDetailsElement).open) {
                (node as HTMLDetailsElement).open = true;
            }
            if (node.getAttribute('role') === 'tabpanel' && node.hidden && node.id) {
                const tabsRoot = node.closest('[data-tabs], .wb-tabs');
                const tabBtn = (tabsRoot || document).querySelector<HTMLElement>('[role="tab"][aria-controls="' + node.id + '"]');
                if (tabBtn && !isAuthzHidden(tabBtn)) {
                    tabBtn.click();
                }
            }
        }
        return !el.closest('[data-authz-hidden], [data-permission-hidden]');
    }

    function controlLabel(form: HTMLFormElement, control: HTMLElement, fallback: string): string {
        if (control.id) {
            const lbl = form.querySelector('label[for="' + (window.CSS?.escape ? window.CSS.escape(control.id) : control.id) + '"]');
            const txt = lbl?.textContent?.replace(/\*$/, '').trim();
            if (txt) return txt;
        }
        const field = control.closest('.form-field');
        const lbl2 = field?.querySelector('label, .form-label');
        const txt2 = lbl2?.textContent?.replace(/\*$/, '').trim();
        if (txt2) return txt2;
        return control.getAttribute('aria-label')?.trim() || fallback;
    }

    // 解析动态行键名：支持 "name[1]"、"name.1"、"items.1.name" 等常见服务端索引形态。
    function resolveIndexedControls(form: HTMLFormElement, key: string): HTMLElement[] {
        const all = Array.from(form.elements).filter(
            (el): el is HTMLElement => el instanceof HTMLElement && el.matches('input:not([type=hidden]), select, textarea')
        );
        const exact = all.filter(el => el.getAttribute('name') === key);
        if (exact.length) return exact;
        const m1 = key.match(/^([^.\[]+)\[(\d+)\]$/);
        const m2 = key.match(/^([^.\[]+)\.(\d+)$/);
        const m3 = key.match(/^[^.\[]+\.(\d+)\.([^.\[]+)$/);
        const name = m1 ? m1[1] : m2 ? m2[1] : m3 ? m3[2] : '';
        const idx = m1 ? Number(m1[2]) : m2 ? Number(m2[2]) : m3 ? Number(m3[1]) : -1;
        if (!name || !Number.isInteger(idx) || idx < 0) return [];
        const byName = all.filter(el => el.getAttribute('name') === name);
        return byName[idx] ? [byName[idx]] : [];
    }

    let fieldSequence = 0;
    const fieldErrors = new WeakMap<HTMLFormElement, Set<() => void>>();
    function showFields(form: HTMLFormElement, fields: Record<string, string>, _details: string[]): ShowFieldsResult {
        const pending = new Set<() => void>();
        fieldErrors.set(form, pending);
        const items: FieldSummaryItem[] = [];
        const unmapped: string[] = [];
        // 按文档顺序收集命中的字段组，支持动态行索引与普通同名字段。
        const all = Array.from(form.elements).filter(
            (el): el is HTMLElement => el instanceof HTMLElement && el.matches('input:not([type=hidden]), select, textarea')
        );
        const entries: Array<{ key: string; message: string; group: HTMLElement[]; order: number }> = [];
        for (const [key, message] of Object.entries(fields)) {
            const group = resolveIndexedControls(form, key);
            if (!group.length) {
                unmapped.push(message);
                continue;
            }
            entries.push({ key, message, group, order: all.indexOf(group[0]) });
        }
        entries.sort((a, b) => a.order - b.order);

        let focus: HTMLElement | undefined;
        for (const { key, message, group } of entries) {
            const first = group[0];
            const host = first.closest('.form-field');
            const slot = host?.querySelector<HTMLElement>('.form-error[hidden], [data-field-error][hidden]');
            const hint = slot || document.createElement('span');
            if (!slot) {
                hint.className = 'form-error';
                (first.closest('.wbs') || first).after(hint);
            }
            const prior = hint.textContent;
            hint.id ||= 'action-field-' + (++fieldSequence);
            hint.textContent = message;
            hint.hidden = false;
            const summaryEntry: FieldSummaryItem = {
                key,
                label: controlLabel(form, first, key),
                message,
                target: first
            };
            items.push(summaryEntry);
            const undo: (() => void)[] = [];
            const clear = () => {
                pending.delete(clear);
                for (const restore of undo) restore();
                if (slot) { hint.textContent = prior; hint.hidden = true; }
                else hint.remove();
                summaryEntry.remove?.();
            };
            pending.add(clear);
            for (const control of group) {
                const trigger = control.matches('.wbs-native') && control.closest('.wbs')?.querySelector<HTMLElement>('.wbs-trigger');
                const visible = trigger || control;
                if (!visible.matches(':disabled') && !control.closest('[data-authz-hidden], [data-permission-hidden]')) {
                    if (visible.getClientRects().length || control.closest('details, [role="tabpanel"]')) {
                        focus ||= visible;
                    }
                }
                for (const el of trigger ? [control, trigger] : [control]) {
                    const invalid = el.getAttribute('aria-invalid');
                    const description = el.getAttribute('aria-describedby');
                    el.setAttribute('aria-invalid', 'true');
                    if (!description?.split(/\s+/).includes(hint.id))
                        el.setAttribute('aria-describedby', [description, hint.id].filter(Boolean).join(' '));
                    undo.push(() => {
                        if (invalid === null) el.removeAttribute('aria-invalid'); else el.setAttribute('aria-invalid', invalid);
                        if (description === null) el.removeAttribute('aria-describedby'); else el.setAttribute('aria-describedby', description);
                    });
                }
                for (const event of ['input','change']) {
                    control.addEventListener(event, clear);
                    undo.push(() => control.removeEventListener(event, clear));
                }
            }
        }
        return { focus, items, unmapped };
    }

    function feedback(box: Element, message: string, details: string[], error: boolean, summaryItems?: FieldSummaryItem[]) {
        box.textContent = message;
        const hasSummary = error && summaryItems && summaryItems.length > 0;
        if (hasSummary || details.length) {
            const list = document.createElement('ul');
            list.className = 'form-error-summary';
            list.setAttribute('data-error-summary', '');
            list.setAttribute('role', 'list');
            const syncEmpty = () => {
                if (!list.children.length) list.remove();
            };
            if (hasSummary) {
                for (const item of summaryItems!) {
                    const li = document.createElement('li');
                    const target = item.target;
                    if (target) {
                        const btn = document.createElement('button');
                        btn.type = 'button';
                        btn.className = 'form-error-summary-link';
                        btn.textContent = item.label ? `${item.label}：${item.message}` : item.message;
                        btn.addEventListener('click', () => {
                            if (!target.isConnected) return;
                            if (!revealControl(target)) return;
                            const trigger = target.matches('.wbs-native') && target.closest('.wbs')?.querySelector<HTMLElement>('.wbs-trigger');
                            const dest = trigger || target;
                            dest.scrollIntoView?.({ block: 'center', behavior: 'auto' });
                            dest.focus();
                        });
                        li.append(btn);
                    } else {
                        li.textContent = item.message;
                    }
                    item.remove = () => { li.remove(); syncEmpty(); };
                    list.append(li);
                }
            }
            for (const detail of details) {
                const li = document.createElement('li');
                li.className = 'form-error-summary-unmapped';
                li.textContent = detail;
                list.append(li);
            }
            box.append(list);
        }
        (box as HTMLElement).hidden = false;
        box.setAttribute('role', error ? 'alert' : 'status');
        box.setAttribute('data-tone', error ? 'error' : 'success');
    }

    function acceptAction(state: WriteState, options: WBHTMLRequest, response: Response, result: ActionResult | null): boolean {
        if (stale(state)) return false;
        const invalid = () => {
            fail(state, 'protocol', failureText(state, 'error'));
            return false;
        };
        if (options.method !== 'POST' || state.error) return invalid();
        if (!result) return invalid();
        const details = (result.data?.items || []).map(item => [item.name || item.id, item.message].filter(Boolean).join(' — '));
        if (!response.ok) {
            if (state.checkAction && !rejected(response)) {
                fail(state, 'http', result.message);
                return false;
            }
            if (state.errorBox && !statusCurrent(state)) {
                state.trace?.('stale', undefined, undefined, 'status-superseded');
                state.done = true;
                return false;
            }
            workError(state);
            const res = result.data?.fields ? showFields(options.form, result.data.fields, details) : undefined;
            const focus = res?.focus;
            const allDetails = res ? [...details, ...res.unmapped] : details;
            state.trace?.('failed', undefined, undefined, 'http');
            state.done = true;
            // 有可见错误区时直接渲染可点击摘要与未映射错误，不重复弹 toast。
            if (state.errorBox) feedback(state.errorBox, result.message, allDetails, true, res?.items);
            else if (allDetails.length && ui.alert) {
                ui.alert(allDetails.join('\n'), {title: result.message, danger: true, onOk: () => { if (focus && revealControl(focus)) focus.focus(); }});
                return false;
            } else toast([result.message, ...allDetails].join('\n'));
            if (focus && revealControl(focus)) {
                focus.scrollIntoView?.({block:'nearest'});
                focus.focus();
            } else state.errorBox?.scrollIntoView?.({block:'nearest'});
            return false;
        }
        // 结构写入必须收到真正的 HTML。不能用一句成功消息替代行、面板、附加区域或动态链接。
        if (!state.target.hasAttribute('data-write-result') || options.swap !== 'innerHTML' ||
            state.regions || hasAttr(state, 'data-write-nav')) return invalid();
        try { state.next = nextURL(state); } catch { return invalid(); }
        state.successMessage = result.message;
        succeed(state, details);
        return true;
    }

    function nextURL(state: WriteState, fragment?: DocumentFragment): string {
        // 去向在提交前已知时由发起表单直接声明；返回片段只负责携带
        // 依赖保存后事实（如新实体 ID）的链接。
        var direct = attr(state, 'data-write-next');
        if (direct) {
            var target = new URL(direct, document.baseURI);
            if (!direct.trim() || target.origin !== location.origin || target.username || target.password) throw new Error((uiWords?.uiLocalLink || '成功导航必须使用本站链接'));
            return target.href;
        }
        var selector = attr(state, 'data-write-nav');
        if (!selector) return '';
        var link = fragment?.querySelector(selector);
        if (!link?.matches('a[href]')) throw new Error((uiWords?.uiMissingLink || '成功响应缺少声明的下一步链接'));
        var url = new URL(link.getAttribute('href') as string, document.baseURI);
        if (url.origin !== location.origin || url.username || url.password) throw new Error((uiWords?.uiLocalLink || '成功导航必须使用本站链接'));
        return url.href;
    }

    function succeed(state: WriteState, details?: string[]): void {
        if (state.done || state.discarded || generations.get(state.target) !== state.generation) return;
        state.trace?.('success');
        // 本表单已收到明确成功，用户可继续编辑。其他页面必须先核实同一操作。
        state.intent?.startNew();
        state.done = true;
        const canUpdateStatus = statusCurrent(state);
        if (canUpdateStatus && state.errorBox?.isConnected) {
            if (state.errorBox !== state.target || (details && state.errorBox.getAttribute('data-tone') === 'error')) {
                state.errorBox.replaceChildren();
                (state.errorBox as HTMLElement).hidden = true;
            } else {
                (state.errorBox as HTMLElement).hidden = false;
            }
            state.errorBox.removeAttribute('data-tone');
            if (state.errorBox.hasAttribute('data-write-status')) state.errorBox.setAttribute('role', 'status');
        }
        if (!state.write) return;
        if (typeof HTMLFormElement !== 'undefined' && state.owner instanceof HTMLFormElement) {
            ui.dirty?.commitSubmit?.(state.owner);
        }
        var eventTarget: Element | Document = state.owner.isConnected ? state.owner : document;
        eventTarget.dispatchEvent(new CustomEvent('write:success', {
            bubbles: true, detail: { owner: state.owner, ...state.successDetail }
        }));
        var close = attr(state, 'data-write-close');
        if (close) {
            var panel = document.querySelector(close) as HTMLElement | null;
            // 成功动作常紧跟 reload/navigate：抽屉必须同步收尾并清掉 URL 参数。
            if (panel?.matches('[data-drawer]') && typeof ui.closeDrawer === 'function') ui.closeDrawer({ immediate: true });
            else if (panel) {
                panel.hidden = true;
                panel.dispatchEvent(new CustomEvent('wbui:drawer-close', { bubbles: true }));
            }
        }
        const area = state.owner.closest?.<HTMLElement>('[data-work-area]');
        let reload = hasAttr(state, 'data-write-reload') || !!area?.hasAttribute('data-work-reload');
        if (!state.next && reload && area) {
            // 独立表单共用长页面。其它部分或在途输入仍有改动时，留到最后一次保存再刷新。
            if (ui.dirty?.any()) {
                area.setAttribute('data-work-reload', '');
                state.freeze = undefined; // 依赖重载更新标识的区域须继续锁定，避免重复新增。
                reload = false;
            } else {
                const main = area.closest('.admin-content');
                const side = area.querySelector(':scope > .work-side');
                history.replaceState({...history.state, workScroll: [main?.scrollTop, side?.scrollTop]}, '');
            }
        }
        var willLeave = !!(state.next || reload);
        var toastApi = ui.toast as WBToastApi | undefined;
        var flashMsg = state.successMessage || (willLeave && typeof toastApi?.flash === 'function' ? (uiWords?.uiOpSuccess || '操作成功') : '');
        const mode = details ? attr(state, 'data-write-feedback') : '';
        if (mode !== 'silent' && flashMsg) {
            if (willLeave) {
                toastApi?.flash?.(flashMsg, { type: 'success' });
            } else if (details && canUpdateStatus && state.errorBox?.isConnected && !close && (mode === 'inline' || details.length || !toastApi)) {
                feedback(state.errorBox, flashMsg, details, false);
            } else if (details && !canUpdateStatus && state.errorBox) {
                // 共享状态区已被更新的请求接管，不再用旧成功覆盖它。
            } else if (details?.length && ui.alert) {
                ui.alert(details.join('\n'), { title: flashMsg });
            } else {
                toastApi?.([flashMsg, ...(details || [])].join('\n'), { type: 'success' });
            }
        }
        if (state.next) window.location.assign(state.next);
        else if (reload) window.location.reload();
    }

    function configure(options: WBHTMLRequest, request: WriteRequest): WriteState {
        const unsafe = options.method === 'POST';
        const form = unsafe ? options.form : options.target.closest('form');
        const button = unsafe ? options.submitter : null;
        // 独立操作只借用表单的凭证与错误区，不能继承保存动作的导航、请求编码和清脏行为。
        var independent = button?.hasAttribute('formaction') ? button : null;
        var owner = independent || form || options.target;
        var submitter = independent ? null : button;
        const drawer = button?.closest?.('[data-drawer]');
        const local = drawer && !drawer.contains(form) && button ? statusOf(button) : null;
        // 先确定错误区的归属，避免读取目标内的表单和抽屉上一步的错误区。
        let errorBox: Element | null;
        let statusOwner: (() => Element | null) | undefined;
        if (!unsafe && options.source) {
            errorBox = options.source.matches('[data-read-trigger]') ? null : statusOf(options.source);
            if (errorBox) statusOwner = () => statusOf(options.source!);
        } else if (!unsafe && options.target.matches('[data-drawer-body]')) {
            errorBox = options.target.closest('[data-drawer]')?.querySelector(':scope > [data-write-status]') || null;
        } else {
            errorBox = local || statusOf(form || owner);
            if (!local && errorBox) statusOwner = () => statusOf(form || owner);
        }
        // 同一区域可由不同表单或读入口更新，按目标分配代数。
        const state: WriteState = { owner, submitter, target: options.target, errorBox, statusOwner, write:unsafe,
            isCurrent:options.isCurrent, onError:unsafe ? undefined : options.onError };
        if (unsafe && !form?.hasAttribute('data-write')) state.error = (uiWords?.uiWriteMissing || '缺少写入声明');
        request.headers.Accept = unsafe ? 'text/html, application/json' : 'text/html';
        var url = new URL(options.action, document.baseURI);
        if (url.origin !== location.origin) state.error = (uiWords?.uiLocalOnly || '界面请求必须使用本站端点');
        if (global.WPSitePreview?.active && (unsafe || /^\/(?:api\/site|_fragments)\//.test(url.pathname))) {
            state.error = (uiWords?.wbPrevReadonly || '模拟预览：不会提交真实数据，请在发布页面中操作。');
            return state;
        }
        if (!unsafe) return state;
        var session = attr(state, 'data-write-session');
        state.visitor = session === 'visitor';
        if (session && session !== 'visitor') state.error = (uiWords?.uiBadSession || '未知的写请求会话类型');
        state.session = state.visitor ? global.WPSiteSession : null;
        var token = state.visitor ? state.session?.csrfToken :
            (form || owner).querySelector<HTMLInputElement>('[name="csrf_token"]')?.value || document.querySelector<HTMLMetaElement>('meta[name="csrf-token"]')?.content;
        state.csrfToken = token;
        if (!token) state.error = state.visitor ? (uiWords?.siteWait || '访客会话尚未就绪，请稍后重试') : (uiWords?.uiNoCsrf || '缺少 CSRF 令牌，请刷新页面');
        else request.headers['X-CSRF-Token'] = token;
        return state;
    }

    function beginRequest(state: WriteState, request: WriteRequest) {
        if (state.discarded) return false;
        state.generation = (generations.get(state.target) || 0) + 1;
        generations.set(state.target, state.generation);
        if (state.errorBox) {
            state.statusGeneration = (statusGenerations.get(state.errorBox) || 0) + 1;
            statusGenerations.set(state.errorBox, state.statusGeneration);
        }
        if (state.error) throw new Error(state.error);
        // 固定去向可以在写入前拒绝，避免动作已成功却无法导航。响应内的实体链接仍需收到片段后校验。
        if (state.write && attr(state, 'data-write-next')) nextURL(state);
        var name = state.write && attr(state, 'data-write-builder');
        if (name) {
            if (!builders[name]) throw new Error((uiWords?.uiNoProvider || '未注册的业务对象提供器：{name}').replace('{name}', () => String(name)));
            var payload = builders[name](state.owner as HTMLFormElement, state.submitter);
            if (!payload || typeof payload !== 'object' || Array.isArray(payload) || typeof (payload as { then?: unknown }).then === 'function') throw new Error((uiWords?.uiBadPayload || '业务对象提供器必须返回对象'));
            request.body = JSON.stringify(payload);
            request.headers['Content-Type'] = 'application/json';
        }
        // 原生表单只有需要比对未保存修改时才显式保留快照，不向事件复制令牌、文件或编辑器 JSON。
        if (state.write && state.visitor) {
            // 工作流用对象身份关联本次提交，不向事件暴露表单正文、凭证或响应。
            const requestKey = Object.freeze({});
            state.successDetail = { requestKey };
            state.owner.dispatchEvent(new CustomEvent('write:start', {
                bubbles: true, detail: {owner: state.owner, requestKey}
            }));
        } else if (state.write && state.owner.hasAttribute('data-write-snapshot') &&
            request.body instanceof URLSearchParams && !state.owner.querySelector('input[type="password"]')) {
            const snapshot = new URLSearchParams(request.body);
            snapshot.delete('csrf_token');
            state.successDetail = {requestBody:snapshot.toString()};
        }
        state.started = true;
        const count = active.get(state.owner) || 0;
        active.set(state.owner, count + 1);
        if (!count) {
            state.owner.setAttribute('aria-busy', 'true');
            if (state.write && typeof HTMLFormElement !== 'undefined' && state.owner instanceof HTMLFormElement) {
                ui.dirty?.beginSubmit?.(state.owner);
                if (state.owner.hasAttribute('data-work-freeze') && state.owner.closest('[data-work-area]')) {
                    state.freeze = state.owner.closest<HTMLElement>('[data-work-freeze-area]') || state.owner;
                    state.freeze.inert = true;
                }
            }
        }
    }

    function readHeaders(state: WriteState, response: Response) {
        state.trace?.('response', response.status, response.headers.get('X-Request-Id'));
        if (state.visitor && state.session && global.WPSiteSession === state.session) {
            var token = response.headers.get('X-CSRF-Token');
            // 会话轮换独立于表单代数；迟到响应只能更新发出时仍有效的令牌。
            if (token && state.session.csrfToken === state.csrfToken) state.session.csrfToken = token;
        }
        for (var header of response.headers.keys()) {
            if (header.toLowerCase().startsWith('hx-')) state.error = (uiWords?.uiBadHeaders || '界面响应不得携带后端导航或交换指令头');
        }
        if (response.redirected) state.error = (uiWords?.uiNoRedirect || '界面响应不得重定向');
    }

    function acceptResponse(state: WriteState, response: Response, fragment: DocumentFragment | null | false) {
        if (stale(state)) return false;
        const html = fragment !== false;
        if (state.error || !fragment) {
            fail(state, state.error ? 'protocol' : html ? 'fragment' : 'content-type', state.error || (state.write ? failureText(state, 'error') : (uiWords?.uiNoFragment || '接口未返回有效 HTML 片段')));
            return false;
        }
        if (!response.ok || fragment.firstElementChild?.hasAttribute?.('data-ui-error')) {
            var error = errorOf(fragment);
            fail(state, response.ok ? 'ui-error' : 'http', failureText(state, 'error'), error, response);
            return false;
        }
        try {
            if (state.target.matches('[data-drawer-body]') && !drawerFragmentOf(fragment)) {
                fail(state, 'drawer', (uiWords?.uiBadDrawer || '接口未返回有效抽屉片段'));
                return false;
            }
            state.next = state.write ? nextURL(state, fragment) : '';
        }
        catch (error) { fail(state, 'navigation', (uiWords?.uiNoFragment || '接口未返回有效 HTML 片段')); return false; }
        state.successMessage = state.write && !state.regions ? successTextOf(fragment) : '';
        return fragment;
    }

    function finishRequest(state: WriteState) {
        state.trace?.('finish');
        if (state.freeze) state.freeze.inert = false;
        if (!state.started) return;
        state.started = false;
        var count = Math.max(0, (active.get(state.owner) || 1) - 1);
        if (count) active.set(state.owner, count);
        else {
            active.delete(state.owner);
            state.owner.removeAttribute('aria-busy');
            if (state.write && typeof HTMLFormElement !== 'undefined' && state.owner instanceof HTMLFormElement) {
                ui.dirty?.endSubmit?.(state.owner);
            }
        }
    }

    ui.writeBase = {
        // 只解码第一方 JSON 信封。载荷仍是 unknown，各调用端核验自己消费的字段。
        async readJSON(response: Response) {
            if (response.redirected || response.headers.get('X-UI-Action') !== null ||
                !/^application\/json(?:;|$)/i.test(response.headers.get('Content-Type') || '')) throw new Error();
            const body: unknown = await response.json();
            if (!record(body) || body.code !== response.status || typeof body.message !== 'string') throw new Error();
            return {code: body.code, message: body.message, data: body.data};
        },
        async request(options) {
            const {target, method, action} = options;
            const source = options.method === 'POST' ? options.form : options.source || target;
            const signal = options.signal;
            if (signal?.aborted || !source.isConnected || !target.isConnected) return false;
            const request: WriteRequest = {headers: {}, body: options.method === 'POST' ? options.body : undefined};
            const state = configure(options, request);
            if (options.method === 'POST' && !state.error) {
                for (const clear of fieldErrors.get(options.form) || []) clear();
                reserveRegions(state);
            }
            state.trace = global.interactionDebug?.begin(method);
            state.trace?.('start');
            const controller = new AbortController();
            const discard = () => {
                if (!state.done && !state.discarded) {
                    state.discarded = true;
                    state.trace?.('discarded', undefined, undefined, signal?.aborted ? 'aborted' : 'pagehide');
                    controller.abort();
                }
            };
            const timeout = setTimeout(() => controller.abort(), 30000);
            inFlight.add(discard);
            signal?.addEventListener('abort', discard);
            let receiving = false;
            document.dispatchEvent(new Event('wb:request-start'));
            try {
                if (beginRequest(state, request) === false) return false;
                if (method === 'POST' && !state.visitor && !signal && !state.owner.hasAttribute('data-write-auto')) {
                    const previous = unverified.get(state.owner)?.get(action);
                    if (previous) {
                        Object.assign(state, previous);
                        state.checkAction = action;
                        fail(state, 'unverified', '');
                        return false;
                    }
                    const actor = document.head?.querySelector<HTMLMetaElement>('meta[name="write-actor"]');
                    if (actor) {
                        try {
                            if (!actor.content || !ui.writeIntent) throw new Error('Missing write identity');
                            state.intent = await ui.writeIntent(state.owner, actor.content, action, request.body);
                        } catch {
                            fail(state, 'storage', uiWords?.uiIntentStore || '未能记录本次操作，未发送请求。请允许本站使用浏览器存储后重试。');
                            return false;
                        }
                        if (!state.intent || stale(state)) return false;
                        if (controller.signal.aborted) throw new Error('Timeout');
                        if (state.intent.blocked) {
                            state.blocked = state.intent.blocked;
                            state.checkAction = action;
                            fail(state, 'unverified', '');
                            return false;
                        }
                        request.headers['Idempotency-Key'] = state.intent.key;
                    }
                    state.checkAction = action;
                }
                receiving = true;
                const response = await fetch(action, {
                    method, headers: request.headers, body: request.body, mode:'same-origin',
                    redirect:'error', signal:controller.signal
                });
                readHeaders(state, response);
                const text = await response.text();
                receiving = false;
                const actionReply = response.headers.has('X-UI-Action');
                const result = actionReply ? actionOf(response, text) : null;
                const parsed = !actionReply && /^text\/html(?:;|$)/i.test(response.headers.get('Content-Type') || '') && fragmentOf(text);
                if (state.intent) {
                    const status = response.headers.get('Idempotency-Status');
                    if (status === 'accepted' && response.ok || status === 'rejected' && rejected(response)) {
                        // 状态头与正文须同时有效，否则另一页仍须用原键核实。
                        const valid = actionReply ? result : parsed && (response.ok
                            ? !parsed.firstElementChild?.hasAttribute('data-ui-error') : errorOf(parsed));
                        if (!state.error && valid) await state.intent.finish(response.ok);
                    } else if (status || response.ok || !rejected(response)) {
                        // 未进入台账的鉴权/CSRF 拒绝不释放旧操作。执行中、存储异常或未知协议只允许同键核实。
                        if (status === 'completed') {
                            await state.intent.finish(true);
                            state.blocked = 'completed';
                        } else if (status === 'conflict') state.blocked = 'conflict';
                        fail(state, 'unverified', '');
                        return false;
                    }
                }
                // 取消可能晚于响应入队，交换前再次确认这仍是原来的表单和目标。
                if (state.discarded) {
                    state.trace?.('stale', undefined, undefined, 'aborted');
                    return false;
                }
                if (controller.signal.aborted) throw new Error((uiWords?.uiTimeout || '请求超时'));
                if (actionReply) return acceptAction(state, options, response, result);
                const fragment = acceptResponse(state, response, parsed);
                if (!fragment) return false;
                if (options.method === 'GET' && options.prepare && !options.prepare(fragment)) {
                    fail(state, 'prepare', (uiWords?.uiNoFragment || '接口未返回有效 HTML 片段'));
                    return false;
                }
                const swaps = options.method === 'POST'
                    ? planWrite(state, fragment, options.swap)
                    : [{target, fragment, swap:options.swap || 'innerHTML'}];
                if (!swaps) {
                    fail(state, 'swap', (uiWords?.uiNoFragment || '接口未返回有效 HTML 片段'));
                    return false;
                }
                if (stale(state)) return false;
                for (const part of swaps) part.target.dispatchEvent(new CustomEvent('wb:before-swap', {bubbles:true}));
                if (stale(state)) return false;
                const added: Element[] = [];
                for (const part of swaps) {
                    if (part.swap === 'morph') {
                        ui.morphHTML!(part.target, text);
                        added.push(part.target);
                    } else if (part.swap === 'delete') part.target.remove();
                    else if (part.swap === 'outerHTML') {
                        added.push(...part.fragment.children);
                        part.target.replaceWith(part.fragment);
                    } else {
                        added.push(part.target);
                        part.target.replaceChildren(part.fragment);
                    }
                }
                succeed(state);
                for (const el of added) {
                    if (!el.isConnected) continue;
                    document.dispatchEvent(new CustomEvent('wb:rescan', {detail:{el}}));
                    document.dispatchEvent(new CustomEvent('wb:content-ready', {detail:{el}}));
                }
                return true;
            } catch {
                if (!state.discarded) {
                    const kind = controller.signal.aborted ? 'timeout' : receiving ? 'network' : 'error';
                    fail(state, kind === 'error' ? (state.started ? 'swap' : 'setup') : kind, failureText(state, kind));
                }
                return false;
            } finally {
                // 离页、抽屉关闭或响应过期时保持静默，若原表单仍被复用，不能据此放行重复写入。
                if (state.checkAction && !state.done) rememberWrite(state, state.checkAction);
                clearTimeout(timeout);
                inFlight.delete(discard);
                signal?.removeEventListener('abort', discard);
                finishRequest(state);
                document.dispatchEvent(new Event('wb:request-end'));
            }
        },
        registerPayloadBuilder: function (name: string, fn: (owner: HTMLFormElement, submitter: Element | null) => unknown) {
            if (!name || typeof fn !== 'function') throw new Error('注册能力需要名称和函数');
            if (Object.prototype.hasOwnProperty.call(builders, name)) throw new Error('能力重复注册: ' + name);
            builders[name] = fn;
        }
    } satisfies WBWriteBaseApi;

    // 静态编辑器预览也拦截普通表单的写提交，不发送真实业务请求。
    document.addEventListener('submit', function (event) {
        // submit 的 target 是提交的表单元素。
        var form = event.target as HTMLFormElement;
        if (global.WPSitePreview?.active && ((event.submitter?.getAttribute('formmethod') || form.getAttribute('method') || 'get').toLowerCase() !== 'get' || form.hasAttribute('data-write'))) {
            event.preventDefault();
            var box = statusOf(form);
            if (box) {
                box.textContent = (uiWords?.wbPrevReadonly || '模拟预览：不会提交真实数据，请在发布页面中操作。');
                (box as HTMLElement).hidden = false;
            }
        }
    }, true);
})();
