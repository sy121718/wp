// 应用侧（internal/templates 前端树）的全局声明。
//
// 这里只补**本树独有**的全局：公共控件基座（WBUIGlobalHost / WBUIRuntime 等）来自
// pkg/view/ui/src/js/ui/globals.d.ts，编辑器宿主的 Window.WBUI / WPIcons / htmx 来自
// pkg/builder/editor/src/js/editor/globals.d.ts。三处 interface 会合并，同名属性必须完全
// 一致，因此不在本文件重复声明已存在的成员。
//
// 本文件声明的都是「本树脚本自举、别处不认」的符号：
//   · SkyRichEditor —— 富文本扩展命名空间（rich-editor/*）
//   · WBUITemplatesHost —— UI 目录脚本拿到的宿主（在公共宿主上补自举标记）

/** Trix 附件实例（只声明本树读取/调用的成员）。 */
interface RichTrixAttachment {
    /** 读取附件属性。 */
    getAttribute(name: string): string | null;
    /** 从文档中移除该附件。 */
    remove(): void;
    /** 附件来源文件（拖入的真实文件才有）。 */
    file?: unknown;
}

/** Trix 附件构造参数。 */
interface RichTrixAttachmentOptions {
    /** 附件 MIME 类型。 */
    contentType: string;
    /** 附件内容（这里是 base64 的 JSON）。 */
    content: string;
    /** 附件文件名/显示名。 */
    filename: string;
}

/** Trix 块属性配置。 */
interface RichTrixBlockAttribute {
    tagName?: string;
    terminal?: boolean;
    breakOnReturn?: boolean;
    group?: string | false;
    [key: string]: unknown;
}

/** Trix 编辑器控制器（Trix.EditorController 的窄形状）。 */
interface RichTrixEditorController {
    insertHTML(html: string): void;
    insertAttachment(attachment: RichTrixAttachment): void;
    activateAttribute(name: string): void;
    deactivateAttribute(name: string): void;
    attributeIsActive(name: string): boolean;
    getSelectedRange(): [number, number];
    setSelectedRange(range: [number, number]): void;
    loadHTML(html: string): void;
    getDocument(): { toString(): string };
}

/** Trix 运行时（在编辑器宿主窄声明之上补附件与配置）。 */
interface RichTrixApi extends TrixGlobal {
    Attachment: new (options: RichTrixAttachmentOptions) => RichTrixAttachment;
    config: {
        blockAttributes: Record<string, RichTrixBlockAttribute>;
        toolbar: { getDefaultHTML?: string | (() => string) };
        [key: string]: unknown;
    };
}

/** `trix-editor` 元素（Trix 运行时补充的成员）。 */
interface RichTrixEditorElement extends HTMLElement {
    editor?: RichTrixEditorController;
    inputElement?: HTMLInputElement;
    toolbarElement?: HTMLElement;
    /** 本树装载流程的幂等标记。 */
    __sreHydrated?: boolean;
    /** 本树认领流程的幂等标记。 */
    __sreAdopted?: boolean;
}

/** 富文本扩展的 MIME 常量表。 */
interface RichEditorMime {
    TABLE: string;
    ACCORDION: string;
    RULE: string;
}

/** 附件 payload（base64 解码后的 JSON 对象）。 */
interface RichEditorPayload {
    type?: string;
    title?: string;
    body?: string;
    rows?: string[][];
    cols?: number;
    header?: boolean;
    [key: string]: unknown;
}

/** 对话框字段配置。 */
interface RichDialogField {
    name: string;
    label: string;
    type?: string;
    value?: string | number | null;
    min?: number | null;
    max?: number | null;
    rows?: number;
    placeholder?: string;
}

/** 对话框字段读取结果。 */
type RichDialogValues = Record<string, string | number>;

/** 对话框辅助按钮。 */
interface RichDialogExtra {
    label: string;
    onClick(values: RichDialogValues, api: { set(name: string, value: string | number): void }): void;
}

/** 对话框打开参数。 */
interface RichDialogOptions {
    title: string;
    fields?: RichDialogField[];
    extra?: RichDialogExtra[];
    submitLabel?: string;
    cancelLabel?: string;
    onSubmit?(values: RichDialogValues): void;
}

/** 对话框对外接口。 */
interface RichDialogApi {
    open(options: RichDialogOptions): HTMLDialogElement;
}

/** 富文本公共工具。 */
interface RichEditorUtilApi {
    hasRichMarkup(src: unknown): boolean;
    escapeHTML(src: unknown): string;
    plainTextToHTML(src: unknown): string;
    safeEditorHTML(src: unknown): string;
    encodePayload(obj: unknown): string;
    decodePayload(text: unknown): RichEditorPayload | null;
    toPlainText(html: unknown): string;
    focusEnd(el: HTMLElement | null): void;
}

/** 表格扩展。 */
interface RichTableApi {
    mime: string;
    insert(editor: RichTrixEditorController): void;
    edit(editor: RichTrixEditorController, range: [number, number], payload: RichEditorPayload | null): void;
    hydrate(tableEl: HTMLTableElement): HTMLElement | null;
    toDocumentHTML(payload: RichEditorPayload | null): string | null;
}

