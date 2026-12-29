import { wbFormat, wbText } from '../editor/i18n.js';
import type { EditorInstance } from '../editor/instance.ts';
import type { EditorMeta } from '../editor/contracts.ts';
import type { EditorHostDeps } from './host.ts';
import type { BuildReq } from '../ui/application-json.generated.d.ts';

const metrics = ['fcp', 'lcp', 'tbt', 'cls', 'si'] as const;
const required = ['performance', 'accessibility', 'best-practices', 'seo'] as const;
const categories = [...required, 'geo'] as const;
type Category = typeof categories[number];
type Gates = Record<typeof required[number], number>;
const minimum: Gates = {performance: 85, accessibility: 90, 'best-practices': 90, seo: 95};
interface Issue { category: Category; kind: string; nodeId?: string; resource?: string; value?: number }
interface Report {
    scores: Gates & {geo?: number};
    thresholds: Gates;
    performanceSamples?: number[];
    lcpElement?: {nodeId?: string; resource?: string; width?: number; height?: number; transferBytes?: number};
    passed: boolean;
    incomplete: boolean;
    metrics: Record<typeof metrics[number], number>;
    issues: Issue[];
}

function valid(value: unknown): value is Report {
    if (!value || typeof value !== 'object' || 'score' in value || 'threshold' in value) return false;
    const data = value as Report;
    const score = (n: number) => Number.isInteger(n) && n >= 0 && n <= 100;
    const amount = (n: number) => Number.isFinite(n) && n >= 0;
    const el = data.lcpElement;
    if (el !== undefined && (!el || typeof el !== 'object' ||
        (el.nodeId !== undefined && typeof el.nodeId !== 'string') ||
        (el.resource !== undefined && typeof el.resource !== 'string') ||
        ![el.width, el.height, el.transferBytes].every(n => n === undefined || amount(n)))) return false;
    return !!data.scores && !!data.thresholds && required.every(key =>
        score(data.scores[key]) && score(data.thresholds[key]) && data.thresholds[key] >= minimum[key]) &&
        (data.scores.geo === undefined || score(data.scores.geo)) &&
        (data.performanceSamples === undefined || (Array.isArray(data.performanceSamples) &&
            data.performanceSamples.length === 2 && data.performanceSamples.every(score))) &&
        typeof data.passed === 'boolean' && typeof data.incomplete === 'boolean' &&
        !!data.metrics && metrics.every(key => amount(data.metrics[key])) &&
        Array.isArray(data.issues) && data.issues.every(item => item && categories.includes(item.category) &&
            typeof item.kind === 'string' && item.kind.trim() && item.kind.length <= 128 &&
            (item.nodeId === undefined || typeof item.nodeId === 'string') &&
            (item.resource === undefined || typeof item.resource === 'string') &&
            (item.value === undefined || amount(item.value)));
}

function label(category: Category): string {
    switch (category) {
        case 'performance': return wbText('wbAuditPerf', '手机性能');
        case 'accessibility': return wbText('wbAuditAccess', '无障碍');
        case 'best-practices': return wbText('wbAuditPractice', '最佳实践');
        case 'seo': return wbText('wbAuditSeo', 'SEO');
        case 'geo': return wbText('wbAuditGeo', 'GEO');
    }
}

function belowTarget(report: Report, key: Category): boolean {
    return key !== 'geo' && report.scores[key] < report.thresholds[key];
}

