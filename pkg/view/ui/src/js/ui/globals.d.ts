// 公共控件树的全局声明。
//
// 这棵树全部是经典脚本 IIFE，靠 window.WBUI 串联、靠 <script src> 顺序加载；
// 每个脚本用 `var WBUI = global.WBUI || (global.WBUI = {});` 自举。
// 这里只声明**确实存在**的 API，不给万能索引签名：成员缺了就是编译期报错。
//
// 不声明 `interface Window`：pkg/builder/editor 与 internal/templates 的编辑器宿主
// 对 Window.WBUI / Window.WPIcons 各有自己的声明，再声明一次会改变
// 它们的类型解析。本树用独立的宿主接口，IIFE 入口断言 window 收窄。

/** 控件初始化函数：DOM 就绪或子树重扫时调用，root 是被扫描的子树根。 */
interface WBControlInit {
    (root: ParentNode): void;
}

/** 控件销毁回调：子树被移出文档时调用。 */
interface WBControlDispose {
    (scope: ParentNode): void;
}

/** 忙碌态选项。 */
interface WBBusyOptions {
    /** 忙碌时替换按钮文字的文案（结束时还原）。 */
    label?: string;
}

/** 确认框选项。 */
interface WBConfirmOptions {
    onCancel?: () => void;
    title?: string;
    ok?: string;
    cancel?: string;
    danger?: boolean;
    /** 只保留一个「确定」按钮。 */
    alertOnly?: boolean;
}

/** 提示框选项。 */
interface WBAlertOptions {
    title?: string;
    ok?: string;
    danger?: boolean;
    onOk?: (() => void) | null;
}

/** 轻提示选项。 */
interface WBToastOptions {
    /** info（默认）| success | error。 */
    type?: string;
    /** 毫秒；0 表示不自动消失。 */
    duration?: number;
    /** 是否带关闭按钮。 */
    dismissible?: boolean;
}

/** 轻提示：可直接调用，附带 dismiss 手动关闭与 flash 跨跳转闪存。 */
interface WBToastApi {
    (message: unknown, opts?: WBToastOptions): HTMLElement | null;
    dismiss(el: Element | null): void;
    flash(message: unknown, opts?: WBToastOptions): void;
}

/** 模态弹窗对外接口。 */
interface WBModalApi {
    /** 打开弹窗；找不到或已打开时返回该弹窗元素（找不到为 null）。 */
    open(id: string | Element | null, opener?: Element | null): HTMLElement | null;
    close(id: string | Element | null): void;
}

/** 主题切换对外接口。 */
interface WBThemeApi {
    current(): string;
    apply(theme: string): void;
    applyPalette?(palette: string, customHex?: string): void;
    resolveMode?(value: string | null): void;
}

/** 自绘下拉实例（select.create 的返回值）。 */
interface WBSelectInstance {
    root: HTMLElement;
    trigger: HTMLElement;
    open(): void;
    close(): void;
    sync(): void;
    value: string;
    destroy(): void;
}

/** 自绘下拉对外接口。 */
interface WBSelectApi {
    /** 按原生或共享目录中的值设置单选项并同步显示。值不存在时不改动，也不触发 change。 */
    setValue(select: HTMLSelectElement, value: string): boolean;
    create(
        choices: Array<[string | number, string]>,
        current: string | number | null | undefined,
        opts?: { label?: string; key?: string; searchable?: boolean | 'auto' | 'always' | 'none'; searchThreshold?: number; onChange?: (value: string) => void }
    ): WBSelectInstance;
    closeAll(): void;
    /** 同步原生 <select> 的已增强控件显示与 aria-selected，不触发 change 或写请求。 */
    sync(target: ParentNode | HTMLSelectElement): void;
    openKeys(scope: ParentNode): Array<string | undefined>;
    restoreOpen(scope: ParentNode, keys: Array<string | undefined>): void;
}

