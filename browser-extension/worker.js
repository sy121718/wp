import {capturePublicSnapshot} from './snapshot.js';
import {render} from './render.js';
import {inspectPublicPage} from './target.js';

const api=chrome;
const state=async()=> (await api.storage.session.get('link')).link || {};
const confirmationURL=api.runtime.getURL('confirm.html');
const popupURL=api.runtime.getURL('popup.html');
const denied=()=>{throw new Error('unavailable')};
const token=/^[0-9a-f]{64}$/;
let running;
let approval;
let writes=Promise.resolve();
function serialized(fn){
    const next=writes.then(fn,fn);
    writes=next.catch(()=>{});
    return next;
}
function adminURL(raw){
    const u=new URL(raw);
    return !u.username&&!u.password&&(u.protocol==='https:'||u.protocol==='http:'&&['localhost','127.0.0.1','[::1]'].includes(u.hostname))&&/^\/admin\/?$/.test(u.pathname);
}
function publicURL(raw){
    const u=new URL(raw);
    return u.protocol==='https:'&&!u.port&&!u.username&&!u.password&&!u.search&&!u.hash&&
        /^[a-z0-9-]+(?:\.[a-z0-9-]+)*\.[a-z]{2,}$/i.test(u.hostname)&&
        !/(?:^|\.)(?:internal|localhost|local|intranet|lan|home|corp|test|invalid|onion)$/i.test(u.hostname)&&
        !/(?:^|\.)(?:admin|mail|cloud|auth|accounts|login|sso|console|drive|docs|chat|bank|banking)\./i.test(u.hostname)&&
        !/(?:^|\/)(?:admin|wp-admin|auth|account|settings|logout|signin|signup|login|register|user|private|dashboard|profile|cart|checkout|order|password|token|payment|billing|inbox|session|pay|reset|personal|customer|oauth|secure|secret|portal|members?)(?:[\/_.-]|$)/i.test(u.pathname)&&
        !/[%@]|[a-z0-9_-]{28,}|\d{8,}/i.test(u.pathname)&&u.pathname.length<=250;
}
async function current(tabId){
    const tab=await api.tabs.get(tabId);
    if(!tab || !tab.url || tab.pendingUrl || tab.incognito)denied();
    return tab;
}
function notify(pair,info){
    if(!pair)return;
    return api.tabs.sendMessage(pair.id,{kind:'status',...info},{documentId:pair.doc}).catch(()=>{});
}
function view(link){
    return {admin:link.admin?.origin||'',target:link.target?.origin||''};
}
async function store(link,previous){
    if(running && (!link.admin||link.admin.doc!==previous?.admin?.doc))running.abort();
    if(approval && (link.target?.doc!==previous?.target?.doc||!link.admin))approval.finish(false);
    await api.storage.session.set({link});
    if(previous?.admin?.doc!==link.admin?.doc)await notify(previous?.admin,view({}));
    await notify(link.admin,view(link));
    await api.action.setBadgeBackgroundColor({color:'#14624d'});
    await api.action.setBadgeText({text:link.target?'TAB':link.admin?'ON':''});
    await api.alarms.clear('target-expiry');
    if(link.target)await api.alarms.create('target-expiry',{when:link.target.expires});
}
async function drop(tabId){
    const link=await state();
    if(link.admin?.id===tabId)await store({},link);
    else if(link.target?.id===tabId)await store({admin:link.admin},link);
}
api.tabs.onRemoved.addListener(id=>{if(running?.source===id)running.abort();return serialized(()=>drop(id))});
api.tabs.onUpdated.addListener((id,change)=>{
    if(!change.status&&!change.url)return;
    if(running?.source===id&&(change.status==='loading'||change.url))running.abort();
    void serialized(async()=>{
        const link=await state();
        if(link.admin?.id===id){
            // 创建任务会更新工作台地址。保留同文档内的历史状态变化，刷新或离开仍撤销。
            if(change.url&&(!adminURL(change.url)||new URL(change.url).origin!==link.admin.origin))return drop(id);
            if(change.status==='complete'){
                const live=await api.tabs.sendMessage(id,{kind:'probe'},{documentId:link.admin.doc}).catch(()=>false);
                if(!live)await drop(id);
            }
            return;
        }
        if(link.target?.id===id&&(change.status==='loading'||change.url))await drop(id);
    });
});
api.tabs.onReplaced.addListener((_,old)=>serialized(()=>drop(old)));
api.alarms.onAlarm.addListener(alarm=>{
    if(alarm.name==='target-expiry')serialized(async()=>{
        const link=await state();
        if(link.target&&link.target.expires<=Date.now())await drop(link.target.id);
    });
});
api.windows.onRemoved.addListener(id=>{if(approval?.window===id)approval.finish(false)});

