// 只在扩展自己创建的临时空白标签页重放。外部请求不能指定标签、调试命令或求值代码。
import {measure} from './measure.js'

const maxHTML = 36 * 1024 * 1024
const maxPNGChars = 28 * 1024 * 1024
const policy = '<meta http-equiv="Content-Security-Policy" content="default-src \'none\'; script-src \'none\'; style-src \'unsafe-inline\'; img-src data:; form-action \'none\'; object-src \'none\'; frame-src \'none\'; base-uri \'none\'; connect-src \'none\'">'
const invalid = () => new Error('renderInvalid')

async function replay(tabId, address, {html,width,height,limit}) {
    const target={tabId}
    const send=(method,params={})=>chrome.debugger.sendCommand(target,method,params)
    for (let tries=0; ; tries++) {
        const current=await chrome.tabs.get(tabId)
        if (current.status==='complete' && current.url===address) break
        if (tries>=80 || (current.url!==address && current.pendingUrl!==address)) throw invalid()
        await new Promise(resolve=>setTimeout(resolve,25))
    }
    await chrome.debugger.attach(target,'1.3')
    const {frameTree}=await send('Page.getFrameTree')
    const frame=frameTree.frame
    if (frame.url+(frame.urlFragment||'')!==address) throw invalid()
    await send('Network.enable')
    await send('Network.setBypassServiceWorker',{bypass:true})
    await send('Network.setCacheDisabled',{cacheDisabled:true})
    await send('Network.setBlockedURLs',{urls:['http:*','https:*','file:*','ftp:*','ws:*','wss:*','chrome-extension:*']})
    await send('Network.emulateNetworkConditions',{offline:true,latency:0,downloadThroughput:0,uploadThroughput:0})
    await send('Emulation.setDeviceMetricsOverride',{width,height,deviceScaleFactor:1,mobile:false})
    await send('Emulation.setEmulatedMedia',{features:[{name:'prefers-reduced-motion',value:'no-preference'}]})
    // 永不拼接 HTML 到求值表达式。接收的数据即便已清洗，也先于它安装本地禁脚本策略。
    await send('Page.setDocumentContent',{frameId:frame.id,html:'<!doctype html>'+policy+html})
    const {executionContextId}=await send('Page.createIsolatedWorld',{frameId:frame.id,worldName:'gowp-layout-reader'})
    if (!executionContextId) throw invalid()
    const {result,exceptionDetails}=await send('Runtime.evaluate',{
        expression:'('+measure.toString()+')()',contextId:executionContextId,
        awaitPromise:true,returnByValue:true,timeout:10000
    })
    const observation=result?.value
    if (exceptionDetails || !Array.isArray(observation?.sections) || !observation.sections.length ||
        observation.sections.length>64 || !Number.isSafeInteger(observation.height) ||
        observation.height<height || observation.height>1000000) throw invalid()
    const latest=await send('Page.getFrameTree')
    if (latest.frameTree.frame.id!==frame.id || latest.frameTree.frame.loaderId!==frame.loaderId) throw invalid()
    const shot=await send('Page.captureScreenshot',{
        format:'png',fromSurface:true,captureBeyondViewport:true,
        clip:{x:0,y:0,width,height:Math.min(limit,observation.height),scale:1}
    })
    if (!shot.data || shot.data.length>maxPNGChars) throw invalid()
    return {observation,png:shot.data}
}

export async function render(job, signal) {
    signal?.throwIfAborted()
    const {html,width,height,limit}=job||{}
    const desktop=width===1440 && height===900 && limit===11000
    const mobile=width===390 && height===844 && limit===15000
    if ((!desktop && !mobile) || typeof html!=='string' || !html ||
        html.length>maxHTML || new TextEncoder().encode(html).length>maxHTML ||
        /<meta\s[^>]*?http-equiv\s*=\s*["']?refresh\b/i.test(html)) throw invalid()
    const address=chrome.runtime.getURL('renderer.html')+'#'+crypto.randomUUID()
    const tab=await chrome.tabs.create({active:false,url:address})
    if (!tab.id) throw invalid()
    let timer, cancel
    try {
        signal?.throwIfAborted()
        const cancelled=new Promise((_,reject)=>{
            cancel=()=>reject(new Error('renderAborted'))
            signal?.addEventListener('abort',cancel,{once:true})
        })
        return await Promise.race([
            cancelled,
            replay(tab.id,address,job),
            new Promise((_,reject)=>{timer=setTimeout(()=>reject(new Error('renderTimeout')),25000)})
        ])
    } finally {
        clearTimeout(timer)
        if (cancel) signal?.removeEventListener('abort',cancel)
        // 调试命令或渲染线程失去响应时，关页不依赖 detach 的返回。
        await Promise.allSettled([chrome.debugger.detach({tabId:tab.id}),chrome.tabs.remove(tab.id)])
    }
}
