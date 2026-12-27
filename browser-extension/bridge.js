// 只在扩展弹窗明确选择的工作台文档安装。没有全站内容脚本或可外部调用扩展的入口。
(() => {
    if(window!==top||!document.querySelector('[data-wb-browser]')||!document.querySelector('[data-wb-stream-url]'))return false;
    if(globalThis.__goWpBridge)return true;
    globalThis.__goWpBridge=true;
    const channel='gowp.local.browser.v1';
    const pending=new Map();
    let connected=false,reservation='',delivery,expiry;
    function resetSnapshot(){
        clearTimeout(expiry);
        if(delivery){clearTimeout(delivery.timer);delivery.reply({id:delivery.id,ok:false});delivery=undefined}
        if(reservation)tell({kind:'snapshotCancel',id:reservation});
        reservation='';
    }
    function forward(message,reply){
        const {kind,id}=message;
        if(!connected||!/^[a-f0-9]{64}$/.test(id))return false;
        if(kind==='snapshotCancel'){
            if(id===reservation)resetSnapshot();
            reply({id,ok:true});return false;
        }
        if(delivery || (kind==='snapshotStart'?!!reservation:id!==reservation)){
            reply({id,ok:false,reason:'busy'});return false;
        }
        reservation=id;
        if(kind==='snapshotStart')expiry=setTimeout(resetSnapshot,30000);
        delivery={id,kind,reply,timer:setTimeout(resetSnapshot,5000)};
        tell(message);
        return true;
    }
    let armed=false;
    function tell(data){
        window.postMessage({channel,from:'extension',...data},location.origin);
    }
    document.addEventListener('change',event=>{
        if(event.isTrusted&&event.target?.matches?.('[data-wb-browser-use]'))armed=event.target.checked;
    },true);
    window.addEventListener('pagehide',()=>{
        resetSnapshot();
        chrome.runtime.sendMessage({kind:'disconnect'}).catch(()=>{});
    },{once:true});
    chrome.runtime.onMessage.addListener((message,_,reply)=>{
        if(_?.id!==chrome.runtime.id)return;
        if(['snapshotStart','snapshot','snapshotCancel'].includes(message?.kind))return forward(message,reply);
        if(message?.kind==='probe'){reply(true);return;}
        if(message?.kind!=='status')return;
        connected=message.admin===location.origin;
        if(!connected)resetSnapshot();
        if(!message.target)armed=false;
        tell({kind:'status',admin:message.admin,target:message.target});
        reply(true);
    });
    window.addEventListener('message',async event=>{
        const message=event.data;
        if(event.source!==window||event.origin!==location.origin||message?.channel!==channel||message.from!=='workbench')return;
        const {kind,turn,id,job}=message;
        if(kind==='snapshotAck'){
            if(!delivery || id!==delivery.id || typeof message.ok!=='boolean')return;
            const sent=delivery;
            delivery=undefined;
            clearTimeout(sent.timer);
            if(!message.ok||sent.kind==='snapshot'){clearTimeout(expiry);reservation=''}
            sent.reply({id,ok:message.ok,reason:message.reason});
            return;
        }
        if(!['status','start','job','finish','disconnect'].includes(kind)||typeof id!=='string'||id.length>64)return;
        if(kind==='start'){
            if(!armed)return tell({id,ok:false});
            armed=false;
            pending.set(turn,chrome.runtime.sendMessage({kind,turn}));
        }
        try{
            if(kind==='job'&&job?.action!=='render'&&!pending.has(turn))throw new Error('turn');
            if(kind==='job'&&pending.has(turn)&&!(await pending.get(turn))?.ok)throw new Error('closed');
            const answer=kind==='start'?await pending.get(turn):await chrome.runtime.sendMessage({kind,turn,job});
            if(kind==='finish')pending.delete(turn);
            tell({id,kind,...answer});
        }catch{
            pending.delete(turn);
            tell({id,kind,ok:false});
        }
    });
    return true;
})();
