import { gridChoice, gridCount, gridOf, gridPicker, layoutLabels } from '../../grid-layout.js';
import { splitContainer } from '../../layout-edit.js';
import { wbFormat, wbText } from '../../i18n.js';
import { currentDevice, deviceSwitcher, fieldHead } from './responsive.js';
import { get, type ControlContext } from './base.js';
import { updateColumnBreakpoint } from '../../geometry-viewport.js';

export function columnPicker(ctx: ControlContext): void {
    const labels=layoutLabels(), device=currentDevice(ctx), grid=gridOf(ctx.node);
    const change=(code:string)=>{
        if (ctx.self.device!==device || ctx.self.selectedId!==ctx.node.id) return;
        splitContainer(ctx.self,ctx.node.id,code);
    };
    const holder=document.createElement('div');
    holder.className='wb-field wb-columns';
    const choice=grid ? gridChoice(grid,device) : '';
    holder.append(fieldHead(ctx,labels.split,deviceSwitcher(ctx,{
        hasValue:d=>!!grid && !!gridChoice(grid,d), onReset:()=>change(''),
    })),gridPicker(labels,choice,change));
    ctx.panel.append(holder);
    const row=document.createElement('div');
    row.className='wb-column-values';
    const caption=document.createElement('span');
    caption.textContent=labels.columns;
    const count=document.createElement('input');
    count.type='number'; count.min='1'; count.max='12'; count.step='1';
    count.inputMode='numeric';
    count.placeholder='1–12';
    count.className='wb-size-value form-input form-input--sm'; count.setAttribute('aria-label',labels.columns);
    const previous=grid ? String(gridCount(grid,device)||'') : '';
    count.value=previous;
    bindCount(count, () => previous, change);
    const variants=document.createElement('select');
    variants.className = 'form-select form-select--compact';
    variants.dataset.wbNative='';
    variants.setAttribute('aria-label',wbText('wbLayWidth','栏宽'));
    const extra=[
        ['1.5-1', wbText('wbLayWideL','左 60%')], ['1-1.5',wbText('wbLayWideR','右 60%')],
        ['sidebar-left',wbText('wbLaySideL','左栏 260px')], ['sidebar-right',wbText('wbLaySideR','右栏 280px')],
        ['header-3col',wbText('wbLayHeader','顶栏三段')],
    ];
    const title=choice==='tracks'?wbText('wbLayCustom','手调栏宽'):wbText('wbLayMore','更多比例');
    const first=new Option(title,'');first.disabled=true;first.selected=true;variants.add(first);
    for(const [code,label] of extra) variants.add(new Option(label,code,false,choice===code));
    variants.onchange=()=>change(variants.value);
    row.append(caption,count,variants);
    holder.append(row);
    if (choice==='tracks') {
        const even=document.createElement('button');
        even.type='button'; even.className='wb-seg-btn'; even.textContent=labels.even;
        even.onclick=()=>change(previous);
        holder.append(even);
    }
}

// 未编辑时保留弹性布局或已有比例。失焦与回车共用一次提交，越界时恢复原值。
function bindCount(count: HTMLInputElement, previous: () => string, change: (value: string) => void): void {
    const commit = () => {
        const current = previous();
        const next = /^\d+$/.test(count.value) && count.validity.valid ? String(count.valueAsNumber) : current;
        count.value = current;
        if (next !== current) change(next);
    };
    count.onchange = commit;
    count.onblur = commit;
    count.onkeydown = e => {
        if (e.key !== 'Enter' || e.isComposing) return;
        e.preventDefault();
        e.stopPropagation();
        count.blur();
    };
}

