import type { ComponentNode } from './contracts.ts';
import type { EditorInstance } from './instance.ts';
import type { LayoutLabels } from './grid-layout.ts';
import { commitGeometryEdit } from './geometry-inspector.js';

// 在快捷条上拖动数字，移动中只试排当前 DOM。松开才经过几何检查并提交一次历史。
export function spacingPopover(self:EditorInstance, button:HTMLButtonElement, labels:LayoutLabels,
    selected:()=>HTMLElement|null, signal:AbortSignal) {
    const doc=button.ownerDocument;
    const panel=doc.createElement('div');
    panel.dataset.wbLayoutTool='spacing';
    panel.style.cssText='position:fixed;display:none;z-index:100070;max-width:calc(100vw - 12px);box-sizing:border-box;padding:6px;gap:6px;flex-wrap:wrap;border-radius:8px;background:var(--wb-surface,#fff);color:var(--wb-ink,#17171b);font:12px system-ui;box-shadow:0 3px 15px #0003';
    button.setAttribute('aria-expanded','false');
    button.setAttribute('aria-haspopup','dialog');
    panel.setAttribute('role','dialog');
    panel.setAttribute('aria-label',labels.spacing);
    let cancel:(()=>void)|undefined;
    let owner:ComponentNode|null=null;
    let device=self.device;
    function close() {
        cancel?.();
        panel.remove();
        owner=null;
        button.setAttribute('aria-expanded','false');
    }
    function refresh(){
        if(!owner)return;
        if(self.findNode(self.selectedId)!==owner || device!==self.device || !button.getClientRects().length) {
            close();
            return;
        }
        const r=button.getBoundingClientRect();
        panel.style.left=Math.max(6,Math.min(r.left,doc.documentElement.clientWidth-panel.offsetWidth-6))+'px';
        panel.style.top=Math.max(6,r.bottom+panel.offsetHeight+6<doc.documentElement.clientHeight?r.bottom+5:r.top-panel.offsetHeight-5)+'px';
    }
    function open(){
        if (owner) { close();return; }
        const el=selected(),node=self.findNode(self.selectedId);
        if (!node || !el || node.locked || node.children?.some(c=>c.locked)) return;
        owner=node;
        device=self.device;
        panel.replaceChildren();
        button.setAttribute('aria-expanded','true');
        const css=el.ownerDocument.defaultView!.getComputedStyle(el);
        const control=(name:string,key:string,path:string)=>{
            const item=doc.createElement('button');
            item.type='button';
            item.dataset.wbSpacing=key;
            item.style.cssText='display:grid;gap:2px;background:var(--wb-hover,#eee);color:inherit;font:inherit;font-variant-numeric:tabular-nums;border:0;border-radius:4px;padding:5px;min-width:45px;cursor:ew-resize;touch-action:none';
            const value=doc.createElement('strong');
            const start=Math.round(parseFloat(css.getPropertyValue(key))||0);
            let px=start;
            item.title=labels.adjust;
            item.setAttribute('role','slider');
            item.setAttribute('aria-label',name);
            item.setAttribute('aria-valuemin','0');
            item.setAttribute('aria-valuemax','512');
            const show=(n:number)=>{
                px=Math.max(0,Math.min(512,n));
                value.textContent=px+'px';
                item.setAttribute('aria-valuenow',String(px));
            };
            show(start);
            item.append(name,value);
            const commit=()=>{
                if(px!==start && el.isConnected && self.findNode(self.selectedId)===node && self.device===device)
                    void commitGeometryEdit(self,node,{[path]:px+'px'});
                close();
            };
            item.onkeydown=e=>{
                if(!['ArrowLeft','ArrowRight','ArrowDown','ArrowUp'].includes(e.key))return;
                e.preventDefault();e.stopPropagation();
                show(start+(['ArrowRight','ArrowUp'].includes(e.key)?1:-1)*(e.shiftKey?10:1));
                commit();
            };
            item.onpointerdown=e=>{
                if(e.button!==0 || cancel)return;
                e.preventDefault();e.stopPropagation();
                const before=el.style.getPropertyValue(key);
                const priority=el.style.getPropertyPriority(key);
                item.setPointerCapture(e.pointerId);
                item.onpointermove=move=>{
                    if(move.pointerId!==e.pointerId)return;
                    show(start+Math.round(move.clientX-e.clientX));
                    el.style.setProperty(key,px+'px','important');
                };
                const finish=(accept:boolean)=>{
                    item.onpointermove=item.onpointerup=item.onlostpointercapture=item.onpointercancel=null;
                    cancel=undefined;
                    el.style.setProperty(key,before,priority);
                    if (accept && px!==start) commit();
                    else show(start);
                };
                cancel=()=>finish(false);
                item.onpointerup=()=>finish(true);
                item.onlostpointercapture=item.onpointercancel=cancel;
            };
            panel.append(item);
        };
        ['top','right','bottom','left'].forEach((edge,i)=>
            control(labels.padding+['↑','→','↓','←'][i],'padding-'+edge,'props.advanced.padding.'+device+'.'+edge));
        if(node.type==='core.container'){
            if(css.display==='grid'){
                control(labels.gapX,'column-gap','props.layout.grid.columnGap.'+device);
                control(labels.gapY,'row-gap','props.layout.grid.rowGap.'+device);
            } else if (css.display==='flex') control(labels.gap,'gap','props.layout.flex.gap.'+device);
        }
        doc.body.append(panel);
        panel.style.display='flex';
        refresh();
        panel.querySelector('button')?.focus({preventScroll:true});
    }
    doc.addEventListener('pointerdown',e=>{
        if(owner && !button.contains(e.target as Node) && !panel.contains(e.target as Node))close();
    },{capture:true,signal});
    doc.addEventListener('keydown',e=>{
        if(owner && e.key==='Escape'){e.preventDefault();e.stopImmediatePropagation();close();button.focus({preventScroll:true});}
    },{capture:true,signal});
    doc.defaultView?.addEventListener('blur',close,{signal});
    signal.addEventListener('abort',close,{once:true});
    return {open,refresh,close};
}
