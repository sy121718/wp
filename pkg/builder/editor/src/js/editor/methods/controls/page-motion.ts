// 整页仅是一种编辑视图。选组和缩放不写进文档，批量操作仍是一条普通历史。
import type { AnimationTrack } from '../../contracts.generated.d.ts';
import type { ComponentNode } from '../../contracts.ts';
import { paletteSpecItems } from '../../catalog.js';
import { paletteItems } from '../../core.js';
import { canEditInspectorFields } from '../../geometry-inspector.js';
import { wbFormat, wbText } from '../../i18n.js';
import { set, unbindBoundProp, type ControlContext } from './base.js';
import { button, element, frameCount, maxFrames, maxTracks, motionLabels, pick, recipe } from './motion-timeline.js';
import { motionPlayer } from './motion-player.js';

const path = 'props.advanced.interaction.animationTracks';
const presetID = 'wb-page-motion';
type Interaction = {animationTracks?:AnimationTrack[]; scrollStory?:string; tracksDisabled?:boolean};
type Row = {
    node:ComponentNode; parent?:Row; depth:number; index:number; locked:boolean; paused:boolean;
    tracks:AnimationTrack[]; stage:boolean; title:string;
};
const scroll = (t:AnimationTrack) => !!(t.scroll?.scrub || t.scroll?.once);
// 列表内的时间条显示第一项的起点。后续每项由实际数据顺序错峰。
const stagger = (row:Row,t:AnimationTrack) => {
    if (!t.staggerMs) return 0;
    const isList = (r:Row) => paletteSpecItems()[r.node.type]?.motionParts?.includes('item');
    if (t.target && isList(row)) return 0;
    for (let r=row.parent; r; r=r.parent) if (isList(r)) return 0;
    return t.staggerMs * row.index;
};
const start = (row:Row,t:AnimationTrack) => (t.delayMs || 0) + stagger(row,t);
const duration = (t:AnimationTrack) => t.durationMs || 600;

function pageRows(nodes:ComponentNode[]) {
    const types = new Map(paletteItems.map(item=>[item.type,item.label]));
    const rows:Row[] = [];
    function visit(list:ComponentNode[],parent?:Row) {
        list.forEach((node,index)=>{
            const advanced = node.props?.advanced as {interaction?:Interaction}|undefined;
            const data = advanced?.interaction;
            const label = node.name || node.props?.text || node.props?.title;
            const title = typeof label === 'string' && label.trim() ? label.replace(/<[^>]*>/g,'').slice(0,60) : types.get(node.type) || node.id;
            const row:Row = {node,parent,index,title,depth:parent ? parent.depth + 1 : 0,
                locked:!!(parent?.locked || node.locked || node.type === 'core.slot' || node.type === 'core.layoutSlot'),
                paused:!!data?.tracksDisabled, stage:data?.scrollStory === 'stage',
                tracks:structuredClone(data?.animationTracks || [])};
            rows.push(row);
            if (node.children?.length) visit(node.children,row);
        });
    }
    visit(nodes);
    return rows;
}

function inGroup(row:Row,id:string) {
    for(let p:Row|undefined=row; p; p=p.parent) if(p.node.id===id) return true;
    return false;
}

function stageFor(row:Row) {
    for(let p=row.parent?.parent; p; p=p.parent) if(p.stage && p.node.children?.length===1) return p;
    return undefined;
}

function numberField(parent:Element,label:string,value:number,min:number,max:number) {
    const input = element(element(parent,'label',label,'wb-field'),'input');
    input.type='number'; input.required=true; input.value=String(value);
    input.min=String(min); input.max=String(max); input.step='1';
    return input;
}