/** 日期区间实例（daterange.create 的返回值）。 */
interface WBDaterangeInstance {
    root: HTMLElement;
    open(): void;
    close(): void;
    reload(): void;
    destroy(): void;
}

/** 日期区间对外接口。 */
interface WBDaterangeApi {
    create(root: HTMLElement): WBDaterangeInstance;
    rangeOf(root: Element): string;
    popMetrics(root: Element): unknown;
    closeAll(): void;
}

/** 原生 HTML 请求。抽屉读取不携带表单写令牌，写入由提交表单约束交换方式。 */
type WBHTMLRequest = {action: string; target: Element} & (
    {method: 'GET'; signal: AbortSignal; source?: HTMLElement; swap?: 'outerHTML' | 'innerHTML';
        isCurrent?(): boolean;
        prepare?(fragment: DocumentFragment): boolean;
        onError?(message: string, box: Element | null): void} |
    {method: 'POST'; signal?: AbortSignal; form: HTMLFormElement; submitter: HTMLElement | null;
        body: FormData | URLSearchParams; swap: 'outerHTML' | 'innerHTML' | 'delete' | 'morph'; isCurrent(): boolean}
);

interface WBWriteIntent {
    key: string;
    blocked?: 'completed' | 'expired';
    startNew(): void;
    finish(accepted: boolean): Promise<void>;
}

interface WBWriteBaseApi {
    readJSON(response: Response): Promise<{code: number; message: string; data: unknown}>;
    request(options: WBHTMLRequest): Promise<boolean>;
    registerPayloadBuilder(name: string, build: (form: HTMLFormElement, submitter: Element | null) => unknown): void;
}

/** 媒体选择器也接受只保存了 URL 的旧编辑值；服务端字段从真实附件类型派生。 */
type WBMediaItem = Partial<Pick<import('./browser-contracts.generated.d.ts').AttachmentResp, 'file_name' | 'file_size' | 'mime_type' | 'extra_info'>> & {
    url: string;
    id?: string | import('./browser-contracts.generated.d.ts').AttachmentResp['id'];
    name?: string;
    type?: string;
    size?: number;
};

/** 媒体选择（单选）回调。 */
interface WBMediaPickHandler {
    (url: string, item?: WBMediaItem | null): void;
}

/** 媒体选择（多选）回调。 */
interface WBMediaPickMultiHandler {
    (urls: string[], items: WBMediaItem[]): void;
}

/** 媒体选择选项。 */
interface WBMediaPickerOptions {
    /** image（默认）| all | video | document。 */
    fileType?: string;
    multi?: boolean;
}

/** 商品标签命中列表对外接口。 */
interface WBProductTagHitsApi {
    render(panel: HTMLElement, data: unknown, state: unknown): void;
}

/** AI 模型目录行编辑对外接口。 */
interface WBAiModelsApi {
    addRow(form: HTMLFormElement): void;
    removeRow(row: Element): void;
    collectModels(form: HTMLFormElement): unknown;
}

/** 趋势图对外接口。 */
interface WBAiTrendApi {
    render(svg: Element | null): boolean;
    renderAll(): number;
    valuesOf(raw: string | null): number[];
    pointsOf(values: number[], peak: unknown): Array<[number, number]>;
}

/** 微图表刷新对外接口。 */
interface WBChartsApi {
    refresh(scope?: ParentNode): void;
}

/** 图标库的窄形状（编辑器宿主只声明 names / svg）。 */
interface WBMinimalIconsApi {
    /** 图标名清单。 */
    names: string[];
    /** 取一个图标的 SVG 标记。 */
    svg(name: string): string;
}

/** 图标库（internal/templates/static/js/icons.js 注册）在本树用到的成员。 */
interface WBControlIconsApi {
    /** 图标名清单。 */
    names: string[];
    /** 取一个图标的 SVG 标记。 */
    svg(name: string): string;
    /** 取一个图标的可读名。 */
    label(name: string): string;
    /** 通用图标选择器。 */
    picker(opts: {
        value?: string;
        placeholder?: string;
        allowEmpty?: boolean;
        onPick?: (name: string) => void;
        names?: string[];
    }): { el: HTMLElement; value: string; set(name: string): void };
}

