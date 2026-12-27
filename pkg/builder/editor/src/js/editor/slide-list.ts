// editor/slide-list.js — 轮播「屏列表」的纯逻辑（无 DOM、无 window 依赖）。
//
// 屏就是 node.children：slider.html 用 `range i, child := .Children` 把每个子节点
// 渲染成一个 .sky-slide，所以面板不需要新的「屏数组」字段 —— 读写都落在 children 上。
//
// 抽成纯函数与 canvas-field.ts 同一个理由：面板里跑的是 TS，用例跑同一份代码，
// 不在 Go 侧重写一遍判据（两边分叉时测试全绿，用户点开还是错的）。

import { wbText } from './i18n.js';
import type { ComponentNode } from './contracts.ts';

/** 一屏在面板里的展示数据。 */
export interface SlideRow {
    /** 序号，1 起（删除/新增后按当前顺序重排）。 */
    index: number;
    /** 行标题：屏内第一个节点的作者命名或组件显示名；没有内容时「空屏」。 */
    label: string;
    /** 点这一行要在画布选中的节点 id。空屏选中屏容器本身。 */
    targetId: string;
    /** 该屏没有可显示的内容。 */
    empty: boolean;
    /** 该屏子组件数量：面板在行尾用「+N」提示还有几个组件（0 = 空屏）。 */
    count: number;
}

/**
 * slideContentOf 一屏的「内容节点」。
 *
 * - 容器（core.container）的第一个子节点是内容；没有子节点就是空屏 —— 空屏是合法
 *   文档形状（ValidateChildren 只管已存在的子节点，slider.html 渲染空 track 不报错）；
 * - 原子组件（标题 / 图片 / 按钮…）自己就是这一屏的内容，不必再包一层容器；
 * - 节点缺失 → null。
 */
export function slideContentOf(slide: ComponentNode | null | undefined): ComponentNode | null {
    if (!slide) return null;
    var children = slide.children || [];
    if (children.length) { return children[0]; }
    return slide.type === 'core.container' ? null : slide;
}

/**
 * slideRowsOf 生成面板行数据。
 *
 * labelOf 由调用方注入（组件类型 → 显示名）：本模块不认识组件目录，
 * 目录由应用在启动前 configureCatalog 注入，工具不内置任何组件清单。
 */
export function slideRowsOf(
    slides: ComponentNode[] | null | undefined,
    labelOf: (type: string) => string
): SlideRow[] {
    return (slides || []).map(function (slide: ComponentNode, i: number): SlideRow {
        var content = slideContentOf(slide);
        var name = content && typeof content.name === 'string' ? content.name.trim() : '';
        var typeLabel = content ? (labelOf(content.type) || '') : '';
        return {
            index: i + 1,
            label: name || typeLabel || (content ? content.type : wbText('wbSys146', '空屏')),
            targetId: (content ? content.id : (slide && slide.id)) || '',
            empty: !content,
            count: slideCountOf(slide)
        };
    });
}

/**
 * slideCountOf 一屏有几个组件。
 *
 * 容器屏数字节点个数；原子组件自己算一个（一屏就一个标题也是正常写法）；
 * 空容器与缺失都是 0 —— 与 slideContentOf 的「空屏」判据一致。
 */
export function slideCountOf(slide: ComponentNode | null | undefined): number {
    if (!slide) return 0;
    var children = slide.children || [];
    if (children.length) return children.length;
    return slide.type === 'core.container' ? 0 : 1;
}

/** slideContains 该 id 是否落在这一屏里（屏本身或它的任意子孙）。 */
export function slideContains(slide: ComponentNode | null | undefined, id: string): boolean {
    if (!slide || !id) return false;
    if (slide.id === id) return true;
    return (slide.children || []).some(function (child: ComponentNode) { return slideContains(child, id); });
}

/**
 * slideRowIndexOf 选中节点在第几屏（1 起，0 = 不在任何屏里）。
 *
 * 面板用它给行加「当前屏」标记：作者点在第二屏里的某个标题时，
 * 屏列表要指出「你在第 2 屏」，否则 9 屏根本不知道自己站在哪。
 */
export function slideRowIndexOf(slides: ComponentNode[] | null | undefined, id: string): number {
    if (!id) return 0;
    var list = slides || [];
    for (var i = 0; i < list.length; i++) {
        if (slideContains(list[i], id)) return i + 1;
    }
    return 0;
}

/** duplicateInsertIndex 复制出来的那一屏插在原屏之后（Elementor 同一语义）。 */
export function duplicateInsertIndex(index: number): number {
    return index + 1;
}
