// 浏览器全局扩展：编辑器在运行时读取、但由别的资产先加载的符号。
//
// 每条都对应一个真实的加载顺序保证（见 internal/templates/workbench/layout.html）：
// 缺了它们，编辑器会在运行时 ReferenceError，而不是编译期报错。
// 因此这里只声明**确实存在**的 API，不给万能索引签名。

/** 公共控件基座（pkg/view/ui/assets/js/ui/index.js 注册）。 */
interface WBUIGlobal {
    assetURL(path: string): string;
    toast(message: string, options?: { type?: string }): unknown;
    /** 注册一个控件初始化函数。 */
    register(init: (root: ParentNode) => void): void;
    /** 文档就绪后执行；已就绪则立即执行。 */
    ready(fn: () => void): void;
    /** 重扫子树里的控件；返回本次初始化失败的控件错误（调用方可就地提示）。 */
    scan(root?: ParentNode): unknown[];
    mount?(el: HTMLElement, flag: string, setup: (signal: AbortSignal) => void): boolean;
    /** 读取当前页面最新 CSRF token。 */
    pageToken?: (fallback?: 'input') => string;
    /** 忙碌态包装：返回恢复函数。 */
    busy(btn: HTMLElement, opts?: { label?: string }): () => void;
    /** 确认框。 */
    confirm(message: string, onOk: () => void, opts?: Record<string, unknown>): void;
    /** 提示框。 */
    alert?: (message: string, opts?: Record<string, unknown>) => void;
    /** 控件表。 */
    controls: Array<unknown>;
    /** 确保图标库已加载（ui/icons-loader.js 提供）；已加载则立即兑现。 */
    ensureIcons?: () => Promise<WPIconsGlobal | undefined>;
    /** 下拉控件工厂（检查器字段用它，见 ui/select.js）。 */
    select: {
        create(
            choices: Array<[string | number, string]>,
            current: string,
            opts?: { key?: string; label?: string; searchable?: boolean; onChange?: (value: string) => void },
        ): { root: HTMLElement };
    };
    /** 拖拽数值调节与四则算式求值（ui/scrub.js 提供）。 */
    scrub?: {
        attach(
            input: HTMLInputElement,
            opts?: {
                handle?: HTMLElement | null;
                min?: number;
                max?: number;
                step?: number;
                pixelsPerStep?: number;
                allowNonNumeric?: boolean;
                fallback?: number;
            },
        ): () => void;
        evalExpr(raw: string): number | null;
    };
    /** 游标精细滑块与速度倾斜读数气泡（ui/vernier.js 提供）。 */
    vernier?: {
        attach(
            slider: HTMLInputElement,
            opts?: { unit?: string | (() => string) },
        ): () => void;
    };
    /** 改动提示复位蓝点（ui/reset_dot.js 提供）。 */
    resetDot?: {
        attach(btn: HTMLButtonElement, opts?: { dirty?: boolean }): void;
    };
    [key: string]: unknown;
}

/**
 * 图标库（internal/templates/static/js/icons.js 注册，首次使用时加载）。
 *
 * 只声明编辑器真正消费的成员：多声明一个就多一处「工具以为图标库能做什么」
 * 的猜测。索引签名保留是必要的 —— 图标库是外部资产，它的完整形状由
 * internal/templates 维护，这里不该把它整个镜像一遍。
 */
interface WPIconsGlobal {
    /** 图标名清单。 */
    names: string[];
    /** 分类键清单。 */
    categories: string[];
    /** 取一个图标的 SVG 标记。 */
    svg(name: string, attrs?: Record<string, string>): string;
    /** 取一个图标的中文标签。 */
    label(name: string): string;
    /** 取图标所属分类键。 */
    categoryOf(name: string): string;
    /** 取分类的中文名。 */
    categoryLabel(category: string): string;
    /** 按分类 + 风格 + 关键词筛选图标名。 */
    filter(category: string, style: string, keyword: string): string[];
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
    __wb?: import('./instance.ts').EditorInstance;
    /** 实例工厂（调试用）。 */
    workbench?: (extraMethods?: Record<string, unknown>) => import('./instance.ts').EditorInstance;

    /** EyeDropper API（Chrome 95+，Safari 未支持）。 */
    EyeDropper?: new () => { open(): Promise<{ sRGBHex: string }> };
}