/** 站点预览事实。 */
interface WBSitePreviewApi {
    active: boolean;
    state: string;
    states: ReadonlyArray<string>;
}

/** 访客会话。 */
interface WBSiteSessionApi {
    csrfToken?: string;
}

/** 站点数据视图基座。 */
interface WBSiteDataApi {
    register(name: string, render: (root: Element, data: unknown) => void, prepare?: (input: unknown) => unknown): void;
    registerPreview(name: string, render: (root: Element, state: string, current: () => boolean) => void | Promise<void>, states?: string[]): void;
    supportedPreviewStates(root?: Element | null): string[];
    refresh(root: Element): unknown;
}

/** 站点动作执行器。 */
interface WBSiteActionsApi {
    run(source: Element | null, key: string | null): boolean;
}

/** 商品属性取值（值键 + 可读标签）。 */
interface WBProductAttributeValue {
    key: string;
    label: string;
}

/** 商品属性维度（维度键 + 可读名 + 可选取值）。 */
interface WBProductAttribute {
    key: string;
    name: string;
    values?: WBProductAttributeValue[];
}

/** 商品显示转换。 */
interface WBProductDisplayApi {
    /** 把「维度键 → 值键」的投影拼成可读规格文案。 */
    formatSpec(values: unknown, attributes?: WBProductAttribute[] | null): string;
    /** 当前商品的属性维度。 */
    attributes: WBProductAttribute[];
}

/** 行内悬浮明细卡。 */
interface WBHoverApi {
    open(source: Element): void;
    close(): void;
    readonly current: Element | null;
}

/** 控件广播 wb:rescan：需要重新认领的新 DOM。 */
interface WBRescanDetail {
    /** 需要认领的元素。 */
    el?: Element;
}

/** 叠层栈条目（WBUI.layer）：统一管理 Escape 与外部点击关闭顺序。 */
interface WBUILayerEntry {
    id?: string;
    element?: Element | null;
    trigger?: Element | null;
    onDismiss: (reason: 'escape' | 'outside' | 'program') => void;
    closeOnEscape?: boolean;
    closeOnOutside?: boolean;
    restoreFocus?: boolean;
}

/** 叠层栈管理 API（WBUI.layer）。 */
interface WBUILayerApi {
    push(id: string, entry: WBUILayerEntry): void;
    pop(id: string): void;
    top(): (WBUILayerEntry & { id: string }) | null;
    isTop(id: string): boolean;
    size(): number;
}

/** Top-Layer 浮层定位参数（WBUI.popover）。 */
interface WBUIPopoverOptions {
    gap?: number;
    edge?: number;
    align?: 'start' | 'end';
    preferSide?: 'top' | 'bottom';
    matchWidth?: boolean;
}

/** 原生 Top-Layer 浮层与视口自适应定位 API（WBUI.popover）。 */
interface WBUIPopoverApi {
    open(trigger: Element, panel: HTMLElement, opts?: WBUIPopoverOptions): void;
    close(panel: HTMLElement): void;
    reposition(trigger: Element, panel: HTMLElement, opts?: WBUIPopoverOptions): void;
}

/** 键盘漫游选项（WBUI.roving）。 */
interface WBUIRovingOptions {
    orientation?: 'horizontal' | 'vertical' | 'both';
    loop?: boolean;
}

/** 优雅退场选项（WBUI.motion.close）。 */
interface WBUIMotionCloseOptions {
    /** 跳过退场过渡并立即执行 finish（如写成功同步跳转）。 */
    immediate?: boolean;
    /** 目标为原生 Top-Layer（<dialog> / [popover]）；若浏览器支持 overlay + allow-discrete 则直接交给原生退出。 */
    topLayer?: boolean;
    /** 最长等待兜底毫秒数（默认 600）。 */
    timeout?: number;
}