// 轨道显示首轮，时间坐标包含同级错峰。始终只写基本延迟，避免拖动后重复加错峰。
function timeBar(parent:Element,row:Row,track:AnimationTrack,span:number,save:(delay:number)=>void) {
    const rail = element(parent,'div','','wb-page-motion-rail');
    const bar = element(rail,'button','','wb-page-motion-bar');
    bar.type='button'; bar.disabled=row.locked;
    bar.setAttribute('role','slider');
    bar.setAttribute('aria-label',wbFormat(wbText('pmShift','调整 {name} 的延迟（毫秒）'),{name:row.title}));
    bar.setAttribute('aria-valuemin','0'); bar.setAttribute('aria-valuemax','120000');
    bar.style.width=(duration(track)*100/span)+'%';
    const initial=track.delayMs || 0, base=stagger(row,track);
    let delay=initial, anchor=0;
    const timing=element(parent,'output','','wb-page-motion-time');
    const preview=(value:number)=>{
        delay=Math.max(0,Math.min(120000,value));
        bar.style.left=((delay+base)*100/span)+'%';
        bar.setAttribute('aria-valuenow',String(delay));
        timing.textContent=wbFormat(wbText('pmPeriod','{start}–{end} ms'),{start:base+delay,end:base+delay+duration(track)});
    };
    preview(initial);
    bar.onpointerdown=e=>{
        if(e.button!==0 || !e.isPrimary) return;
        anchor=e.clientX; bar.setPointerCapture(e.pointerId);
    };
    bar.onpointermove=e=>{
        if(!bar.hasPointerCapture(e.pointerId)) return;
        const shift=Math.round((e.clientX-anchor)*span/rail.clientWidth/10)*10;
        preview(Math.min(Math.max(initial,span-base-duration(track)),initial+shift));
    };
    bar.onpointerup=e=>{
        if(bar.hasPointerCapture(e.pointerId) && delay!==initial) save(delay);
    };
    bar.onlostpointercapture=()=>preview(initial);
    bar.onkeydown=e=>{
        if(!['ArrowRight','ArrowLeft','Home','End'].includes(e.key)) return;
        e.preventDefault();
        const delta=(e.key==='ArrowRight'?1:-1)*(e.shiftKey?100:10);
        preview(e.key==='Home'?0:e.key==='End'?120000:initial+delta);
        if(delay!==initial) save(delay);
    };
}

