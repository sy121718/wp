// 用同一套规则解读和写入网格。无论入口是面板、右键还是拖线，每个设备只保留一种栏宽来源。
import type { ComponentNode } from './contracts.ts';
import type { Device } from './instance.ts';
import { wbText } from './i18n.js';

type Responsive<T> = Partial<Record<Device, T>>;
export interface GridSettings {
    columns?: Responsive<number>;
    preset?: Responsive<string>;
    tracks?: Responsive<string>;
    columnGap?: Responsive<string>;
    rowGap?: Responsive<string>;
    split?: 'manual' | 'auto';
}

export function gridOf(node: ComponentNode | null | undefined): GridSettings | undefined {
    const layout = node?.props?.layout as {engine?: string, grid?: GridSettings} | undefined;
    return node?.type === 'core.container' && layout?.engine === 'grid' ? layout.grid : undefined;
}

export function layoutLabels() {
    return {
        split: wbText('wbLaySplit', '分栏'), full: wbText('wbLayFull', '整栏'), two: wbText('wbLayTwo', '两栏'),
        three: wbText('wbLayThree', '三栏'), four: wbText('wbLayFour', '四栏'), left: wbText('wbLayLeft', '左宽'),
        right: wbText('wbLayRight', '右宽'), center: wbText('wbLayCenter', '中间宽'), auto: wbText('wbLayAuto', '自适应'),
        addLeft: wbText('wbLayAddLeft', '左侧加栏'), addRight: wbText('wbLayAddRight', '右侧加栏'),
        merge: wbText('wbLayMerge', '合并相邻栏'), even: wbText('wbLayEven', '等分栏宽'),
        resize: wbText('wbLayResize', '拖动调宽，双击等分'), group: wbText('wbLayGroup', '组合为容器'),
        row: wbText('wbLayRow', '横排'), stack: wbText('wbLayStack', '竖排'), batch: wbText('wbLayBatch', '排列所选'),
        card: wbText('wbLayCard', '编辑卡片'), style: wbText('wbLayStyle', '样式'), motion: wbText('wbLayMotion', '动效'),
        copyMotion: wbText('wbLayCopyMotion','复制动效'), copyStyle: wbText('wbLayCopyStyle', '复制样式'), pasteStyle: wbText('wbLayPasteStyle', '粘贴样式'),
        size: wbText('wbLaySize', '尺寸'), select: wbText('wbLaySelect', '选择'), parent: wbText('wbLayParent', '选择父级'),
        inside: wbText('wbLayInside', '选择子项'), fit: wbText('wbLayFit', '适应内容'), wide: wbText('wbLayWide', '适应全宽'),
        arrange: wbText('wbLayArrange', '排列'), wrap: wbText('wbLayWrap', '包裹为容器'), sort: wbText('wbLaySort', '按视觉排序'),
        mode: wbText('wbLayMode', '切换自由 / 排序'), unit: wbText('wbLayUnit', '切换宽度单位'),
        ratio: wbText('wbLayRatio', '锁定缩放比例'), inherit: wbText('wbLayInherit', '继承当前端几何'),
        align: wbText('wbLayAlign', '对齐'), start: wbText('wbLayStart', '靠左'), middle: wbText('wbLayMiddle', '居中'),
        end: wbText('wbLayEnd', '靠右'), copy: wbText('wbLayCopy', '创建副本'), groupX: wbText('wbLayDistX', '水平等距'),
        groupY: wbText('wbLayDistY', '垂直等距'), lock: wbText('wbLayLock', '锁定'), hide: wbText('wbLayHide', '隐藏'),
        spacing: wbText('wbLaySpacing','间距'), padding: wbText('wbLayPadding','内距'),
        gap: wbText('wbLayGap','间距'), gapX: wbText('wbLayGapX','栏距'), gapY: wbText('wbLayGapY','行距'),
        more: wbText('wbLayActions','更多'), adjust: wbText('wbLayAdjust','左右拖动或用方向键调整'),
        edit: wbText('wbGeo045','编辑'), editTitle: wbText('wbGeo046','编辑组件内容'),
        moving: wbText('wbGeo028','拖动移动组件'), free: wbText('wbGeo031','自由'), order: wbText('wbGeo033','排序'),
        tools: wbText('wbLayTools', '编辑'), columns: wbText('wbLayCols', '栏数'), inset: wbText('wbLayInset', '插入此栏'),
    };
}
export type LayoutLabels = ReturnType<typeof layoutLabels>;

