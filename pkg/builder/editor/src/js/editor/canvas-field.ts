// editor/canvas-field.ts — 画布字段就地编辑的写回规则（纯逻辑，无 DOM 依赖）。
//
// 画布桥接层双击表格的标题/表头/单元格后发 `wb-edit-field`（字段路径 + 新文本），
// 父窗口在这里把路径落进 node.props。为什么单独一层：
// 1) 组件的校验规则（空表头会被编译拒绝）必须和画布手势保持同一套判据，
//    不能让画布允许清空表头、再让编译期报错；
// 2) 纯函数便于单测，画布方法只负责脏标记与重绘。
import type { ComponentNode } from './contracts.js';

/** 字段文本上限：与表格组件控件声明/validateExtra 对齐（标题 100，表头与单元格 500）。 */
const CAPTION_MAX = 100;
const CELL_MAX = 500;

export interface CanvasFieldResult {
    ok: boolean;
    /** 没写回时的原因（供调用处判断是否要提示/回滚），写成不可翻译的内部标记。 */
    reason?: string;
}

/** 归一：产物里的标题/表头/单元格都是单行文本，换行在渲染时只会变成空格。 */
export function normalizeFieldValue(value: unknown): string {
    return String(value == null ? '' : value).replace(/\s+/g, ' ').trim();
}

function clipped(value: string, max: number): string {
    return value.length > max ? value.slice(0, max) : value;
}

/**
 * applyCanvasField 把画布字段写进节点属性。
 *
 * 字段路径（与组件模板的 data-wb-field 一一对应）：
 * - `caption` → props.caption
 * - `header:<i>` → props.headers[i]
 * - `cell:<r>:<c>` → props.rows[r][c]
 */
export function applyCanvasField(node: ComponentNode | null | undefined, field: string, value: unknown): CanvasFieldResult {
    if (!node) return { ok: false, reason: 'no-node' };
    if (!node.props) return { ok: false, reason: 'no-props' };
    var parts = String(field || '').split(':');
    var kind = parts[0];
    var text = normalizeFieldValue(value);

    if (kind === 'caption') {
        // 清空标题会让 <caption> 从产物里消失，画布上再也点不回来；改标题去左侧内容面板。
        if (text === '') return { ok: false, reason: 'empty-caption' };
        node.props.caption = clipped(text, CAPTION_MAX);
        return { ok: true };
    }

    if (kind === 'header') {
        var headers = Array.isArray(node.props.headers) ? (node.props.headers as unknown[]) : [];
        var hi = Number(parts[1]);
        if (!Number.isInteger(hi) || hi < 0 || hi >= headers.length) return { ok: false, reason: 'out-of-range' };
        // 空表头在编译期会被组件校验拒绝（表头为空即失败），画布不能先放行。
        if (text === '') return { ok: false, reason: 'empty-header' };
        headers[hi] = clipped(text, CELL_MAX);
        node.props.headers = headers;
        return { ok: true };
    }

    if (kind === 'cell') {
        var rows = Array.isArray(node.props.rows) ? (node.props.rows as unknown[][]) : [];
        var ri = Number(parts[1]);
        var ci = Number(parts[2]);
        if (!Number.isInteger(ri) || ri < 0 || ri >= rows.length) return { ok: false, reason: 'out-of-range' };
        var row = Array.isArray(rows[ri]) ? rows[ri] : [];
        if (!Number.isInteger(ci) || ci < 0 || ci >= row.length) return { ok: false, reason: 'out-of-range' };
        // 空格子是合法内容（用户就是要在画布里清空它），不拦。
        row[ci] = clipped(text, CELL_MAX);
        rows[ri] = row;
        node.props.rows = rows;
        return { ok: true };
    }

    return { ok: false, reason: 'unknown-field' };
}
