const byId = id => document.getElementById(id);
const [tab] = await chrome.tabs.query({active:true,currentWindow:true});
let destination='';
async function update(action) {
    if(action==='snapshot'){
        byId('message').textContent='正在准备页面快照，请留在当前页面。';
        const result=await chrome.runtime.sendMessage({kind:action,tabId:tab.id,url:tab.url,admin:destination}).catch(()=>null);
        if(result?.ok){
            byId('snapshot').hidden=true;
            byId('message').textContent='已暂存，请返回工作台核对。已带回 '+result.resources+' 张图片，未能带回 '+result.missing+' 项资源。';
        }else{
            const reasons={busy:'工作台正忙，请先处理上一份快照或任务。',scope:'工作台范围已变，请重新准备快照。',forbidden:'当前工作台没有复刻权限。',invalid:'快照格式或大小不符合要求。',rejected:'工作台拒绝接收，请检查连接。'};
            byId('message').textContent=reasons[result?.reason]||'无法取得公开快照，请检查授权、页面隐私和工作台连接。';
        }
        return;
    }
    const response = await chrome.runtime.sendMessage({kind:action,tabId:tab?.id}).catch(()=>null);
    if (!response?.ok) {
        byId('message').textContent = action === 'grant' ? '该页面不符合公开页要求，或含账号、表单等隐私内容。请换一个公开页面。' : '无法连接。请确认当前页是 Go WP 工作台，并重新点击扩展图标。';
        return;
    }
    const {current,admin,target,canConnect,canGrant}=response;
    destination=admin;
    byId('snapshotPanel').hidden=byId('snapshot').hidden=!response.canSnapshot;
    byId('address').textContent = current || '当前标签页不可用';
    byId('admin').textContent = admin || '尚未连接';
    byId('target').textContent = target || '未授权';
    byId('status').textContent = admin ? '已连接' : '未连接';
    byId('connect').hidden = !canConnect;
    byId('grant').hidden = !canGrant;
    byId('disconnect').hidden = !admin;
    byId('release').hidden = !target;
    byId('message').textContent = !admin ? '在 Go WP 后台打开 AI 工作台，点击扩展图标并连接。' :
        target ? '返回工作台，勾选「本轮使用已授权页面」后发送问题。' : '复刻预览已就绪。需要对话取证时，在另一个公开 HTTPS 页面点击扩展图标授权。';
}
for (const id of ['grant','connect','release','disconnect','snapshot']) {
    byId(id).addEventListener('click',async event=>{
        if(!event.isTrusted)return;
        byId(id).disabled=true;
        try{await update(id)}finally{byId(id).disabled=false}
    });
}
await update('status');
