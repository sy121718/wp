// 编辑器与 Go 之间的数据契约：浏览器读到的 JSON 形状。
//
// 这些类型的真源在 Go，本文件是它的 TS 镜像：
//
//   ComponentNode   ← pkg/builder/core/component.go
//   Control/Option  ← pkg/builder/core/controls.go 的 SchemaJSON
//   EditTarget      ← internal/module/workbench/dto/canvas_resp.go
//   EditorMeta      ← internal/module/workbench/inbound/http/canvas_handle.go 的 metaJSON
//
// 镜像与真源的一致性由 internal/module/workbench/inbound/http/editor_contract_shape_test.go
// 守着：那边用真实 Go 值跑一遍 jsonx 编码，把输出的键集合与本文件的字段逐个对账。
// 只改一边会让那个测试变红 —— 这正是本文件存在的意义。
//
// 约定：
//   - 字段可缺省就用 `?`，不要用 `| undefined` 的联合表达「可选」；
//   - 数字只在 Go 侧确实是数字时才是 number（UUID 等标识一律 string）；
//   - props 是 json.RawMessage，内容随组件类型变化，用 Record<string, unknown> 收窄。

/**
 * 组件节点。props 的具体形状由 type 决定，读之前必须先按 type 收窄。
 *
 * 名字带 Component 前缀是为了不与 DOM 的全局 `Node` 冲突 —— 编辑器里两者都用，
 * 后者是真实的 DOM 节点类型（WeakSet<Node>、事件回调参数），混用会互相遮蔽。
 */
export interface ComponentNode {
    id: string;
    type: string;
    props: Record<string, unknown>;
    children: ComponentNode[];
    actions?: Record<string, ActionTarget>;
    name?: string;
    hidden?: boolean;
    locked?: boolean;
}

/**
 * 草稿节点：组件默认内容、组合区块里声明的那种子树。
 *
 * 只给 type/name/props/children —— id 由插入时分配，所以草稿里不写。
 * 与 ComponentNode 分开是必要的：如果让 DraftNode 带 id，每个默认内容都要造
 * 一个假 id，插入后再覆盖；如果不让 ComponentNode 带 id，节点树就失去主键。
 */
export interface DraftNode {
    type: string;
    name?: string;
    props?: Record<string, unknown>;
    children?: DraftNode[];
}

/** 节点动作目标：链接到另一份页面/展示产物。 */
export interface ActionTarget {
    kind: string;
    /** kind=page 时的目标页面 ID。 */
    pageId?: string;
    /** kind=presentation 时的展示实例 ID。 */
    instanceId?: string;
}

/** 页面文档：编辑器打开、保存、预览的顶层结构。 */
export interface EditorDocument {
    root: ComponentNode[];
    settings: Record<string, unknown>;
}

/** 检查器控件的一个选项。 */
export interface ControlOption {
    value: string;
    label?: string;
}

/**
 * 检查器控件声明。
 *
 * kind 决定用哪种输入形态渲染（text/number/select/color/repeater…），
 * 取值由 Go 的 ControlKind 决定；这里用 string 收窄不划算 —— 新增 kind 时
 * 每个 switch 都会因为缺分支而报错，那才是想要的提示。
 */
export interface Control {
    key: string;
    kind: string;
    label?: string;
    section?: string;
    default?: string;
    min?: number;
    max?: number;
    step?: number;
    maxLen?: number;
    unit?: string;
    options?: ControlOption[];
    hidden?: boolean;
}

/** 一个组件类型的控件表：分组名 → 该组控件。 */
export type ComponentSchema = Record<string, Control[]>;

/** 全量组件控件表：组件 type → 控件表。 */
export type ComponentSchemas = Record<string, ComponentSchema>;

/** 保存端点。 */
export interface TargetEndpoint {
    path: string;
}

/**
 * 保存请求体的字段映射。
 *
 * 宿主按这份描述组装请求体，因此它同时是「浏览器侧字段名」的唯一来源 ——
 * 改这里必须同步改 Go 的请求 DTO 的 json tag，反之亦然。
 */
export interface TargetSaveBody {
    idKey: string;
    documentKey: string;
    versionKey?: string;
    pathKey?: string;
    extras?: Record<string, string>;
}

/** 编辑目标声明的可用操作。 */
export interface TargetCapabilities {
    publish: boolean;
    build: boolean;
    rollback: boolean;
    history: boolean;
    url: boolean;
}

/** 编辑目标：四种宿主（页面/区块/模板/实例）各一份。 */
export interface EditTarget {
    type: string;
    save: TargetEndpoint;
    saveBody: TargetSaveBody;
    caps: TargetCapabilities;
}

/** 工程可引用的全局块摘要。 */
export interface BlockSummary {
    id: string;
    name: string;
    kind?: string;
    category?: string;
    reuseMode?: string;
    projectId?: string;
    /** 由业务预设创建的块会带上来源标识，用于「引用已有区块」的筛选。 */
    presetKey?: string;
    presetVersion?: number;
}

/** 业务预设：应用注册的组合内容。 */
export interface BusinessPreset {
    presetKey?: string;
    presetVersion?: number;
    id?: string;
    label: string;
    category?: string;
    description?: string;
    kind?: string;
    document?: ComponentNode[];
}

/** 主题设置里编辑器会读的那几项。其余字段编辑器不消费，故不声明。 */
export interface ThemeSettings {
    colors?: { primary?: string };
    [key: string]: unknown;
}

/**
 * 工作台注入的元数据（#wb-meta 数据岛）。
 *
 * 只声明编辑器真正读取的字段。数据岛里有更多键（业务面板用），
 * 那些由宿主或扩展面板自己收窄，不在这里一次性展开。
 */
export interface EditorMeta {
    pageId: string;
    version: number;
    projectId?: string;
    draftPath?: string;

    /** 媒体库基址：相对媒体键按它补全。 */
    mediaBaseUrl?: string;

    /** 保存/发布/预览的目标描述；缺省表示页面宿主。 */
    target?: EditTarget;

    /** 宿主类别：page / block / template / instance。部分分支按它选端点。 */
    saveBase?: string;

    blocks?: BlockSummary[];
    presets?: BusinessPreset[];
    businessPresets?: BusinessPreset[];
    componentActions?: unknown;

    themeId?: string;
    themeSettings?: ThemeSettings;

    /** 区块宿主的块名，保存时作为 extras 的 name 字段。 */
    blockName?: string;

    /** 区块宿主的返回地址：保存成功后跳回。 */
    returnUrl?: string;

    /** 实例宿主的实体定位。 */
    entityType?: string;
    entityId?: string;
    instanceMode?: boolean;
    renderMode?: string;
}
