import { getHost, wbAnchorIDOf } from './core.js';
import type { ComponentNode, EditorMeta } from './contracts.js';
import type { EditorActionSpec } from './contracts.generated.js';
import type { EditorInstance } from './instance.js';

/** 标题节点：绑定文本优先取真实画布渲染结果，取不到才回退 props.text。 */
interface HeadingTarget {
    node: ComponentNode;
    title: string;
}

/** 已发布的可跳转目标（页面或展示页）。 */
export interface PublishedTarget {
    kind: string;
    id: string;
    label: string;
}

/** 检查器渲染上下文：宿主传进来的当前节点与面板容器。 */
export interface InspectorContext {
    self: EditorInstance;
    node: ComponentNode;
    panel: Element;
}

/** 动作目标声明表：组件类型 → 该组件允许配置的跳转。 */
type ActionDeclarations = EditorMeta['componentActions'];
type ActionSpec = EditorActionSpec & { allowedKinds: NonNullable<EditorActionSpec['allowedKinds']> };

// 动作目标只来自组件声明和本工程的已发布对象；作者不填写协议或API。
export function editorLabel(key: string, fallback: string): string {
    var labels = document.getElementById('wb-editor-labels');
    return labels && labels.getAttribute('data-' + key) || fallback;
}

// 只列当前文档的标题节点；绑定文本优先使用真实画布渲染的标题，不让作者选择 CSS 选择器。
function headingTargets(self: EditorInstance): { headings: HeadingTarget[]; used: Set<string> } {
    var canvas = (document.getElementById('wb-canvas') as HTMLIFrameElement | null)?.contentDocument;
    var headings: HeadingTarget[] = [], used = new Set<string>();
    function walk(nodes: ComponentNode[] | null | undefined, hidden: boolean, locked: boolean) {
        (nodes || []).forEach(function (node) {
            var p = (node.props || {}) as Record<string, any>, id = p.advanced?.customId;
            used.add(node.id);
            if (id) used.add(id);
            var hide = hidden || !!node.hidden, lock = locked || !!node.locked;
            if (node.type === 'core.heading' && !hide && (!lock || id)) {
                var el = canvas?.getElementsByClassName('sky-c-' + node.id)[0];
                var title = String((p.binding?.field && (el?.textContent || p.binding.fallback)) || p.text || '').trim();
                if (title && (!el || el.getClientRects().length) && (!id || wbAnchorIDOf(id) === id)) {
                    headings.push({node:node, title:title});
                }
            }
            walk(node.children, hide, lock);
        });
    }
    walk(self.doc.root, false, false);
    return {headings:headings, used:used};
}

// 只在作者明确选择时生成锚点；同一份撤销快照同时包含按钮和目标标题。
export function renderHeadingLink(ctx: InspectorContext): void {
    if (ctx.self.tab !== 'content' || ctx.node.type !== 'core.button') return;
    var valueField = ctx.panel.querySelector('[data-wb-path="value"]')?.closest('.wb-field');
    if (!valueField) return;
    var {headings} = headingTargets(ctx.self);
    if (!headings.length) return;
    var field = document.createElement('div'), label = document.createElement('label'), select = document.createElement('select');
    field.className = 'wb-field'; label.textContent = editorLabel('heading-link', '选择本页标题');
    select.dataset.wbHeadingLink = ''; select.setAttribute('data-wb-native', '');
    var placeholder = new Option(label.textContent, ''); placeholder.disabled = true; select.add(placeholder);
    var current = (ctx.node.props as any).action === 'anchor' ? String((ctx.node.props as any).value || '') : '';
    var counts = new Map(), chosen = '';
    headings.forEach(h => counts.set(h.title, (counts.get(h.title) || 0) + 1));
    headings.forEach(function (h, i) {
        // 同文案按页面顺序和作者元素名区分，真正的选项值仍是节点 ID。
        var extra = (counts.get(h.title) || 0) > 1 ? ' · ' + (i + 1) + (h.node.name ? ' · ' + h.node.name : '') : '';
        select.add(new Option(h.title + extra, h.node.id));
        if (current && (h.node.props as any).advanced?.customId === current) chosen = h.node.id;
    });
    select.value = chosen;
    field.append(label, select); valueField.before(field);
    select.addEventListener('change', function () {
        var self = ctx.self;
        if (self.immersive || ctx.node.locked || self.findNode(self.selectedId) !== ctx.node || !ctx.panel.contains(select)) return;
        var targets = headingTargets(self), target = targets.headings.find(h => h.node.id === select.value)?.node;
        if (!target) return;
        var anchor = (target.props as any).advanced?.customId;
        if (!anchor) {
            var base = ('heading-' + target.id).slice(0, 64);
            anchor = base;
            for (var n = 2; targets.used.has(anchor) || (document.getElementById('wb-canvas') as HTMLIFrameElement | null)?.contentDocument?.getElementById(anchor); n++) {
                var suffix = '-' + n;
                anchor = base.slice(0, 64 - suffix.length) + suffix;
            }
            if (wbAnchorIDOf(anchor) !== anchor) return;
        }
        if ((ctx.node.props as any).action === 'anchor' && (ctx.node.props as any).value === anchor && (target.props as any).advanced?.customId === anchor) return;
        self.snapshot();
        var targetProps = target.props as any;
        if (!targetProps.advanced?.customId) (targetProps.advanced ||= {}).customId = anchor;
        var nodeProps = ctx.node.props as any;
        nodeProps.action = 'anchor'; nodeProps.value = anchor;
        delete nodeProps.binding;
        self.renderTree(); self.refreshCanvas(); self.renderUI(); self.syncInspector();
    });
}

