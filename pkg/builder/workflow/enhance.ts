// ---------- 节点级条件工作流：script[data-wb-wf] 里的 JSON 规则 ----------
//
// 编译端把每个节点的工作流序列化成 <script type="application/json" data-wb-wf="ID">，
// 这里只解释白名单里的 trigger / condition / action —— 页面上没有可执行的作者代码，
// 规则里也不存在表达式的求值面（AGENTS.md 不变量 4）。
//
// 编辑器画布不执行：预览产物带 data-wb-wf-preview，见到即整体跳过（否则 hide / load /
// goto 会在作者编辑时把画布搅乱）。

type WfRule = import('../editor/src/js/editor/contracts.generated.d.ts').WorkflowRule;
type WfAction = import('../editor/src/js/editor/contracts.generated.d.ts').Action;
type WfTrigger = WfRule['trigger'];
type WfGroup = NonNullable<WfRule['when']>;
type WfCond = import('../editor/src/js/editor/contracts.generated.d.ts').CondLeaf;

interface WfContext {
    el: HTMLElement | null;
    form: HTMLFormElement | null;
}

interface WfRuntime {
    init: () => void;
    evaluate: (group: WfGroup | undefined, ctx: WfContext) => boolean;
    run: (rule: WfRule) => void;
}

var wfScriptsBound = false;
// 每个请求捕获提交当时的动作分支，表单重置或乱序响应不影响本次选择。
type WfCommit = () => void;
var wfClicks = new WeakMap<HTMLElement, Array<(ev: MouseEvent) => void>>();
var wfSubmitBindings = new WeakMap<HTMLFormElement, Array<() => WfCommit | undefined>>();
var wfPendingSubmits = new WeakMap<object, { owner: HTMLFormElement; commits: WfCommit[] }>();

function initWorkflows(): void {
    var scripts = wfToArray(document.querySelectorAll('script[data-wb-wf]')) as HTMLScriptElement[];
    if (!scripts.length) return;
    for (var i = 0; i < scripts.length; i++) {
        // 编辑器画布/草稿预览：整页不执行。
        if (scripts[i].hasAttribute('data-wb-wf-preview')) return;
    }
    if (!wfScriptsBound) {
        wfScriptsBound = true;
        document.addEventListener('write:start', wfOnWriteStart);
        document.addEventListener('write:success', wfOnWriteSuccess);
    }
    for (var s = 0; s < scripts.length; s++) {
        var script = scripts[s];
        if (script.getAttribute('data-wb-wf-bound') === '1') continue;
        script.setAttribute('data-wb-wf-bound', '1');
        var raw = script.textContent || '';
        var rules = wfParseRules(raw);
        if (!rules.length) continue;
        for (var r = 0; r < rules.length; r++) {
            wfBindRule(rules[r], script);
        }
    }
    (window as any).__wbWorkflow = {
        init: initWorkflows,
        evaluate: wfMatchGroup,
        run: (rule: WfRule) => wfRunActions(rule.actions || [])
    } as WfRuntime;
}

function wfParseRules(raw: string): WfRule[] {
    try {
        var parsed = JSON.parse(raw);
        if (!parsed || !parsed.rules || !parsed.rules.length) return [];
        return parsed.rules as WfRule[];
    } catch (_) {
        return [];
    }
}

function wfToArray(list: NodeListOf<Element> | null): Element[] {
    return list ? [].slice.call(list) : [];
}

// 每个节点只监听一次。外部已经阻止的事件不处理，节点自己的拦截不影响后续规则。
function wfBindClick(el: HTMLElement, run: (ev: MouseEvent) => void): void {
    const existing = wfClicks.get(el);
    if (existing) {
        existing.push(run);
        return;
    }
    const handlers = [run];
    wfClicks.set(el, handlers);
    el.addEventListener('click', (ev: MouseEvent) => {
        if (ev.defaultPrevented || ev.button && ev.button !== 0) return;
        if (ev.metaKey || ev.ctrlKey || ev.shiftKey || ev.altKey) return;
        // 弹窗内的操作不应冒泡到背后页面的开窗规则。
        if (typeof Element !== 'undefined' && ev.target instanceof Element &&
            ev.target.closest('dialog') !== el.closest('dialog')) return;
        for (const handle of handlers) handle(ev);
    });
}

