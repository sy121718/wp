import { wbFormat, wbText } from '../editor/i18n.js';
import type { EditorInstance } from '../editor/instance.ts';
import type { EditorMeta } from '../editor/contracts.ts';
import type { EditorHostDeps } from './host.ts';
import type { BuildReq } from '../ui/application-json.generated.d.ts';

const categories = ['performance', 'accessibility', 'best-practices', 'seo', 'geo'] as const;
type Category = typeof categories[number];
interface Issue {
    category: Category;
    kind: string;
    blocking: boolean;
    nodeId?: string;
    resource?: string;
    value?: number;
}
interface Report {
    passed: boolean;
    checks: number;
    htmlBytes: number;
    resourceBytes: number;
    resources: number;
    geo: number;
    issues: Issue[];
}

function valid(value: unknown): value is Report {
    if (!value || typeof value !== 'object') return false;
    const data = value as Report;
    const count = (n: number) => Number.isSafeInteger(n) && n >= 0;
    return typeof data.passed === 'boolean' &&
        [data.checks, data.htmlBytes, data.resourceBytes, data.resources, data.geo].every(count) &&
        data.checks > 0 && data.htmlBytes > 0 && data.geo <= 100 &&
        Array.isArray(data.issues) && data.issues.every(item => item && categories.includes(item.category) &&
            typeof item.kind === 'string' && item.kind.trim() && item.kind.length <= 128 &&
            typeof item.blocking === 'boolean' && !(item.blocking && data.passed) &&
            (item.nodeId === undefined || typeof item.nodeId === 'string') &&
            (item.resource === undefined || typeof item.resource === 'string') &&
            (item.value === undefined || (Number.isFinite(item.value) && item.value >= 0)));
}

function label(category: Category): string {
    switch (category) {
        case 'performance': return wbText('wbAuditPerf', '资源');
        case 'accessibility': return wbText('wbAuditAccess', '无障碍');
        case 'best-practices': return wbText('wbAuditPractice', '最佳实践');
        case 'seo': return wbText('wbAuditSeo', 'SEO');
        case 'geo': return wbText('wbAuditGeo', 'GEO');
    }
}

function advice({category, kind}: Issue): string {
    switch (kind) {
        case 'alt': return wbText('wbAuditAlt', '为有信息的图片填写替代文字。装饰图请使用空替代文字。');
        case 'title': return wbText('wbAuditTitleTag', '在页面设置中填写简短、准确且独特的标题。');
        case 'lang': return wbText('wbAuditLang', '核对页面语种和 HTML 的 lang 属性，使用有效的语言代码。');
        case 'heading': return wbText('wbAuditHeading', '检查页面主标题和标题层级，确保正文主题明确。');
        case 'viewport': return wbText('wbAuditViewport', '检查移动视口设置，允许用户缩放页面。');
        case 'description': return wbText('wbAuditDesc', '在页面设置中补充能概括正文的搜索摘要。');
        case 'geo-text': return wbText('wbAuditGeoText', '补充独有正文，删去重复的宣传语和模板内容。');
        case 'geo-entity': return wbText('wbAuditEntity', '用明确的主标题和开头段落说明页面主体。');
        case 'geo-facts': return wbText('wbAuditFacts', '用正文段落、列表或表格提供可核实的具体事实。');
        case 'geo-source': return wbText('wbAuditSource', '标明可核实的作者、发布日期或资料来源。');
        case 'geo-links': return wbText('wbAuditRelated', '为正文中的相关主题添加有意义的站内链接。');
        case 'geo-index': return wbText('wbAuditIndex', '核对 noindex 和 nosnippet 设置是否符合公开意图。');
        case 'geo-markup': return wbText('wbAuditMarkup', '修正结构化数据，并与页面可见内容逐项核对。');
        case 'geo-product': return wbText('wbAuditProduct', '核对商品价格、库存状态和商品标识，只使用真实数据。');
        case 'image': return wbText('wbAuditImage', '按显示尺寸裁剪图片，压缩或改用 WebP。');
        case 'blocking': return wbText('wbAuditBlock', '同步脚本可能阻塞渲染，请延后执行非必要脚本。');
        case 'payload': return wbText('wbAuditBytes', '页面体积较大。压缩媒体文件并删除冗余资源。');
        case 'network': return wbText('wbAuditNet', '本站资源缺失或无效。请检查文件路径或重新上传到媒体库。');
        case 'external': return wbText('wbAuditExternal', '未核验外部资源。请自行确认可访问性，或将文件转存到本站媒体库。');
    }
    switch (category) {
        case 'accessibility': return wbText('wbAuditA11yTip', '检查控件名称、键盘操作和页面可读性。');
        case 'best-practices': return wbText('wbAuditBestTip', '检查浏览器控制台、资源和安全设置。');
        case 'seo': return wbText('wbAuditSeoTip', '检查页面元数据、链接和索引设置。');
        case 'geo': return wbText('wbAuditGeoTip', '核对主体、可验证事实和来源。');
        default: return wbText('wbAuditOther', '请在检查面板核对组件和资源，调整后重新验证。');
    }
}