export function pageMotion(ctx:ControlContext):void {
    const {self,node,panel}=ctx;
    const root=element(panel,'details','','wb-page-motion');
    element(root,'summary',wbText('pmTitle','整页动画编排'));
    let chosen=new Set(self.selectedIds?.length ? self.selectedIds : [node.id]);
    const controls=element(root,'div','','wb-page-motion-controls');
    let rendered=false;
    root.ontoggle=()=>{if(root.open && !rendered) setup();};
    root.addEventListener('wb-motion-change',()=>{if(rendered) draw();});
    let status:HTMLElement, list:HTMLElement, total:HTMLElement, ruler:HTMLElement;
    let step:HTMLInputElement, group:HTMLSelectElement, library:HTMLSelectElement;
    let rows:Row[]=[];
    function setup() {
        rendered=true;
        motionPlayer({...ctx,panel:controls},'page');
        element(controls,'p',wbText('pmHelp','勾选图层后套用组合。再次套用只替换组合轨道。轨道优先于入场和循环效果，同一属性以后面的轨道为准。'),'wb-field-hint');
        group=pick(controls,wbText('pmGroup','快速选择'),'selection',[
            ['selection',wbText('pmSelection','当前选区')],['tree',wbText('pmTree','当前层和所有子层')],
            ['children',wbText('pmChildren','直接子层')],['siblings',wbText('pmSiblings','同级图层')],
            ['animated',wbText('pmAnimated','已有轨道的图层')],['all',wbText('pmAll','所有可编辑图层')],['none',wbText('pmNone','取消全选')],
            ['custom',wbText('pmCustom','手动选择')]
        ]);
        group.options[group.options.length-1].disabled=true;
        group.onchange=()=>{
            const active=rows.find(r=>r.node.id===node.id);
            const selection=new Set(self.selectedIds?.length ? self.selectedIds : [node.id]);
            chosen=new Set(rows.filter(r=>!r.locked && (
                group.value==='selection'?selection.has(r.node.id):
                group.value==='tree'?inGroup(r,node.id):
                group.value==='children'?r.parent===active:
                group.value==='siblings'?r.parent===active?.parent:
                group.value==='animated'?r.tracks.length>0:group.value==='all'
            )).map(r=>r.node.id));
            draw();
        };
        const grid=element(controls,'div','','wb-page-motion-pair');
        library=pick(grid,wbText('pmLibrary','组合预设'),'cascade',[
            ['cascade',wbText('pmCascade','依次升起')],['nested',wbText('pmNested','父层淡入 · 子层聚焦')],
            ['together',wbText('pmTogether','同步柔焦')],['view',wbText('pmView','滚动浮现')],
            ['stage',wbText('pmStage','舞台远近景')]
        ]);
        step=numberField(grid,wbText('pmStep','间隔 (ms)'),120,0,5000);
        const hint=element(controls,'p','','wb-field-hint');
        const describe=()=>{
            step.disabled=library.value!=='cascade' && library.value!=='nested';
            hint.textContent=library.value==='stage'?wbText('pmStageHelp','请在同一滚动舞台的唯一子容器中选择至少两层。首层为远景，其余为前景。'):
                library.value==='nested'?wbText('pmNestHelp','从选中父层开始，每深入一级延后一个间隔。'):
                library.value==='cascade'?wbText('pmOrder','按页面顺序依次播放，间隔设为零可同步播放。'):'';
        };
        library.onchange=describe; describe();
        const tools=element(controls,'div','','wb-page-motion-pair');
        button(tools,wbText('pmApply','套用组合'),()=>apply(false));
        button(tools,wbText('pmClear','清除组合'),()=>apply(true));
        status=element(controls,'p','','wb-field-hint');status.setAttribute('role','status');
        total=element(controls,'strong');
        element(controls,'p',wbText('pmDrag','拖动色条或按左右键移动首轮动画。时间已计入同级错峰。滚动轨道按进度播放。'),'wb-field-hint');
        ruler=element(controls,'div','','wb-page-motion-ruler');
        list=element(controls,'div','','wb-page-motion-list');
        draw();
    }
    function announce() {
        total.textContent=wbFormat(wbText('pmCount','已选 {count} 层，共 {total} 层'),{count:chosen.size,total:rows.length});
    }
    function apply(clear:boolean) {
        const targets=rows.filter(r=>chosen.has(r.node.id));
        if(!targets.length){ status.textContent=wbText('pmChoose','请先选择可编辑图层。'); return; }
        if(!clear && !step.reportValidity()) return;
        const kind=library.value;
        if(!clear && kind==='stage' && (targets.length<2 || !stageFor(targets[0]) || targets.some(r=>stageFor(r)!==stageFor(targets[0])))) {
            status.textContent=wbText('pmStageHelp','请在同一滚动舞台的唯一子容器中选择至少两层。首层为远景，其余为前景。'); return;
        }
        const changes=new Map<Row,AnimationTrack[]>();
        targets.forEach((row,i)=>{
            const tracks=row.tracks.filter(t=>t.id!==presetID);
            if(!clear){
                let depth=0;
                for(let p=row.parent; p; p=p.parent) if(chosen.has(p.node.id)) depth++;
                const track=recipe(kind==='stage'?(i?'near':'far'):kind==='nested'?(depth?'focus':'fade'):kind==='together'?'focus':'lift');
                track.id=presetID;
                track.staggerMs=0;
                track.delayMs=step.disabled?0:step.valueAsNumber*(kind==='cascade'?i:depth);
                if(kind==='view') track.scroll={scrub:true,once:false};
                tracks.push(track);
            }
            if(JSON.stringify(tracks)!==JSON.stringify(row.tracks)) changes.set(row,tracks);
        });
        commit(changes);
    }
    function commit(changes:Map<Row,AnimationTrack[]>,focus?:HTMLButtonElement) {
        if(!root.isConnected || self.selectedId!==node.id || self.busy) return;
        if(!changes.size){ status.textContent=wbText('pmSame','所选图层没有变化。'); return; }
        // 写前按当前文档复核层级、锁定、节点实例和轨道，避免失效的拖动覆盖撤销或来自另一面板的编辑。
        const live=pageRows(self.doc.root);
        if(live.length!==rows.length || live.some((r,i)=>r.node!==rows[i].node || r.depth!==rows[i].depth ||
            r.locked!==rows[i].locked || r.stage!==rows[i].stage || r.paused!==rows[i].paused ||
            JSON.stringify(r.tracks)!==JSON.stringify(rows[i].tracks))) {
            draw(); status.textContent=wbText('pmChanged','图层已更新，请重新确认选择。'); return;
        }
        for(const [r,tracks] of changes){
            if(!rows.includes(r) || r.locked || !canEditInspectorFields(self,r.node,[path])) return;
            if(tracks.length>maxTracks || frameCount(tracks)>maxFrames || tracks.some(t=>t.delayMs>120000)) {
                status.textContent=wbFormat(wbText('pmLimit','{name} 超出 24 轨、40 帧或 120 秒延迟限制。本次未修改任何图层。'),{name:r.title}); return;
            }
        }
        const index=focus?Array.from(list.querySelectorAll('.wb-page-motion-bar')).indexOf(focus):-1;
        self.snapshot();
        for(const [r,tracks] of changes) {
            set({...ctx,node:r.node},path,tracks.length?structuredClone(tracks):undefined);
            unbindBoundProp(r.node,path);
        }
        self.renderTree(); self.refreshCanvas(); self.renderUI();
        if([...changes.keys()].some(r=>r.node.id===node.id)) panel.querySelector('.wb-motion-timeline')?.dispatchEvent(new Event('wb-motion-change'));
        draw();
        if(index>=0) list.querySelectorAll<HTMLButtonElement>('.wb-page-motion-bar')[index]?.focus({preventScroll:true});
        status.textContent=wbFormat(wbText('pmDone','已更新 {count} 个图层，可一次撤销。'),{count:changes.size});
    }
    function draw() {
        rows=pageRows(self.doc.root);
        chosen=new Set(rows.filter(r=>!r.locked && chosen.has(r.node.id)).map(r=>r.node.id));
        announce(); status.textContent='';
        let span=2000;
        for(const r of rows) for(const t of r.tracks) if(!scroll(t)) span=Math.max(span,start(r,t)+duration(t)+500);
        span=Math.ceil(span/500)*500;
        ruler.replaceChildren();
        for(const s of [0,.5,1]) element(ruler,'span',String(span*s/1000)+'s');
        const top=list.scrollTop;
        const labels=motionLabels();
        list.replaceChildren();
        for(const row of rows) {
            const line=element(list,'div','','wb-page-motion-row');
            const head=element(line,'div','','wb-page-motion-head');
            head.style.paddingInlineStart=Math.min(row.depth,6)*8+'px';
            const check=element(head,'input'); check.type='checkbox'; check.disabled=row.locked;
            check.setAttribute('aria-label',wbFormat(wbText('pmPick','选择 {name}'),{name:row.title}));
            check.checked=chosen.has(row.node.id);
            check.onchange=()=>{
                if(check.checked) chosen.add(row.node.id); else chosen.delete(row.node.id);
                group.value='custom'; announce(); status.textContent='';
            };
            const jump=button(head,row.title,()=>self.select(row.node.id));
            jump.title=wbFormat(wbText('pmEdit','编辑 {name}'),{name:row.title});
            if(row.locked) element(head,'small',wbText('pmLocked','只读'));
            if(row.paused) element(head,'small',wbText('pmPaused','已停用'));
            row.tracks.forEach((track,i)=>{
                const save=(delta:Partial<AnimationTrack>)=>{
                    const next=row.tracks.slice();
                    next[i]={...track,...delta};
                    commit(new Map([[row,next]]),line.querySelectorAll<HTMLButtonElement>('.wb-page-motion-bar')[barIndex]);
                };
                const barIndex=line.querySelectorAll('.wb-page-motion-bar').length;
                if(scroll(track)){
                    element(line,'small',wbFormat(wbText('pmProgress','{track} · {mode}'),{track:labels.describe(track,i),
                        mode:track.scroll?.trigger==='section'?wbText('mtStage','跟随舞台'):track.scroll?.once?wbText('mtEntry','进入视口'):wbText('mtView','随滚动')}),'wb-page-motion-progress');
                    return;
                }
                const editor=element(line,'details');
                element(editor,'summary',labels.describe(track,i));
                editor.ontoggle=()=>{
                    if(!editor.open || editor.children.length>1 || row.locked) return;
                    const fields=element(editor,'div','','wb-page-motion-pair');
                    const delay=numberField(fields,wbText('mtDelay','延迟 (ms)'),track.delayMs||0,0,120000);
                    const length=numberField(fields,wbText('mtDuration','时长 (ms)'),duration(track),1,120000);
                    button(editor,wbText('pmSave','更新时间'),()=>{
                        if(delay.reportValidity() && length.reportValidity()) save({delayMs:delay.valueAsNumber,durationMs:length.valueAsNumber});
                    });
                };
                timeBar(line,row,track,span,delayMs=>save({delayMs}));
            });
        }
        list.scrollTop=top;
    }
}