// wfBindRule 把一条规则挂到它的触发条件上；once 规则执行后自行解绑。
function wfBindRule(rule: WfRule, script: HTMLElement): void {
    if (!rule || rule.disabled || !rule.trigger || !Array.isArray(rule.actions) || !rule.actions.length) return;
    var ctx: WfContext = { el: wfTriggerElement(rule.trigger, script), form: null };
    ctx.form = ctx.el && ctx.el.closest ? (ctx.el.closest('form') as HTMLFormElement) : null;
    var fired = false;

    function prepare(): WfCommit | undefined {
        if (fired) return;
        const actions = wfMatchGroup(rule.when, ctx) ? rule.actions : rule.otherwise;
        if (!Array.isArray(actions) || !actions.length) return;
        return () => {
            if (fired) return;
            if (rule.once) fired = true;
            wfRunActions(actions);
        };
    }

    function fire(): void {
        prepare()?.();
    }

    switch (rule.trigger.type) {
        case 'load':
            fire();
            break;
        case 'delay': {
            var seconds = parseFloat(rule.trigger.value || '');
            if (isNaN(seconds) || seconds < 0) return;
            setTimeout(fire, Math.round(seconds * 1000));
            break;
        }
        case 'click': {
            var clickEl = ctx.el;
            if (!clickEl) return;
            wfBindClick(clickEl, (ev) => {
                const commit = prepare();
                if (!commit) return;
                // 未选中任何分支时保留原生链接，也不消耗「仅一次」。
                if (rule.trigger.block) ev.preventDefault();
                commit();
            });
            break;
        }
        case 'inview': {
            var target = ctx.el;
            if (!target) return;
            var pct = parseFloat(rule.trigger.value || '');
            var threshold = isNaN(pct) ? 0.25 : pct / 100;
            if (threshold < 0) threshold = 0;
            if (threshold > 1) threshold = 1;
            if (typeof IntersectionObserver !== 'function') {
                // 没有观察器就退化成「进页面即视为可见」，宁可早一点也不要永远不触发。
                fire();
                return;
            }
            var observer = new IntersectionObserver(function (entries) {
                for (var i = 0; i < entries.length; i++) {
                    if (!entries[i].isIntersecting) continue;
                    fire();
                    if (fired) observer.disconnect();
                }
            }, { threshold: threshold });
            observer.observe(target);
            break;
        }
        case 'submit': {
            var form = ctx.el && ctx.el.tagName === 'FORM'
                ? (ctx.el as HTMLFormElement)
                : (ctx.el && ctx.el.closest ? (ctx.el.closest('form') as HTMLFormElement) : null);
            if (!form) return;
            ctx.form = form;
            var readonlyPreview = typeof document.querySelector === 'function' && !!document.querySelector('meta[name="site-preview-mode"][content="readonly"]');
            if (readonlyPreview) {
                // 独立交互预览页不发真实写请求，但允许表单提交模拟触发工作流分支，方便作者验收联动。
                form.addEventListener('submit', function (ev: Event) {
                    if (typeof form.checkValidity === 'function' && !form.checkValidity()) return;
                    ev.preventDefault();
                    fire();
                }, true);
            } else if (form.hasAttribute('data-write')) {
                const bindings = wfSubmitBindings.get(form) || [];
                bindings.push(prepare);
                wfSubmitBindings.set(form, bindings);
            } else {
                form.addEventListener('submit', fire);
            }
            break;
        }
        case 'resize': {
            var band = wfBand();
            var onBandChange = function (): void {
                if (fired) return;
                var next = wfBand();
                if (next === band) return;
                band = next;
                fire();
            };
            window.addEventListener('resize', wfDebounce(onBandChange, 150));
            if (typeof window.matchMedia === 'function') {
                var queries = [window.matchMedia('(max-width: 767px)'), window.matchMedia('(max-width: 1023px)')];
                for (var q = 0; q < queries.length; q++) {
                    var mq = queries[q];
                    if (typeof mq.addEventListener === 'function') mq.addEventListener('change', onBandChange);
                    else if (typeof (mq as any).addListener === 'function') (mq as any).addListener(onBandChange);
                }
            }
            break;
        }
    }
}

interface WfWriteDetail {
    owner: HTMLFormElement;
    requestKey: object;
}

