import { wbText } from '../editor/i18n.js';
import { motionChoices } from './generated-contracts.js';
import type { getHost, meta } from '../editor/core.js';
import type { EditorInstance } from '../../../../../pkg/builder/editor/src/js/editor/instance.ts';
import type { ComponentNode } from '../../../../../pkg/builder/editor/src/js/editor/contracts.ts';

function plain(value: unknown, limit: number): string {
    if (typeof value !== 'string' || !value.trim() || value.length > limit || /[<>]/.test(value)) throw Error();
    return value.trim();
}

function readDraft(stream: string) {
    let text = '', done = false;
    for (const line of stream.split('\n')) {
        if (!line.startsWith('data: ')) continue;
        const part: unknown = JSON.parse(line.slice(6));
        if (!part || typeof part !== 'object' || !('kind' in part)) throw Error();
        if (part.kind === 'text' && 'text' in part && typeof part.text === 'string') text += part.text;
        else if (part.kind === 'done') done = true;
        else throw Error();
    }
    if (!done) throw Error();
    const data: unknown = JSON.parse(text.trim().replace(/^```(?:json)?\s*/i,'').replace(/\s*```$/,''));
    const doc=record(data);
    const seo={title:plain(doc.title,100),description:plain(doc.description,280),focusKeyword:plain(doc.keyword,60)};
    const colors=record(doc.palette);
    // 限定不透明纯色和相对亮度，避免模型色板降低文字对比度。
    const palette={
        ink:color(colors.ink,false,'#172437'),accent:color(colors.accent,false,'#125545'),
        paper:color(colors.paper,true,'#f4f5f6'),highlight:color(colors.highlight,true,'#ffe496'),white:'#ffffff'
    };
    return {seo,palette,sections:array(doc.sections,12)};
}

