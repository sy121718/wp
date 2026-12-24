// 应用宿主把公共写基座和编辑器的局部更新能力接到同一实例。
interface WBUIGlobal {
    writeBase?: WBWriteBaseApi;
    morphHTML?(target: Element, html: string): void;
}