// 只记录提交时选中的分支。失败与被取代的请求不会派发成功事件，键随请求释放。
function wfOnWriteStart(ev: Event): void {
    const detail = (ev as CustomEvent<WfWriteDetail>).detail;
    if (!detail?.requestKey || detail.owner !== ev.target) return;
    const commits: WfCommit[] = [];
    for (const prepare of wfSubmitBindings.get(detail.owner) || []) {
        const commit = prepare();
        if (commit) commits.push(commit);
    }
    if (commits.length) wfPendingSubmits.set(detail.requestKey, { owner: detail.owner, commits });
}

// 整表单替换后 owner 已离开文档，成功事件仍携带原始提交者和同一请求键。
function wfOnWriteSuccess(ev: Event): void {
    const detail = (ev as CustomEvent<WfWriteDetail>).detail;
    if (!detail?.requestKey) return;
    const pending = wfPendingSubmits.get(detail.requestKey);
    if (!pending || pending.owner !== detail.owner) return;
    wfPendingSubmits.delete(detail.requestKey);
    for (const commit of pending.commits) commit();
}

function wfTriggerElement(trigger: WfTrigger, script: HTMLElement): HTMLElement | null {
    if (trigger.target) {
        var found = wfFindNodes(trigger.target);
        return found.length ? found[0] : null;
    }
    // 编译器可把规则脚本补在文末，所属节点按声明的 ID 定位。
    var owner = wfFindNodes(script.getAttribute('data-wb-wf') || '');
    return owner.length ? owner[0] : null;
}

function wfFindNodes(id: string): HTMLElement[] {
    if (!id) return [];
    // 编译期已把节点 ID 与条件 key 限制在字母/数字/_/-，这里再包一层 try：
    // 手改产物塞进带引号的 ID 时，选择器抛错会连带后面所有规则一起失效。
    try {
        var out = wfToArray(document.querySelectorAll('[data-wb-wf-target="' + id + '"]')) as HTMLElement[];
        if (out.length) return out;
        // 预览态没有目标标记时（或作者手写 HTML），退回节点类名。
        return wfToArray(document.querySelectorAll('.sky-c-' + id)) as HTMLElement[];
    } catch (_) {
        return [];
    }
}

// wfMatchGroup 递归求值：leaves 之间按 match（all/any）合并，groups 视为同层的子组，
// negate 取反 —— 与或非三层都能表达，深度由编译期限制在 3 层。
function wfMatchGroup(group: WfGroup | undefined, ctx: WfContext): boolean {
    if (!group) return true;
    var leaves = group.leaves || [];
    var groups = group.groups || [];
    if (!leaves.length && !groups.length) return true;
    var any = group.match === 'any';
    var result = any ? false : true;
    for (var i = 0; i < leaves.length; i++) {
        var hit = wfMatchLeaf(leaves[i], ctx);
        result = any ? (result || hit) : (result && hit);
    }
    for (var g = 0; g < groups.length; g++) {
        var ghit = wfMatchGroup(groups[g], ctx);
        result = any ? (result || ghit) : (result && ghit);
    }
    return group.negate ? !result : result;
}

function wfMatchLeaf(cond: WfCond, ctx: WfContext): boolean {
    if (!cond) return false;
    var op = cond.op || 'eq';
    switch (cond.source) {
        case 'url': {
            var params = new URLSearchParams(location.search);
            var key = cond.key || '';
            if (op === 'exists') return params.has(key);
            var values = params.getAll(key);
            var current = values.length ? values[0] : '';
            return wfCompare(current, op, cond.value || '', cond.value2 || '');
        }
        case 'viewport':
            return wfCompareNumeric(window.innerWidth, op, cond.value || '', cond.value2 || '');
        case 'device':
            var device = wfDevice();
            if (op === 'in') return wfInList(device, cond.value || '');
            if (op === 'ne') return device !== cond.value;
            return device === cond.value;
        case 'time':
            return wfMatchTime(cond);
        case 'field': {
            var field: Element[] = [];
            if (ctx.form) {
                try {
                    field = wfToArray(ctx.form.querySelectorAll('[name="' + wfEscapeAttr(cond.key || '') + '"]'));
                } catch (_) {
                    field = [];
                }
            }
            var value = '';
            if (field.length) {
                var input = field[0] as HTMLInputElement;
                if (input.type === 'checkbox' || input.type === 'radio') value = input.checked ? (input.value || 'on') : '';
                else value = input.value || '';
            }
            if (op === 'exists') return value.trim() !== '';
            return wfCompare(value, op, cond.value || '', cond.value2 || '');
        }
    }
    return false;
}

