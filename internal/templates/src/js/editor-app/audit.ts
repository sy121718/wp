import { wbFormat, wbText } from '../editor/i18n.js';
import type { EditorInstance } from '../editor/instance.ts';
import type { EditorMeta } from '../editor/contracts.ts';
import type { EditorHostDeps } from './host.ts';
import type { BuildReq } from '../ui/application-json.generated.d.ts';

const metrics = ['fcp', 'lcp', 'tbt', 'cls', 'si'] as const;
interface Issue { kind: string; nodeId?: string; resource?: string; value?: number }
interface Report {
    score: number;
    passed: boolean;
    incomplete: boolean;
    threshold: number;
    metrics: Record<typeof metrics[number], number>;
    issues: Issue[];
}

function valid(value: unknown): value is Report {
    if (!value || typeof value !== 'object') return false;
    const data = value as Report;
    const score = (n: number) => Number.isInteger(n) && n >= 0 && n <= 100;
    const amount = (n: number) => Number.isFinite(n) && n >= 0;
    return score(data.score) && score(data.threshold) && data.threshold >= 85 &&
        typeof data.passed === 'boolean' && typeof data.incomplete === 'boolean' && !!data.metrics && metrics.every(key => amount(data.metrics[key])) &&
        Array.isArray(data.issues) && data.issues.every(item => item && typeof item.kind === 'string' &&
            (item.nodeId === undefined || typeof item.nodeId === 'string') &&
            (item.resource === undefined || typeof item.resource === 'string') &&
            (item.value === undefined || amount(item.value)));
}

function advice(kind: string): string {
    switch (kind) {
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
        default: return wbText('wbAuditOther', '请在检查面板核对组件和资源，调整后重新验证。');
    }
}

function detail({kind, value}: Issue): string {
    if (value === undefined) return '';
    if (kind === 'network') return value ? 'HTTP ' + value : '';
    if (kind === 'cls' || kind === 'layout') return value > 0 && value < 0.001 ? '<0.001' : String(Number(value.toFixed(3)));
    if (['image', 'javascript', 'css', 'cache', 'payload'].includes(kind)) {
        const size = value < 1048576 ? Math.ceil(value / 1024) + ' KiB' : Number((value / 1048576).toFixed(2)) + ' MiB';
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
const failed = () => wbText('wbAuditFail', '未取得完整的手机性能报告，暂不能发布。请重试。');
const running = new WeakSet<EditorInstance>();
const views = new WeakMap<EditorInstance, {
    open(): void;
    show(text: string, report?: Report, current?: () => boolean): void;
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
        view?.show(wbText('wbAuditBusy', '正在用 Lighthouse 模拟手机加载，请稍候…'));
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
        const passed = !report.incomplete && report.passed && report.score >= report.threshold;
        const text = wbFormat(report.incomplete
            ? wbText('wbAuditMissing', '部分资源未能加载，{score} 分仅供参考，暂不能发布。请检查资源地址，或将外部资源转存到本站媒体库后重新验证。')
            : passed
            ? wbText('wbAuditPass', '手机性能 {score} 分，达到 {threshold} 分的发布要求。')
            : wbText('wbAuditStop', '手机性能 {score} 分，未通过发布检查。至少需要 {threshold} 分。'),
            {score: report.score, threshold: report.threshold});
        view?.show(text, {...report, passed}, current);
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

export function bindMobileAudit(wb: EditorInstance, meta: EditorMeta, request: EditorHostDeps['request']) {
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
    function show(text: string, report?: Report, current?: () => boolean) {
        fresh = current;
        status.textContent = text;
        status.dataset.state = report ? (report.passed ? 'pass' : 'stop') : '';
        numbers.hidden = !report;
        issues.replaceChildren();
        if (!report) return;
        for (const key of metrics) {
            const value = report.metrics[key];
            numbers.querySelector('dd[data-metric="' + key + '"]')!.textContent = detail({kind:key, value});
        }
        const ordered = [...report.issues].sort((a, b) => Number(b.kind === 'network') - Number(a.kind === 'network'));
        for (const issue of ordered) {
            const row = template.content.cloneNode(true) as DocumentFragment;
            const button = row.querySelector('button')!;
            const node = issue.nodeId && wb.findNode(issue.nodeId);
            const heading = row.querySelector<HTMLElement>('.wb-audit-detail')!;
            const metric = metrics.find(key => key === issue.kind)?.toUpperCase();
            heading.textContent = [issue.resource, metric, detail(issue)].filter(Boolean).join(' · ');
            heading.hidden = !heading.textContent;
            row.querySelector('.wb-diag-msg')!.textContent = advice(issue.kind);
            button.textContent = node ? wbFormat(wbText('wbPerfJump', '定位到 {name}'), {name: node.name || node.id})
                : wbText('wbAuditCheck', '打开检查面板');
            button.addEventListener('click', () => {
                if (!current?.()) { show(stale()); return; }
                hide();
                if (node && wb.findNode(node.id)) wb.select(node.id);
                else wb.showPanel('diagnostics');
            });
            issues.append(row);
        }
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
