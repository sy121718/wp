// 快照只存于当前工作台文档。采集前固定来源与范围，接收和提交分别核对。
type Scope = {project:string; site:string};
export type LocalSnapshot = Scope & {url:string; file:File};
type Reservation = Scope & {id:string; url:string; expires:number};
type Failure = 'scope'|'busy'|'invalid'|'forbidden';

function publicURL(value:unknown):value is string {
    if(typeof value!=='string'||value.length>2048||!/^https:\/\/[a-z0-9.-]+\//i.test(value)||/[?#]/.test(value))return false;
    try {
        const u=new URL(value);
        return u.href===value && u.origin!==location.origin && u.hostname.includes('.') &&
            !/(?:^|\.)(?:localhost|local|internal|test|invalid|\d+)$/i.test(u.hostname);
    } catch { return false; }
}

function readFile(data:Record<string,unknown>,url:string) {
    if(data.name!=='public-page.mhtml'||typeof data.data!=='string'||!data.data||data.data.length>16*1024*1024||
        ![data.resources,data.missing].every(n=>Number.isSafeInteger(n)&&Number(n)>=0&&Number(n)<=100000))return;
    let raw:string;
    try {raw=atob(data.data);} catch {return;}
    if(raw.length>12*1024*1024)return;
    const start='Snapshot-Content-Location: '+url+'\r\nMIME-Version: 1.0\r\nContent-Type: multipart/related; boundary="';
    if(!raw.startsWith(start))return;
    const boundary=raw.slice(start.length,start.length+100).split('"')[0];
    if(!/^gowp-[a-z0-9_-]{8,80}$/i.test(boundary))return;
    const prefix=start+boundary+'"\r\n\r\n--'+boundary+'\r\nContent-Type: text/html; charset=utf-8\r\nContent-Location: '+url+'\r\nContent-Transfer-Encoding: base64\r\n\r\n';
    if(!raw.startsWith(prefix)||!raw.trimEnd().endsWith('--'+boundary+'--'))return;
    const bytes=new Uint8Array(raw.length);
    for (let i=0;i<raw.length;i++)bytes[i]=raw.charCodeAt(i);
    return new File([bytes],data.name,{type:'multipart/related'});
}

export function bindSnapshot(host:HTMLElement,scope:()=>Scope|undefined) {
    const panel=host.querySelector<HTMLDetailsElement>('[data-wb-browser]');
    const card=panel?.querySelector<HTMLElement>('[data-wb-snapshot]');
    const dialog=host.querySelector<HTMLDialogElement>('[data-wb-replica]');
    const tip=panel?.querySelector<HTMLElement>('[data-wb-snapshot-tip]');
    const help=card?.querySelector<HTMLElement>('[data-wb-snapshot-help]');
    const grant=panel?.querySelector<HTMLElement>('[data-wb-browser-grant]');
    let pending:Reservation|undefined, item:LocalSnapshot|undefined;
    let connected=false, authorized=false;
    function syncHints(){
        if(grant)grant.hidden=authorized||!!item;
        if(tip)tip.hidden=!connected||!!item;
    }
    let removed:(()=>void)|undefined;
    function clear(){
        pending=undefined;
        if(item){
            item=undefined;
            removed?.();
        }
        if (card) {
            card.hidden=true;
            card.querySelectorAll('[data-wb-snapshot-url],[data-wb-snapshot-size],[data-wb-snapshot-count],[data-wb-snapshot-missing]')
                .forEach(el=>el.textContent='');
        }
        syncHints();
    }
    function matches(record:Scope){
        const active=scope();
        return active?.project===record.project && active.site===record.site;
    }
    function receive(data:Record<string,unknown>):Failure|undefined {
        if(!connected||!card||!panel||!dialog||host.dataset.activeTab!=='ai')return 'forbidden';
        if(typeof data.id!=='string'||!/^[0-9a-f]{64}$/.test(data.id))return 'invalid';
        if(data.kind==='snapshotCancel') {
            if(pending?.id===data.id)pending=undefined;
            return;
        }
        if(data.kind==='snapshotStart'){
            if(item||dialog.open)return 'busy';
            if(!publicURL(data.url))return 'invalid';
            const current=scope();
            if(!current)return 'scope';
            if(pending&&pending.expires>Date.now())return 'busy';
            pending={...current,id:data.id,url:data.url,expires:Date.now()+30000};
            return;
        }
        if(!pending||data.id!==pending.id)return 'scope';
        const record=pending;
        pending=undefined;
        if(item||dialog.open)return 'busy';
        if(record.expires<=Date.now()||!matches(record))return 'scope';
        if(record.url!==data.url)return 'invalid';
        const file=readFile(data,record.url);
        if(!file)return 'invalid';
        item={url:record.url,project:record.project,site:record.site,file};
        card.querySelector('[data-wb-snapshot-url]')!.textContent=item.url;
        card.querySelector('[data-wb-snapshot-size]')!.textContent='MHTML · '+Math.ceil(file.size/1024)+' KiB';
        card.querySelector('[data-wb-snapshot-count]')!.textContent=String(data.resources);
        card.querySelector('[data-wb-snapshot-missing]')!.textContent=String(data.missing);
        card.hidden=false;
        if(help)help.hidden=data.missing===0;
        syncHints();
        panel.open=true;
        card.scrollIntoView({block:'nearest'});
    }
    card?.querySelector('[data-wb-snapshot-remove]')?.addEventListener('click',clear);
    return {
        receive,clear,
        onRemove(callback:()=>void){removed=callback;},
        current:()=>item && connected && matches(item) ? item : undefined,
        connection(ready:boolean,hasPage:boolean) {
            authorized=hasPage;
            connected=ready;
            if(!connected)clear();
            else syncHints();
        },
    };
}