/** 折叠块扩展。 */
interface RichAccordionApi {
    mime: string;
    insert(editor: RichTrixEditorController): void;
    edit(editor: RichTrixEditorController, range: [number, number], payload: RichEditorPayload | null): void;
    hydrate(detailsEl: HTMLDetailsElement): HTMLElement | null;
    toDocumentHTML(payload: RichEditorPayload | null): string | null;
}

/** 水平线扩展。 */
interface RichRuleApi {
    mime: string;
    insert(editor: RichTrixEditorController): boolean;
    hydrate(node: Element): HTMLElement;
    toDocumentHTML(payload: RichEditorPayload | null): string | null;
    label: string;
}

/** 图片扩展。 */
interface RichImageApi {
    insert(editor: RichTrixEditorController): void;
}

/** 附件扩展。 */
interface RichAttachmentApi {
    insert(editor: RichTrixEditorController): void;
}

/** 块级格式配置项。 */
interface RichBlockLevel {
    name: string;
    tag: string;
    label: string;
}

/** 块级格式扩展。 */
interface RichBlocksApi {
    LEVELS: RichBlockLevel[];
    ATTRS: string[];
    switchBlock(editor: RichTrixEditorController | undefined, name: string | null): void;
    currentBlock(editor: RichTrixEditorController | undefined): string;
}

/** 工具条扩展。 */
interface RichToolbarApi {
    html(): string;
    bindEvents(): void;
    sync(editorEl: RichTrixEditorElement): void;
}

/** 富文本扩展命名空间（window.SkyRichEditor）。
 *
 * 各成员由对应扩展模块按序加载后安装；模块内部先判自己的挂载点再早退，
 * 因此声明为可选，读取处按加载顺序保证的非空来收窄。
 */
interface SkyRichEditor {
    MIME?: RichEditorMime;
    util?: RichEditorUtilApi;
    dialog?: RichDialogApi;
    blocks?: RichBlocksApi;
    toolbar?: RichToolbarApi;
    table?: RichTableApi;
    accordion?: RichAccordionApi;
    rule?: RichRuleApi;
    image?: RichImageApi;
    attachment?: RichAttachmentApi;
    /** 扩展入口的启动状态。 */
    __booting?: boolean;
    __booted?: boolean;
    __toolbarBound?: boolean;
    blockLevelInstalled?: boolean;
    ruleInstalled?: boolean;
    boot?(): void;
    rescan?(): void;
}

/** UI 目录脚本的宿主：公共宿主 + 本树脚本的自举标记。 */
interface WBUITemplatesHost extends WBUIGlobalHost {
    /** Web Crypto（访客请求号与幂等键的来源）。 */
    crypto: Crypto;
    /** 站点购物车脚本的自举标记。 */
    __wpSiteCommerceReady?: boolean;
    /** 站点订单脚本的自举标记。 */
    WPSiteOrdersReady?: boolean;
    /** 站点账号脚本的自举标记。 */
    __wpSiteUserReady?: boolean;
}

interface Window {
    /** 富文本扩展命名空间。 */
    SkyRichEditor?: SkyRichEditor;
    /** 媒体库页初始化失败的堆栈（诊断用，失败时写入）。 */
    __mediaInitError?: string;
    /** 流量归因采集配置（服务端构建期内联）。 */
    __skyTrack?: SkyTrackConfig;
}

/* ===== 公共控件基座 ===== */

/**
 * 裸全局名 WBUI（本树脚本以 `window.WBUI && WBUI.toast` 形态使用）。
 *
 * 形状直接复用 pkg/view/ui 已声明的 WBUIRuntime：基座由 ui/index.js 在更早的
 * 脚本里建立，本树脚本按 `<script src>` 顺序总是拿到同一个对象。
 */
declare var WBUI: WBUIRuntime;

/* ===== 媒体库（media-lib.js 注册的 window.MediaLib 完整形状） ===== */

/** 媒体分类树节点（后端 category/tree 返回行）。id 为数字，其余字段按需读取。 */
interface MediaCategoryNode {
    id: number;
    name?: string;
    category_name?: string;
    parent_id?: number;
    children?: MediaCategoryNode[];
    [key: string]: unknown;
}

/** 附件变体状态行。 */
interface MediaVariant {
    variant_type?: string;
    status?: string;
    width?: number;
    height?: number;
    file_size?: number;
    [key: string]: unknown;
}

/** 媒体附件行（list / detail 接口的 data 项）。 */
interface MediaAttachment {
    id: number;
    file_name?: string;
    mime_type?: string;
    file_type?: string;
    file_size?: number;
    create_time?: string;
    category_id?: number;
    parent_id?: number;
    url?: string;
    extra_info?: string;
    storage_type?: string;
    variants?: MediaVariant[];
    [key: string]: unknown;
}

/** ExtraInfo JSON 解析结果。 */
interface MediaExtraInfo {
    alt: string;
    title: string;
    description: string;
}

