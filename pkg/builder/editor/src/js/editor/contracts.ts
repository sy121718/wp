// 线上的 JSON 形状由 Go 生成；这里仅定义浏览器可编辑的文档和本地状态。
import type { CanvasMeta, ControlSchema, NodeJSON, PageJSON, BusinessPreset } from './contracts.generated.d.ts';
export type { BlockSummary, BusinessPreset, ControlOption } from './contracts.generated.d.ts';

/** 草稿节点允许缺省子节点及标志；props 的内容随组件类型变化。 */
export type ComponentNode = Omit<Partial<NodeJSON>, 'id' | 'type' | 'props' | 'children'> &
    Pick<NodeJSON, 'id' | 'type'> & { [K in keyof Pick<NodeJSON, 'props' | 'children'>]?:
        K extends 'props' ? Record<string, unknown> | null : ComponentNode[] | null
    };

/** 插入模板不带 id，由编辑器分配后才成为文档节点。 */
export type DraftNode = Pick<ComponentNode, 'type' | 'name'> & {
    props?: Record<string, unknown>;
    children?: DraftNode[];
};

/** 文档只补齐顶层设置和根数组，不丢弃草稿中的扩展数据。 */
type PageSettings = PageJSON['settings'];
export type EditorSettings = Omit<Partial<PageSettings>, 'theme'> & Record<string, unknown> & {
    theme?: Partial<NonNullable<PageSettings['theme']>> & Record<string, unknown>;
};
export type EditorDocument = Omit<PageJSON, 'root' | 'settings'> & { root: ComponentNode[]; settings: EditorSettings };

/** 检查器的部分控件由前端就地构造，可以省略 Go 会显式输出的零值。 */
export type Control = Pick<ControlSchema, 'key' | 'kind'> & Partial<ControlSchema>;
export type ComponentSchemas = Partial<Record<string, ControlSchema[] | null>>;

/** 起始模板和块克隆提供本地 AST，与仅提供来源的业务预设分开。 */
export interface LocalPreset {
    id?: string;
    label?: string;
    category?: string;
    thumbnail?: string;
    document: ComponentNode[];
}
export type EditorPreset = LocalPreset | BusinessPreset;

/** 编辑器内的元数据允许数据岛未装配；线上必填性以 CanvasMeta 为准。 */
export type EditorMeta = Pick<CanvasMeta, 'pageId'> & Partial<CanvasMeta>;