export function actionSpecs(node: ComponentNode, declarations: ActionDeclarations): ActionSpec[] {
    return ((declarations || {})[node.type] || []).filter(function (spec): spec is ActionSpec {
        return !!spec.allowedKinds && spec.allowedKinds.some(function (kind: string) { return kind === 'page' || kind === 'presentation'; });
    });
}

export function publishedTargets(rows: unknown, kind: string, projectId: string, lang: string): PublishedTarget[] {
    if (!Array.isArray(rows)) return [];
    return (rows as Array<Record<string, any>>).flatMap(function (row: Record<string, any>): PublishedTarget[] {
        if (!row || row.projectId !== projectId) return [];
        var publication = ((row.publications || []) as Array<Record<string, any>>).find(function (pub: Record<string, any>) {
            return pub.lang === lang && pub.artifactId && pub.artifactHash && pub.activePath;
        });
        return publication ? [{kind:kind, id:row.id, label:publication.activePath}] : [];
    });
}

export function applyActionTarget(
    self: EditorInstance, node: ComponentNode, key: string, value: string, choices: PublishedTarget[],
): void {
    if (value === 'keep') return;
    var selected = choices.find(function (choice: PublishedTarget) { return choice.kind + ':' + choice.id === value; });
    if (value && !selected) return;
    self.snapshot();
    node.actions = node.actions || {};
    if (!selected) delete node.actions[key];
    else node.actions[key] = selected.kind === 'page' ? {kind:'page',pageId:selected.id} : {kind:'presentation',instanceId:selected.id};
    if (!Object.keys(node.actions).length) delete node.actions;
    self.renderTree(); self.refreshCanvas(); self.renderUI();
}