function wfMatchTime(cond: WfCond): boolean {
    var now = new Date();
    if ((cond.key || '') === 'weekday') {
        var iso = now.getDay() === 0 ? 7 : now.getDay();
        if (cond.op === 'in') return wfInList(String(iso), cond.value || '');
        if (cond.op === 'ne') return String(iso) !== cond.value;
        return String(iso) === cond.value;
    }
    var range = (cond.value || '').split('-');
    if (range.length !== 2) return false;
    var start = wfClockMinutes(range[0]);
    var end = wfClockMinutes(range[1]);
    if (start < 0 || end < 0) return false;
    var cur = now.getHours() * 60 + now.getMinutes();
    // 跨零点（22:00-02:00）：起点大于终点时区间折成环形的两段。
    return start <= end ? (cur >= start && cur <= end) : (cur >= start || cur <= end);
}

function wfClockMinutes(value: string): number {
    var parts = (value || '').trim().split(':');
    if (parts.length !== 2) return -1;
    var h = parseInt(parts[0], 10);
    var m = parseInt(parts[1], 10);
    if (isNaN(h) || isNaN(m) || h < 0 || h > 23 || m < 0 || m > 59) return -1;
    return h * 60 + m;
}

function wfDevice(): string {
    var width = window.innerWidth;
    var coarse = typeof window.matchMedia === 'function' && window.matchMedia('(pointer: coarse)').matches;
    if (width < 768 || (coarse && width < 1024)) return 'mobile';
    if (width < 1024 || coarse) return 'tablet';
    return 'desktop';
}

function wfBand(): string {
    var width = window.innerWidth;
    if (width < 768) return 'sm';
    if (width < 1024) return 'md';
    return 'lg';
}

function wfCompare(current: string, op: string, value: string, value2: string): boolean {
    switch (op) {
        case 'eq': return current === value;
        case 'ne': return current !== value;
        case 'contains': return current.indexOf(value) >= 0;
        case 'exists': return current !== '';
        case 'in': return wfInList(current, value);
        case 'gt':
        case 'lt':
        case 'gte':
        case 'lte':
        case 'between':
            return wfCompareNumeric(current, op, value, value2);
    }
    return false;
}

function wfCompareNumeric(current: string | number, op: string, value: string, value2: string): boolean {
    var a = typeof current === 'number' ? current : parseFloat(current);
    var b = parseFloat(value);
    var c = parseFloat(value2);
    if (isNaN(a) || isNaN(b)) return false;
    switch (op) {
        case 'eq': return a === b;
        case 'ne': return a !== b;
        case 'gt': return a > b;
        case 'lt': return a < b;
        case 'gte': return a >= b;
        case 'lte': return a <= b;
        case 'between': return !isNaN(c) && a >= b && a <= c;
    }
    return false;
}

function wfInList(current: string, list: string): boolean {
    var items = (list || '').split(',');
    for (var i = 0; i < items.length; i++) {
        if (items[i].trim() === current) return true;
    }
    return false;
}

// 仅写入编译器确认过的文字位置。缺少标记或结构不符时保持原样，不能清空弹窗、表单或容器。
function wfSetText(host: HTMLElement, value: string): void {
    const kind = host.getAttribute('data-wb-wf-text');
    let text: HTMLElement | null;
    if (kind === 'button') {
        text = host.querySelector<HTMLElement>(':scope > .bt-text');
    } else if (kind === 'plaintext') {
        text = host.querySelector<HTMLElement>(':scope > :is(p,span):only-child');
    } else if (kind === 'heading') {
        const main = host.querySelector<HTMLElement>(':scope > .sky-heading-main') || host;
        text = main.querySelector<HTMLElement>(':scope > .sky-heading-highlight') || main;
        if (text.childElementCount && Array.from(text.children).every(el => el.classList.contains('sky-h-seg'))) {
            // 动画标题的可访问名称在主标题上，替换后改为直接朗读新文字。
            text.removeAttribute('aria-label');
            text.textContent = value;
            return;
        }
    } else {
        return;
    }
    if (text && !text.childElementCount) text.textContent = value;
}

