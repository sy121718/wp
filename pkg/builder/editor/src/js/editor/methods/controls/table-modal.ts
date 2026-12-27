// 宽屏弹窗表格编辑器：复用 structured.ts 同构的 TableProps（headers + rows），
// 通过居中模态框提供宽敞的多列网格编辑、行列增删与列顺序移动，保存统一走 commit。
import { clone } from '../../core.js';
import { commit } from './base.js';
import { wbText, wbFormat } from '../../i18n.js';
import type { ControlContext } from './base.ts';

/** 与 structured.ts 中 tablePanel 保持完全一致的表格 props 结构。 */
export interface TableModalProps {
    headers?: string[];
    rows?: string[][];
    [key: string]: unknown;
}

/** 宽屏表格弹窗附加回调。 */
export interface TableModalOptions {
    onSaved?: () => void;
}

const MAX_TABLE_COLS = 20;
const MAX_TABLE_ROWS = 200;
const MAX_CELL_LEN = 500;
const MODAL_ID = 'wb-table-modal';

function computeColumns(headers: string[], rows: string[][]): number {
    return Math.max(headers.length, ...rows.map(row => row.length), 0);
}

function normalizeDraft(raw: TableModalProps): { hasHeaders: boolean; headers: string[]; rows: string[][] } {
    const srcHeaders = Array.isArray(raw.headers) ? raw.headers.map(v => String(v ?? '')) : [];
    const srcRows = Array.isArray(raw.rows)
        ? raw.rows.map(row => (Array.isArray(row) ? row.map(v => String(v ?? '')) : []))
        : [];
    let cols = computeColumns(srcHeaders, srcRows);
    if (cols === 0) {
        cols = 2;
    }
    cols = Math.min(cols, MAX_TABLE_COLS);
    const hasHeaders = srcHeaders.length > 0 || srcRows.length === 0;
    const headers: string[] = [];
    if (hasHeaders) {
        for (let c = 0; c < cols; c++) {
            const val = (srcHeaders[c] || '').slice(0, MAX_CELL_LEN);
            headers.push(val || wbFormat(wbText('wbIns211', '列{num}'), { num: c + 1 }));
        }
    }
    const rows = srcRows.slice(0, MAX_TABLE_ROWS).map(row => {
        const next: string[] = [];
        for (let c = 0; c < cols; c++) {
            next.push((row[c] || '').slice(0, MAX_CELL_LEN));
        }
        return next;
    });
    return { hasHeaders, headers, rows };
}

function makeButton(label: string, className: string, onClick: () => void, disabled?: boolean): HTMLButtonElement {
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = className;
    btn.textContent = label;
    btn.disabled = !!disabled;
    btn.addEventListener('click', onClick);
    return btn;
}

/**
 * 打开居中宽屏模态框编辑当前 core.table 节点的表头与单元格网格。
 *
 * 合流时在 structured.ts 的 tablePanel 顶部只需挂载：
 *   action(ctx.panel, '在宽屏弹窗中编辑表格', () => openTableModalEditor(ctx));
 */