export function patterns(labels: LayoutLabels): [string, string, number[]][] {
    return [
        ['1', labels.full, [1]], ['2', labels.two, [1,1]], ['3', labels.three, [1,1,1]], ['4', labels.four, [1,1,1,1]],
        ['2-1', labels.left, [2,1]], ['1-2', labels.right, [1,2]], ['1-2-1', labels.center, [1,2,1]], ['auto-fit',labels.auto,[1,1,1]],
    ];
}

export function gridPicker(labels: LayoutLabels, selected: string, choose: (code: string) => void, preview?: (value: string) => void) {
    const picker = document.createElement('div');
    picker.className = 'wb-grid-picker';
    picker.setAttribute('role','group');
    picker.setAttribute('aria-label', labels.split);
    for (const [code,label,tracks] of patterns(labels)) {
        const button = document.createElement('button');
        button.type = 'button';
        button.dataset.wbSplit = code;
        button.setAttribute('aria-pressed', String(code===selected));
        const icon = document.createElement('span');
        icon.setAttribute('aria-hidden','true');
        tracks.forEach(size => {
            const cell = document.createElement('i');
            cell.style.flex = String(size);
            icon.appendChild(cell);
        });
        button.append(icon, label);
        button.onclick = () => choose(code);
        if (preview) {
            button.onpointerenter = e => { if (e.pointerType === 'mouse') preview(code); };
            button.onpointerleave = () => preview('');
            button.onfocus = () => preview(code);
            button.onblur = () => preview('');
        }
        picker.appendChild(button);
    }
    return picker;
}

const presets: Record<string, number> = {
    '1.5-1':2, '1-1.5':2, '2-1':2, '1-2':2, '1-2-1':3, 'sidebar-left':2, 'sidebar-right':2, 'header-3col':3, 'auto-fit':0,
};
export function gridChoice(grid: GridSettings, device: Device): string {
    return grid.tracks?.[device] ? 'tracks' : grid.preset?.[device] || String(grid.columns?.[device] || '');
}
export function gridCount(grid: GridSettings, device: Device): number {
    const choice = gridChoice(grid, device);
    if (!choice && device !== 'desktop') {
        if (device === 'mobile' && (grid.tracks?.desktop || grid.preset?.desktop || grid.tracks?.tablet || grid.preset?.tablet)) return 1;
        return gridCount(grid, device === 'mobile' ? 'tablet' : 'desktop');
    }
    if (choice === 'tracks') return grid.tracks![device]!.trim().replace(/,\s+/g, ',').split(/\s+/).length;
    return Object.hasOwn(presets, choice) ? presets[choice] : Number(choice);
}

export function setGridChoice(grid: GridSettings, device: Device, code: string, tracks?: string): boolean {
    if (tracks !== undefined) {
        if (!tracks || tracks.length>240) return false;
        const tokens = tracks.trim().replace(/,\s+/g, ',').split(/\s+/);
        if (tokens.length < 2 || tokens.length > 12 || tokens.some(s=>{
            const match=/^minmax\(0,(\d+(?:\.\d+)?)fr\)$/.exec(s);
            return !match || !(Number(match[1])>0 && Number.isFinite(Number(match[1])));
        })) return false;
    } else if (code === '' ? device==='desktop' : !/^(?:[1-9]|1[0-2])$/.test(code) && !Object.hasOwn(presets, code)) return false;
    for (const key of ['preset','columns','tracks'] as const) {
        const values = grid[key];
        if (!values) continue;
        delete values[device];
        if (!Object.keys(values).length) delete grid[key];
    }
    if (tracks) (grid.tracks ??= {})[device] = tracks;
    else if (Object.hasOwn(presets,code)) (grid.preset ??= {})[device] = code;
    else if (code) (grid.columns ??= {})[device] = Number(code);
    return true;
}