function record(value:unknown):Record<string,unknown> {
    if (!value || typeof value!=='object' || Array.isArray(value)) throw Error();
    return value as Record<string,unknown>;
}
function array(value:unknown,max:number):unknown[] {
    if (!Array.isArray(value)||!value.length||value.length>max) throw Error();
    return value;
}
function color(value:unknown,light:boolean,fallback:string) {
    if (typeof value!=='string'||!/^#[a-f0-9]{6}$/i.test(value)) return fallback;
    const lum=[.2126,.7152,.0722].reduce((sum,w,i)=>{
        const c=parseInt(value.slice(1+2*i,3+2*i),16)/255;
        return sum+w*(c<=.04045?c/12.92:((c+.055)/1.055)**2.4);
    },0);
    return (light?lum>=.64:lum<=.10)?value:fallback;
}
function block(type: string, props: Record<string,unknown>, children?: ComponentNode[]): ComponentNode {
    return {id:crypto.randomUUID(),type:'core.'+type,props,children};
}

const dim = (desktop:string, mobile=desktop, tablet=desktop) => ({desktop, tablet, mobile});
const space = (vertical:string,horizontal=vertical) => ({top:vertical,bottom:vertical,left:horizontal,right:horizontal});
const margin = {desktop:space('0px')};
const pad = (y:string,x:string,mobile:string) => ({desktop:space(y,x),tablet:space(y,'32px'),mobile:space(mobile,'20px')});
const column = (gap:string) => ({engine:'flex',flex:{direction:dim('column'),gap:dim(gap)}});
function grid(n:number, gap:string, preset='') {
    return {engine:'grid',grid:{columns:{desktop:n,tablet:Math.min(n,2),mobile:1},
        preset:dim(preset,''),columnGap:dim(gap,'16px'),rowGap:dim(gap,'20px')}};
}
const roundBox = (value:string) => ({desktop:{topLeft:value,topRight:value,bottomRight:value,bottomLeft:value}});
function box(children:ComponentNode[],layout:object,advanced:object={},tag='div') {
    return block('container',{tag,layout,advanced:{padding:{desktop:space('0px')},...advanced}},children);
}
function copy(text:string,color:string,size:number,mobile:number,tag='p') {
    const isTitle = tag.startsWith('h');
    const advanced = {
        margin, color: {desktop: color}, lineHeight: {desktop: isTitle ? '1.23' : '1.75'},
        fontSize: dim(size+'px',mobile+'px',Math.round((size+mobile)/2)+'px'),
        ...(isTitle ? {fontWeight: {desktop: '700'}} : {})
    };
    return block(isTitle?'heading':'text',{text,advanced,
        ...(isTitle?{tag}:{mode:'plaintext',plainTag:tag,paragraphSpacing:'0px'})});
}

const icons=new Set(['book-open','graduation-cap','cpu','briefcase','utensils','compass','palette','leaf','shopping-bag','landmark','building-2','stethoscope']);
function hasHeading(nodes:ComponentNode[]):boolean {
    return nodes.some(n=>(n.type==='core.heading' && n.props?.tag==='h1') || hasHeading(n.children || []));
}

function motionValue(field:keyof typeof motionChoices, value:unknown) {
    const choices:readonly string[]=motionChoices[field];
    return typeof value==='string' && choices.includes(value) ? value : undefined;
}

function sectionMotion(section:Record<string,unknown>) {
    const scrollStory=motionValue('scrollStory',section.scrollStory);
    if (scrollStory && scrollStory!=='stage') return {interaction:{scrollStory}};
    const entrance=motionValue('entrance',section.entrance);
    if (!entrance) return {};
    const entranceEasing=motionValue('entranceEasing',section.entranceEasing);
    return {interaction:{scrollReveal:'reveal',entrance,...(entranceEasing?{entranceEasing}:{})}};
}

function arrival(index:number) {
    // 长列表限制错峰距离，让最后一项也能在进入视口后及时显示。
    const delay=Math.min(index*4,12);
    return {
        name:'arrival',easing:'ease-out',
        scroll:{scrub:true,start:`cover ${delay}%`,end:`cover ${delay+32}%`},
        frames:[
            {offset:0,opacity:'0.18',transform:'translateY(54px)'},
            {offset:100,opacity:'1',transform:'translateY(0px)'}
        ]
    };
}

// AI 决定每层组合，编辑器只接受已知组件和经过校验的内容字段。
function composePage(draft:ReturnType<typeof readDraft>,hasTitle:boolean) {
    const {ink,accent,paper,highlight,white}=draft.palette;
    let count=0,headlines=0,hasSection=false;
    function group(raw:unknown,depth:number,parent:string,sectionIndex=0):ComponentNode {
        const g=record(raw);
        const bg=g.tone==='ink'?ink:g.tone==='accent'?accent:g.tone==='paper'?paper:
            g.tone==='highlight'?highlight:g.tone==='white'?white:parent;
        const outer=depth===0, inset=!outer&&bg!==parent;
        const tight=g.space==='tight',airy=g.space==='airy';
        const gap=tight?'12px':airy?'40px':outer?'28px':'18px';
        const cols=g.layout==='four'?4:g.layout==='three'?3:
            ['split','left','right'].includes(String(g.layout))?2:1;
        const layout=cols===1?column(gap):grid(cols,gap,g.layout==='left'?'2-1':g.layout==='right'?'1-2':'');
        const stagger=sectionIndex>0 && g.motion==='stagger';
        const children=array(g.children,24).map((item,index)=>{
            try {
                const input=record(item);
                const child=node(input,depth+1,bg);
                const interaction:Record<string,unknown>={};
                for (const field of ['hoverEffect','activeEffect','pointerEffect','loopEffect'] as const) {
                    const effect=motionValue(field,input[field]);
                    if (effect) interaction[field]=effect;
                }
                // 轨道在终帧仍占用 transform，和悬停、按压等反馈分层。
                const separate=stagger && Object.keys(interaction).length>0;
                if (stagger && !separate) interaction.animationTracks=[arrival(index)];
                if (Object.keys(interaction).length) {
                    const props=child.props ??= {};
                    props.advanced={...record(props.advanced ?? {}),interaction};
                }
                if (separate) return box([child],column('0px'),{
                    minWidth:dim('0px'),interaction:{animationTracks:[arrival(index)]}
                });
                return child;
            }
            catch (err) {
                const kind=record(item).type;
                if (typeof kind==='string' && /^[a-z]{1,20}$/.test(kind)) console.warn(wbText('wbAiInvalid', 'AI 组件校验失败'),kind);
                throw err;
            }
        });
        if (!outer) return box(children,layout,
            {minWidth:dim('0px'),...(inset?{backgroundColor:dim(bg),radius:roundBox('16px'),padding:pad('26px','26px','18px')}:{})});
        const content=box(children,layout,{
            maxWidth:dim(g.width==='reading'?'760px':'1140px'),width:dim('100%'),alignSelf:'center',minWidth:dim('0px')
        });
        return box([content],column('0px'),{backgroundColor:dim(bg),
            ...(sectionIndex>0 && !stagger ? sectionMotion(g) : {}),
            padding:pad(tight?'22px':airy?'74px':'44px','6%',tight?'16px':'28px')},'section');
    }
    function node(raw:unknown,depth:number,bg:string):ComponentNode {
        if (++count>80||depth>6) throw Error();
        const n=record(raw);
        const dark=bg===ink||bg===accent,fg=dark?white:ink;
        const text=(max=2400)=>plain(n.text,max);
        const surface=(widget:ComponentNode)=>dark||bg===highlight?
            box([widget],column('0px'),{backgroundColor:dim(white),radius:roundBox('14px'),minWidth:dim('0px'),padding:pad('24px','24px','16px')}):widget;
        switch(n.type) {
            case 'stack':case 'group':return group(n,depth,bg);
            case 'headline':
                if (++headlines>1) throw Error();
                return copy(text(120),fg,depth===1?58:46,32,hasTitle?'h2':'h1');
            case 'heading':hasSection=true;return copy(text(160),fg,32,24,hasTitle?'h3':'h2');
            case 'subheading':return copy(text(160),fg,22,20,hasSection?(hasTitle?'h4':'h3'):(hasTitle?'h3':'h2'));
            case 'text':return copy(text(),fg,17,16);
            case 'lead':return copy(text(600),fg,22,18);
            case 'badge':return block('badge',{advanced:{alignSelf:'start',width:dim('fit-content')},text:text(50),color:dark?highlight:accent,textColor:dark?ink:white,variant:'solid'});
            case 'button':{
                const variant=typeof n.variant==='string'&&['solid','outline','soft','ghost'].includes(n.variant)?n.variant:'solid';
                const size=typeof n.size==='string'&&['sm','md','lg'].includes(n.size)?n.size:'md';
                const href=typeof n.href==='string'&&/^\/[A-Za-z0-9/-]{0,200}$/.test(n.href)?n.href:'';
                const anchor=typeof n.anchor==='string'&&/^[A-Za-z][A-Za-z0-9_-]{0,63}$/.test(n.anchor)?n.anchor:'';
                const action=href?'internal':anchor?'anchor':'internal';
                const value=href||anchor||'/';
                const advanced:Record<string,unknown>={alignSelf:'start'};
                if (variant==='solid') {
                    advanced.backgroundColor={desktop:dark?highlight:accent};
                    advanced.color={desktop:dark?ink:white};
                } else if (variant==='outline'||variant==='ghost') {
                    advanced.color={desktop:fg};
                }
                return block('button',{text:text(60),action,value,variant,size,advanced});
            }
            case 'divider':return block('divider',{style:'solid',color:dark?highlight:accent});
            case 'icon': {
                const name=plain(n.name,40);
                if (!icons.has(name)) throw Error();
                return block('icon',{iconName:name,color:dark?highlight:accent,advanced:{width:dim('68px','42px'),height:dim('68px','42px')}});
            }
            case 'quote':return surface(block('quote',{text:text(1000),author:n.author?plain(n.author,100):''}));
            case 'statcard':return surface(block('statcard',{label:plain(n.label,100),value:plain(typeof n.value==='number'?String(n.value):n.value,60),accentColor:accent,variant:'outline'}));
            case 'card':return surface(block('card',{title:plain(n.title,80),titleTag:'h3',text:text(500),
                cornerPeel:true,cardBg:white,titleColor:ink,textColor:ink}));
            case 'announcementbar':return block('announcementbar',{text:text(100),dismissible:true,bgColor:dark?highlight:accent,textColor:dark?ink:white});
            case 'dialog':case 'bottomsheet':
                return surface(block(n.type,{trigger:plain(n.trigger,40),title:plain(n.title,80),content:text(800),overlay:true,
                    titleColor:ink,textColor:ink,triggerColor:accent}));
            case 'datalist':return surface(block('datalist',{dividers:true,striped:true,accentColor:accent,items:array(n.items,20).map(v=>{
                const item=record(v);
                return {id:crypto.randomUUID(),label:plain(item.label,80),text:plain(item.text,240)};
            })}));
            case 'glassmetrics':{
                const items=array(n.items,8).map(v=>{
                    const item=record(v);
                    return {id:crypto.randomUUID(),title:plain(item.title,60),value:plain(item.value,40)};
                });
                return surface(block('glassmetrics',{items,columns:Math.min(items.length,4),accentColor:accent}));
            }
            case 'pricingtoggle':{
                const stripPeriod=(v:unknown)=>plain(v,20).replace(/\s*\/\s*(?:月|年|month|year|mo|yr)\s*$/i,'').trim();
                const plans=array(n.plans,4).map(v=>{
                    const plan=record(v);
                    return {id:crypto.randomUUID(),name:plain(plan.name,40),monthlyPrice:stripPeriod(plan.monthlyPrice),
                        yearlyPrice:stripPeriod(plan.yearlyPrice),features:plain(plan.features,600)};
                });
                return surface(block('pricingtoggle',{plans,columns:plans.length,monthlyPeriodText:wbText('wbPerMonth', '/月'),yearlyPeriodText:wbText('wbPerYear', '/年'),
                    activeColor:accent,priceColor:ink,cardBg:white}));
            }
            case 'infobox':return surface(block('infobox',{title:plain(n.title,100),text:text(900),titleColor:ink,textColor:ink,iconColor:accent}));
            case 'progress':
                if (typeof n.value!=='number'||!Number.isInteger(n.value)||n.value<0||n.value>100) throw Error();
                return surface(block('progress',{label:plain(n.label,80),value:n.value,max:100,showPercent:true,color:accent}));
            case 'barlist':return surface(block('barlist',{mode:'bars',accentColor:accent,items:array(n.items,12).map(v=>{
                const item=record(v);
                if(typeof item.value!=='number'||!Number.isFinite(item.value)||item.value<0) throw Error();
                return {label:plain(item.label,60),value:item.value};
            })}));
            case 'counter':
                if(typeof n.value!=='number'||!Number.isSafeInteger(n.value)||n.value<1||n.value>999999999) throw Error();
                return block('counter',{end:n.value,label:plain(n.label,90),suffix:n.suffix?plain(n.suffix,14):'',duration:1.2,color:dark?highlight:accent,labelColor:fg});
            case 'rating':
                if(typeof n.value!=='number'||!Number.isFinite(n.value)||n.value<0||n.value>5) throw Error();
                return surface(block('rating',{max:5,value:n.value,caption:plain(n.label,80)}));
            case 'shapedivider':{
                const shape=plain(n.shape,20);
                if(!['wave','curve','slope','tilt','triangle','round'].includes(shape)) throw Error();
                return block('shapedivider',{shape,color:dark?highlight:accent,layers:2});
            }
            case 'marquee':{
                const words=array(n.items,10);
                if(words.length<2||(count+=words.length)>80) throw Error();
                return block('marquee',{speed:32,direction:'left',pauseOnHover:true,edgeFade:true},
                    words.map(word=>copy(plain(word,40),fg,22,18)));
            }
            case 'table':{
                const headers=array(n.headers,6).map(v=>plain(v,80));
                if(headers.length<2) throw Error();
                const rows=array(n.rows,50).map(r=>{
                    const row=array(r,6);
                    if(row.length!==headers.length) throw Error();
                    return row.map(v=>plain(typeof v==='number'?String(v):v,320));
                });
                return surface(block('table',{headers,rows,striped:true,bordered:true,thBg:ink,thColor:white}));
            }
            case 'tabs':case 'accordion':{
                const tabs=n.type==='tabs';
                const items=array(n.items,tabs?6:12).map(record);
                if(tabs&&items.length<2) throw Error();
                const panels=items.map(item=>item.children?
                    group({children:item.children},depth+1,white):copy(plain(item.text,1200),ink,17,16));
                return surface(tabs?block('tabs',{tabs:items.map(v=>({label:plain(v.label,60)})),navStyle:'underline',activeColor:accent,panelBg:white,panelPadding:'20px'},panels)
                    :block('accordion',{items:items.map(v=>({title:plain(v.label,120)})),oneOpen:true,activeColor:accent,bgColor:white},panels));
            }
            case 'infoboxcarousel':case 'faq':case 'stepper':case 'timeline':case 'list':{
                const items=array(n.items,12).map(v=>{const i=record(v);return {label:plain(i.label,100),text:plain(i.text,900)};});
                if(n.type==='infoboxcarousel'){
                    if(items.length<2) throw Error();
                    return surface(block('infoboxcarousel',{displayMode:'carousel',perView:Math.min(3,items.length-1),
                        perViewTablet:Math.min(2,items.length-1),perViewMobile:1,showArrows:true,showDots:true,
                        numberColor:accent,titleColor:ink,textColor:ink,cardBg:white,
                        items:items.map((i,index)=>({id:crypto.randomUUID(),visualType:'number',
                            iconText:String(index+1).padStart(2,'0'),title:i.label,content:i.text}))}));
                }
                if(n.type==='faq')return surface(block('faq',{oneOpen:true,variant:'divider',items:items.map(i=>({question:i.label,answer:i.text}))}));
                if(n.type==='stepper')return surface(block('stepper',{current:1,orientation:'vertical',steps:items.map(i=>({label:i.label,desc:i.text}))}));
                if(n.type==='timeline')return surface(block('timeline',{mode:'story',activeIndex:1,items:items.map((v,i)=>({tag:String(i+1).padStart(2,'0'),title:v.label,desc:v.text,color:accent}))}));
                return block('list',{style:'dot',textColor:fg,iconColor:dark?highlight:accent,items:items.map(i=>({text:i.label+' · '+i.text}))});
            }
            default:throw Error();
        }
    }
    const sections=draft.sections.map((s,index)=>group(s,0,white,index));
    if(headlines!==1) throw Error();
    return box(sections,column('0px'),{width:dim('100%')},'article');
}

export function installPageWriter(dialog: HTMLDialogElement, editor: EditorInstance, headers: (extra: Record<string,string>) => Record<string,string>,
    projectId: typeof meta.projectId, submit: ReturnType<typeof getHost>['submitPreview']) {
    const prompt = dialog.querySelector('textarea')!;
    const preview = dialog.querySelector('article')!;
    const frame = dialog.querySelector('iframe')!;
    const apply = dialog.querySelector<HTMLButtonElement>('[data-apply]')!;
    const generate = dialog.querySelector<HTMLButtonElement>('[data-generate]')!;
    let current: AbortController | undefined;
    function reset() {
        current?.abort();
        current = undefined;
        generate.disabled = false;
        apply.disabled = true;
        apply.onclick = null;
        frame.hidden = true;
        frame.onload = null;
        frame.src = 'about:blank';
        preview.replaceChildren();
    }
    dialog.querySelector('[data-close]')?.addEventListener('click', () => dialog.close());
    dialog.addEventListener('close', reset);
    prompt.addEventListener('input', reset);
    generate.onclick = async () => {
        if (!prompt.value.trim()) { prompt.focus(); return; }
        reset();
        let stage='stream';
        const before = JSON.stringify(editor.doc);
        const attempt = current = new AbortController();
        generate.disabled = true;
        preview.textContent = dialog.dataset.wait || '';
        try {
            const res = await fetch(dialog.dataset.stream!, {method:'POST', redirect:'error', headers:headers({'Content-Type':'application/json'}),
                signal:attempt.signal, body:JSON.stringify({input:prompt.value, assistMode:'canvas',projectId})});
            if (!res.ok || !res.headers.get('content-type')?.includes('text/event-stream')) throw Error();
            stage="json";
            const draft = readDraft(await res.text());
            const {seo} = draft;
            if (attempt !== current) return;
            preview.replaceChildren();

            function line(tag: string, text: string) {
                const el = document.createElement(tag);
                el.textContent = text;
                preview.append(el);
            }
            line('strong', seo.title);
            line('p', seo.description);
            line('small', seo.focusKeyword);
            apply.disabled = true;
            frame.hidden = true;
            stage="compose";
            const node = composePage(draft,hasHeading(editor.doc.root));
            const doc = {...editor.doc,settings:{...editor.doc.settings,seo:{...editor.doc.settings.seo,...seo}},root:[...editor.doc.root,node]};
            // 通过真实预览响应加载样式，禁用预览中的脚本和交互。
            stage="preview";
            if (!submit) { preview.textContent = dialog.dataset.error || ''; return; }
            frame.onload = () => {
                if (attempt !== current || frame.contentDocument?.URL === 'about:blank') return;
                if (before !== JSON.stringify(editor.doc) || !frame.contentDocument?.querySelector('.sky-c-' + node.id)) {
                    console.warn(wbText('wbAiPreview', 'AI 页面预览失败'),before !== JSON.stringify(editor.doc)?'changed':'render');
                    preview.textContent = dialog.dataset.error || '';
                    return;
                }
                frame.hidden = false;
                apply.disabled = false;
                apply.onclick = () => {
                    if (before !== JSON.stringify(editor.doc)) {
                        reset();
                        preview.textContent = dialog.dataset.error || '';
                        return;
                    }
                    editor.snapshot();
                    editor.doc.settings.seo = doc.settings.seo;
                    editor.doc.root.push(node);
                    editor.selectedId = '';
                    editor.selectedIds = [];
                    editor.renderTree();
                    editor.syncInspector();
                    editor.refreshCanvas();
                    editor.renderUI();
                    dialog.close();
                };
            };
            submit({...editor,doc},frame);

        } catch {
            if (current === attempt) {
                console.warn(wbText('wbAiGenerate', 'AI 页面生成失败'),stage);
                preview.textContent = dialog.dataset.error || '';
            }
        } finally {
            if (current === attempt) generate.disabled = false;
        }
    };
}