/** 拖拽数值调节配置（WBUI.scrub）。 */
interface WBScrubOptions {
    /** 附加拖拽手柄（例如字段 <label>）；未传时直接作用于输入框本身。 */
    handle?: HTMLElement | null;
    min?: number;
    max?: number;
    step?: number;
    /** 水平拖拽多少像素对应 1 个 step（默认 6）。 */
    pixelsPerStep?: number;
    /** 允许非数字（如 auto / calc() / var()）；拖拽时从 fallback 起步。 */
    allowNonNumeric?: boolean;
    fallback?: number;
    signal?: AbortSignal;
}

/** 拖拽数值调节 API（WBUI.scrub）。 */
interface WBScrubApi {
    attach(input: HTMLInputElement, opts?: WBScrubOptions): () => void;
    evalExpr(raw: string): number | null;
}

/** 游标精细滑块配置（WBUI.vernier）。 */
interface WBVernierOptions {
    /** 可选单位后缀或动态读取函数（如 () => unitSel.value）。 */
    unit?: string | (() => string);
    signal?: AbortSignal;
}

/** 游标精细滑块 API（WBUI.vernier）。 */
interface WBVernierApi {
    attach(slider: HTMLInputElement, opts?: WBVernierOptions): () => void;
}

/** 改动提示复位点配置（WBUI.resetDot）。 */
interface WBResetDotOptions {
    label?: string;
    dirty?: boolean;
    onReset?: () => void;
}

/** 改动提示复位点实例。 */
interface WBResetDotHandle {
    el: HTMLButtonElement;
    setDirty(dirty: boolean): void;
    pulse(): void;
}

/** 改动提示复位点 API（WBUI.resetDot）。 */
interface WBResetDotApi {
    create(opts?: WBResetDotOptions): WBResetDotHandle;
    attach(btn: HTMLButtonElement, opts?: { dirty?: boolean }): void;
}

/** 物理动效与跨浏览器退场原语（WBUI.motion）。 */
interface WBSpringOptions {
    /** 响应周期（秒，默认 0.34），越小越干脆。 */
    response?: number;
    /** 阻尼比（默认 0.82），<1 带柔和回弹，>=1 过阻尼无回弹。 */
    damping?: number;
    /** 收敛阈值（默认 0.001）。 */
    precision?: number;
    /** 可选减动效判定覆盖（默认走 WBUI.motion.prefersReduced）。 */
    reducedMotion?: () => boolean;
}

/** 单维阻尼弹簧求解器实例。 */
interface WBSpringInstance {
    value: number;
    target: number;
    velocity: number;
    tune(response: number, damping: number): WBSpringInstance;
    to(target: number, velocity?: number): WBSpringInstance;
    jump(value: number): WBSpringInstance;
    step(dt: number): number;
    settled(): boolean;
}

/** 基于 requestAnimationFrame 的弹簧动画参数。 */
interface WBSpringAnimateOptions extends WBSpringOptions {
    from?: number;
    to?: number;
    velocity?: number;
    signal?: AbortSignal;
    onUpdate: (value: number, velocity: number) => void;
    onComplete?: () => void;
}

/** rAF 弹簧动画控制器。 */
interface WBSpringHandle {
    to(target: number, velocity?: number): void;
    jump(value: number): void;
    stop(): void;
    value(): number;
    target(): number;
    running(): boolean;
}

/** 阻尼弹簧对外 API（WBUI.spring / WBUI.motion.spring）。 */
interface WBSpringApi {
    create(initial?: number, opts?: WBSpringOptions): WBSpringInstance;
    animate(opts: WBSpringAnimateOptions): WBSpringHandle;
}

/** 二维点坐标（安全三角几何判断）。 */
interface WBPoint2D {
    x: number;
    y: number;
}

