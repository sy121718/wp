import type { ControlContext } from './base.ts';
import { get, showFieldError, clearFieldError } from './base.js';
import { wbFormat, wbText } from '../../i18n.js';

type Props = Record<string, unknown>;
const values = (raw: unknown) => String(raw ?? '').split(',').map(item => item.trim()).filter(Boolean);
// 只接受十进制输入，避免 Number 把粘贴的十六进制等文本认作可提交的价格。
const number = (value: string) => /^(?:\d+(?:\.\d*)?|\.\d+)(?:e[+-]?\d+)?$/i.test(value) && Number.isFinite(Number(value));

// 与组件声明的「按布局默认」一致。默认值只用于回显，不因打开面板写入文档。
export function catalogSelections(props: Props, key: string): string[] {
    const set = values(props[key]);
    if (set.length) return set[0] === 'off' ? [] : set;
    const paged = props.layout === 'pagedGrid';
    if (key === 'filters' && paged) return ['categories', 'brands', 'tags', 'attributes'];
    if (key === 'toolbar' && paged) return ['search'];
    if (key === 'priceBounds') return ['0', '1000'];
    if (key === 'priceSlider' && (paged || props.priceBounds || props.priceRanges || props.filterMinPrice || props.filterMaxPrice)) return ['on'];
    return [];
}

export function attributeSelection(props: Props): string[] {
    const options = values(props.filterOptions).map(value => value.split(':').map(s => s.trim()).join(':'));
    const key = String(props.filterOptionKey || '').trim(), value = String(props.filterOptionValue || '').trim();
    // 组件同名属性的单选条件优先。首次实际编辑时合为一次多选提交。
    return key && value ? [...options.filter(item => !item.startsWith(key + ':')), key + ':' + value] : options;
}

export function catalogError(key: string, value: string): string {
    if (key === 'priceRanges') {
        if (value.length > 200) return wbText('wbFeedMax','选项过多，请减少选择。');
        for (const range of values(value)) {
            const [lo, hi, extra] = range.split('-');
            if (range.endsWith('+') && number(range.slice(0,-1))) continue;
            if (!number(lo) || !hi || !number(hi) || extra !== undefined || Number(lo) > Number(hi))
                return wbText('wbFeedRangeErr','请填写非负价格，上限不能低于下限。');
        }
    }
    if (key === 'filterOptions' && value.length > 500) return wbText('wbFeedMax','选项过多，请减少选择。');
    if (key === 'filterMinRating' && value && (!number(value) || Number(value) > 5))
        return wbText('wbFeedRatingErr','评分须为 0 到 5 之间的数值。');
    if (['filterMinPrice','filterMaxPrice'].includes(key) && value && !number(value))
        return wbText('wbFeedPriceErr','请填写非负价格。');
    return '';
}

function missingChoices(row: HTMLElement, raw: string[]): void {
    const grid = row.querySelector('.wb-checkgrid');
    if (!grid) return;
    const selected = new Set(raw);
    for (const input of grid.querySelectorAll<HTMLInputElement>('[data-wb-ref]')) {
        input.checked = selected.delete(input.dataset.wbRef || '');
    }
    // 分类/属性下架后保留原选择，只有显式取消才会移除，避免勾选新项时静默丢失。
    let index = 0;
    for (const id of selected) {
        const label = document.createElement('label'), check = document.createElement('input');
        label.className = 'wb-check-cell checkbox';
        check.type = 'checkbox';
        check.dataset.wbRef = id;
        check.checked = true;
        label.append(check, wbFormat(wbText('wbFeedNoMatch','原选项 {index} 已不可用'), {index: ++index}));
        grid.append(label);
    }
    if (!grid.children.length) {
        const hint = document.createElement('small');
        hint.className = 'wb-hint';
        hint.textContent = row.dataset.wbPath === 'filterOptions'
            ? wbText('wbFeedNoAttrs','暂无可选属性，请先在商品中设置规格属性。')
            : wbText('wbFeedEmpty','暂无可选项');
        grid.append(hint);
    }
    row.dataset.searchText = grid.textContent || '';
}