/** 媒体接口统一响应回执（只读本树关心的字段）。 */
interface MediaApiEnvelope {
    code?: number;
    message?: string;
    data?: unknown;
}

/** 带业务码的请求错误。 */
interface MediaApiError extends Error {
    code?: number;
}

/** 分类树递归渲染选项（全部可选，由调用方按需传）。 */
interface MediaTreeRenderOptions {
    /** 当前选中分类 id。 */
    selectedId?: number;
    /** 分类折叠状态（id 字符串 → 是否折叠）。 */
    collapsed?: Record<string, boolean>;
    /** 各分类附件数（id 字符串 → 数量）。 */
    counts?: Record<string, number>;
    /** 是否显示管理操作（新建子分类 / 改名 / 删除）。 */
    manage?: boolean;
    onToggle?(id: number, caret: HTMLButtonElement): void;
    onSelect?(id: number, name: string): void;
    onAdd?(parentId: number): void;
    onEdit?(node: MediaCategoryNode): void;
    onDelete?(node: MediaCategoryNode): void;
}

/** 列表加载参数。 */
interface MediaListOptions {
    page?: number;
    limit?: number;
    type?: string;
    categoryId?: number;
    search?: string;
}

/** 列表加载结果。 */
interface MediaListResult {
    list?: MediaAttachment[];
    total?: number;
}

/** 统一请求参数。 */
interface MediaApiOptions {
    method?: string;
    body?: unknown;
}

/** 媒体库公共接口（window.MediaLib）。 */
interface MediaLibApi {
    /** 递归渲染分类树。 */
    renderTree(container: HTMLElement | HTMLUListElement, tree: MediaCategoryNode[], opts?: MediaTreeRenderOptions): void;
    /** 按名称过滤分类树（命中或后代命中保留整条链路）。 */
    filterTree(nodes: MediaCategoryNode[], keyword: string): MediaCategoryNode[];
    /** 加载附件分页。 */
    list(opts: MediaListOptions): Promise<MediaListResult>;
    /** 类型中文标签。 */
    typeLabel(fileType: string): string;
    /** 人类可读大小。 */
    formatSize(bytes: number | null | undefined): string;
    /** 时间字符串 → 展示形态。 */
    formatTime(s: string | null | undefined): string;
    /** 是否图片类。 */
    isImage(mime: string | null | undefined, type: string | null | undefined): boolean;
    /** 缩略图 URL（非图片返回 null）。 */
    thumbUrl(item: MediaAttachment | null | undefined): string | null;
    /** 统一 /api/media/* 请求（返回 data 或抛错）。 */
    api<T = unknown>(path: string, opts?: MediaApiOptions): Promise<T>;
    /** CSRF token（meta 优先，兜底 sessionStorage）。 */
    csrfToken(): string;
    /** 给写请求附 X-CSRF-Token 头。 */
    apiHeaders(extra?: Record<string, string>): Record<string, string>;
    /** 解析 ExtraInfo JSON。 */
    parseExtra(item: MediaAttachment): MediaExtraInfo;
}

/* ===== 构建产物客户端增强（enhance.js 运行时由组件脚本注入的全局函数） ===== */

/** 计数器增强（pkg/builder/components/counter/enhance）。 */
declare function initCounters(): void;
/** 轮播增强（pkg/builder/components/slider/enhance）。 */
declare function initSliders(): void;
/** 图集轮播增强（pkg/builder/components/gallery/enhance-carousel）。 */
declare function initCarousels(): void;
/** 倒计时增强（pkg/builder/components/countdown/enhance）。 */
declare function initCountdowns(): void;
/** 灯箱增强（pkg/builder/components/gallery/enhance-lightbox）。 */
declare function initLightboxes(): void;
/** 卡片堆叠增强（internal/builder/extensions/cardstack/enhance-drag）。 */
declare function initCardStacks(): void;
/** 卡片牌组增强（internal/builder/extensions/cardstack/enhance-deck）。 */
declare function initCardDecks(): void;
/** 滑动堆叠增强（internal/builder/extensions/cardstack/enhance-slide）。 */
declare function initSlideStacks(): void;

/* ===== 流量归因采集（track.js） ===== */

/** 广告点击 id 的归类规则（只有点击 id、没有 utm 时使用）。 */
interface SkyTrackClickSpec {
    key: string;
    platform: string;
    medium: string;
    campaign: string;
}

/** 广告点击 id 命中（含点击值）。 */
interface SkyTrackClick extends SkyTrackClickSpec {
    value: string;
}

/** 一次来源判定结果（detect 的返回；null 表示站内跳转）。 */
interface SkyTrackTouch {
    /** 来源类型：utm / organic / referral / typein / paid。 */
    t: string;
    s: string;
    m: string;
    c?: string;
    n?: string;
    k?: string;
    i?: string;
    r?: string;
    click?: SkyTrackClick | null;
}

/** 采集配置（服务端构建期内联到 window.__skyTrack）。 */
interface SkyTrackConfig {
    projectId?: string;
    lang?: string;
}
