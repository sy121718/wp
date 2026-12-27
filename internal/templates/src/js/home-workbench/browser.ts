import {bindSnapshot} from './snapshot';
import {responseData} from './protocol';
import type {
    BrowserAcceptedResp, BrowserAudit, BrowserHeading, BrowserClaimReq, BrowserJobResp, BrowserObservation, BrowserResultReq,
} from '../ui/application-json.generated';

const channel = 'gowp.local.browser.v1';
const isObject = (x:unknown):x is Record<string,unknown> => !!x && typeof x==='object' && !Array.isArray(x);
const validToken = (x:unknown):x is string => typeof x === 'string' && /^[a-f0-9]{64}$/.test(x);
const validInteger = (x:unknown, maximum:number) => Number.isSafeInteger(x) && Number(x)>0 && Number(x)<=maximum;
const randomKey = () => Array.from(crypto.getRandomValues(new Uint8Array(32)),n=>n.toString(16).padStart(2,'0')).join('');

function jobData(value:unknown, replay:boolean, full:boolean):Partial<BrowserJobResp>|null {
    if (!isObject(value) || !validToken(value.token)) return null;
    const token=value.token;
    if (replay) {
        if (value.action!=='render'||typeof value.html!=='string'||!value.html||value.html.length>36*1024*1024||
            !validInteger(value.width,1440)||!validInteger(value.height,900)||!validInteger(value.limit,15000)) return null;
        return {token, action:'render',html:value.html,width:Number(value.width),height:Number(value.height),limit:Number(value.limit)};
    }
    if (value.action==='observe'||value.action==='audit') return {token,action:value.action};
    if (value.action==='scroll' && Number.isSafeInteger(value.delta) && validInteger(Math.abs(Number(value.delta)),900)) {
        return {token,action:'scroll',delta:Number(value.delta)};
    }
    if ((value.action==='hover' || (full && value.action==='click')) && typeof value.ref==='string' && /^[a-zA-Z0-9_-]{1,48}$/.test(value.ref)) {
        return {token,action:value.action,ref:value.ref};
    }
    return null;
}

