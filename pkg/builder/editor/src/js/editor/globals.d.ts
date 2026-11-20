// 浏览器全局扩展：编辑器在运行时读取、但由别的资产先加载的符号。
//
// 每条都对应一个真实的加载顺序保证（见 internal/templates/workbench/layout.html）：
// 缺了它们，编辑器会在运行时 ReferenceError，而不是编译期报错。
// 因此这里只声明**确实存在**的 API，不给万能索引签名。

/** 公共控件基座（pkg/view/ui/assets/js/ui/index.js 注册）。 */
interface WBUIGlobal {
    /** 注册一个控件初始化函数。 */
    register(init: (root: ParentNode) => void): void;
    /** 文档就绪后执行；已就绪则立即执行。 */
    ready(fn: () => void): void;
    /** 重扫子树里的控件。 */
    scan(root?: ParentNode): void;
    /** 忙碌态包装：返回恢复函数。 */
    busy(btn: HTMLElement, opts?: { text?: string; disabled?: boolean }): () => void;
    /** 确认框。 */
    confirm(message: string, onOk: () => void, opts?: Record<string, unknown>): void;
    /** 控件表。 */
    controls: Array<unknown>;
    [key: string]: unknown;
}

/** 图标库（internal/templates/static/js/icons.js 注册，首次使用时加载）。 */
interface WPIconsGlobal {
    /** 图标名清单。 */
    names: string[];
    /** 取一个图标的 SVG 标记。 */
    svg(name: string, attrs?: Record<string, string>): string;
    [key: string]: unknown;
}

/** idiomorph：DOM morphing 库（vendor）。 */
interface IdiomorphGlobal {
    morph(oldNode: Node, newContent: string | Node, options?: Record<string, unknown>): void;
}

/** Trix 富文本编辑器（vendor）。 */
interface TrixGlobal {
    Editor: new (options?: Record<string, unknown>) => unknown;
    [key: string]: unknown;
}

interface Window {
    WBUI: WBUIGlobal;
    WPIcons: WPIconsGlobal;
    Idiomorph?: IdiomorphGlobal;
    Trix?: TrixGlobal;

    /** 当前编辑器实例（mount 时挂上，重复 mount 直接返回它）。 */
    __wb?: import('./instance.js').EditorInstance;
    /** 实例工厂（调试用）。 */
    workbench?: (extraMethods?: Record<string, unknown>) => import('./instance.js').EditorInstance;

    /** EyeDropper API（Chrome 95+，Safari 未支持）。 */
    EyeDropper?: new () => { open(): Promise<{ sRGBHex: string }> };
}