async function sendSnapshot(message) {
    if(running)denied();
    const task=new AbortController();
    running=task;
    const id=crypto.randomUUID().replaceAll('-','')+crypto.randomUUID().replaceAll('-','');
    const expires=Date.now()+22000;
    let admin,started=false,accepted=false;
    const timer=setTimeout(()=>task.abort(),22000);
    const stopped=new Promise((_,reject)=>task.signal.addEventListener('abort',()=>reject(new Error('snapshotExpired')),{once:true}));
    const run=async()=>{
        const link=await state();
        const tab=await current(message.tabId);
        const origin=new URL(tab.url).origin;
        admin=link.admin;
        if(!admin||admin.id===tab.id||admin.origin===origin||admin.origin!==message.admin||
            tab.url!==message.url||!tab.active||!publicURL(tab.url)||link.target?.turn||
            link.target&&link.target.id!==tab.id)denied();
        task.source=tab.id;
        const [checked]=await api.scripting.executeScript({target:{tabId:tab.id},func:inspectPublicPage,args:['check']});
        const doc=checked?.documentId;
        if(!doc||checked.result?.url!==tab.url||link.target&&link.target.doc!==doc)denied();
        async function verify(){
            task.signal.throwIfAborted();
            const [target,dest,active]=await Promise.all([current(tab.id),current(admin.id),state()]);
            if(!target.active || target.url!==tab.url||active.admin?.doc!==admin.doc||
                active.target?.turn||active.target&&active.target.doc!==doc||
                !adminURL(dest.url)||new URL(dest.url).origin!==admin.origin||expires<=Date.now())denied();
            task.signal.throwIfAborted();
        }
        const send=async(kind,data={})=>{
            await verify();
            const ack=await api.tabs.sendMessage(admin.id,{kind,id,url:tab.url,...data},{documentId:admin.doc});
            if(ack?.id!==id || ack.ok!==true){
                task.reason=['busy','scope','forbidden','invalid'].includes(ack?.reason)?ack.reason:'rejected';
                denied();
            }
        };
        started=true;
        await send('snapshotStart');
        await verify();
        const [frame]=await api.scripting.executeScript({target:{tabId:tab.id,documentIds:[doc]},func:capturePublicSnapshot,args:[tab.url,expires]});
        const result=frame?.result;
        if(!result||frame.documentId!==doc||result.url!==tab.url||typeof result.data!=='string'||
            !result.data.length||result.data.length>16*1024*1024)denied();
        await send('snapshot',result);
        accepted=true;
        return {ok:true,resources:result.resources,missing:result.missing};
    };
    try{return await Promise.race([run(),stopped])}
    catch{return {ok:false,reason:task.reason||'unavailable'}}
    finally{
        clearTimeout(timer);
        if(started&&!accepted)api.tabs.sendMessage(admin.id,{kind:'snapshotCancel',id},{documentId:admin.doc}).catch(()=>{});
        if(running===task)running=undefined;
    }
}

async function fromPopup(message){
    let link=await state();
    const tab=await current(message.tabId);
    const origin=new URL(tab.url).origin;
    if(!tab.active)denied();
    switch(message.kind){
        case 'connect': {
            if(!adminURL(tab.url))denied();
            const [injected]=await api.scripting.executeScript({target:{tabId:tab.id},files:['bridge.js']});
            if(!injected?.result||!injected.documentId)denied();
            const next={admin:{id:tab.id,origin,doc:injected.documentId}};
            await store(next,link);
            link=next;
            break;
        }
        case 'grant': {
            if(!link.admin||link.admin.id===tab.id||link.admin.origin===origin||!publicURL(tab.url)||running)denied();
            const [checked]=await api.scripting.executeScript({target:{tabId:tab.id},func:inspectPublicPage,args:['check']});
            if(!checked.documentId||checked.result?.url!==tab.url)denied();
            const next={admin:link.admin,target:{id:tab.id,origin,doc:checked.documentId,url:tab.url,expires:Date.now()+15*60*1000}};
            await store(next,link);link=next;
            break;
        }
        case 'release':
            await store({admin:link.admin},link);link=await state();break;
        case 'disconnect':
            await store({},link);link={};break;
        case 'status':break;
        default:denied();
    }
    return {ok:true,current:origin,...view(link),
        canSnapshot:!!link.admin&&!running&&!link.target?.turn&&link.admin.origin!==origin&&link.admin.id!==tab.id&&(!link.target||link.target.id===tab.id)&&publicURL(tab.url),
        canConnect:adminURL(tab.url)&&link.admin?.id!==tab.id,
        canGrant:!!link.admin&&link.admin.origin!==origin&&publicURL(tab.url)&&link.target?.id!==tab.id};
}