function fileSize(value: number): string {
    if (value < 1024) return value + ' B';
    return value < 1048576 ? Math.ceil(value / 1024) + ' KiB' : Number((value / 1048576).toFixed(2)) + ' MiB';
}

const stale = () => wbText('wbAuditStale', '草稿已修改，检测结果已过期。请重新验证。');
const failed = () => wbText('wbAuditFail', '未取得有效的页面体检报告，暂不能发布。请重试。');
const running = new WeakSet<EditorInstance>();
const views = new WeakMap<EditorInstance, {
    open(): void;
    show(text: string, report?: Report, current?: () => boolean, manual?: boolean): void;
    sync(): void;
}>();

export function auditRunning(wb: EditorInstance): boolean {
    return running.has(wb);
}

// 手动检测只提交内存文档。发布必须检测保存后的版本，不能复用手动报告。
export async function auditPage(wb: EditorInstance, meta: EditorMeta, request: EditorHostDeps['request'], digest?: string): Promise<boolean> {
    if (running.has(wb) || wb._exitPending || (meta.target?.type || meta.saveBase) !== 'page') return false;
    running.add(wb);
    const view = views.get(wb);
    const manual = digest === undefined;
    try {
        const draft = JSON.stringify(wb.doc);
        const version = wb.draftVersion;
        const lang = meta.lang?.trim();
        const current = () => lang === meta.lang?.trim() && (manual || wb.draftVersion === version) && draft === JSON.stringify(wb.doc);
        view?.show(wbText('wbAuditBusy', '正在检查页面结构和本站资源…'));
        view?.open();
        const body = {
            id: meta.pageId, expectedVersion: version, performance: true,
            ...(lang ? {lang} : {}),
            ...(manual ? {auditDocument: wb.doc} : {documentDigest: digest}),
        } satisfies Pick<BuildReq, 'id' | 'performance' | 'auditDocument'> & Partial<Pick<BuildReq, 'expectedVersion' | 'documentDigest' | 'lang'>>;
        const data = await request('/api/page/build', body);
        if (wb._exitPending) {
            // 返回操作可能取消。丢弃迟到报告，并让当前页面仍可重试。
            view?.show(failed());
            return false;
        }
        if (!current()) {
            view?.show(stale());
            wb.setNotice(stale());
            return false;
        }
        const report = data['performance'];
        if (!valid(report)) throw new Error(failed());
        const blocked = categories.filter(key => report.issues.some(issue => issue.category === key && issue.blocking));
        const text = report.passed ? wbText('wbAuditPass', '静态检查通过。')
            : blocked.length ? wbFormat(wbText('wbAuditStop', '{items}存在阻断问题，暂不能发布。'), {items:blocked.map(label).join(' / ')})
            : wbText('wbAuditDenied', '服务端未通过发布检查，请重新验证。');
        view?.show(text, report, current, manual);
        if (!manual && !report.passed) wb.setNotice(text);
        return report.passed;
    } catch (error) {
        view?.show(failed());
        throw error;
    } finally {
        running.delete(wb);
        view?.sync();
    }
}

