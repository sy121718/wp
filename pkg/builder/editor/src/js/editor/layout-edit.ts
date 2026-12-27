import type { ComponentNode, EditorDocument } from './contracts.ts';
import type { Device, EditorInstance } from './instance.ts';
import { MAX_NEST_DEPTH, effective, override } from './geometry.js';
import { locate, contains, height } from './geometry-transaction.js';
import { gridOf, gridCount, gridChoice, setGridChoice } from './grid-layout.js';
import type { GridSettings } from './grid-layout.ts';
import { wbText } from './i18n.js';

type Alloc = (prefix: string) => string;
type Edit = (doc: EditorDocument, alloc: Alloc) => string | undefined;

// 先校验完整的新结构，再保存一次撤销快照。失败不得改变树、当前选中或撤销栈。
function changeLayout(self: EditorInstance, edit: Edit): void {
    if (self.busy || self.immersive) return;
    const next = structuredClone(self.doc);
    const selected = edit(next,self.makeIdAllocator());
    if (!selected || next.root.some(n=>height(n)>MAX_NEST_DEPTH)) {
        self.feedback?.fail('layout', wbText('wbLayReject', '无法调整布局，请检查锁定、层级、定位或所选组件。'));
        return;
    }
    if (JSON.stringify(next.root) === JSON.stringify(self.doc.root)) return;
    self.feedback?.clear('layout');
    self.snapshot();
    self.doc = next;
    self.selectedId = selected;
    self.selectedIds = [selected];
    (self as unknown as { _pendingScrollNodeId?: string })._pendingScrollNodeId = selected;
    self.tab = 'layout';
    self.saveState = 'dirty';
    self.backupDoc();
    self.renderTree();
    self.invalidateInspector();
    self.syncInspector();
    self.refreshCanvas();
    self.renderUI();
}