async function confirmClick(target,item){
    const id=crypto.randomUUID();
    return new Promise(resolve=>{
        if(approval)return resolve(false);
        let timer;
        const pending={id,origin:target.origin,label:item.label,type:item.type,
            finish(ok){
                if(approval!==pending)return;
                approval=undefined;
                clearTimeout(timer);
                if(pending.window)api.windows.remove(pending.window).catch(()=>{});
                resolve(ok);
            }};
        approval=pending;
        timer=setTimeout(()=>pending.finish(false),20000);
        api.windows.create({type:'popup',width:420,height:440,focused:true,url:confirmationURL+'#'+id}).then(w=>{
            pending.window=w.id;
            if(approval!==pending)api.windows.remove(w.id).catch(()=>{});
        }).catch(()=>pending.finish(false));
    });
}
function sameAdmin(sender,link){
    return sender.tab?.id===link.admin?.id&&sender.documentId===link.admin?.doc&&sender.frameId===0&&sender.origin===link.admin?.origin&&adminURL(sender.url);
}
async function observe(sender,target,turn,job){
    async function checked(){
        const link=await state();
        if(!target||!sameAdmin(sender,link)||link.target?.doc!==target.doc||link.target.turn!==turn||target.expires<=Date.now()||!publicURL(target.url))denied();
        const tab=await current(target.id);
        if(tab.url!==target.url)denied();
    }
    async function execute(action,expected=null){
        await checked();
        const [frame]=await api.scripting.executeScript({target:{tabId:target.id,documentIds:[target.doc]},func:inspectPublicPage,
            args:[action,turn,job.ref||'',job.delta||0,expected]});
        if(!frame?.result||frame.documentId!==target.doc)denied();
        await checked();
        return frame.result;
    }
    if(!['observe','hover','scroll','click','audit'].includes(job.action))denied();
    if(job.action==='audit' && (job.ref||job.delta))denied();
    if(['hover','click'].includes(job.action)&&!/^r[0-9a-f]{20}$/.test(job.ref))denied();
    let item;
    if(job.action==='click'){
        item=await execute('checkClick');
        if(!await confirmClick(target,item))denied();
    }
    const result=await execute(job.action,item);
    if(result.url!==target.url)denied();
    return result;
}

async function fromBridge(message,sender){
    const link=await state();
    if(!sameAdmin(sender,link))denied();
    if(message.kind==='status')return {ok:true,...view(link)};
    if(message.kind==='disconnect')return serialized(async()=>{
        const active=await state();
        if(sameAdmin(sender,active))await store({},active);
        return {ok:true};
    });
    if(!token.test(message.turn))denied();
    if(message.kind==='finish'){
        if(running?.turn===message.turn)running.abort();
        if(approval)approval.finish(false);
        return serialized(async()=>{
            const active=await state();
            if(active.target?.turn===message.turn&&sameAdmin(sender,active))await store({admin:active.admin},active);
            return {ok:true};
        });
    }
    if(message.kind==='start')return serialized(async()=>{
        const active=await state();
        if(running||!sameAdmin(sender,active)||!active.target||active.target.turn||active.target.expires<=Date.now())denied();
        active.target.turn=message.turn;
        await store(active,link);
        return {ok:true};
    });
    if(message.kind!=='job'||running||!token.test(message.job?.token))denied();
    running=new AbortController();
    running.turn=message.turn;
    try{
        const job=message.job;
        const replay=job.action==='render';
        if(!replay&&link.target?.turn!==message.turn)denied();
        const result=replay?await render(job,running.signal):await observe(sender,link.target,message.turn,job);
        if(!sameAdmin(sender,await state()))denied();
        return {ok:true,result};
    }finally{running=undefined}
}
async function dispatch(message,sender){
    if(sender.id!==api.runtime.id || !message || typeof message!=='object')denied();
    if(sender.url===popupURL)return message.kind==='snapshot'?sendSnapshot(message):serialized(()=>fromPopup(message));
    if(approval&&sender.url===confirmationURL+'#'+approval.id&&message.id===approval.id){
        if(message.kind==='confirmation')return {ok:true,origin:approval.origin,label:approval.label,type:approval.type};
        approval.finish(message.kind==='approve');
        return {ok:true};
    }
    return fromBridge(message,sender);
}
api.runtime.onMessage.addListener((message,sender,reply)=>{
    dispatch(message,sender).then(reply,()=>reply({ok:false}));
    return true;
});