export function renderActionTargets(ctx: InspectorContext, meta: Pick<EditorMeta, 'componentActions' | 'projectId'>): void {
    if (ctx.self.tab !== 'content') return;
    var specs = actionSpecs(ctx.node, meta.componentActions);
    if (!specs.length || !meta.projectId) return;
    var frame = document.getElementById('wb-canvas') as HTMLIFrameElement | null;
    var lang = frame && frame.contentDocument && frame.contentDocument.documentElement.lang;
    var group = document.createElement('details');
    group.className = 'wb-control-group'; group.open = true;
    var summary = document.createElement('summary');
    summary.textContent = editorLabel('destinations', '跳转到'); group.appendChild(summary);
    ctx.panel.appendChild(group);
    var fields = specs.map(function (spec: ActionSpec) {
        var field = document.createElement('div'); field.className = 'wb-field';
        var label = document.createElement('label');
        label.textContent = editorLabel('action-' + spec.key, '跳转到');
        var select = document.createElement('select'); select.id = 'wb-action-' + ctx.node.id + '-' + spec.key;
        select.setAttribute('aria-label', label.textContent); select.setAttribute('data-wb-action', spec.key); label.htmlFor = select.id;
        var fallback = document.createElement('option'); fallback.value = '';
        fallback.textContent = editorLabel('default-flow', '默认流程'); select.appendChild(fallback);
        var current = ctx.node.actions && ctx.node.actions[spec.key];
        var currentValue = current ? (current.kind === 'page' ? 'page:' + (current.pageId || '') : current.kind === 'presentation' ? 'presentation:' + (current.instanceId || '') : 'keep') : '';
        if (current) {
            var retained = document.createElement('option'); retained.value = currentValue;
            retained.textContent = currentValue === 'keep' ? editorLabel('current-flow', '当前区块内流程') : editorLabel('current-target', '当前已选目标');
            select.appendChild(retained); select.value = currentValue;
        }
        select.disabled = true; field.appendChild(label); field.appendChild(select); group.appendChild(field);
        return {spec:spec,select:select,currentValue:currentValue};
    });
    var message = document.createElement('p'); message.className = 'wb-empty'; message.setAttribute('role','status');
    message.textContent = editorLabel('targets-loading', '正在读取已发布目标…'); group.appendChild(message);
    if (!lang) {
        message.textContent = editorLabel('preview-first', '画布就绪后可选择目标');
        fields.forEach(function (field: { spec: ActionSpec; select: HTMLSelectElement; currentValue: string }) {
            if (!field.currentValue) return;
            field.select.disabled = false;
            field.select.addEventListener('change', function () {
                if (!ctx.panel.contains(group) || ctx.self.findNode(ctx.node.id) !== ctx.node) return;
                applyActionTarget(ctx.self, ctx.node, field.spec.key, field.select.value, []);
            });
        });
        return;
    }
    // 已发布跳转目标属于应用事实（页面/展示发布台账 + 权限）；工具只渲染宿主返回的候选。
    var loadTargets = getHost().loadActionTargets as ((wb: EditorInstance, lang: string) => Promise<{ targets?: PublishedTarget[]; failures?: number }>) | undefined;
    Promise.resolve(loadTargets ? loadTargets(ctx.self, lang) : { targets: [], failures: 0 }).then(function (result) {
        if (!ctx.panel.contains(group) || ctx.self.findNode(ctx.node.id) !== ctx.node) return;
        var targets = (result && result.targets) || [];
        var failures = (result && result.failures) || 0;
        fields.forEach(function (field: { spec: ActionSpec; select: HTMLSelectElement; currentValue: string }) {
            var choices = targets.filter(function (target: PublishedTarget) { return field.spec.allowedKinds.indexOf(target.kind) !== -1; });
            var current = ctx.node.actions && ctx.node.actions[field.spec.key];
            if (current && !choices.some(function (choice: PublishedTarget) { return choice.kind + ':' + choice.id === field.currentValue; })) {
                var retained = Array.from(field.select.options).find(function (option) { return option.value === field.currentValue; });
                if (retained) retained.textContent = editorLabel('target-unavailable', '当前目标不可用，请重新选择');
                var hint = document.createElement('p'); hint.className = 'wb-empty'; hint.setAttribute('role', 'alert');
                hint.textContent = editorLabel('target-reselect', '当前跳转目标不可用，请重新选择已发布目标或恢复默认流程。');
                (field.select.parentNode as Element).appendChild(hint);
            }
            choices.forEach(function (choice: PublishedTarget) {
                var value = choice.kind + ':' + choice.id;
                var existing = Array.from(field.select.options).find(function (option) { return option.value === value; });
                var option = existing || document.createElement('option'); option.value = value;
                option.textContent = editorLabel(choice.kind, choice.kind === 'page' ? '页面' : '展示页') + ' · ' + choice.label;
                if (!existing) field.select.appendChild(option);
            });
            field.select.value = field.currentValue || ''; field.select.disabled = false;
            field.select.addEventListener('change', function () {
                if (!ctx.panel.contains(group) || ctx.self.findNode(ctx.node.id) !== ctx.node) return;
                applyActionTarget(ctx.self, ctx.node, field.spec.key, field.select.value, choices);
            });
        });
        message.textContent = failures ? editorLabel('targets-partial', '部分目标无法读取；仍可选择已列出的页面。') : targets.length ? '' : editorLabel('targets-empty', '尚无已发布目标，请先发布目标页面');
    }).catch(function (error: unknown) {
        if (!ctx.panel.contains(group)) return;
        message.textContent = ((error as Error) && (error as Error).message) || editorLabel('targets-failed', '目标读取失败，请重试');
        message.setAttribute('role','alert');
        var retry = document.createElement('button'); retry.type = 'button'; retry.className = 'wb-btn wb-btn-ghost wb-btn-sm';
        retry.textContent = editorLabel('retry','重试'); retry.addEventListener('click', function () { ctx.self.syncInspector(); }); group.appendChild(retry);
    });
}
