import { wbText } from './i18n.js';

// 只传有限的拒绝原因。画布在独立 sandbox 中，文案由编辑器按当前语言显示。
export type CanvasRejection = 'overflow' | 'measuring' | 'constraints' | 'locked';
type Scope = 'geometry' | 'check' | 'layout' | 'locked' | 'insert' | 'paste' | 'delete' |
    'save' | 'publish' | 'preview' | 'field' | 'repair' | 'instance' | 'exit';
type Issue = { scope: Scope; title: string; reason: string };

function heading(scope: Scope): string {
    switch (scope) {
        case 'geometry': return wbText('wbEditUndone', '本次调整已撤销');
        case 'check': return wbText('wbEditKept', '校验未通过，已保留输入');
        case 'save': return wbText('wbNoDraft', '草稿未保存');
        case 'publish': return wbText('wbNoPublish', '页面未发布');
        case 'preview': return wbText('wbNoPreview', '画布预览未就绪');
        case 'locked': return wbText('wbEditLocked', '组件已锁定');
        case 'insert': return wbText('wbNoInsert', '未能插入组件');
        case 'delete': return wbText('wbNoDelete', '未能删除组件');
        case 'paste': return wbText('wbNoPaste', '未能套用样式');
        default: return wbText('wbEditBlocked', '本次操作未完成');
    }
}

// 仅接收接口明确交付的用户提示；网络异常和解析异常不得把内部 message 交给界面。
export function requestReason(error: unknown, fallback: string): string {
    if (!error || typeof error !== 'object') return fallback;
    const { status, message, userMessage } = error as Record<string, unknown>;
    if (typeof userMessage === 'string' && userMessage) return userMessage;
    return typeof status === 'number' && status >= 400 && status < 500 &&
        typeof message === 'string' && message ? message : fallback;
}

// 与普通状态行、保存队列和文档历史隔离。每类只保留最新一次失败，
// 前一类问题仍未解决时，新的错误处理完毕后可再次看到它。
export function createFeedback() {
    const unresolved = new Map<Scope, Issue>();
    const banner = globalThis.document?.getElementById('wb-alert');
    const title = globalThis.document?.getElementById('wb-alert-title');
    const reason = globalThis.document?.getElementById('wb-alert-reason');
    let shown: Issue | undefined;
    function render() {
        const issue = Array.from(unresolved.values()).at(-1);
        if (shown === issue) return;
        shown = issue;
        if (!banner || !title || !reason) return;
        banner.hidden = !issue;
        banner.dataset.scope = issue?.scope || '';
        // 即使原因相同也替换文本节点，让读屏软件感知到这一次新的拒绝。
        title.textContent = issue?.title || '';
        reason.textContent = issue?.reason || '';
        if (issue && !window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
            banner.animate([{ transform: 'translateY(-5px)' }, { transform: 'none' }], { duration: 180, easing: 'ease-out' });
        }
    }
    function fail(scope: Scope, reason: string, title = heading(scope)) {
        unresolved.delete(scope);
        unresolved.set(scope, { scope, title, reason });
        render();
    }
    function clear(scope: Scope) {
        if (unresolved.delete(scope)) render();
    }
    globalThis.document?.getElementById('wb-alert-close')?.addEventListener('click', () => {
        if (shown) clear(shown.scope);
    });
    function reject(cause: CanvasRejection) {
        switch (cause) {
            case 'overflow': return fail('geometry', wbText('wbGeomReject', '内容将超出画布，请减小尺寸或调整定位。'));
            case 'measuring': return fail('geometry', wbText('wbGeo066', '内容尚未完成布局，请等待媒体或字体加载。'), heading('layout'));
            case 'constraints': return fail('geometry', wbText('wbGeo067', '内容尺寸与 min/max 或作者比例冲突，请先调整约束。'), heading('layout'));
            case 'locked': return fail('locked', wbText('wbUnlockFirst', '请在页面结构中解锁组件或其上级容器，再重试。'));
        }
    }
    return { fail, clear, reject, requestReason };
}

export type EditorFeedback = ReturnType<typeof createFeedback>;
