import { canvasChrome } from "./canvas-chrome.js";
import type { Device } from './instance.ts';
import type { LayoutLabels } from './grid-layout.ts';
import { patterns } from './grid-layout.js';

type Send = (type:string,payload:Record<string,unknown>)=>void;
interface SplitState {
    device: Device;
    docRev: number;
    labels: LayoutLabels;
    send: Send;
}

let outline:HTMLElement|undefined;
export function showGridPreview(target?:Element, code?:string, labels?:LayoutLabels, side?:'left'|'right'):void {
    outline?.remove();
    outline=undefined;
    if (!target || !code || !labels) return;
    const box=target.getBoundingClientRect();
    const size=patterns(labels).find(p=>p[0]===code)?.[2] ?? [];
    if (!size.length || !box.width || !box.height) return;
    const layer=document.createElement('div');
    layer.className='wb-grid-preview';
    layer.setAttribute('aria-hidden','true');
    Object.assign(layer.style,{left:box.left+'px',top:box.top+'px',width:box.width+'px',height:box.height+'px'});
    size.forEach((ratio,i)=>{
        const zone=document.createElement('span');
        zone.style.flex=String(ratio);
        if(side && i===(side==='left'?0:size.length-1))zone.className='is-drop';
        zone.textContent=code==='auto-fit'?labels.auto:String(i+1);
        layer.append(zone);
    });
    canvasChrome(document.body).append(layer);
    outline=layer;
}

// 所有把手都位于画布业务树之外，避免污染 grid 子元素序号或发布 HTML。
export function installColumnHandles() {
    const layer=document.createElement('div');
    layer.dataset.wbLayoutTool='columns';
    layer.className='wb-column-handles';
    canvasChrome(document.body).append(layer);
    let selected:HTMLElement|null=null;
    let state:SplitState|undefined;
    let frame=0;
    let lastBox="";
    let cancel:(()=>void)|undefined;
    const observer=typeof ResizeObserver==='undefined'?null:new ResizeObserver(schedule);
    function schedule(){
        if(!frame && !cancel && selected) frame=requestAnimationFrame(draw);
    }
    function draw(){
        frame=0;
        if(cancel) return;
        const el=selected,context=state;
        if (!el?.isConnected || !context || el.closest('[data-sky-slot],[data-wb-locked=true]') || el.querySelector('[data-wb-locked=true]')) { layer.replaceChildren(); return; }
        const css=getComputedStyle(el);
        if(css.display!=='grid'){layer.replaceChildren();return;}
        const tracks=css.gridTemplateColumns.trim().split(/\s+/).map(Number.parseFloat);
        if(tracks.length<2 || tracks.length>12 || !tracks.every(n=>Number.isFinite(n)&&n>0)){layer.replaceChildren();return;}
        const box=el.getBoundingClientRect();
        if(!box.width || !box.height || !el.offsetWidth || box.bottom<0 || box.top>innerHeight){layer.replaceChildren(); return;}
        const scale=box.width/el.offsetWidth;
        const rtl=css.direction==='rtl';
        const edge=rtl?box.right-(parseFloat(css.paddingRight)+parseFloat(css.borderRightWidth))*scale:box.left+(el.clientLeft+parseFloat(css.paddingLeft))*scale;
        const gap=parseFloat(css.columnGap)||0,total=tracks.reduce((a,b)=>a+b,0);
        const key = [edge, box.top, box.bottom, scale, gap, rtl, ...tracks, innerHeight].join('/');
        if (layer.childElementCount && key===lastBox) return;
        lastBox=key;
        layer.replaceChildren();
        const sign=rtl?-1:1;
        const transmit=(values:number[])=>{
            const tracksCSS=values.map(v=>'minmax(0,'+Math.max(.001,Math.round(v/total*10000)/100)+'fr)').join(' ');
            context.send('wb-set-tracks',{id:el.dataset.skyId,device:context.device,docRev:context.docRev,tracks:tracksCSS});
        };
        let offset=0;
        tracks.slice(0,-1).forEach((width,i)=>{
            offset+=width+gap/2;
            const x=edge+sign*offset*scale;
            offset+=gap/2;
            const button=document.createElement('button');
            button.type='button';
            button.title=context.labels.resize;
            button.setAttribute('aria-label',context.labels.resize+' '+(i+1));
            const top=Math.max(0,box.top),height=Math.min(box.bottom,innerHeight)-top;
            Object.assign(button.style,{left:x+'px',top:top+'px',height:Math.max(0,height)+'px'});
            const pair=tracks[i]+tracks[i+1],min=Math.min(pair/3,Math.max(24,total*.06));
            const resize=(delta:number)=>{
                const values=tracks.slice();
                values[i]=Math.min(pair-min,Math.max(min,tracks[i]+delta));
                values[i+1]=pair-values[i];
                return values;
            };
            button.ondblclick=e=>{
                e.stopPropagation();
                context.send('wb-ctx',{op:'split',id:el.dataset.skyId,value:String(tracks.length)});
            };
            button.onkeydown=e=>{
                if(e.key!=='ArrowLeft' && e.key!=='ArrowRight' && e.key!=='Enter')return;
                e.preventDefault();e.stopPropagation();
                if(e.key==='Enter')context.send('wb-ctx',{op:'split',id:el.dataset.skyId,value:String(tracks.length)});
                else transmit(resize((e.key==='ArrowLeft'?-1:1)*sign*(e.shiftKey?10:1)));
            };
            button.onmousedown=e=>e.preventDefault();
            button.onpointerdown=e=>{
                if(e.button!==0 || cancel)return;
                e.stopPropagation();

                button.setPointerCapture(e.pointerId);
                const before=el.style.gridTemplateColumns;
                let values:number[]|undefined;
                button.onpointermove=move=>{
                    if(move.pointerId!==e.pointerId || (!values && Math.abs(move.clientX-e.clientX)<3))return;
                    values=resize(sign*(move.clientX-e.clientX)/scale);
                    el.style.gridTemplateColumns=values.map(v=>'minmax(0,'+v+'fr)').join(' ');
                    button.classList.add('dragging');
                    button.style.left=(x+sign*(values[i]-tracks[i])*scale)+'px';
                    button.dataset.ratio=values.slice(i,i+2).map(v=>Math.round(v/total*100)+'%').join(' / ');
                };
                const finish=(commit:boolean)=>{
                    button.onpointermove=button.onpointerup=button.onlostpointercapture=button.onpointercancel=null;
                    cancel=undefined;
                    button.classList.remove('dragging');
                    button.style.left=x+'px';
                    if(!values)return;
                    el.style.gridTemplateColumns=before;
                    if(commit && el.isConnected && state===context) transmit(values);
                    schedule();
                };
                cancel=()=>finish(false);
                button.onpointerup=()=>finish(true);
                button.onlostpointercapture=button.onpointercancel=cancel;
            };
            layer.append(button);
        });
    }
    window.addEventListener('keydown',e=>{if(e.key==='Escape' && cancel){e.stopImmediatePropagation();e.preventDefault();cancel();}},true);
    window.addEventListener('blur',()=>cancel?.());
    document.addEventListener('scroll',schedule,{capture:true,passive:true});
    window.addEventListener('resize',schedule);
    return (element:HTMLElement|null,context:SplitState)=>{
        if (selected===element && state?.device===context.device) {
            Object.assign(state,context);
            schedule();
            return;
        }
        cancel?.();
        layer.replaceChildren();
        observer?.disconnect();
        selected=element;
        state=context;
        if (!selected){layer.replaceChildren();return;}
        observer?.observe(selected);
        schedule();
    };
}