export function bindPageAudit(wb: EditorInstance, meta: EditorMeta, request: EditorHostDeps['request'], ask?: (question: string) => void) {
    const trigger = document.querySelector<HTMLButtonElement>('#wb-audit');
    const panel = document.getElementById('wb-audit-panel');
    if (!trigger || !panel || (meta.target?.type || meta.saveBase) !== 'page') return;
    const retry = panel.querySelector<HTMLButtonElement>('#wb-audit-retry')!;
    const close = panel.querySelector<HTMLButtonElement>('#wb-audit-close')!;
    const status = panel.querySelector<HTMLElement>('#wb-audit-status')!;
    const numbers = panel.querySelector<HTMLElement>('#wb-audit-metrics')!;
    const issues = panel.querySelector<HTMLElement>('#wb-audit-issues')!;
    const publish = document.querySelector<HTMLButtonElement>('#wb-publish');
    const template = document.querySelector<HTMLTemplateElement>('#wb-perf-item')!;
    let fresh: (() => boolean) | undefined;
    function hide() {
        panel!.hidden = true;
        trigger!.setAttribute('aria-expanded', 'false');
        trigger!.focus();
    }
    function open() {
        panel!.hidden = false;
        panel!.scrollTop = 0;
        trigger!.setAttribute('aria-expanded', 'true');
        close.focus();
        sync();
    }
    function sync() {
        const busy = running.has(wb);
        retry.disabled = busy || !!wb.busy;
        trigger!.disabled = !!wb.busy && !status.textContent;
        if (publish) publish.disabled = busy || !!wb.busy;
        if (!panel!.hidden && fresh && !fresh()) show(stale());
    }
    const categoryGroup = panel.querySelector<HTMLElement>('#wb-audit-categories')!;
    const categoryItem = panel.querySelector<HTMLTemplateElement>('#wb-audit-category')!;
    const all = panel.querySelector<HTMLButtonElement>('#wb-audit-all')!;
    const empty = panel.querySelector<HTMLElement>('#wb-audit-empty')!;
    const history = panel.querySelector<HTMLDetailsElement>('#wb-audit-history')!;
    const historyRow = panel.querySelector<HTMLTemplateElement>('#wb-audit-record')!;
    const records = history.querySelector('ol')!;
    const changeRow = panel.querySelector<HTMLTemplateElement>('#wb-audit-change')!;
    const recent: {counts: number[]; source: string; time: string}[] = [];
    let previousLang = meta.lang;
    // 页面所属工程与站点来自当前画布。抓取记录归工程，访客指标按站点查看。
    for (const link of panel.querySelectorAll<HTMLAnchorElement>('a[data-audit-report]')) {
        const url = new URL(link.href);
        if (meta.projectId) url.searchParams.set('project', meta.projectId);
        if (meta.siteId && link.dataset.auditReport === 'vitals') url.searchParams.set('siteId', meta.siteId);
        link.href = url.href;
    }

    function record(report: Report, manual: boolean) {
        const source = manual ? wbText('wbAuditManual', '手动') : wbText('wbAuditAuto', '发布前');
        recent.unshift({
            counts: categories.map(key => report.issues.filter(issue => issue.category === key).length),
            time: new Date().toLocaleTimeString(),
            source,
        });
        recent.splice(5);
        records.replaceChildren();
        recent.forEach((entry, index) => {
            const row = historyRow.content.cloneNode(true) as DocumentFragment;
            row.querySelector('strong')!.textContent = entry.time + ' · ' + entry.source;
            const counts = row.querySelector('dl')!;
            categories.forEach((key, position) => {
                const now = entry.counts[position], before = recent[index + 1]?.counts[position];
                const delta = now != null && before != null ? now - before : undefined;
                const change = delta == null ? '' : ' (' + (delta > 0 ? '+' : '') + delta + ')';
                const cell = changeRow.content.cloneNode(true) as DocumentFragment;
                cell.querySelector('dt')!.textContent = label(key);
                const value = cell.querySelector('dd')!;
                value.textContent = String(now ?? '—') + change;
                if (delta) value.dataset.change = delta > 0 ? 'more' : 'fewer';
                counts.append(cell);
            });
            records.append(row);
        });
        history.hidden = false;
    }

    function filter(key?: Category) {
        for (const button of categoryGroup.querySelectorAll('button')) {
            button.setAttribute('aria-pressed', String(button.dataset.category === key));
        }
        all.setAttribute('aria-pressed', String(!key));
        for (const row of issues.querySelectorAll('li')) row.hidden = !!key && key !== row.dataset.category;
        empty.hidden = !!issues.querySelector('li:not([hidden])');
    }
    all.addEventListener('click', () => filter());

    function renderSummary(report: Report) {
        for (const key of categories) {
            const tile = categoryItem.content.cloneNode(true) as DocumentFragment;
            const button = tile.querySelector('button')!;
            button.dataset.category = key;
            const found = report.issues.filter(issue => issue.category === key);
            const blocked = found.some(issue => issue.blocking);
            button.dataset.state = blocked ? 'stop' : found.length ? 'info' : 'pass';
            button.querySelector('span')!.textContent = label(key);
            button.querySelector('strong')!.textContent = String(found.length);
            button.querySelector('small')!.textContent = blocked ? wbText('wbAuditBlocker', '阻断发布')
                : found.length ? wbText('wbAuditTip', '提醒') : wbText('wbAuditClear', '未列出');
            button.addEventListener('click', () => filter(button.getAttribute('aria-pressed') === 'true' ? undefined : key));
            categoryGroup.append(tile);
        }
        const facts = {
            checks: report.checks, htmlBytes: fileSize(report.htmlBytes), resources: report.resources,
            resourceBytes: fileSize(report.resourceBytes), geo: report.geo + '/100',
        };
        for (const [key, value] of Object.entries(facts)) {
            numbers.querySelector('dd[data-metric="' + key + '"]')!.textContent = String(value);
        }
    }

    function renderIssues(report: Report, current: () => boolean) {
        for (const issue of [...report.issues].sort((a,b) => Number(b.blocking) - Number(a.blocking))) {
            const row = template.content.cloneNode(true) as DocumentFragment;
            const li = row.querySelector('li')!;
            li.dataset.category = issue.category;
            const badge = row.querySelector<HTMLElement>('.wb-audit-tag')!;
            badge.hidden = false;
            badge.dataset.state = issue.blocking ? 'stop' : 'info';
            const state = issue.blocking ? wbText('wbAuditBlocker', '阻断发布') : wbText('wbAuditTip', '提醒');
            badge.textContent = [label(issue.category), state].join(' · ');
            const button = row.querySelector('button')!;
            const node = issue.nodeId && wb.findNode(issue.nodeId);
            const settings = issue.category === 'seo' || ['title','lang','geo-index','geo-markup'].includes(issue.kind);
            const heading = row.querySelector<HTMLElement>('.wb-audit-detail')!;
            const size = (issue.kind === 'image' || issue.kind === 'payload') && issue.value != null ? fileSize(issue.value) : '';
            heading.textContent = [issue.resource, size].filter(Boolean).join(' · ');
            heading.hidden = !heading.textContent;
            const suggestion = advice(issue);
            row.querySelector('.wb-diag-msg')!.textContent = suggestion;
            button.textContent = node ? wbFormat(wbText('wbPerfJump', '定位到 {name}'), {name: node.name || node.id})
                : settings ? wbText('wbPanSettings', '页面设置') : wbText('wbAuditCheck', '打开检查面板');
            button.addEventListener('click', () => {
                if (!current()) { show(stale()); return; }
                hide();
                if (node && wb.findNode(node.id)) wb.select(node.id);
                else wb.showPanel(settings ? 'settings' : 'diagnostics');
            });
            const help = row.querySelector<HTMLButtonElement>('[data-audit-help]');
            if (help && ask) {
                help.hidden = false;
                help.addEventListener('click', () => {
                    if (!current()) { show(stale()); return; }
                    hide();
                    if (node && wb.findNode(node.id)) wb.select(node.id);
                    // 仅预填词库里的建议，不把文件名、草稿、未知审计 ID 作为提示词。
                    ask(wbFormat(wbText('wbAuditPrompt', '请针对页面体检中的“{category}”问题，给出在画布中修复和验证的具体步骤。仅提供建议，不改写页面。问题说明：{advice}'), {category:label(issue.category), advice:suggestion}));
                });
            }
            issues.append(row);
        }
    }

    function show(text: string, report?: Report, current?: () => boolean, manual = false) {
        fresh = current;
        status.textContent = text;
        status.dataset.state = report ? (report.passed ? 'pass' : 'stop') : '';
        if (previousLang !== meta.lang) {
            previousLang = meta.lang;
            recent.length = 0;
            records.replaceChildren();
            history.hidden = true;
        }
        categoryGroup.hidden = all.hidden = numbers.hidden = !report;
        empty.hidden = true;
        issues.replaceChildren();
        categoryGroup.replaceChildren();
        if (!report || !current) return;
        record(report, manual);
        renderSummary(report);
        renderIssues(report, current);
        filter();
    }
    async function run() {
        if (wb.busy || running.has(wb)) return;
        try {
            await auditPage(wb, meta, request);
        } catch (error) {
            if (!wb._exitPending) show(wb.feedback?.requestReason(error, failed()) || failed());
        }
    }
    views.set(wb, {open, show, sync});
    close.addEventListener('click', hide);
    panel.querySelector('#wb-audit-canvas')!.addEventListener('click', () => {
        hide();
        wb.showPanel('diagnostics');
    });
    panel.addEventListener('keydown', e => {
        if (e.key === 'Escape') { e.stopPropagation(); hide(); }
    });
    trigger.addEventListener('click', () => {
        if (!panel.hidden) hide();
        else if (status.textContent) open();
        else void run();
    });
    retry.addEventListener('click', run);
    return sync;
}