/** 意图延时控制器选项。 */
interface WBIntentOptions {
    enterDelay?: number;
    leaveDelay?: number;
    signal?: AbortSignal;
    onEnter?: () => void;
    onLeave?: () => void;
}

/** 意图延时控制器实例。 */
interface WBIntentController {
    enter(): void;
    leave(): void;
    cancel(): void;
    active(): boolean;
}

/** 领跑/拖尾指示器配置。 */
interface WBStretchOptions {
    x: number;
    width: number;
    y?: number;
    height?: number;
    fromX?: number;
    fromWidth?: number;
    animate?: boolean;
    varPrefix?: string;
}

/** 按住确认 + 松手回卷选项。 */
interface WBHoldConfirmOptions {
    /** 需按住毫秒数（默认 900）。 */
    duration?: number;
    /** 绑定销毁信号。 */
    signal?: AbortSignal;
    onProgress?: (progress: number) => void;
    onConfirm?: () => void;
    onCancel?: () => void;
}

/** 按住确认控制器。 */
interface WBHoldConfirmHandle {
    progress(): number;
    cancel(): void;
    destroy(): void;
}


/** 物理动效与跨浏览器退场原语（WBUI.motion）。 */
interface WBUIMotionApi {
    prefersReduced(): boolean;
    canTransitionDisplay(): boolean;
    supportsTopLayerExit(): boolean;
    cancel(el: Element | null | undefined): void;
    close(el: HTMLElement | null | undefined, finish: () => void, opts?: WBUIMotionCloseOptions): void;
    spring?: WBSpringApi;
    stretch?: (host: HTMLElement, opts: WBStretchOptions) => void;
    inTriangle?: (p: WBPoint2D, a: WBPoint2D, b: WBPoint2D, c: WBPoint2D) => boolean;
    createIntent?: (opts?: WBIntentOptions) => WBIntentController;
    holdConfirm?: (el: HTMLElement, opts?: WBHoldConfirmOptions) => WBHoldConfirmHandle;
}

/** 控件懒加载条目：按 DOM 出现或交互事件按需动态 import 模块。 */
interface WBUILazySpec {
    /** 与模块一起按需加载，样式就绪后才挂载控件。 */
    stylesheet?: string;
    /** 模块静态 URL（例如 '/static/js/ui/daterange.js'）。 */
    url: string;
    /** 命中选择器：无 events 时 DOM 出现即加载；有 events 时作为事件委托目标选择器。 */
    selector: string;
    /** 交互级触发事件名（例如 ['click', 'focusin']）；省略则退化为 DOM 出现即加载。 */
    events?: string[];
    /** 满足条件时绕过懒加载立即加载（例如跨页续聊标记或内嵌面板）。 */
    eagerWhen?: () => boolean;
    /** 模块加载并完成扫描后的回调（可用于重放首次点击动作）。 */
    onLoaded?: (target: Element | null, event?: Event) => void;
}

