// 由 Go 生成物的形状派生：请勿手改。
//
// 真源是 `go run ./cmd/workbench-contracts` 产出的 generated-contracts.js；
// 这里只声明它的类型形状，供编辑器应用侧在编译期收窄。
//
// 为什么手写成 .d.ts 而不是从 JS 推断：生成物在 /static 里（embed 资产），
// 不在 TS 源码树内；把它 include 进 tsc 会让「生成的 JS」和「作者写的 TS」
// 混在同一个检查面上。声明文件是两者之间干净的边界。

// 组件库条目复用编辑器的目录类型：两边是同一份 Go 契约
// （pkg/builder/core/palette.go 的 PaletteMeta），各写一份会漂移。
import type { PaletteSpecItem } from '../../../../../pkg/builder/editor/src/js/editor/catalog.js';
export type { PaletteSpecItem };

/** 结构型组件的对齐声明（Go 侧 AlignedRepeaterSpec）。 */
export interface AlignedRepeaterSpec {
    type: string;
    alignKey: string;
    field: string;
    noun: string;
    label: string;
    addText: string;
    extra?: Array<{ key: string; label: string }>;
}

export declare const paletteSpec: { items: Record<string, PaletteSpecItem> };
export declare const alignedRepeaters: Record<string, AlignedRepeaterSpec>;
