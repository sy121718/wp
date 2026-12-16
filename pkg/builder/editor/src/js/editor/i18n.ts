// editor/i18n.ts — 编辑器界面文案词典：优先读 Jet 模板渲染的 #wb-editor-texts 模板标签，
// 缺项回落到工作台经 meta.i18n 下发的词典，最后回落调用处 fallback。
interface I18nMetaShape {
    i18n?: Record<string, string> | null;
}

var cachedDict: Record<string, string> | null | undefined;

function readTemplateDict(): Record<string, string> | null {
    if (typeof document === 'undefined') return null;
    var tpl = document.getElementById('wb-editor-texts');
    if (!tpl || typeof tpl.querySelectorAll !== 'function') return null;
    var out: Record<string, string> = {};
    tpl.querySelectorAll<HTMLElement>('[data-wb-text]').forEach(function (el) {
        var key = el.dataset.wbText || '';
        var text = (el.textContent || '').trim();
        if (key && text) out[key] = text;
    });
    return Object.keys(out).length ? out : null;
}

function readDict(): Record<string, string> | null {
    if (cachedDict !== undefined) return cachedDict;
    cachedDict = readTemplateDict();
    if (cachedDict) return cachedDict;
    cachedDict = null;
    if (typeof document === 'undefined') return cachedDict;
    var island = document.getElementById('wb-meta');
    if (!island || !island.textContent) return cachedDict;
    try {
        var parsed = JSON.parse(island.textContent) as I18nMetaShape;
        if (parsed && parsed.i18n) cachedDict = parsed.i18n;
    } catch (_err) {
        cachedDict = null;
    }
    return cachedDict;
}

/** wbText 按 key 读取当前请求语言词典；模板缺项时回落 meta.i18n，再回落 fallback。 */
export function wbText(key: string, fallback: string): string {
    var dict = readDict();
    if (dict && typeof dict[key] === 'string' && dict[key] !== '') return dict[key];
    return fallback;
}

/** wbFormat 用命名参数替换取词结果里的 {name} 占位符。 */
export function wbFormat(template: string, args: Record<string, string | number>): string {
    return template.replace(/\{(\w+)\}/g, function (match, name: string) {
        return Object.prototype.hasOwnProperty.call(args, name) ? String(args[name]) : match;
    });
}

/** resetWbI18n 丢掉缓存的词典（测试或重新解析 #wb-meta 数据岛后调用）。 */
export function resetWbI18n(): void {
    cachedDict = undefined;
}