// 编译时的缺省值与新插入组件的初值可能不同。按当前内容和前一端的生效值计算，
// 继承数可能超过当前端输入上限，只作提示，不能当成显式值提交。
function columnHint(ctx: ControlContext, key: string, initial: string): {count: number, inherits?: boolean} {
    const p = ctx.node.props || {};
    const read = (name:string) => Number(get(ctx, 'props.' + name)) || 0;
    const inherited = (count:number) => ({count, inherits:true});
    switch (key) {
        case 'columns':
            if (ctx.node.type === 'core.productList' && p.layout === 'carousel') return {count:4};
            if (ctx.node.type === 'core.pricingtoggle' && Array.isArray(p.plans) && p.plans.length) {
                return {count: Math.min(p.plans.length, Number(initial))};
            }
            break;
        case 'columnsTablet':
            return inherited(read('columns') || (ctx.node.type === 'core.multicard' ? 3 : 0));
        case 'columnsMobile':
            if (ctx.node.type === 'core.multicard') return inherited(read('columnsTablet') || read('columns') || 3);
            return {count:1};
        case 'grid.columns.desktop': return {count:4};
        case 'grid.columns.tablet': return inherited(read('grid.columns.desktop') || 4);
        case 'grid.columns.mobile': return inherited(read('grid.columns.tablet') || read('grid.columns.desktop') || 4);
        case 'perView.desktop': return {count:1};
        case 'perView.tablet': return inherited(read('perView.desktop') || 1);
        case 'perView.mobile': return inherited(read('perView.tablet') || read('perView.desktop') || 1);
        case 'perView':
        case 'perViewDesktop': return {count:3};
        case 'perViewTablet':
            if (ctx.node.type === 'core.infoboxcarousel') return {count: Math.min(read('perView') || 3, 2)};
            return inherited(read('perViewDesktop') || 3);
        case 'perViewMobile':
            if (ctx.node.type === 'core.infoboxcarousel') return {count:1};
            return inherited(read('perViewTablet') || read('perViewDesktop') || 3);
    }
    return {count:Number(initial) || 0};
}

export function bindColumnFields(ctx: ControlContext): void {
    const {self, node, panel} = ctx;
    const paints: Array<() => void> = [];
    for (const row of panel.querySelectorAll<HTMLElement>('.wb-column-field')) {
        const carrier = row.querySelector<HTMLInputElement>('input[data-wb-path]')!;
        const count = row.querySelector<HTMLInputElement>('input[type="number"]')!;
        count.dataset.wbColumnNode = node.id;
        const mode = row.querySelector<HTMLButtonElement>('[data-wb-column-mode]');
        const key = carrier.dataset.wbPath!;
        const initial = count.dataset.wbColumnDefault || '';
        const value = () => String(get(ctx, 'props.' + key) ?? '');
        const display = () => {
            const raw = value();
            return Number(raw) > 0 ? raw : '';
        };
        const caption = row.querySelector('label')?.textContent?.trim();
        if (caption) count.setAttribute('aria-label', caption);
        const paint = () => {
            const raw = carrier.value = value();
            count.value = display();
            const hint = columnHint(ctx, key, initial);
            const auto = wbText('wbCtl028','自动');
            count.placeholder = hint.count ? String(hint.count) : auto;
            count.title = count.min + '–' + count.max;
            if (!mode) return;
            const active = (raw || initial || '0') === (mode.dataset.wbColumnMode || '0');
            if (hint.inherits) mode.textContent = wbText('wbCtl035','继承');
            else if (key === 'columnsMobile') mode.textContent = wbText('wbLayOneCol','单列');
            else if (hint.count) {
                const label = row.hasAttribute('data-wb-per-view')
                    ? wbText('wbOptPerView','每屏 {count} 项') : wbText('wbOptNumCols','{count} 列');
                mode.textContent = wbFormat(label, {count: String(hint.count)});
            }
            else mode.textContent = wbText('wbLayAuto','自适应');
            mode.classList.toggle('is-active', active);
            mode.setAttribute('aria-pressed', String(active));
        };
        const change = (next: string) => {
            // 几何提交会替换文档对象。在同一面板连续调整三端时，以当前节点的身份和锁定状态为准。
            const current = self.findNode(node.id);
            if (!row.isConnected || !panel.contains(row) || self.selectedId !== node.id || !current ||
                current.type !== node.type || current.locked || carrier.disabled || count.disabled) return;
            carrier.value = next;
            carrier.dispatchEvent(new Event('change', {bubbles:true}));
            for (const refresh of paints) refresh();
        };
        bindCount(count, display, change);
        if (mode) mode.onclick = () => {
            if (mode.getAttribute('aria-pressed') !== 'true') change(mode.dataset.wbColumnMode!);
        };
        paints.push(paint);
        paint();
    }
    if (paints.length) updateColumnBreakpoint(document.getElementById('wb-canvas')?.clientWidth || 0);
}
