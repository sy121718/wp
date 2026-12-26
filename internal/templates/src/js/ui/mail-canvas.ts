// 两个编辑器只读取本页 Jet 下发的词条。参数作为文本替换，保留邮件本身的 {{.name}} 等占位符。
const canvasTexts = new Map<string, string>();
if (typeof document !== 'undefined') {
    const texts = document.querySelector<HTMLTemplateElement>('#mail-canvas-texts');
    texts?.content.querySelectorAll<HTMLElement>('[data-mail-text]').forEach(el => {
        if (el.dataset.mailText && el.textContent) canvasTexts.set(el.dataset.mailText, el.textContent);
    });
}

export function mailText(key: string, fallback: string, params?: Record<string, unknown>): string {
    const value = canvasTexts.get(key) ?? fallback;
    if (!params) return value;
    return value.replace(/\{(\w+)\}/g, (token, name: string) =>
        Object.prototype.hasOwnProperty.call(params, name) ? String(params[name] ?? '') : token);
}

// 邮件模板与自动化画布共用状态提示，常驻错误保留到下一次更新。
export function createCanvasStatus(element: HTMLElement | null) {
    let timer: number | undefined;
    return (message: string, sticky = false): void => {
        if (!element) return;
        window.clearTimeout(timer);
        element.textContent = message;
        if (message && !sticky) {
            timer = window.setTimeout(() => {
                if (element.textContent === message) element.textContent = '';
            }, 3200);
        }
    };
}

// 两种邮件画布的缩放边界和输入方式一致，舞台变换及坐标换算由各自的编辑器负责。
export function bindCanvasZoom(viewport: HTMLElement | null, zoomIn: HTMLElement | null,
    zoomOut: HTMLElement | null, reset: HTMLElement | null, render: (scale: number) => void) {
    let scale = 1;
    function applyZoom(next: number): void {
        scale = Math.max(0.5, Math.min(1.5, Math.round(next * 100) / 100));
        render(scale);
        if (reset) reset.textContent = Math.round(scale * 100) + '%';
    }
    zoomIn?.addEventListener('click', () => applyZoom(scale + 0.1));
    zoomOut?.addEventListener('click', () => applyZoom(scale - 0.1));
    reset?.addEventListener('click', () => applyZoom(1));
    viewport?.addEventListener('wheel', ev => {
        if (!ev.ctrlKey && !ev.metaKey) return;
        ev.preventDefault();
        applyZoom(scale + (ev.deltaY < 0 ? 0.08 : -0.08));
    }, { passive: false });
    return { applyZoom, get scale() { return scale; } };
}

// 初始折叠由模板决定。只有用户主动收起才阻止后续选择节点时自动展开。
export function bindCanvasPanel(pane: HTMLElement | null, toggle: HTMLElement | null,
    close: HTMLElement | null, expand: HTMLElement | null) {
    let pinnedClosed = false;
    let pending: (() => void) | undefined;
    function setOpen(open: boolean) {
        if (!pane) return;
        if (open) pane.removeAttribute('data-collapsed');
        else pane.dataset.collapsed = '1';
        toggle?.setAttribute('aria-pressed', String(open));
        if (expand) expand.hidden = open;
        if (open && pending) {
            const render = pending;
            pending = undefined;
            render();
        }
    }
    function choose(open: boolean) {
        pinnedClosed = !open;
        setOpen(open);
    }
    toggle?.addEventListener('click', () => choose(pane?.dataset.collapsed === '1'));
    close?.addEventListener('click', () => choose(false));
    expand?.addEventListener('click', () => choose(true));
    return {
        // 折叠期间只保留一次刷新，展开时读取最新编辑状态。
        render(draw: () => void) {
            if (pane?.dataset.collapsed === '1') pending = draw;
            else draw();
        },
        reveal() { if (!pinnedClosed) setOpen(true); },
        open() { choose(true); }
    };
}

export function readCanvasData<T>(id: string, fallback: T): T {
    const raw = document.getElementById(id)?.textContent;
    if (!raw) return fallback;
    try { return JSON.parse(raw) as T; } catch { return fallback; }
}

// 保留原始状态码，模板和流程分别处理版本冲突及成功后的编辑状态。
async function saveCanvasData(url: string, payload: object) {
    const token = window.WBUI!.pageToken();
    const response = await fetch(url, {
        method: 'POST', credentials: 'same-origin', redirect: 'error',
        headers: { 'Content-Type': 'application/json', Accept: 'application/json', 'X-CSRF-Token': token },
        body: JSON.stringify(payload)
    });
    const reader = window.WBUI?.writeBase;
    const body = reader ? await reader.readJSON(response).catch(() => null) : null;
    return { status: response.status, body };
}

// 按钮、快捷键和右键菜单共用同一在途请求。重复触发不排队，避免重发旧版本。
export function createCanvasSaver(button: HTMLButtonElement | null) {
    let pending = false;
    return async (url: string, payload: object) => {
        if (pending || button?.disabled) return null;
        pending = true;
        if (button) button.disabled = true;
        try {
            return await saveCanvasData(url, payload);
        } finally {
            pending = false;
            if (button) button.disabled = false;
        }
    };
}