function locked(node: ComponentNode): boolean {
    return !!node.locked || node.type === 'core.layoutSlot' || !!node.children?.some(locked);
}
function outOfFlow(node: ComponentNode, device: Device): boolean {
    const advanced = node.props?.advanced as Record<string,unknown> | undefined;
    return ['absolute','fixed'].includes(effective(advanced?.position,device));
}
function region(alloc: Alloc, children: ComponentNode[] = []): ComponentNode {
    return {id:alloc('column'), name:wbText('wbLayColumn', '分栏区域'), type:'core.container',children,
        props:{tag:'div',advanced:{padding:{desktop:{top:'0px',right:'0px',bottom:'0px',left:'0px'}}},
            layout:{region:true,engine:'flex',flex:{direction:{desktop:'column'},gap:{desktop:'16px'}}}}};
}
// 仅回收系统生成且未改过的空栏。保留被重命名、设置过属性或绑定过内容的区域。
// 保存重开后字段顺序可能改变，逐字段比较，不能按对象序列化顺序判断。
function sameFields(a:unknown,b:unknown):boolean {
    if (a===b) return true;
    if (!a || !b || typeof a!=='object' || typeof b!=='object') return false;
    const source=a as Record<string,unknown>, expected=b as Record<string,unknown>;
    return Object.keys(a).length===Object.keys(b).length &&
        Object.keys(a).every(key=>Object.hasOwn(expected,key) && sameFields(source[key],expected[key]));
}
function vacant(node:ComponentNode):boolean {
    if (node.children?.length || !(node.props?.layout as {region?:boolean})?.region) return false;
    return sameFields({...node,children:[]},region(()=>node.id));
}
function fitColumn(node:ComponentNode,device:Device) {
    const advanced=node.props?.advanced as Record<string,unknown>|undefined;
    if (!advanced) return;
    const width=effective(advanced.width,device);
    if (/^\d+(?:\.\d+)?%$/.test(width) && parseFloat(width)>0 && parseFloat(width)<100)
        advanced.width=override(advanced.width,device,'100%');
}
export function reclaimColumns(doc:EditorDocument, source:ComponentNode|null, device:Device):void {
    if (!source) return;
    let group=source;
    if (vacant(source)) {
        const at=locate(doc.root,source.id);
        if (!at?.parent || gridOf(at.parent)?.split!=='auto' || at.locked) return;
        at.siblings.splice(at.index,1);
        group=at.parent;
    }
    const grid=gridOf(group);
    if (grid?.split!=='auto') return;
    const length=group.children?.length||0;
    // 桌面自动行随内容收缩。其他设备显式设置的列数不受影响。
    if (grid.columns?.desktop) setGridChoice(grid,'desktop',String(Math.max(1,Math.min(length,3))));
    if (device!=='desktop' && grid.columns?.[device] && grid.columns[device]!>1)
        setGridChoice(grid,device,String(Math.max(1,Math.min(length,3))));
}
function configure(node: ComponentNode, mode: 'manual'|'auto', device: Device): GridSettings {
    const props = node.props ??= {};
    const layout = (props.layout ??= {}) as {engine?:string, grid?:GridSettings};
    layout.engine = 'grid';
    const grid = layout.grid ??= {};
    const firstSplit = !grid.split;
    grid.split = mode;
    grid.columnGap ??= {desktop:'16px'};
    grid.rowGap ??= {desktop:'16px'};
    if (device!=='desktop' && !gridChoice(grid,'desktop')) setGridChoice(grid,'desktop','1');
    if (firstSplit && device!=='mobile' && !gridChoice(grid,'mobile')) setGridChoice(grid,'mobile','1');
    return grid;
}
function makeRegions(node: ComponentNode, alloc: Alloc, count: number, device:Device, firstSplit=true): ComponentNode[] {
    // 分栏区域复用已有容器。普通元素外增加无装饰的容器，避免覆盖自身宽度、圆角和其他设备设置。
    const children = node.children = (node.children||[]).map(child=>{
        // 新落入栏内时才把旧的百分比行宽转成整栏。后续改栏数保留栏与内容在各端的独立宽度。
        if (firstSplit || child.type!=='core.container') fitColumn(child,device);
        return child.type==='core.container'?child:region(alloc,[child]);
    });
    const grid=gridOf(node)!;
    const needed=Math.max(count,...(['desktop','tablet','mobile'] as const).map(d=>gridChoice(grid,d)?gridCount(grid,d):0));
    for(let i=children.length-1;i>=0 && children.length>needed;i--) {
        if(vacant(children[i])) children.splice(i,1);
    }
    while (children.length<count) children.push(region(alloc));
    return children;
}

export function splitContainer(self: EditorInstance,id: string, code: string, tracks?: string): void {
    changeLayout(self,(doc,alloc)=>{
        const at = locate(doc.root,id);
        if (!at || at.locked || at.node.type!=='core.container' || locked(at.node)) return;
        const target = at.node;
        const device = self.device;
        const firstSplit = !gridOf(target)?.split;
        const grid = configure(target,'manual',device);
        if (!setGridChoice(grid,device,code,tracks)) return;
        // 手调栏宽或恢复继承只改变当前断点的比例，不移动子节点。
        if (tracks || !code) return id;
        if (target.children?.some(n=>outOfFlow(n,device))) return;
        const count = gridCount(grid,device);
        makeRegions(target,alloc,count || 1,device,firstSplit);
        return id;
    });
}