/** 公共控件树挂到 window.WBUI 上的成员（全部脚本加载完之后完整）。 */
interface WBUIRuntime {
    /** 与自动提交共用参数、范围联动和日期清理规则。 */
    filterURL?(form: HTMLFormElement): string;
    /** 文档就绪后回调；已就绪则同步执行。 */
    ready(fn: () => void): void;
    /** 类数组遍历。 */
    each<T>(list: ArrayLike<T> | null | undefined, fn: (value: T, index: number) => void): void;
    /** 查询（scope 缺省 document）。 */
    $$<T extends HTMLElement = HTMLElement>(sel: string, scope?: ParentNode | null): NodeListOf<T>;
    /** 打一次性标记；已标记返回 false。 */
    markOnce(el: HTMLElement | null, flag: string): boolean;
    /** 登记控件增强与可选销毁回调。 */
    selectionCounter(label: HTMLElement | null, boxes: readonly HTMLInputElement[], includeDisabled?: boolean): () => void;
    registerControl<T extends HTMLElement = HTMLElement>(selector: string, flag: string, setup: (host: T, signal: AbortSignal) => void): void;
    register(init: WBControlInit, dispose?: WBControlDispose): void;
    /** 已登记的初始化函数表。 */
    controls: Array<WBControlInit>;
    /** 对给定范围跑一遍全部控件，返回发生的错误。 */
    scan(scope?: ParentNode | null): unknown[];
    /** 当前页面的资产版本（meta[name="asset-version"] 优先，其次已加载 /static 资源的 ?v=）。 */
    assetVersion(): string;
    stepDecimals(step: number): number;
    assetURL(path: string): string;
    /** 按需动态加载 JS 模块（并发共享同一 Promise，失败清除缓存允许重试，完成后自动重扫）。 */
    pageToken(fallback?: 'input'): string;
    loadStylesheet(path: string): Promise<void>;
    loadModule(url: string, stylesheet?: string): Promise<void>;
    /** 登记懒加载控件：按 DOM 出现或交互事件动态加载模块。 */
    lazy(spec: WBUILazySpec): void;
    /** 对给定范围跑一遍全部销毁回调，返回发生的错误。 */
    dispose(scope: ParentNode): unknown[];
    /** 挂载带 AbortSignal 的对称生命周期控件；同一 flag 不重复挂载，DOM 移除时自动 abort。 */
    mount(el: HTMLElement | null, flag: string, setup: (signal: AbortSignal, release: () => void) => void, owner?: AbortSignal): boolean;
    eachInScope<T extends HTMLElement>(root: ParentNode, selector: string, fn: (el: T) => void): void;
    /** 统一叠层栈管理（Esc 与点外关闭永远只作用于栈顶）。 */
    layer?: WBUILayerApi;
    /** 原生 Top-Layer 浮层开合与视口边界自动翻转定位。 */
    popover?: WBUIPopoverApi;
    /** 键盘方向键 / Home / End 漫游工具（自动跳过禁用与隐藏项）。 */
    roving?(items: ArrayLike<HTMLElement>, current: Element | null, key: string, opts?: WBUIRovingOptions): HTMLElement | null;
    /** 跨浏览器退场过渡协调与减动效探测。 */
    motion?: WBUIMotionApi;
    /** 阻尼弹簧求解器与 rAF 驱动器（spring.ts 注册）。 */
    spring?: WBSpringApi;
    /** 拖拽数值调节与安全算式求值（scrub.ts 注册）。 */
    scrub?: WBScrubApi;
    /** 游标精细滑块与速度倾斜读数气泡（vernier.ts 注册）。 */
    vernier?: WBVernierApi;
    /** 改动提示复位蓝点（reset_dot.ts 注册）。 */
    resetDot?: WBResetDotApi;
    /** 读取实际 CSS 过渡时长（毫秒）。 */
    transitionTime(el: Element): number;
    /** 按钮忙碌态包装；返回收尾函数。 */
    busy(btn: HTMLElement | null, wait?: Promise<unknown> | WBBusyOptions | null, opts?: WBBusyOptions): () => void;
    /** 确认框。 */
    confirm(message: string, onOk: (() => void) | null, opts?: WBConfirmOptions): void;
    /** 单按钮提示框。 */
    alert(message: string, opts?: WBAlertOptions): void;
    /** SSE 实时区（首次加载 sse_zone 后可用）。 */
    sse?: {
        open(el: HTMLElement): void;
        close(el: HTMLElement): void;
    };
    /** 未保存改动守卫（首次加载 dirty_guard 后可用）。 */
    dirty?: {
        any(): boolean;
        of(form: HTMLFormElement): boolean;
        clear(form: HTMLFormElement | null): void;
        /** 工作区异步控件用原始语义值参与快照，避免回显覆盖其它字段的改动。 */
        watch(field: HTMLInputElement, read: () => string): void;
        /** 工作区内明确声明且可操作的唯一保存按钮，快捷键与操作前保存共用。 */
        saveButton(form: HTMLFormElement): HTMLButtonElement | HTMLInputElement | undefined;
        /** 写请求实际发起时锁定当前快照作为待确认基线；不受并发输入或重复回车影响。 */
        beginSubmit?(form: HTMLFormElement): void;
        /** 写请求确认成功时，仅将基线推进到已提交快照，并按最新现值重算 dirty 与 saved 状态。 */
        commitSubmit?(form: HTMLFormElement): void;
        /** 写请求结束（含失败/取消/超时）时释放未提交的在途快照，不推进基线。 */
        endSubmit?(form: HTMLFormElement): void;
    };
    /** 轻提示（首次加载 toast 后可用）。 */
    toast?: WBToastApi;
    /** 模态弹窗（首次加载 modal 后可用）。 */
    modal?: WBModalApi;
    /** 明暗主题：控制台由 theme-boot 接线，访客控件由 themetoggle 接线。 */
    theme?: WBThemeApi;
    /** 自绘下拉（首次加载 select 后可用）。 */
    select?: WBSelectApi;
    /** 日期区间（首次加载 daterange 后可用）。 */
    daterange?: WBDaterangeApi;
    /** 写基座（首次加载 write-base 后可用）。 */
    readFilter?(source: HTMLElement, committed: () => void): void;
    writeIntent?(owner: Element, actor: string, action: string, body?: BodyInit): Promise<WBWriteIntent | undefined>;
    writeBase?: WBWriteBaseApi;
    /** 通过真实按钮提交，仅返回本次同步点击实际获准发出的请求。 */
    submitAndWait?(button: HTMLButtonElement | HTMLInputElement): Promise<boolean> | undefined;
    morphHTML?(target: Element, html: string): void;
    /** 请求进度（首次加载 request-progress 后可用）。 */
    requestProgress?: Record<string, unknown>;
    /** 按需加载图标库。 */
    ensureIcons?(): Promise<WBControlIconsApi | undefined>;
    /** 图标库是否就绪。 */
    iconsReady?(): boolean;
    /** 图标库加载状态（只读 getter）。 */
    readonly iconsState?: number;
    /** 本地文件只读选择与独立入库均由媒体控件提供。 */
    localFileInput?: (accept: string) => HTMLInputElement;
    uploadMedia?: (file: File, categoryId?: string) => Promise<WBMediaItem>;
    /** 打开媒体选择器（单选）。 */
    openMediaPicker?: (onPick: WBMediaPickHandler, opts?: WBMediaPickerOptions) => void;
    /** 打开媒体选择器（多选）。 */
    openMediaPickerMulti?: (onPick: WBMediaPickMultiHandler, opts?: WBMediaPickerOptions) => void;
    /** 关闭抽屉。 */
    closeDrawer?: (opts?: { immediate?: boolean }) => void;
    /** 商品标签命中列表。 */
    productTagHits?: WBProductTagHitsApi;
    /** AI 模型目录行编辑。 */
    aiModels?: WBAiModelsApi;
    /** 趋势图。 */
    aiTrend?: WBAiTrendApi;
    /** 微图表集合。 */
    charts?: WBChartsApi;
    /** AI / 任务 SSE 结构化执行时间线。 */
    sseTimeline?: WBSseTimelineApi;
}

