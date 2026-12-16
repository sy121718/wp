// editor/i18n.ts — 编辑器界面文案词典：工作台按当前编辑语种经 meta.i18n 下发，
// 缺词（数据岛未装配、词典缺项或空值）时回落调用处的 fallback。
interface I18nMetaShape {
    i18n?: Record<string, string> | null;
}

var cachedDict: Record<string, string> | null | undefined;

function readDict(): Record<string, string> | null {
    if (cachedDict !== undefined) return cachedDict;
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

/** wbText 按 key 读取当前请求语言词典；meta.i18n 缺失或未命中时回落 fallback。 */
export function wbText(key: string, fallback: string): string {
    var dict = readDict();
    if (dict && typeof dict[key] === 'string' && dict[key] !== '') return dict[key];
    return fallback;
}

/** resetWbI18n 丢掉缓存的词典（测试或重新解析 #wb-meta 数据岛后调用）。 */
export function resetWbI18n(): void {
    cachedDict = undefined;
}