export function changeColumn(self:EditorInstance, id:string, op:string):void {
    changeLayout(self,(doc,alloc)=>{
        const at = locate(doc.root,id);
        if (!at || at.locked || !at.parent || locked(at.parent)) return;
        const grid = gridOf(at.parent);
        if (!grid?.split) return;
        const count = gridCount(grid,self.device);
        const children = at.siblings;
        if (!count || at.node.type!=='core.container') return;
        if (op==='merge-column') {
            if (children.length<2 || count<2) return;
            // 合并时相邻两栏进入同一个新容器，旧栏的样式、绑定、子节点及顺序都保留。
            const index = at.index % count === count-1 || at.index===children.length-1 ? at.index-1 : at.index;
            const keep=children.slice(index,index+2).filter(n=>!vacant(n));
            children.splice(index,2,keep.length===1?keep[0]:region(alloc,keep));
        } else {
            if (count>=12 || !['column-left','column-right'].includes(op)) return;
            children.splice(at.index+(op==='column-left'?0:1),0,region(alloc));
        }
        grid.split='manual';
        setGridChoice(grid,self.device,String(count+(op==='merge-column'?-1:1)));
        return at.parent.id;
    });
}

// 侧边拖入在已分栏容器中追加兄弟格。普通元素首次并排时建立一个自适应组。
// 当前端明确指定的栏数优先，自动排满三项后继续换行。
export function dropBeside(self:EditorInstance,targetID:string,side:'left'|'right',insert:ComponentNode|string):void {
    changeLayout(self,(doc,alloc)=>{
        let at=locate(doc.root,targetID);
        if (!at || at.locked || locked(at.node) || outOfFlow(at.node,self.device)) return;
        const src=typeof insert==='string'?locate(doc.root,insert):null;
        let added:ComponentNode;
        if (typeof insert==='string') {
            if (!src || src.locked || locked(src.node) || contains(src.node,targetID) || contains(at.node,insert) ||
                (src.parent && src.parent.type!=='core.container') || outOfFlow(src.node,self.device)) return;
            added = src.node;
            const oldParent=src.parent;
            src.siblings.splice(src.index,1);
            reclaimColumns(doc,oldParent,self.device);
            at=locate(doc.root,targetID);
            if (!at) return;
        } else added=insert;
        const owner=at.parent && locate(doc.root,at.parent.id);
        if (owner && owner.node.children?.length===1 && gridOf(owner.parent)?.split) at=owner;
        const grid=gridOf(at.parent);
        if (grid?.split && at.parent) {
            if (locked(at.parent)) return;
            fitColumn(added,self.device);
            at.siblings.splice(at.index+(side==='left'?0:1),0,added.type==='core.container'?added:region(alloc,[added]));
            if (grid.split==='auto') setGridChoice(grid,self.device,String(Math.min(3,at.siblings.length)));
            return at.parent.id;
        }
        if (at.parent && at.parent.type!=='core.container') return;
        const items=side==='left'?[added,at.node]:[at.node,added];
        const group=region(alloc,items);
        const setup=configure(group,'auto',self.device);
        setGridChoice(setup,self.device,'2');
        makeRegions(group,alloc,2,self.device);
        at.siblings.splice(at.index,1,group);
        return group.id;
    });
}

export function arrangeSelection(self:EditorInstance,mode:string):void {
    changeLayout(self,(doc,alloc)=>{
        const ids=new Set(self.selectedIds);
        const first=locate(doc.root,self.selectedId);
        if(!first || first.locked || !ids.has(first.node.id) || ids.size<2 || (first.parent && first.parent.type!=='core.container'))return;
        const siblings=first.siblings;
        const items=siblings.filter(n=>ids.has(n.id));
        if(items.length!==ids.size || items.some(n=>locked(n)||outOfFlow(n,self.device))) return;
        const index=siblings.indexOf(items[0]);
        const group=region(alloc,items);
        const grid=configure(group,'manual',self.device);
        if (!setGridChoice(grid,self.device,mode==='row'?String(Math.min(12,items.length)):mode==='stack'?'1':mode))return;
        makeRegions(group,alloc,gridCount(grid,self.device),self.device);
        for(let i=siblings.length-1;i>=0;i--)if(ids.has(siblings[i].id))siblings.splice(i,1);
        siblings.splice(index,0,group);
        return group.id;
    });
}
