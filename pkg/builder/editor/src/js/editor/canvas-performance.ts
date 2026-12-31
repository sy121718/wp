// 仅在隔离画布响应查询时读取已有 DOM 和资源记录。不得探测 URL 或加载图片。
export interface CanvasRisk {
    kind: 'overflow' | 'lazy' | 'size' | 'pixels' | 'shift' | 'script' | 'style' | 'total';
    id: string;
    value: number;
    name: string;
}
export interface CanvasPerformance {
    revision: number;
    viewport: number;
    images: number;
    bytes: number;
    partial: boolean;
    risks: CanvasRisk[];
}

const KiB = 1024;
const bridgeScript = document.currentScript;

function reservesSpace(img: HTMLImageElement, renderedHeight: number): boolean | undefined {
    if (Number(img.getAttribute('width')) > 0 && Number(img.getAttribute('height')) > 0) return true;
    // getComputedStyle().height 会给出加载后的像素值，不能据此判断图片加载前是否留有空间。
    if (!img.computedStyleMap) return;
    let containers = 0;
    for (let el: Element | null = img; el && el !== document.body && el.tagName !== 'MAIN'; el = el.parentElement) {
        const style = getComputedStyle(el);
        if (style.display === 'contents' || (el !== img && style.display === 'inline')) continue;
        if (style.position === 'absolute' || style.position === 'fixed' ||
            (style.aspectRatio && style.aspectRatio !== 'auto')) return true;
        const height = el.computedStyleMap().get('height');
        if (height == null) return;
        if (String(height) !== 'auto' || parseFloat(style.minHeight) >= renderedHeight) return true;
        if (el !== img && el.hasAttribute('data-sky-id') && ++containers === 2) break;
    }
    return false;
}

export function inspectCanvas(nodes: Array<{id: string; hidden: boolean}>, revision?: number): CanvasPerformance | null {
    if (!revision || document.readyState !== 'complete' || !innerWidth || !innerHeight) return null;
    const viewport = document.documentElement.clientWidth;
    if (!viewport) return null;
    const report: CanvasPerformance = { revision, viewport, images: 0, bytes: 0, partial: false, risks: [] };
    const ids = new Set(nodes.filter(n => !n.hidden).map(n => n.id));
    const seen = new Set<string>();
    const resources = new Map<string, number>();
    for (const entry of performance.getEntriesByType('resource') as PerformanceResourceTiming[]) {
        if (entry.encodedBodySize > 0) resources.set(entry.name, entry.encodedBodySize);
    }
    const measured = new Set<string>();
    function bytes(url: string): number {
        const size = resources.get(url) || 0;
        if (!size) report.partial = true; // 不透明源、无 Timing-Allow-Origin 或缓存等情况均不能当作 0 字节。
        if (!measured.has(url)) { measured.add(url); report.bytes += size; }
        return size;
    }
    function owner(element: Element): string {
        for (let el: Element | null = element; el; el = el.parentElement) {
            const id = el.getAttribute('data-sky-id');
            if (id && ids.has(id)) return id;
        }
        return '';
    }
    function add(kind: CanvasRisk['kind'], id: string, value = 0, name = '') {
        const key = kind + ':' + id + ':' + name;
        if (seen.has(key)) return;
        seen.add(key);
        if (report.risks.length < 40) report.risks.push({ kind, id, value, name });
        else report.partial = true;
    }
    const overflow = document.documentElement.scrollWidth - viewport;
    if (overflow > 0) add('overflow', '', overflow);
    let hero: {id: string; lazy: boolean; area: number} | undefined;
    for (const img of document.images) {
        const id = owner(img);
        if (!id || img.closest('[data-wb-hidden="true"],[hidden],dialog:not([open]),[aria-hidden="true"]')) continue;
        const rect = img.getBoundingClientRect();
        if (rect.width <= 0 || getComputedStyle(img).visibility !== 'visible' ||
            (img.checkVisibility && !img.checkVisibility({ opacityProperty: true, visibilityProperty: true }))) continue;
        if (rect.height <= 0) { if (!img.complete || !img.naturalWidth) report.partial = true; continue; }
        const url = img.currentSrc || img.src;
        if (!url) continue;
        const size = bytes(url);
        // 从文档起点计算首屏，不能把编辑器当前滚动位置当作访客起点。
        const x = rect.left + scrollX, y = rect.top + scrollY;
        const width = Math.min(viewport, x + rect.width) - Math.max(0, x);
        const height = Math.min(innerHeight, y + rect.height) - Math.max(0, y);
        if (width < 120 || height < 80) continue;
        report.images++;
        if (!hero || hero.area < width * height) hero = { id, area: width * height, lazy: img.loading === 'lazy' };
        if (size > 512 * KiB) add('size', id, Math.ceil(size / KiB));
        else if (img.naturalWidth >= 1920 && img.naturalWidth > rect.width * Math.max(1, devicePixelRatio) * 2 &&
                 !/^(data:image\/svg)|\.svg([?#]|$)/i.test(url)) add('pixels', id, img.naturalWidth);
        if (!img.complete || !img.naturalWidth) { report.partial = true; continue; }
        const reserved = reservesSpace(img, rect.height);
        if (reserved === false) add('shift', id);
        if (reserved === undefined) report.partial = true;
    }
    if (hero?.lazy) add('lazy', hero.id);
    // 预览自带的桥和内联增强脚本不属于访客阻塞资源。只报告实际生效的外链。
    for (const el of document.querySelectorAll<HTMLScriptElement | HTMLLinkElement>('script[src],head link[rel~="stylesheet"][href]')) {
        if (el === bridgeScript || el.previousElementSibling?.id === 'wb-bridge-i18n') continue;
        if (el instanceof HTMLScriptElement) {
            if (el.noModule || !/^(?:|(?:text|application)\/(?:java|ecma)script|module)$/i.test(el.type.trim())) continue;
            bytes(el.src);
            if (el.async || el.defer || el.type.trim().toLowerCase() === 'module') continue;
        } else {
            if (el.disabled || (el.media && !matchMedia(el.media).matches) || el.relList.contains('alternate')) continue;
            bytes(el.href);
        }
        const script = el instanceof HTMLScriptElement;
        const url = new URL(script ? el.src : el.href);
        const name = /^https?:$/.test(url.protocol) ? url.pathname.split('/').pop()?.slice(0, 60) : '';
        add(script ? 'script' : 'style', owner(el), 0, name);
    }
    if (report.bytes > 2 * 1024 * KiB) add('total', '', Math.ceil(report.bytes / KiB));
    return report;
}