function wfRunActions(actions: WfAction[]): void {
    for (const action of actions) {
        switch (action.type) {
            case 'openDialog':
            case 'closeDialog': {
                // 只操作该节点自己的原生弹窗，不按可选的自定义 modalId 查找子孙。
                const host = wfFindNodes(action.target || '')[0];
                const dialog = host?.querySelector<HTMLDialogElement>(':scope > dialog[data-dialog]');
                if (!dialog) break;
                if (action.type === 'openDialog') skyOpenDialog(dialog);
                else skyCloseDialog(dialog);
                break;
            }
            case 'switchIndex': {
                const switchTargets = wfFindNodes(action.target || '');
                const rawVal = (action.value || '').trim();
                for (let sw = 0; sw < switchTargets.length; sw++) {
                    wfSwitchComponentIndex(switchTargets[sw], rawVal);
                }
                break;
            }
            case 'goto':
                // 只放行站内路径与 http(s)：编译期已校验，这里再做一次兜底，
                // 免得有人手改产物里的 JSON。
                if (wfSafeGoto(action.value || '')) location.assign((action.value || '').trim());
                break;
            case 'copy':
                wfCopyText(action.value || '');
                break;
            case 'toast':
                wfShowToast(action.value || '');
                break;
            case 'settext': {
                var textTargets = wfFindNodes(action.target || '');
                for (var t = 0; t < textTargets.length; t++) {
                    wfSetText(textTargets[t], action.value || '');
                }
                break;
            }
            case 'addclass':
            case 'removeclass': {
                var classTargets = wfFindNodes(action.target || '');
                var tokens = (action.value || '').split(/\s+/);
                for (var c = 0; c < classTargets.length; c++) {
                    for (var k = 0; k < tokens.length; k++) {
                        if (!tokens[k]) continue;
                        if (action.type === 'addclass') classTargets[c].classList.add(tokens[k]);
                        else classTargets[c].classList.remove(tokens[k]);
                    }
                }
                break;
            }
            case 'scrollto': {
                var scrollTargets = wfFindNodes(action.target || '');
                for (var s = 0; s < scrollTargets.length; s++) {
                    if (typeof scrollTargets[s].scrollIntoView === 'function') {
                        scrollTargets[s].scrollIntoView({ behavior: 'smooth', block: 'start' });
                    }
                }
                break;
            }
            case 'show':
            case 'hide':
            case 'toggle':
            case 'load': {
                var visibilityTargets = wfFindNodes(action.target || '');
                for (var v = 0; v < visibilityTargets.length; v++) {
                    var el = visibilityTargets[v];
                    if (action.type === 'hide') wfSetVisible(el, false);
                    else if (action.type === 'toggle') wfSetVisible(el, el.hasAttribute('hidden'));
                    else wfSetVisible(el, true);
                }
                break;
            }
        }
    }
}

function wfSwitchComponentIndex(el: HTMLElement, rawVal: string): void {
    var cur = wfCurrentComponentIndex(el);
    var next = cur;
    if (rawVal === 'next') next = cur + 1;
    else if (rawVal === 'prev') next = Math.max(0, cur - 1);
    else {
        var parsed = parseInt(rawVal, 10);
        if (isNaN(parsed) || parsed < 0) return;
        next = parsed;
    }
    el.dataset.syncIndex = String(next);
    if (el.classList.contains('sky-tabs')) {
        var radios = el.querySelectorAll<HTMLInputElement>(':scope > .sky-tabs-nav > input.sky-tabs-radio');
        if (!radios.length) return;
        var radio = radios[Math.min(Math.max(0, next), radios.length - 1)];
        if (radio && !radio.checked) {
            radio.checked = true;
            radio.dispatchEvent(new Event('change', { bubbles: true }));
        }
        return;
    }
    if (el.classList.contains('sky-accordion')) {
        var items = el.querySelectorAll<HTMLDetailsElement>(':scope > details.sky-accordion-item');
        if (!items.length) return;
        var idx = Math.min(Math.max(0, next), items.length - 1);
        for (var i = 0; i < items.length; i++) items[i].open = i === idx;
        return;
    }
    if (el.classList.contains('sky-stepper')) {
        var steps = el.querySelectorAll<HTMLElement>(':scope > li.sky-step');
        if (!steps.length) return;
        var stepIdx = Math.min(Math.max(0, next), steps.length - 1);
        el.dataset.progress = String(stepIdx + 1);
        for (var s = 0; s < steps.length; s++) {
            steps[s].classList.toggle('is-done', s < stepIdx);
            steps[s].classList.toggle('is-current', s === stepIdx);
            if (s === stepIdx) steps[s].setAttribute('aria-current', 'step');
            else steps[s].removeAttribute('aria-current');
        }
        return;
    }
    el.dispatchEvent(new CustomEvent('sky:sync-set', { detail: { index: next } }));
}