export function openTableModalEditor(ctx: ControlContext, options?: TableModalOptions): HTMLDialogElement | null {
    const mountedDoc = ctx.self.doc;
    const foundNode = ctx.self.findNode ? ctx.self.findNode(ctx.node.id) : ctx.node;
    if (!foundNode || foundNode.locked) {
        return null;
    }
    const mountedNode = foundNode;

    const existing = document.getElementById(MODAL_ID);
    if (existing) {
        existing.remove();
    }

    const draft = normalizeDraft((mountedNode.props || {}) as TableModalProps);

    const dialog = document.createElement('dialog');
    dialog.id = MODAL_ID;
    dialog.className = 'wb-modal';
    dialog.setAttribute('aria-label', wbText('wbIns313', '宽屏编辑表格'));
    dialog.style.cssText = 'width:min(92vw, 1080px);max-width:min(92vw, 1080px);max-height:min(88vh, 820px);';

    const inner = document.createElement('div');
    inner.className = 'wb-modal-inner';
    inner.style.cssText = 'max-height:min(88vh, 820px);';

    const head = document.createElement('div');
    head.className = 'wb-modal-head';
    const title = document.createElement('span');
    title.textContent = wbText('wbIns314', '宽屏表格编辑');
    const closeBtn = document.createElement('button');
    closeBtn.type = 'button';
    closeBtn.className = 'wb-modal-x';
    closeBtn.setAttribute('aria-label', wbText('wbIns315', '关闭'));
    closeBtn.textContent = '×';
    head.appendChild(title);
    head.appendChild(closeBtn);

    const body = document.createElement('div');
    body.className = 'wb-modal-body';
    body.style.cssText = 'display:flex;flex-direction:column;gap:12px;flex:1;min-height:0;';

    const toolbar = document.createElement('div');
    toolbar.className = 'wb-structured-actions';
    toolbar.style.cssText = 'align-items:center;justify-content:space-between;margin:0;';

    const leftActions = document.createElement('div');
    leftActions.className = 'wb-structured-actions';
    leftActions.style.margin = '0';

    const hint = document.createElement('p');
    hint.className = 'wb-hint';
    hint.style.margin = '0';
    hint.textContent = wbText('wbIns316', '提示：单元格填 [check] 或 ✓ 可渲染绿色对勾，填 [cross] 或 ✗ 渲染叉号图标。');

    const status = document.createElement('p');
    status.className = 'wb-hint';
    status.setAttribute('role', 'alert');
    status.style.cssText = 'margin:0;color:var(--sky-c-danger,#c0392b);display:none;';

    const scroller = document.createElement('div');
    scroller.className = 'wb-table-editor';
    scroller.style.cssText = 'max-block-size:min(58vh, 520px);flex:1;';

    function setError(msg: string): void {
        status.textContent = msg;
        status.style.display = msg ? 'block' : 'none';
    }

    function currentColCount(): number {
        return computeColumns(draft.headers, draft.rows);
    }

    function addRow(): void {
        const cols = currentColCount() || 1;
        if (draft.rows.length >= MAX_TABLE_ROWS) {
            setError(wbFormat(wbText('wbIns317', '数据行数已达上限（{max} 行）'), { max: MAX_TABLE_ROWS }));
            return;
        }
        setError('');
        if (!currentColCount()) {
            draft.hasHeaders = true;
            draft.headers = [wbFormat(wbText('wbIns211', '列{num}'), { num: 1 })];
        }
        draft.rows.push(Array(cols).fill(''));
        renderGrid();
    }

    function addColumn(): void {
        const cols = currentColCount();
        if (cols >= MAX_TABLE_COLS) {
            setError(wbFormat(wbText('wbIns318', '表格列数已达上限（{max} 列）'), { max: MAX_TABLE_COLS }));
            return;
        }
        setError('');
        const nextIndex = cols + 1;
        if (draft.hasHeaders) {
            draft.headers.push(wbFormat(wbText('wbIns211', '列{num}'), { num: nextIndex }));
        } else if (cols === 0) {
            draft.hasHeaders = true;
            draft.headers = [wbFormat(wbText('wbIns211', '列{num}'), { num: 1 })];
        }
        draft.rows = draft.rows.map(row => row.concat(''));
        renderGrid();
    }

    function removeColumn(col: number): void {
        const cols = currentColCount();
        if (cols <= 1) return;
        setError('');
        if (draft.hasHeaders) {
            draft.headers.splice(col, 1);
        }
        draft.rows.forEach(row => {
            row.splice(col, 1);
        });
        renderGrid();
    }

    function moveColumn(col: number, delta: -1 | 1): void {
        const target = col + delta;
        const cols = currentColCount();
        if (target < 0 || target >= cols) return;
        setError('');
        if (draft.hasHeaders) {
            const tmp = draft.headers[col];
            draft.headers[col] = draft.headers[target];
            draft.headers[target] = tmp;
        }
        draft.rows.forEach(row => {
            const tmp = row[col];
            row[col] = row[target];
            row[target] = tmp;
        });
        renderGrid();
    }

    function moveRow(rowIndex: number, delta: -1 | 1): void {
        const target = rowIndex + delta;
        if (target < 0 || target >= draft.rows.length) return;
        setError('');
        const tmp = draft.rows[rowIndex];
        draft.rows[rowIndex] = draft.rows[target];
        draft.rows[target] = tmp;
        renderGrid();
    }

    function removeRow(rowIndex: number): void {
        setError('');
        draft.rows.splice(rowIndex, 1);
        renderGrid();
    }

    function renderGrid(): void {
        scroller.textContent = '';
        leftActions.textContent = '';

        const cols = currentColCount();
        leftActions.appendChild(makeButton(wbText('wbIns218', '+ 添加行'), 'wb-btn wb-btn-secondary wb-btn-sm', addRow, draft.rows.length >= MAX_TABLE_ROWS));
        leftActions.appendChild(makeButton(wbText('wbIns219', '+ 添加列'), 'wb-btn wb-btn-secondary wb-btn-sm', addColumn, cols >= MAX_TABLE_COLS));

        const table = document.createElement('table');
        table.style.cssText = 'width:100%;min-width:max-content;';

        const thead = document.createElement('thead');
        const headRow = document.createElement('tr');
        const corner = document.createElement('th');
        corner.textContent = wbText('wbIns212', '行');
        corner.style.cssText = 'min-width:96px;text-align:center;';
        headRow.appendChild(corner);

        for (let col = 0; col < cols; col++) {
            const th = document.createElement('th');
            th.style.minWidth = '160px';

            if (draft.hasHeaders) {
                const input = document.createElement('input');
                input.className = 'form-input form-input--sm';
                input.type = 'text';
                input.maxLength = MAX_CELL_LEN;
                input.value = draft.headers[col] || '';
                input.placeholder = wbFormat(wbText('wbIns211', '列{num}'), { num: col + 1 });
                input.setAttribute('aria-label', wbFormat(wbText('wbIns214', '第{col}列表头'), { col: col + 1 }));
                input.addEventListener('input', event => {
                    draft.headers[col] = (event.target as HTMLInputElement).value;
                });
                th.appendChild(input);
            } else {
                const colTitle = document.createElement('span');
                colTitle.textContent = wbFormat(wbText('wbIns211', '列{num}'), { num: col + 1 });
                th.appendChild(colTitle);
            }

            const colTools = document.createElement('div');
            colTools.style.cssText = 'display:flex;gap:4px;margin-top:4px;flex-wrap:wrap;';
            const moveLeftBtn = makeButton(wbText('wbIns319', '← 左移'), 'wb-btn wb-btn-secondary wb-btn-sm', () => moveColumn(col, -1), col === 0);
            moveLeftBtn.setAttribute('aria-label', wbFormat(wbText('wbIns320', '左移第{col}列'), { col: col + 1 }));
            const moveRightBtn = makeButton(wbText('wbIns321', '右移 →'), 'wb-btn wb-btn-secondary wb-btn-sm', () => moveColumn(col, 1), col === cols - 1);
            moveRightBtn.setAttribute('aria-label', wbFormat(wbText('wbIns322', '右移第{col}列'), { col: col + 1 }));
            const delColBtn = makeButton(wbText('wbIns323', '删列'), 'wb-btn wb-btn-secondary wb-btn-sm', () => removeColumn(col), cols <= 1);
            delColBtn.setAttribute('aria-label', wbFormat(wbText('wbIns215', '删除第{col}列'), { col: col + 1 }));
            colTools.appendChild(moveLeftBtn);
            colTools.appendChild(moveRightBtn);
            colTools.appendChild(delColBtn);
            th.appendChild(colTools);
            headRow.appendChild(th);
        }
        thead.appendChild(headRow);
        table.appendChild(thead);

        const tbody = document.createElement('tbody');
        draft.rows.forEach((row, rowIndex) => {
            const tr = document.createElement('tr');
            const rowHead = document.createElement('th');
            rowHead.scope = 'row';
            rowHead.style.minWidth = '96px';

            const rowIndexLabel = document.createElement('div');
            rowIndexLabel.textContent = String(rowIndex + 1);
            rowIndexLabel.style.cssText = 'font-weight:600;text-align:center;';
            rowHead.appendChild(rowIndexLabel);

            const rowTools = document.createElement('div');
            rowTools.style.cssText = 'display:flex;gap:4px;justify-content:center;flex-wrap:wrap;';
            const upBtn = makeButton('↑', 'wb-btn wb-btn-secondary wb-btn-sm', () => moveRow(rowIndex, -1), rowIndex === 0);
            upBtn.setAttribute('aria-label', wbFormat(wbText('wbIns324', '上移第{row}行'), { row: rowIndex + 1 }));
            const downBtn = makeButton('↓', 'wb-btn wb-btn-secondary wb-btn-sm', () => moveRow(rowIndex, 1), rowIndex === draft.rows.length - 1);
            downBtn.setAttribute('aria-label', wbFormat(wbText('wbIns325', '下移第{row}行'), { row: rowIndex + 1 }));
            const delRowBtn = makeButton(wbText('wbIns326', '删行'), 'wb-btn wb-btn-secondary wb-btn-sm', () => removeRow(rowIndex));
            delRowBtn.setAttribute('aria-label', wbFormat(wbText('wbIns216', '删除第{row}行'), { row: rowIndex + 1 }));
            rowTools.appendChild(upBtn);
            rowTools.appendChild(downBtn);
            rowTools.appendChild(delRowBtn);
            rowHead.appendChild(rowTools);
            tr.appendChild(rowHead);

            for (let col = 0; col < cols; col++) {
                const td = document.createElement('td');
                td.style.minWidth = '160px';
                const input = document.createElement('input');
                input.className = 'form-input form-input--sm';
                input.type = 'text';
                input.maxLength = MAX_CELL_LEN;
                input.value = row[col] || '';
                input.setAttribute('aria-label', wbFormat(wbText('wbIns217', '第{row}行第{col}列'), { row: rowIndex + 1, col: col + 1 }));
                input.addEventListener('input', event => {
                    draft.rows[rowIndex][col] = (event.target as HTMLInputElement).value;
                });
                td.appendChild(input);
                tr.appendChild(td);
            }
            tbody.appendChild(tr);
        });
        table.appendChild(tbody);
        scroller.appendChild(table);
    }

    function closeModal(): void {
        if (typeof dialog.close === 'function' && dialog.hasAttribute('open')) {
            dialog.close();
        }
        dialog.remove();
    }

    function saveAndClose(): void {
        const liveNode = ctx.self.findNode ? ctx.self.findNode(ctx.node.id) : ctx.node;
        if (ctx.self.doc !== mountedDoc || liveNode !== mountedNode || mountedNode.locked) {
            closeModal();
            return;
        }
        const cols = currentColCount();
        if (draft.hasHeaders) {
            for (let c = 0; c < cols; c++) {
                const trimmed = (draft.headers[c] || '').trim();
                if (!trimmed) {
                    setError(wbFormat(wbText('wbIns327', '第 {col} 个表头不能为空'), { col: c + 1 }));
                    return;
                }
            }
        }
        const nextProps = clone(mountedNode.props || {}) as TableModalProps;
        if (draft.hasHeaders) {
            nextProps.headers = draft.headers.slice(0, cols).map(h => h.slice(0, MAX_CELL_LEN));
        } else {
            delete nextProps.headers;
        }
        nextProps.rows = draft.rows.map(row => {
            const aligned: string[] = [];
            for (let c = 0; c < cols; c++) {
                aligned.push((row[c] || '').slice(0, MAX_CELL_LEN));
            }
            return aligned;
        });
        commit({ ...ctx, node: mountedNode }, 'props', nextProps);
        if (ctx.self.syncInspector) {
            ctx.self.syncInspector();
        }
        if (options && options.onSaved) {
            options.onSaved();
        }
        closeModal();
    }

    toolbar.appendChild(leftActions);
    toolbar.appendChild(hint);
    body.appendChild(toolbar);
    body.appendChild(status);
    body.appendChild(scroller);

    const foot = document.createElement('div');
    foot.className = 'wb-modal-foot';
    const cancelBtn = makeButton(wbText('wbIns328', '取消'), 'wb-btn wb-btn-secondary', closeModal);
    const saveBtn = makeButton(wbText('wbIns329', '保存修改'), 'wb-btn wb-btn-primary', saveAndClose);
    foot.appendChild(cancelBtn);
    foot.appendChild(saveBtn);

    inner.appendChild(head);
    inner.appendChild(body);
    inner.appendChild(foot);
    dialog.appendChild(inner);

    closeBtn.addEventListener('click', closeModal);
    dialog.addEventListener('close', () => {
        dialog.remove();
    });
    dialog.addEventListener('click', event => {
        if (event.target === dialog) {
            closeModal();
        }
    });

    renderGrid();
    document.body.appendChild(dialog);
    if (typeof dialog.showModal === 'function') {
        dialog.showModal();
    } else {
        dialog.setAttribute('open', '');
    }
    return dialog;
}

/**
 * 挂载「在宽屏弹窗中编辑表格」触发按钮的便捷辅助函数。
 */
export function mountTableModalTrigger(ctx: ControlContext, parent?: Element): HTMLButtonElement {
    const target = parent || ctx.panel;
    const btn = makeButton(wbText('wbIns330', '在宽屏弹窗中编辑表格'), 'wb-btn wb-btn-secondary wb-btn-sm', () => {
        openTableModalEditor(ctx);
    }, !!ctx.node.locked);
    target.appendChild(btn);
    return btn;
}