function auditData(raw:unknown):BrowserAudit|undefined {
    const text=(s:unknown,n:number):s is string=>typeof s==='string'&&s.length<=2*n&&Array.from(s).length<=n;
    const color=(s:unknown):s is string=>typeof s==='string'&&/^(?:#[0-9a-f]{6})?$/i.test(s);
    const count=(n:unknown):n is number=>Number.isSafeInteger(n)&&Number(n)>=0&&Number(n)<=10000;
    if(!isObject(raw)||!text(raw.description,360)||!text(raw.fontFamily,80)||typeof raw.truncated!=='boolean'||
        !Array.isArray(raw.headings)||raw.headings.length>32||!Array.isArray(raw.actions)||raw.actions.length>10||
        !count(raw.images)||!count(raw.missingAlt)||raw.missingAlt>raw.images||
        !count(raw.links)||!count(raw.unlabeledLinks)||raw.unlabeledLinks>raw.links||!count(raw.navLinks)||raw.navLinks>raw.links||
        !validInteger(raw.viewportWidth,100000)||!validInteger(raw.contentWidth,100000)||!validInteger(raw.bodyFontSize,300)||
        !color(raw.bodyColor)||!color(raw.background))return;
    const headings:BrowserHeading[]=[];
    const actions:string[]=[];
    for(const heading of raw.headings) {
        if(!isObject(heading)||!validInteger(heading.level,6)||!text(heading.text,120))return;
        headings.push({level:Number(heading.level),text:heading.text});
    }
    for(const action of raw.actions) {
        if(!text(action,80)||!action.trim())return;
        actions.push(action);
    }
    return {description:raw.description,headings,actions,images:raw.images,missingAlt:raw.missingAlt,
        links:raw.links,unlabeledLinks:raw.unlabeledLinks,navLinks:raw.navLinks,viewportWidth:Number(raw.viewportWidth),
        contentWidth:Number(raw.contentWidth),bodyFontSize:Number(raw.bodyFontSize),bodyColor:raw.bodyColor,
        background:raw.background,fontFamily:raw.fontFamily,truncated:raw.truncated};
}

function browserResult(response:unknown,action:string,origin:string):unknown {
    if (!isObject(response)||response.ok!==true||!isObject(response.result))return;
    const data=response.result;
    if (action==='render') {
        if (typeof data.png!=='string'||data.png.length>28*1024*1024||!data.png.startsWith('iVBORw0KGgo')||
            !isObject(data.observation)||!Array.isArray(data.observation.sections)||data.observation.sections.length>64)return;
        return {observation:data.observation,png:data.png};
    }
    if (typeof data.url!=='string'||!data.url.startsWith(origin+'/')||/[?#]/.test(data.url)||
        typeof data.title!=='string'||data.title.length>300||typeof data.text!=='string'||data.text.length>5000||
        !Array.isArray(data.refs)||data.refs.length>32||(action==='click'&&data.confirmed!==true))return;
    if(action==='audit') {
        const audit=auditData(data.audit);
        if(!audit||data.text!==''||data.refs.length||data.confirmed)return;
        return {url:data.url,title:data.title,text:'',refs:[],audit} satisfies BrowserObservation;
    }
    const refs:NonNullable<BrowserObservation['refs']>=[];
    for (const item of data.refs) {
        if (!isObject(item)||typeof item.ref!=='string'||!/^[a-zA-Z0-9_-]{1,48}$/.test(item.ref)||
            typeof item.role!=='string'||!['link','summary','text'].includes(item.role)||typeof item.label!=='string'||item.label.length>250)return;
        refs.push({ref:item.ref,role:item.role,label:item.label});
    }
    return {url:data.url,title:data.title,text:data.text,refs,confirmed:action==='click'} satisfies BrowserObservation;
}

type Turn = {key:string; origin:string; poll():void; close():void};
export interface BrowserLink {
    snapshot:ReturnType<typeof bindSnapshot>;
    resetConsent():void;
    consented():boolean;
    allowed(enabled:boolean):void;
    start(project:string,site:string,replay:boolean,full:boolean,signal:AbortSignal):Turn|undefined;
}

export function bindBrowser(host:HTMLElement, csrf:()=>string,scope:Parameters<typeof bindSnapshot>[1],consentChanged:()=>void):BrowserLink {
    const snapshot=bindSnapshot(host,scope);
    const box=host.querySelector<HTMLDetailsElement>('[data-wb-browser]');
    const status=box?.querySelector<HTMLElement>('[data-wb-browser-status]');
    const use=box?.querySelector<HTMLInputElement>('[data-wb-browser-use]');
    const consent=box?.querySelector<HTMLElement>('[data-wb-browser-consent]');
    const install=box?.querySelector<HTMLElement>('[data-wb-browser-install]');
    const diagnose=box?.querySelector<HTMLButtonElement>('[data-wb-browser-diagnose]');
    const disconnect=box?.querySelector<HTMLButtonElement>('[data-wb-browser-disconnect]');
    const replayStatus=host.querySelector<HTMLElement>('[data-replica-browser]');
    let ready=false, target='', allowed=true;
    const pending=new Map<string,(data:unknown)=>void>();
    let current:Turn|undefined;
    function update(connected:boolean, origin:string) {
        if (!box||!use||!status||!disconnect||!consent)return;
        // 重新授权到相同来源的另一标签页也必须重新勾选。
        const revoked=!!use.checked;
        use.checked=false;
        if (!connected)current?.close();
        const changed=ready!==connected||target!==origin;
        ready=connected;
        snapshot.connection(connected,!!origin);
        if(install)install.hidden=connected;
        target=origin;
        disconnect.hidden=!ready;
        consent.hidden=!target;
        use.disabled=!target||!allowed;
        status.textContent=(ready?status.dataset.on:status.dataset.off)||'';
        if (target)status.textContent+=' · '+target;
        if (target)box.open=true;
        box.dataset.link=ready?'connected':'offline';
        if(changed||revoked)consentChanged();
        if (replayStatus)replayStatus.textContent=(ready?replayStatus.dataset.on:replayStatus.dataset.off)||'';
    }
    function send(kind:string,turn='',job?:Partial<BrowserJobResp>):Promise<unknown> {
        return new Promise(resolve=>{
            const id=randomKey();
            const timer=window.setTimeout(()=>finish(null),kind==='job'?29000:2000);
            function finish(data:unknown) {
                clearTimeout(timer);
                pending.delete(id);
                resolve(data);
            }
            pending.set(id,finish);
            window.postMessage({channel,from:'workbench',kind,turn,job,id},location.origin);
        });
    }
    function receive(event:MessageEvent<unknown>) {
        if(!host.isConnected || event.source!==window || event.origin!==location.origin || !isObject(event.data))return;
        const data=event.data;
        if(data.channel!==channel||data.from!=='extension')return;
        if(data.kind==='snapshotStart'||data.kind==='snapshot'||data.kind==='snapshotCancel') {
            const reason=snapshot.receive(data);
            if(data.kind!=='snapshotCancel'&&validToken(data.id))window.postMessage({
                channel,from:'workbench',kind:'snapshotAck',id:data.id,ok:!reason,reason,
            },location.origin);
            return;
        }
        if(data.kind==='status' && typeof data.admin==='string' && typeof data.target==='string') {
            const connected=data.admin===location.origin;
            const origin=connected&&/^https:\/\/[a-z0-9.-]+$/i.test(data.target)?data.target:'';
            update(connected,origin);
        }
        if(typeof data.id==='string')pending.get(data.id)?.(data);
    }
    if (box) {
        update(false,'');
        use?.addEventListener('change',consentChanged);
        window.addEventListener('message',receive);
        window.addEventListener('pagehide',()=>{
            update(false,'');
            window.removeEventListener('message',receive);
        },{once:true});
        void send('status');
        disconnect?.addEventListener('click',()=>{update(false,'');void send('disconnect');});
    }
    return {
        snapshot,
        resetConsent(){if(use)use.checked=false;},
        consented:()=>ready&&!!target&&!!use?.checked&&allowed,
        allowed(enabled) {
            allowed=enabled;
            if(diagnose)diagnose.disabled=!enabled||!target;
            if(use) {
                use.disabled=!enabled||!target;
                if(!enabled)use.checked=false;
            }
        },
        start(projectId,siteId,replay,full,signal) {
            if(!box || !ready || signal.aborted || current || (!replay && (!target||!use?.checked)))return;
            if(use)use.checked=false;
            const browserKey=randomKey();
            const turn=randomKey();
            const payload:BrowserClaimReq={projectId,siteId,browserKey};
            const origin=target;
            const controller=new AbortController();
            async function post(endpoint:string,body:BrowserClaimReq|BrowserResultReq) {
                return responseData(await fetch(endpoint,{
                    method:'POST',credentials:'same-origin',redirect:'error',cache:'no-store',
                    headers:{'Content-Type':'application/json','X-CSRF-Token':csrf()},
                    body:JSON.stringify(body),signal:controller.signal,
                }));
            }
            async function poll(){
                if(!replay){
                    const answer=await send('start',turn);
                    if (!isObject(answer)||answer.ok!==true)throw new Error('turn');
                }
                while(!controller.signal.aborted&&host.isConnected&&ready&&host.dataset.activeTab==='ai'){
                    const raw=await post(box!.dataset.claim!,payload);
                    if (controller.signal.aborted)break;
                    if (isObject(raw)&&Object.keys(raw).length===0)continue;
                    const job=jobData(raw,replay,full);
                    if(!job?.token||!job.action)throw new Error('job');
                    const result=browserResult(await send('job',turn,job),job.action,origin);
                    if(controller.signal.aborted)break;
                    const reply:BrowserResultReq={...payload,token:job.token,ok:!!result,result};
                    const ack=await post(box!.dataset.result!,reply);
                    if(!isObject(ack)||typeof ack.accepted!=='boolean')throw new Error('result');
                    const response:BrowserAcceptedResp={accepted:ack.accepted};
                    if (!response.accepted || !result)break;
                }
            }
            const item:Turn={
                key:browserKey,origin,
                poll(){void poll().catch(()=>item.close());},
                close(){
                    if (current!==item)return;
                    current=undefined;
                    controller.abort();
                    void send('finish',turn);
                },
            };
            current=item;
            signal.addEventListener('abort',item.close,{once:true});
            return item;
        },
    };
}