export function bindCatalogControls(ctx: ControlContext): () => void {
    const {panel, node} = ctx;
    if (node.type !== 'core.productList' || ctx.self.tab !== 'content') return () => {};
    const props = () => (get(ctx,'props') || {}) as Props;
    for (const row of panel.querySelectorAll<HTMLElement>('[data-wb-kind="multientityref"]')) {
        const key = row.dataset.wbPath!;
        missingChoices(row, key === 'filterOptions' ? attributeSelection(props()) : values(props()[key]));
    }
    const controls = Array.from(panel.querySelectorAll<HTMLElement>('[data-catalog-key]')).map(row => {
        const key = row.dataset.catalogKey!;
        const carrier = row.querySelector<HTMLInputElement>('input[data-wb-path]')!;
        const group = row.querySelector<HTMLElement>('.wb-catalog-choices')!;
        const reset = row.querySelector<HTMLButtonElement>('[data-catalog-reset]');
        group.setAttribute('aria-label',row.querySelector('label')?.textContent?.trim() || '');
        if (key === 'ratingOptions') {
            const scores = new Set(['1','2','3','4','4.5','5',...values(carrier.value)]);
            for (const score of Array.from(scores).sort((a,b) => Number(a) - Number(b))) {
                const label = document.createElement('label'), input = document.createElement('input');
                input.type = 'checkbox';
                label.className = 'checkbox';
                input.value = score;
                label.append(input, '≥ ' + score + ' ★');
                group.append(label);
            }
        }
        row.dataset.searchText = group.textContent || '';
        const boxes = Array.from(group.querySelectorAll<HTMLInputElement>('input[type=checkbox]'));
        const bounds = Array.from(group.querySelectorAll<HTMLInputElement>('[data-catalog-bound]'));
        const apply = (value:string) => {
            if (!row.isConnected || ctx.self.selectedId !== node.id || ctx.self.findNode(node.id)?.locked) return;
            carrier.value = value;
            carrier.dispatchEvent(new Event('change',{bubbles:true}));
        };
        const update = () => {
            const model = props(), selected = catalogSelections(model,key);
            if (reset) reset.hidden = !model[key];
            for (const box of boxes) {
                box.checked = selected.includes(box.value);
                if (box.value === 'pageSize') {
                    const inactive = !Number(model.pageSize);
                    box.disabled = inactive || !!node.locked;
                    group.querySelector<HTMLElement>('[data-catalog-page-hint]')!.hidden = !inactive;
                }
            }
            if (bounds.length && !row.querySelector('[aria-invalid=true]')) bounds.forEach((b,i) => b.value = selected[i]);
        };
        if (reset) reset.onclick = () => {
            for (const b of bounds) b.removeAttribute('aria-invalid');
            apply('');
            update();
        };
        group.onchange = event => {
            if (bounds.length) {
                const [min,max] = bounds.map(b => b.value.trim());
                const invalid = !number(min) || !number(max) || Number(min) >= Number(max) || min.length + max.length > 31;
                for (const b of bounds) b.setAttribute('aria-invalid',String(invalid));
                if (invalid) return showFieldError(ctx,'props.'+key,wbText('wbFeedLimits','请填写非负价格，上限须高于下限。'));
                clearFieldError(ctx,'props.'+key);
                apply(min + ',' + max);
                return;
            }
            const box = event.target as HTMLInputElement;
            if (!boxes.includes(box) || box.disabled) return;
            const selected = new Set(catalogSelections(props(), key));
            if (box.checked) selected.add(box.value); else selected.delete(box.value);
            apply(Array.from(selected).join(',') || (key === 'ratingOptions' ? '' : 'off'));
        };
        return update;
    });
    return () => controls.forEach(update => update());
}