function advice({category, kind}: Issue): string {
    switch (kind) {
        case 'image-alt': case 'input-image-alt': return wbText('wbAuditAlt', '为有信息的图片填写替代文字。装饰图请使用空替代文字。');
        case 'color-contrast': return wbText('wbAuditContrast', '增大文字与背景的明暗对比，特别注意图片上的文字。');
        case 'link-name': case 'link-text': return wbText('wbAuditLink', '给链接添加描述目标的文字，避免只写“更多”。');
        case 'button-name': case 'aria-command-name': return wbText('wbAuditButton', '给按钮添加清晰的文字或无障碍名称。');
        case 'label': case 'select-name': case 'aria-input-field-name': return wbText('wbAuditField', '给表单控件关联明确的标签，不要只用占位文字。');
        case 'document-title': return wbText('wbAuditTitleTag', '在页面设置中填写简短、准确且独特的标题。');
        case 'html-has-lang': case 'html-lang-valid': case 'html-xml-lang-mismatch': return wbText('wbAuditLang', '核对页面语种和 HTML 的 lang 属性，使用有效的语言代码。');
        case 'heading-order': return wbText('wbAuditHeading', '按内容层级排列标题，避免跳级。');
        case 'landmark-one-main': return wbText('wbAuditMainTag', '用一个 main 元素标识页面的主要内容。');
        case 'aria-valid-attr': case 'aria-valid-attr-value': case 'aria-allowed-attr': case 'aria-required-attr': return wbText('wbAuditAria', '检查 ARIA 属性名、属性值及控件角色是否匹配。');
        case 'target-size': return wbText('wbAuditTap', '增大可点击区域，给相邻按钮留出间距。');
        case 'meta-viewport': case 'viewport': return wbText('wbAuditViewport', '检查移动视口设置，允许用户缩放页面。');
        case 'errors-in-console': case 'inspector-issues': return wbText('wbAuditConsole', '在浏览器开发者工具中检查控制台错误和资源加载失败。');
        case 'is-on-https': return wbText('wbAuditHttps', '检查页面和资源的 HTTPS 设置，并在正式域名上复核。');
        case 'image-aspect-ratio': case 'image-size-responsive': return wbText('wbAuditRatio', '保持图片原始比例，并为不同屏幕提供合适尺寸。');
        case 'meta-description': return wbText('wbAuditDesc', '在页面设置中补充能概括正文的搜索摘要。');
        case 'crawlable-anchors': return wbText('wbAuditAnchor', '为需要抓取的链接设置有效的目标地址，避免只靠脚本跳转。');
        case 'is-crawlable': case 'robots-txt': return wbText('wbAuditRobots', '检查索引开关和 robots.txt，确认需要公开的内容允许抓取。');
        case 'http-status-code': return wbText('wbAuditHttp', '确认页面地址正确，且能返回成功状态。');
        case 'hreflang': return wbText('wbAuditHreflang', '核对各语言版本的网址、语言代码和互相指向的链接。');
        case 'canonical': return wbText('wbAuditCanon', '在页面设置中核对规范网址，确认指向当前站点的正确页面。');
        case 'geo-text': return wbText('wbAuditGeoText', '补充独有正文，删去重复的宣传语和模板内容。');
        case 'geo-entity': return wbText('wbAuditEntity', '用明确的主标题和开头段落说明页面主体。');
        case 'geo-facts': return wbText('wbAuditFacts', '用正文段落、列表或表格提供可核实的具体事实。');
        case 'geo-source': return wbText('wbAuditSource', '标明可核实的作者、发布日期或资料来源。');
        case 'geo-links': return wbText('wbAuditRelated', '为正文中的相关主题添加有意义的站内链接。');
        case 'geo-index': return wbText('wbAuditIndex', '核对 noindex 和 nosnippet 设置是否符合公开意图。');
        case 'geo-markup': return wbText('wbAuditMarkup', '修正结构化数据，并与页面可见内容逐项核对。');
        case 'geo-product': return wbText('wbAuditProduct', '核对商品价格、库存状态和商品标识，只使用真实数据。');
        case 'lcp': return wbText('wbAuditLcp', '主要内容显示较晚。若是首屏主图，请检查图片大小和是否启用了懒加载。');
        case 'fcp': return wbText('wbAuditFcp', '首屏内容出现较晚。优先加载正文和首屏样式。');
        case 'tbt': return wbText('wbAuditTbt', '脚本长时间阻塞交互。拆分任务，延后加载非必要脚本。');
        case 'cls': case 'layout': return wbText('wbAuditLayout', '页面元素发生位移。为图片、视频和动态内容预留空间。');
        case 'si': return wbText('wbAuditSi', '首屏显示较慢。简化首屏动效并延后加载屏外资源。');
        case 'image': return wbText('wbAuditImage', '按显示尺寸裁剪图片，压缩或改用 WebP。');
        case 'blocking': return wbText('wbAuditBlock', '资源阻塞渲染。精简首屏样式，延后执行非必要脚本。');
        case 'javascript': return wbText('wbAuditJs', '精简脚本，移除未使用的代码并按需加载组件。');
        case 'css': return wbText('wbAuditCss', '移除未使用的样式，按页面拆分样式表。');
        case 'font': return wbText('wbAuditFont', '减少字体和字重，设置 font-display: swap。');
        case 'cache': return wbText('wbAuditCache', '检查静态资源的缓存有效期，优先复用带版本的资源。');
        case 'payload': return wbText('wbAuditBytes', '传输量较大。压缩媒体文件并删除冗余资源。');
        case 'network': return wbText('wbAuditNet', '资源加载失败。检查文件地址和访问权限。');
        case 'mainthread': return wbText('wbAuditMain', '主线程繁忙。减少复杂布局、脚本执行和重复渲染。');
    }
    switch (category) {
        case 'accessibility': return wbText('wbAuditA11yTip', '检查控件名称、键盘操作和页面可读性。');
        case 'best-practices': return wbText('wbAuditBestTip', '检查浏览器控制台、资源和安全设置。');
        case 'seo': return wbText('wbAuditSeoTip', '检查页面元数据、链接和索引设置。');
        case 'geo': return wbText('wbAuditGeoTip', '核对主体、可验证事实和来源。');
        default: return wbText('wbAuditOther', '请在检查面板核对组件和资源，调整后重新验证。');
    }
}

