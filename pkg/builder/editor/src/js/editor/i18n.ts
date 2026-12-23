// 词典由宿主的 Jet 模板提供。模板子节点位于 content 文档片段中。
let cachedDict: Map<string, string> | undefined;

function readDict(): Map<string, string> {
    if (cachedDict) return cachedDict;
    const texts = new Map<string, string>();
    const tpl = typeof document === 'undefined' ? null : document.querySelector<HTMLTemplateElement>('#wb-editor-texts');
    tpl?.content.querySelectorAll<HTMLElement>('[data-wb-text]').forEach(el => {
        const key = el.dataset.wbText;
        const value = el.textContent;
        if (key && value && value !== key) texts.set(key, value);
    });
    cachedDict = texts;
    return texts;
}

export function wbText(key: string, fallback: string): string {
    return readDict().get(key) ?? fallback;
}

/** wbFormat 用命名参数替换取词结果里的 {name} 占位符。 */
export function wbFormat(template: string, args: Record<string, string | number>): string {
    return template.replace(/\{(\w+)\}/g, function (match, name: string) {
        return Object.prototype.hasOwnProperty.call(args, name) ? String(args[name]) : match;
    });
}

/** resetWbI18n 丢掉缓存的词典（宿主更换词典后调用）。 */
export function resetWbI18n(): void {
    cachedDict = undefined;
}
