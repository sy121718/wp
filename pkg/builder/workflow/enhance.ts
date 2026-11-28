// ---------- 节点级条件工作流：script[data-wb-wf] 里的 JSON 规则 ----------
//
// 编译端把每个节点的工作流序列化成 <script type="application/json" data-wb-wf="ID">，
// 这里只解释白名单里的 trigger / condition / action —— 页面上没有可执行的作者代码，
// 规则里也不存在表达式的求值面（AGENTS.md 不变量 4）。
//
// 编辑器画布不执行：预览产物带 data-wb-wf-preview，见到即整体跳过（否则 hide / load /
// goto 会在作者编辑时把画布搅乱）。

interface WfCond {
    source: string;
    key?: string;
    op: string;
    value?: string;
    value2?: string;
}

interface WfGroup {
    match?: string;
    negate?: boolean;
    leaves?: WfCond[];
    groups?: WfGroup[];
}

interface WfAction {
    type: string;
    target?: string;
    value?: string;
}

interface WfTrigger {
    type: string;
    target?: string;
    value?: string;
    block?: boolean;
}

interface WfRule {
    trigger: WfTrigger;
    when?: WfGroup;
    actions: WfAction[];
    once?: boolean;
}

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
interface WfSubmitBinding {
    eligible: () => boolean;
    fire: () => void;
}

// 表单和请求分别关联；不同表单、同表单多规则及乱序响应互不覆盖。
var wfSubmitBindings = new WeakMap<HTMLFormElement, WfSubmitBinding[]>();
var wfPendingSubmits = new WeakMap<object, { owner: HTMLFormElement; bindings: WfSubmitBinding[] }>();

function initWorkflows(): void {
    var scripts = wfToArray(document.querySelectorAll('script[data-wb-wf]')) as HTMLScriptElement[];
    if (!scripts.length) return;
    for (var i = 0; i < scripts.length; i++) {
        // 编辑器画布/草稿预览：整页不执行。
        if (scripts[i].hasAttribute('data-wb-wf-preview')) return;
    }
    if (!wfScriptsBound) {
        wfScriptsBound = true;
        document.addEventListener('htmx:before:request', wfOnHtmxBeforeRequest);
        document.addEventListener('write:success', wfOnWriteSuccess);
        document.addEventListener('htmx:finally:request', wfOnHtmxFinallyRequest);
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
        run: wfRunActions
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

// wfBindRule 把一条规则挂到它的触发条件上；once 规则执行后自行解绑。
function wfBindRule(rule: WfRule, script: HTMLElement): void {
    if (!rule || !rule.trigger || !rule.actions) return;
    var ctx: WfContext = { el: wfTriggerElement(rule.trigger, script), form: null };
    ctx.form = ctx.el && ctx.el.closest ? (ctx.el.closest('form') as HTMLFormElement) : null;
    var fired = false;

    function fire(): void {
        if (fired) return;
        if (!wfMatchGroup(rule.when, ctx)) return;
        if (rule.once) fired = true;
        wfRunActions(rule);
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
            clickEl.addEventListener('click', function (ev: MouseEvent) {
                if (fired) return;
                if (ev.defaultPrevented) return;
                if (ev.button && ev.button !== 0) return;
                if (ev.metaKey || ev.ctrlKey || ev.shiftKey || ev.altKey) return;
                if (!wfMatchGroup(rule.when, ctx)) return;
                // 只有「条件成立、真的要跑动作」时才拦默认跳转：
                // 条件不成立还把链接拦下来，等于把作者的链接变成死链。
                if (rule.trigger.block) ev.preventDefault();
                if (rule.once) fired = true;
                wfRunActions(rule);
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
                    if (rule.once) observer.disconnect();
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
            var htmx = form.hasAttribute('hx-post') || form.hasAttribute('hx-get') || form.hasAttribute('data-write');
            if (htmx) {
                var bindings = wfSubmitBindings.get(form) || [];
                bindings.push({ eligible: function () { return !fired && wfMatchGroup(rule.when, ctx); }, fire: fire });
                wfSubmitBindings.set(form, bindings);
            }
            form.addEventListener('submit', function (ev: Event) {
                if (fired || !wfMatchGroup(rule.when, ctx)) return;
                if (rule.trigger.block) ev.preventDefault();
                // HTMX 规则只在共享写基座确认成功后兑现，原生表单保持提交时执行。
                if (!htmx) fire();
            });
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

function wfOnHtmxBeforeRequest(ev: Event): void {
    var requestCtx = (ev as CustomEvent).detail?.ctx;
    var owner = requestCtx?.request?.form as HTMLFormElement | undefined;
    if (!owner || requestCtx.sourceEvent?.type !== 'submit') return;
    var bindings = wfSubmitBindings.get(owner);
    if (!bindings) return;
    var eligible = bindings.filter(function (binding) { return binding.eligible(); });
    if (eligible.length) wfPendingSubmits.set(requestCtx, { owner: owner, bindings: eligible });
}

// 状态码、HTML、导航与迟到响应的成功判据只归 write-base；交换后仍用原 owner。
function wfOnWriteSuccess(ev: Event): void {
    var detail = (ev as CustomEvent).detail;
    if (!detail?.ctx) return;
    var pending = wfPendingSubmits.get(detail.ctx);
    if (!pending || pending.owner !== detail.owner) return;
    wfPendingSubmits.delete(detail.ctx);
    for (var i = 0; i < pending.bindings.length; i++) pending.bindings[i].fire();
}

function wfOnHtmxFinallyRequest(ev: Event): void {
    var requestCtx = (ev as CustomEvent).detail?.ctx;
    if (requestCtx) wfPendingSubmits.delete(requestCtx);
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

function wfRunActions(rule: WfRule): void {
    if (!rule || !rule.actions) return;
    for (var i = 0; i < rule.actions.length; i++) {
        var action = rule.actions[i];
        switch (action.type) {
            case 'goto':
                // 只放行站内路径与 http(s)：编译期已校验，这里再做一次兜底，
                // 免得有人手改产物里的 JSON。
                if (wfSafeGoto(action.value || '')) location.assign((action.value || '').trim());
                break;
            case 'settext': {
                var textTargets = wfFindNodes(action.target || '');
                for (var t = 0; t < textTargets.length; t++) {
                    // 只写文本节点：作者填什么就显示什么，不解释 HTML。
                    textTargets[t].textContent = action.value || '';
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