function wfCurrentComponentIndex(el: HTMLElement): number {
    if (el.classList.contains('sky-tabs')) {
        var radios = el.querySelectorAll<HTMLInputElement>(':scope > .sky-tabs-nav > input.sky-tabs-radio');
        for (var i = 0; i < radios.length; i++) if (radios[i].checked) return i;
    }
    if (el.classList.contains('sky-accordion')) {
        var items = el.querySelectorAll<HTMLDetailsElement>(':scope > details.sky-accordion-item');
        for (var j = 0; j < items.length; j++) if (items[j].open) return j;
    }
    if (el.classList.contains('sky-stepper')) {
        var steps = el.querySelectorAll<HTMLElement>(':scope > li.sky-step');
        for (var k = 0; k < steps.length; k++) if (steps[k].classList.contains('is-current')) return k;
    }
    var raw = parseInt(el.dataset.syncIndex || '0', 10);
    return isNaN(raw) || raw < 0 ? 0 : raw;
}

function wfSetVisible(el: HTMLElement, visible: boolean): void {
    if (visible) {
        el.removeAttribute('hidden');
        // load 的目标带着 data-wb-wf-lazy 与对应的隐藏样式：显示时必须一起摘掉。
        el.removeAttribute('data-wb-wf-lazy');
        return;
    }
    el.setAttribute('hidden', '');
}

function wfSafeGoto(raw: string): boolean {
    var value = (raw || '').trim();
    if (!value) return false;
    var lower = value.toLowerCase();
    if (lower.indexOf('javascript:') === 0 || lower.indexOf('data:') === 0 || lower.indexOf('vbscript:') === 0) return false;
    if (value.indexOf('//') === 0) return false;
    return value.charAt(0) === '/' || lower.indexOf('https://') === 0 || lower.indexOf('http://') === 0;
}

function wfEscapeAttr(value: string): string {
    return value.replace(/["\\]/g, '\\$&');
}

function wfDebounce(fn: () => void, wait: number): () => void {
    var timer = 0;
    return function () {
        if (timer) clearTimeout(timer);
        timer = setTimeout(fn, wait) as any;
    };
}

var wfToastTimer = 0;
function wfCopyText(text: string): void {
    var val = String(text || '');
    if (!val) return;
    if (navigator.clipboard && typeof navigator.clipboard.writeText === 'function') {
        navigator.clipboard.writeText(val).catch(function () { wfFallbackCopy(val); });
        return;
    }
    wfFallbackCopy(val);
}

function wfFallbackCopy(val: string): void {
    try {
        var ta = document.createElement('textarea');
        ta.className = 'form-textarea';
        ta.value = val;
        ta.setAttribute('readonly', '');
        ta.style.cssText = 'position:fixed;left:-9999px;top:0;opacity:0;';
        document.body.appendChild(ta);
        ta.select();
        document.execCommand('copy');
        ta.remove();
    } catch (_) { /* ignore clipboard restriction */ }
}

function wfShowToast(msg: string): void {
    var text = String(msg || '').trim();
    if (!text) return;
    var el = document.querySelector<HTMLElement>('[data-sky-toast]');
    if (!el) {
        el = document.createElement('div');
        el.setAttribute('data-sky-toast', '');
        el.setAttribute('role', 'status');
        el.setAttribute('aria-live', 'polite');
        el.style.cssText = 'position:fixed;left:50%;bottom:28px;z-index:999;max-width:min(90vw,420px);padding:10px 20px;border-radius:999px;background:var(--sky-c-text,#1a1333);color:var(--sky-c-bg,#fffaf1);border:2px solid var(--sky-c-bg,#fffaf1);box-shadow:4px 5px 0 var(--sky-c-primary,#ff5c8a);font:600 13px/1.4 system-ui,-apple-system,sans-serif;text-align:center;pointer-events:none;opacity:0;transform:translate(-50%,12px);transition:opacity 180ms ease,transform 220ms cubic-bezier(0.22,1,0.36,1);';
        document.body.appendChild(el);
    }
    el.textContent = text;
    if (wfToastTimer) clearTimeout(wfToastTimer);
    void el.offsetWidth;
    el.style.opacity = '1';
    el.style.transform = 'translate(-50%,0)';
    wfToastTimer = window.setTimeout(function () {
        el!.style.opacity = '0';
        el!.style.transform = 'translate(-50%,12px)';
        wfToastTimer = 0;
    }, 2600);
}