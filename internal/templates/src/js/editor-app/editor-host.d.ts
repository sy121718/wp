// 应用宿主侧的全局扩展声明。
//
// 本目录是「应用把编辑器工具接到具体业务」的那一层，因此它比工具层多认识
// 两类东西：htmx（由 ui 基座提供）与 WBUI 写入基座。工具层（pkg/builder/editor）
// 刻意不认识它们 —— 两条边界各自只声明自己真正会用的 API。

/** 写入基座（pkg/view/ui/assets/js/ui/write-base.js 注册到 WBUI 上）。 */
interface WBUIWriteBase {
    /** 把表单标记为提交中并返回恢复函数。 */
    begin(form: HTMLFormElement): () => void;
    /** 读取错误区节点。 */
    errorBoxOf(form: HTMLFormElement): HTMLElement | null;
}

interface Window {
    /** HTMX 4 运行时。这里只声明编辑器宿主真正调用的那几个入口。 */
    htmx?: {
        process(el: Element): void;
        trigger(el: Element, event: string, detail?: unknown): void;
    };
    WBUI: {
        /** 写入基座；未加载时应用侧会给出「基座未就绪」提示。 */
        writeBase?: WBUIWriteBase;
        [key: string]: unknown;
    };
}
