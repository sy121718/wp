import type {WorkbenchTargetResp} from './browser-contracts.generated';

function validTarget(value:unknown):value is WorkbenchTargetResp {
    if(!value||typeof value!=='object')return false;
    const row=value as Record<string,unknown>;
    return typeof row.projectId==='string' && typeof row.siteId==='string' &&
        typeof row.projectName==='string' && typeof row.siteName==='string' &&
        typeof row.readOnly==='boolean' && (!row.siteId || !!row.projectId);
}

// 仅发送用户主动输入的首行。用户选区、上传资料和历史记录都不能决定目标。
export async function checkTarget(root:HTMLElement, text:string, project:string, site:string, flow='') {
    const endpoint=root.dataset.aiTarget;
    const input=text.trim().split('\n',1)[0];
    if(!endpoint||!input||input.length>4096)return;
    const body=new URLSearchParams({projectId:project,siteId:site,input});
    if(flow==='operations'||flow==='seo')body.set('workflow',flow);
    const res=await fetch(endpoint,{method:'POST',body,credentials:'same-origin',redirect:'error',cache:'no-store',
        headers:{'X-CSRF-Token':((window as WBUIGlobalHost).WBUI as WBUIRuntime).pageToken(),Accept:'application/json'}});
    const reply:unknown=await res.json();
    if(reply && typeof reply==='object' && 'code' in reply && reply.code===res.status){
        if(res.ok && 'data' in reply && validTarget(reply.data)){
            const item=reply.data;
            if((project && project!==item.projectId)||(site && site!==item.siteId))throw new Error();
            if(item.projectId===project && item.siteId===site)return;
            return item;
        }
        if(!res.ok && 'message' in reply && typeof reply.message==='string')throw reply.message;
    }
    throw new Error();
}