/** SSE 结构化时间线事件帧。 */
interface WBSseTimelineFrame {
    type?: string;
    id?: string;
    stepId?: string;
    title?: string;
    status?: string;
    meta?: string;
    name?: string;
    summary?: string;
    detail?: string;
    text?: string;
    message?: string;
    open?: boolean;
}

/** SSE 结构化时间线对外接口。 */
interface WBSseTimelineApi {
    apply(host: HTMLElement, frame: WBSseTimelineFrame): void;
    connect(host: HTMLElement): void;
    stop(host: HTMLElement): void;
    reset(host: HTMLElement): void;
}

/** 控件树脚本拿到的宿主：Window 的 DOM 能力 + 本树（或别的资产）自举的全局。 */
interface WBUIGlobalHost {
    interactionDebug?: {
        begin(method: string): (stage: string, status?: number, requestID?: string | null, reason?: string) => void;
        records(): readonly object[];
        clear(): void;
    };
    /** window.confirm：控件在没有基座确认框时退回浏览器的原生实现。 */
    confirm?(message: string): boolean;
    /** 公共控件基座。另一支是编辑器宿主已声明的窄形状，读取时收窄成本树完整形状。 */
    WBUI?: WBUIRuntime | WBUIGlobal;
    /** 图标库（/static/js/icons.js 按需注册）。另一支是编辑器宿主的窄声明。 */
    WPIcons?: WBControlIconsApi | WBMinimalIconsApi;
    /** 站点预览事实（site-preview.js 注册）。 */
    WPSitePreview?: WBSitePreviewApi;
    /** 隔离画布由编辑器宿主代读当前工程的商品预览。 */
    WBPreviewCatalog?: (query: string) => Promise<unknown>;
    /** 访客会话。 */
    WPSiteSession?: WBSiteSessionApi | null;
    /** 站点数据视图基座（site-data.js 注册）。 */
    WPSiteData?: WBSiteDataApi;
    /** 站点动作执行器（site-actions.js 注册）。 */
    WPSiteActions?: WBSiteActionsApi;
    /** 商品显示转换（product-display.js 注册）。 */
    WBProductDisplay?: WBProductDisplayApi;
    /** 行内悬浮明细卡（hovercard.js 注册）。 */
    WBHover?: WBHoverApi;
    /** 文档。 */
    document: Document;
    /** 窗口位置。 */
    location: Location;
    /** 历史记录。 */
    history: History;
    /** MutationObserver 构造器。 */
    MutationObserver: typeof MutationObserver;
    /** 老 WebKit 的 MutationObserver 别名。 */
    WebKitMutationObserver?: typeof MutationObserver;
    /** 定时器。 */
    setTimeout(handler: TimerHandler, timeout?: number): number;
    /** 清除定时器。 */
    clearTimeout(id?: number): void;
    /** 动画帧调度。 */
    requestAnimationFrame?(callback: FrameRequestCallback): number;
    /** 取消动画帧调度。 */
    cancelAnimationFrame?(handle: number): void;
    /** 高精度时间源。 */
    performance?: {
        now(): number;
    };
    /** 计算样式。 */
    getComputedStyle(el: Element): CSSStyleDeclaration;
    /** 媒体查询。 */
    matchMedia?(query: string): MediaQueryList;
    /** CSS 特性检测对象。 */
    CSS?: {
        supports?(property: string, value?: string): boolean;
    };
    /** 尺寸观察器。 */
    ResizeObserver?: typeof ResizeObserver;
    /** fetch。 */
    fetch(input: RequestInfo | URL, init?: RequestInit): Promise<Response>;
    /** 会话存储。 */
    sessionStorage: Storage;
    /** 本地存储。 */
    localStorage: Storage;
    /** 解析器。 */
    DOMParser: typeof DOMParser;
    /** 新开窗口。 */
    open(url?: string, target?: string, features?: string): Window | null;
    /** 视口宽度。 */
    innerWidth: number;
    /** 视口高度。 */
    innerHeight: number;
    /** 导航器。 */
    navigator: Navigator;
    /** 注册窗口级事件。 */
    addEventListener(type: string, listener: EventListenerOrEventListenerObject, options?: boolean | AddEventListenerOptions): void;
    /** 移除窗口级事件。 */
    removeEventListener(type: string, listener: EventListenerOrEventListenerObject, options?: boolean | EventListenerOptions): void;
}
