const { spawn } = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

async function main() {
  const [url, width, screenshot] = process.argv.slice(2);
  const profile = fs.mkdtempSync(path.join(os.tmpdir(), 'imagecarousel-cdp-'));
  const chrome = spawn('/usr/bin/google-chrome', ['--headless=new', '--no-sandbox', '--disable-gpu', '--remote-debugging-port=0', '--user-data-dir=' + profile, 'about:blank']);
  let ws;
  try {
    const endpoint = await new Promise((resolve, reject) => {
      let text = '';
      const timer = setTimeout(() => reject(new Error('CDP 启动超时')), 8000);
      chrome.stderr.on('data', data => { text += data; const endpoint = text.split('DevTools listening on ')[1]; if (endpoint && endpoint.includes(String.fromCharCode(10))) { clearTimeout(timer); resolve(endpoint.split(String.fromCharCode(10))[0].trim()); } });
      chrome.on('error', reject);
    });
    ws = new WebSocket(endpoint);
    await new Promise((resolve, reject) => { ws.onopen = resolve; ws.onerror = reject; });
    let nextId = 0; const pending = new Map();
    ws.onmessage = e => { const msg = JSON.parse(e.data); if (msg.id && pending.has(msg.id)) { const p = pending.get(msg.id); pending.delete(msg.id); msg.error ? p.reject(new Error(JSON.stringify(msg.error))) : p.resolve(msg.result); } };
    function send(method, params = {}, sessionId) { return new Promise((resolve, reject) => { const id = ++nextId; pending.set(id, {resolve,reject}); ws.send(JSON.stringify({id,method,params,...(sessionId ? {sessionId} : {})})); }); }
    const target = await send('Target.createTarget', {url:'about:blank'});
    const attached = await send('Target.attachToTarget', {targetId:target.targetId,flatten:true});
    const session = attached.sessionId; const call = (m,p) => send(m,p,session);
    await call('Page.enable');
    await call('Emulation.setDeviceMetricsOverride', {width:Number(width),height:800,deviceScaleFactor:1,mobile:false});
    await call('Emulation.setEmulatedMedia', {features:[{name:'prefers-reduced-motion',value:'reduce'}]});
    await call('Page.navigate',{url});
    const evaluate = async expression => { const out = await call('Runtime.evaluate',{expression,returnByValue:true,awaitPromise:true}); if(out.exceptionDetails) throw new Error(JSON.stringify(out.exceptionDetails)); return out.result.value; };
    await evaluate('new Promise(resolve=>{function check(){if(document.querySelector("[data-imgcarousel][data-ready]"))resolve(true);else setTimeout(check,20)}check()})');
    await evaluate('document.querySelector("[data-next]").click()');
    await evaluate('new Promise(resolve=>setTimeout(resolve,200))');
    const sample = '(()=>{var r=document.querySelector("[data-imgcarousel]"),v=r.querySelector(".sky-ifc-viewport"),ss=[...r.querySelectorAll(".sky-ifc-slide")],b=v.getBoundingClientRect();var rb=r.getBoundingClientRect(),f0=ss[0].querySelector(".sky-imgcarousel-frame").getBoundingClientRect(),f1=ss[1].querySelector(".sky-imgcarousel-frame").getBoundingClientRect();return {layout:{documentWidth:document.documentElement.scrollWidth,bodyWidth:document.body.scrollWidth,rootLeft:rb.left,rootRight:rb.right,rootWidth:rb.width,viewportLeft:b.left,viewportRight:b.right,viewportWidth:b.width,gap:f1.left-f0.right},viewport:innerWidth,pv:parseInt(getComputedStyle(r).getPropertyValue("--sky-ifc-pv")),page:r.dataset.page,scroll:v.scrollLeft,width:ss[0].offsetWidth,states:ss.map(s=>({index:s.dataset.index,hidden:s.getAttribute("aria-hidden"),tab:s.tabIndex})),active:ss.filter(s=>s.classList.contains("is-active")).map(s=>s.dataset.index).join(","),visible:ss.filter(s=>{var a=s.getBoundingClientRect();return a.right>b.left+2&&a.left<b.right-2}).map(s=>s.dataset.index).join(",")}})()';
    const beforeWheel = await evaluate(sample);
    const rect = await evaluate('(()=>{var b=document.querySelector(".sky-ifc-viewport").getBoundingClientRect();return {x:b.left+b.width/2,y:b.top+b.height/2}})()');
    await call('Input.dispatchMouseEvent',{type:'mouseWheel',x:rect.x,y:rect.y,deltaX:-10000,deltaY:0});
    await evaluate('new Promise(resolve=>setTimeout(resolve,350))');
    const afterWheel = await evaluate(sample);
    await call('Input.dispatchMouseEvent',{type:'mouseWheel',x:rect.x,y:rect.y,deltaX:afterWheel.width,deltaY:0});
    await evaluate('new Promise(resolve=>setTimeout(resolve,500))');
    const afterOne = await evaluate(sample);
    const resizedWidth = Number(width) === 375 ? 1440 : 375;
    await call('Emulation.setDeviceMetricsOverride',{width:resizedWidth,height:800,deviceScaleFactor:1,mobile:false});
    await evaluate('new Promise(resolve=>setTimeout(resolve,350))');
    const afterResize = await evaluate(sample);
    await call('Emulation.setDeviceMetricsOverride',{width:Number(width),height:800,deviceScaleFactor:1,mobile:false});
    await evaluate('new Promise(resolve=>setTimeout(resolve,350))');
    const png = await call('Page.captureScreenshot',{format:'png'}); fs.writeFileSync(screenshot,Buffer.from(png.data,'base64'));
    console.log(JSON.stringify({beforeWheel,afterWheel,afterOne,afterResize}));
    await send('Browser.close');
  } finally { if(ws) ws.close(); setTimeout(()=>{try{fs.rmSync(profile,{recursive:true,force:true,maxRetries:5,retryDelay:50});}catch{}},100); }
}
main().catch(err=>{console.error(err);process.exitCode=1;});