function transferSize(value: number): string {
    return value < 1048576 ? Math.ceil(value / 1024) + ' KiB' : Number((value / 1048576).toFixed(2)) + ' MiB';
}

function detail({kind, value}: Pick<Issue, 'kind' | 'value'>): string {
    if (value === undefined) return '';
    if (kind === 'network') return value ? 'HTTP ' + value : '';
    if (kind === 'cls' || kind === 'layout') return value > 0 && value < 0.001 ? '<0.001' : String(Number(value.toFixed(3)));
    if (['image', 'javascript', 'css', 'cache', 'payload'].includes(kind)) {
        const size = transferSize(value);
        return kind === 'payload'
            ? wbFormat(wbText('wbAuditWeight', '总传输量 {size}'), {size})
            : wbFormat(wbText('wbAuditSavings', '预计可节省 {amount}'), {amount: size});
    }
    const time = value < 1000 ? Math.round(value) + ' ms' : Number((value / 1000).toFixed(2)) + ' s';
    if (kind === 'blocking' || kind === 'font') return wbFormat(wbText('wbAuditSavings', '预计可节省 {amount}'), {amount: time});
    if (['fcp', 'lcp', 'tbt', 'si', 'mainthread'].includes(kind)) return time;
    return '';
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
        view?.show(wbText('wbAuditBusy', '正在运行 Lighthouse 手机测试和 GEO 自评…'));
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
        const missed = required.filter(key => belowTarget(report, key));
        const passed = !report.incomplete && report.passed && !missed.length;
        const text = report.incomplete ? wbText('wbAuditMissing', '部分资源未能加载，分数仅供参考，暂不能发布。请检查地址或将外部资源转存到本站媒体库。')
            : passed ? wbText('wbAuditPass', '四项发布检查均达标。')
            : missed.length ? wbFormat(wbText('wbAuditStop', '{items}未达标，暂不能发布。'), {items:missed.map(label).join(' / ')})
            : wbText('wbAuditDenied', '服务端未通过发布检查，请重新验证。');
        view?.show(text, {...report, passed}, current, manual);
        if (!manual && !passed) wb.setNotice(text);
        return passed;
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
    const paint = panel.querySelector<HTMLElement>('#wb-audit-lcp')!;
    const jump = paint.querySelector('button')!;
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
    const scoreGroup = panel.querySelector<HTMLElement>('#wb-audit-scores')!;
    const scoreItem = panel.querySelector<HTMLTemplateElement>('#wb-audit-score')!;
    const all = panel.querySelector<HTMLButtonElement>('#wb-audit-all')!;
    const empty = panel.querySelector<HTMLElement>('#wb-audit-empty')!;
    const history = panel.querySelector<HTMLDetailsElement>('#wb-audit-history')!;
    const historyRow = panel.querySelector<HTMLTemplateElement>('#wb-audit-record')!;
    const records = history.querySelector('ol')!;
    const changeRow = panel.querySelector<HTMLTemplateElement>('#wb-audit-change')!;
    const recent: {scores: Array<number | undefined>; source: string; time: string}[] = [];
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
            scores: categories.map(key => report.scores[key]),
            time: new Date().toLocaleTimeString(),
            source: report.incomplete ? source + ' · ' + wbText('wbAuditPartial', '资源不完整') : source,
        });
        recent.splice(5);
        records.replaceChildren();
        recent.forEach((entry, index) => {
            const row = historyRow.content.cloneNode(true) as DocumentFragment;
            row.querySelector('strong')!.textContent = entry.time + ' · ' + entry.source;
            const scores = row.querySelector('dl')!;
            categories.forEach((key, position) => {
                const now = entry.scores[position], before = recent[index + 1]?.scores[position];
                const delta = now != null && before != null ? now - before : undefined;
                const change = delta == null ? '' : ' (' + (delta > 0 ? '+' : '') + delta + ')';
                const cell = changeRow.content.cloneNode(true) as DocumentFragment;
                cell.querySelector('dt')!.textContent = label(key);
                const value = cell.querySelector('dd')!;
                value.textContent = String(now ?? '—') + change;
                if (delta) value.dataset.change = delta > 0 ? 'up' : 'down';
                scores.append(cell);
            });
            records.append(row);
        });
        history.hidden = false;
    }

    function filter(key?: Category) {
        for (const button of scoreGroup.querySelectorAll('button')) {
            button.setAttribute('aria-pressed', String(button.dataset.category === key));
        }
        all.setAttribute('aria-pressed', String(!key));
        for (const row of issues.querySelectorAll('li')) row.hidden = !!key && key !== row.dataset.category;
        empty.hidden = !!issues.querySelector('li:not([hidden])');
        numbers.hidden = !!key && key !== 'performance';
    }
    all.addEventListener('click', () => filter());

    function renderScores(report: Report) {
        for (const key of categories) {
            const tile = scoreItem.content.cloneNode(true) as DocumentFragment;
            const button = tile.querySelector('button')!;
            button.dataset.category = key;
            button.dataset.state = key === 'geo' || report.incomplete ? 'info' : belowTarget(report, key) ? 'stop' : 'pass';
            button.querySelector('span')!.textContent = label(key);
            button.querySelector('strong')!.textContent = String(report.scores[key] ?? '—');
            button.querySelector('small')!.textContent = key !== 'geo'
                ? wbFormat(wbText('wbAuditMin', '至少 {score} 分'), {score:report.thresholds[key]})
                : report.scores.geo === undefined ? wbText('wbAuditNoGeo', '暂不可用') : wbText('wbAuditSelf', '自评');
            if (key === 'performance' && report.performanceSamples) {
                button.querySelector('small')!.append(' · ' + report.performanceSamples.join(' → '));
            }
            button.addEventListener('click', () => filter(button.getAttribute('aria-pressed') === 'true' ? undefined : key));
            scoreGroup.append(tile);
        }
        for (const key of metrics) {
            numbers.querySelector('dd[data-metric="' + key + '"]')!.textContent = detail({kind:key, value:report.metrics[key]});
        }
    }

    function renderIssues(report: Report, current: () => boolean) {
        const blocked = (item: Issue) => belowTarget(report, item.category) || (report.incomplete && item.kind === 'network');
        const rank = (item: Issue) => item.kind === 'network' && report.incomplete ? 0 : blocked(item) ? 1 : 2;
        for (const issue of [...report.issues].sort((a,b) => rank(a) - rank(b))) {
            const row = template.content.cloneNode(true) as DocumentFragment;
            const li = row.querySelector('li')!;
            li.dataset.category = issue.category;
            const badge = row.querySelector<HTMLElement>('.wb-audit-tag')!;
            badge.hidden = false;
            badge.dataset.state = blocked(issue) ? 'stop' : 'info';
            const state = report.incomplete && issue.kind === 'network' ? wbText('wbAuditPartial', '资源不完整')
                : belowTarget(report, issue.category) ? wbText('wbAuditBlocker', '分类未达标') : wbText('wbAuditTip', '提醒');
            badge.textContent = [label(issue.category), state].join(' · ');
            const button = row.querySelector('button')!;
            const node = issue.nodeId && wb.findNode(issue.nodeId);
            const settings = issue.category === 'seo' || ['document-title','geo-index','geo-markup'].includes(issue.kind);
            const heading = row.querySelector<HTMLElement>('.wb-audit-detail')!;
            const metric = metrics.find(key => key === issue.kind)?.toUpperCase();
            const facts = issue.category === 'performance' ? [metric, detail(issue)]
                : issue.category === 'geo' ? [] : [issue.kind];
            heading.textContent = [issue.resource, ...facts].filter(Boolean).join(' · ');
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
        paint.hidden = true;
        jump.onclick = null;
        scoreGroup.hidden = all.hidden = numbers.hidden = !report;
        empty.hidden = true;
        issues.replaceChildren();
        scoreGroup.replaceChildren();
        if (!report || !current) return;
        const el = report.lcpElement;
        if (el) {
            const node = el.nodeId && wb.findNode(el.nodeId);
            const box = el.width && el.height ? el.width + ' × ' + el.height + ' px' : '';
            const size = el.transferBytes ? transferSize(el.transferBytes) : '';
            paint.hidden = !node && !box && !size && !el.resource;
            paint.querySelector('span')!.textContent = ['LCP', el.resource, box, size].filter(Boolean).join(' · ');
            jump.hidden = !node;
            if (node) {
                jump.textContent = wbFormat(wbText('wbPerfJump', '定位到 {name}'), {name:node.name || node.id});
                jump.onclick = () => {
                    if (!current() || !wb.findNode(node.id)) { show(stale()); return; }
                    hide();
                    wb.select(node.id);
                };
            }
        }
        record(report, manual);
        renderScores(report);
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
