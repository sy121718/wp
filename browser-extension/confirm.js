const id=location.hash.slice(1);
const request=kind=>chrome.runtime.sendMessage({kind,id}).catch(()=>null);
const byId=id=>document.getElementById(id);
const item=await request('confirmation');
if (item?.ok) {
    byId('origin').textContent=item.origin;
    byId('label').textContent=item.label;
    byId('kind').textContent=item.type==='anchor'?'在本页定位到':'切换详情的展开状态';
    byId('approve').disabled=false;
}else byId('message').textContent='操作已过期，请返回工作台。';
for(const action of ['approve','deny']){
    byId(action).addEventListener('click',async event=>{
        if(!event.isTrusted)return;
        byId('approve').disabled=true;
        await request(action);
        window.close();
    });
}
