// 此函数整体注入当前文档的隔离世界。只重建允许公开的结构，不序列化源页面、表单或脚本。
export async function capturePublicSnapshot(expectedURL,deadline) {
    const abort=()=>{throw new Error('snapshotUnavailable')};
    const check=()=>{
        if(document!==window.document||document.hidden||window!==top||location.href!==expectedURL||
            location.protocol!=='https:'||location.search||location.hash||Date.now()>deadline||
            document.querySelector('input[type=password],input[autocomplete^="cc-"],input[autocomplete="one-time-code"],[data-private-page],a[href*="/logout"],a[href*="/signout"],body.logged-in,#wpadminbar'))abort();
    };
    check();
    const encoder=new TextEncoder();
    const maxPart=3*1024*1024,maxTotal=12*1024*1024;
    const escape=s=>s.replaceAll('&','&amp;').replaceAll('<','&lt;').replaceAll('>','&gt;').replaceAll('"','&quot;');
    const sensitive=/(?:password|cookie|passwd|access[_ -]?key|api[_ -]?key|token|bearer|authorization|session|secret|验证码|密码|密钥|令牌|个人资料|退出登录|收货地址|银行卡|身份证|余额|账户资料|订单号|@|[a-z0-9_-]{28,}|\d[\d +()-]{7,}\d|https?:\/\/|[\u0000-\u0008\u200b-\u200f\u202a-\u202e])/i;
    const clean=(input,max=1200)=>{
        const value=(input||'').replace(/\s+/g,' ').trim();
        return !value||value.length>max||sensitive.test(value)?'':value;
    };
    const privateSelector='[hidden],[contenteditable],[data-private],[data-sensitive],[data-secret],[autocomplete],[role=dialog],[role=textbox],[class*="private" i],[class*="account" i],[class*="avatar" i],[class*="profile" i],[class*="token" i],[class*="secret" i],[id*="private" i],[id*="account" i],[id*="profile" i],[id*="secret" i],[id*="token" i],.sr-only,.visually-hidden,.screen-reader-text';
    const tags=new Set('body div main nav header footer section article aside ul ol li a p span picture img figure figcaption h1 h2 h3 h4 h5 h6 small strong b em i u s blockquote br hr time details summary table thead tbody tfoot tr th td caption dl dt dd button'.split(' '));
    const assets=new Map(),loaded=new Set();
    for(const row of performance.getEntriesByType('resource').slice(-3000)){
        if(['css','img'].includes(row.initiatorType) && row.responseEnd>0 && !row.redirectStart && !row.workerStart)loaded.add(row.name);
    }
    function url(raw,picture){
        if(!raw || raw.length>768)return '';
        try{
            const u=new URL(raw,location.href);
            if(u.origin!==location.origin || u.username || u.password || u.hash ||
                (u.search && !(picture && /^\?ver=[\w.-]{1,48}$/.test(u.search))))return '';
            const path=decodeURIComponent(u.pathname);
            if(/[%@\\?#\x00-\x1f]|(?:^|[\/_.-])(?:admin|wp-admin|wp-login|auth|login|logout|account|cart|user|member|password|token|order|pay|private|checkout|avatar|profile|customer|secure|session|billing|downloads?)(?:[\/_.-]|$)/i.test(path)||
                /[a-f0-9]{24,}|[a-z0-9_-]{40,}|\d{12}|(?:api[_-]?key|bearer|secret|signature|token|session)/i.test(path))return '';
            if(picture && !/\.(?:png|jpe?g|webp)$/i.test(path))return '';
            return u.href;
        }catch{return ''}
    }
    // 元素 class、标识与局部时间线均重新编号。只保留采集器识别布局所需的固定类。
    const names=new Map();
    const alias=key=>{
        if(!names.has(key))names.set(key,'rf'+names.size);
        return names.get(key);
    };
    const structural=/^(?:swiper-wrapper|swiper-slide(?:-active|-duplicate)?|slick-track|slick-slide|slick-cloned|carousel-inner|carousel-item|carousel|slide|slider|swiper|e-con-inner|e-con|e-parent|elementor|elementor-widget-text-editor|inner|container|wrap|sky-imgcarousel-title|sky-ifc-slide)$/;
    const cls=v=>structural.test(v)?v:alias('.'+v);
    const known=new Set();
    const safeProperty=/^(?:display|position|top|bottom|left|right|inset|z-index|box-sizing|overflow(?:-x|-y)?|aspect-ratio|object-fit|object-position|(?:min-|max-)?(?:height|width)|(?:row-|column-)?gap|flex(?:-direction|-wrap|-grow|-shrink|-basis)?|grid-(?:template-columns|template-rows|column|row|auto-flow)|(?:justify|align|place)-(?:items|content|self)|order|(?:padding|margin)(?:-\w+){0,2}|color|background-(?:color|position(?:-x|-y)?|size|repeat|image|clip)|font-(?:size|weight|style)|text-(?:align|transform|decoration|shadow)|letter-spacing|line-height|white-space|opacity|translate|scale|rotate|transform(?:-origin)?|filter|border(?:-\w+){0,2}|outline(?:-\w+)?|box-shadow|visibility|isolation|pointer-events)$/;
    // 只保留明确的布局、颜色和动效语法。变量名统一映射，变量值不能携带文字、网址或自定义标识。
    const cssTerms=/^(?:px|rem|em|vh|dvh|svh|vw|vmin|vmax|ch|pt|fr|deg|turn|s|ms|rgb|rgba|hsl|hsla|transparent|currentcolor|black|white|calc|clamp|min|max|minmax|max-content|min-content|fit-content|repeat|auto|inherit|initial|normal|unset|none|contents|block|inline|inline-block|flex|inline-flex|grid|row|column|row-reverse|column-reverse|nowrap|wrap|wrap-reverse|start|end|flex-start|flex-end|center|stretch|baseline|space-between|space-around|space-evenly|left|right|top|bottom|solid|dashed|dotted|border-box|content-box|relative|absolute|sticky|fixed|visible|hidden|clip|cover|contain|no-repeat|linear-gradient|radial-gradient|to|at|circle|ellipse|bold|bolder|lighter|uppercase|lowercase|capitalize|italic|underline|text)$/i;
    function value(raw,custom=false){
        if(!raw || raw.length>480 || !/^[\w .,()#%/+*-]+$/.test(raw)||/\b(?:attr|url|image|expression|env)\s*\(/i.test(raw))return '';
        const v=raw.replace(/var\(\s*(--[\w-]+)\s*(?=,|\))/g,(_,key)=>'var(--'+alias('$'+key));
        const literals=v.replace(/var\(--rf\d+|#[\da-f]{3,8}\b/gi,'');
        if(literals.includes('--')||sensitive.test(literals))return '';
        if(custom && (literals.match(/[a-z][a-z-]*/gi)||[]).some(t=>!cssTerms.test(t)))return '';
        return v;
    }
    const animNames=new Set();
    function declarations(style){
        const rules=[];
        for(const prop of Array.from(style).slice(0,140)){
            const custom=prop.startsWith('--');
            if(!safeProperty.test(prop)&&!custom)continue;
            const v=value(style.getPropertyValue(prop).trim(),custom);
            if(v)rules.push((custom?'--'+alias('$'+prop):prop)+':'+v+(style.getPropertyPriority(prop)?'!important':''));
        }
        if(['""',"''"].includes(style.content))rules.push('content:""');
        if(/^--[\w-]{1,70}$/.test(style.viewTimelineName))rules.push('view-timeline-name:--'+alias(style.viewTimelineName));
        if(/^--[\w-]{1,70}$/.test(style.animationTimeline)&&/^[\w-]{1,80}$/.test(style.animationName)&&style.animationRange.startsWith('contain')){
            animNames.add(style.animationName);
            rules.push('animation:'+alias('@'+style.animationName)+' linear both','animation-timeline:--'+alias(style.animationTimeline),'animation-range:contain');
        }
        return rules.join(';');
    }
    function asset(el,raw){
        const key=url(raw,true);
        if(!key)return '';
        if(!assets.has(key)){
            if(assets.size>=64)return '';
            assets.set(key,null);
        }
        if(el?.complete && el.naturalWidth && el.currentSrc===key)assets.set(key,el);
        return key;
    }
    const viewport={left:0,right:innerWidth,top:-scrollY,bottom:Math.max(document.documentElement.scrollHeight,innerHeight)-scrollY};
    const overlaps=(b,c)=>Math.min(b.right,c.right)-Math.max(b.left,c.left)>1&&Math.min(b.bottom,c.bottom)-Math.max(b.top,c.top)>1;
    let count=0,size=0,defaults='';
    function scrollFrame(el){
        // 仅当本页实际的滚动时间线明确声明了可见关键帧时，允许透明首帧参与还原。
        if(typeof ViewTimeline==='undefined')return false;
        return el.getAnimations().some(a=>a instanceof CSSAnimation && a.timeline instanceof ViewTimeline &&
            a.timeline.subject?.contains(el) && a.effect.target===el && a.effect.getKeyframes().some(k=>Number(k.opacity)>.5));
    }
    const heroPath=new Set(),displayFallback=new Map();
    const trackSelector='.swiper-wrapper,.slick-track,.carousel-inner';
    const frameSelector='.swiper-slide,.slick-slide,.carousel-item';
    function copy(el,clip,depth,layoutOnly=false,track=false){
        if(depth>100 || ++count>16000 || size>maxPart)abort();
        const tag=el.localName;
        if(!tags.has(tag)||el.namespaceURI!=='http://www.w3.org/1999/xhtml'||el.matches(privateSelector))return '';
        const style=getComputedStyle(el);
        const slide=track&&el.matches(frameSelector);
        if(el.matches('[inert],[aria-hidden=true]')){
            if(!slide)return '';
            layoutOnly=true;
        }
        if(style.display==='none'||style.visibility!=='visible'||style.contentVisibility==='hidden'||
           (Number(style.opacity)<.05&&!scrollFrame(el))||style.clip!=='auto'||style.clipPath!=='none'||/opacity\(0%?\)/.test(style.filter))return '';
        const rect=el.getBoundingClientRect();
        // 轨道经过平移后自身可能完全离屏，以可视窗和真实活动帧的交集判断。
        // 其余帧仅保留结构和已加载的同源位图，不读取文字、链接和替代文本。
        const moving=el.matches(trackSelector) && style.overflowX==='visible' &&
            Array.from(el.children).slice(0,40).some(c=>c.matches(frameSelector)&&overlaps(c.getBoundingClientRect(),clip));
        if(slide&&!overlaps(rect,clip))layoutOnly=true;
        const inner=layoutOnly&&slide?{left:rect.left,right:rect.right,top:rect.top,bottom:rect.bottom}:{...clip};
        if(style.position==='fixed')inner.bottom=Math.min(inner.bottom,innerHeight);
        if(!moving&&tag!=='body'&&style.display!=='contents'&&tag!=='br'&&!overlaps(rect,inner))return '';
        if(tag!=='body'&&style.display!=='inline'){
            if(style.overflowX!=='visible'){inner.left=Math.max(inner.left,rect.left);inner.right=Math.min(inner.right,rect.right)}
            if(style.overflowY!=='visible'){inner.top=Math.max(inner.top,rect.top);inner.bottom=Math.min(inner.bottom,rect.bottom)}
        }
        // 一份快照只能带回当前端公开的首屏大图。另一个断点不具备独立素材时，
        // 沿用已采集的同一组图片；不读取页面上 display:none 的另一套轮播内容。
        if(moving&&el.parentElement.clientWidth>=innerWidth*.7&&rect.height>=innerHeight*.3){
            for(let frame=el;frame&&frame!==document.body;frame=frame.parentElement)heroPath.add(frame);
        }
        const attrs=[];
        const set=(k,v)=>{if(v)attrs.push(k+'="'+escape(v)+'"')};
        const classes=Array.from(el.classList).slice(0,32).filter(v=>/^[\w-]{1,90}$/.test(v));
        for(const v of classes)known.add('.'+v);
        set('class',[...classes.map(cls),'fallback'+count].join(' '));
        if(el.id && /^[\w-]{1,90}$/.test(el.id)){known.add('#'+el.id);set('id',alias('#'+el.id))}
        if(!layoutOnly&&tag==='a')set('href',url(el.getAttribute('href'),false));
        if(tag==='img'){
            set('src',asset(el,el.currentSrc));
            if(!layoutOnly)set('alt',clean(el.getAttribute('alt'),120));
            set('width',String(Math.round(rect.width)));
            set('height',String(Math.round(rect.height)));
        }
        if(tag==='details'&&el.open)set('open','open');
        const role=el.getAttribute('role');
        if(['banner','heading','contentinfo','main','navigation','button'].includes(role))set('role',role);
        const rules=[declarations(el.style)];
        // 可读样式表优先。兜底样式的零优先级不会覆盖响应式字号、行高或悬停效果。
        const fallback=[];
        for(const prop of ['color','background-color','font-size','font-weight','line-height','border-color']){
            const v=value(style.getPropertyValue(prop));
            if(v)fallback.push(prop+':'+v);
        }
        const family=style.fontFamily.split(',').at(-1).trim().toLowerCase();
        if(['system-ui','sans-serif','serif','monospace','cursive','fantasy'].includes(family))fallback.push('font-family:'+family);
        if(fallback.length){
            defaults+=':where(.fallback'+count+'){'+fallback.join(';')+'}';
        }
        if(moving)rules.push('transform:none');
        if(slide && el.parentElement.parentElement && Math.abs(rect.width-el.parentElement.parentElement.clientWidth)<5){
            rules.push('width:100%','flex-shrink:0');
        }
        const background=style.backgroundImage.match(/url\("([^"]+)"\)/);
        if(background && loaded.has(background[1])){
            const key=asset(null,background[1]);
            if(key){
                rules.push('background-image:url("'+key+'")');
                for(const prop of ['background-position','background-size','background-repeat']){
                    const v=value(style.getPropertyValue(prop));
                    if(v)rules.push(prop+':'+v);
                }
            }
        }else if(style.backgroundImage.startsWith('linear-gradient(') && value(style.backgroundImage)){
            rules.push('background-image:'+value(style.backgroundImage));
            if(style.backgroundClip==='text')rules.push('background-clip:text');
        }
        if(/^(?:block|inline-block|flex|grid)$/.test(style.display)){
            if(background&&heroPath.has(el.closest(trackSelector)))heroPath.add(el);
            displayFallback.set(el,'.fallback'+count+'.fallback'+count+'{display:'+style.display+'!important}');
        }
        set('style',rules.filter(Boolean).join(';'));
        const open='<'+tag+(attrs.length?' '+attrs.join(' '):'')+'>';
        size+=open.length;
        if(['img','hr','br'].includes(tag))return open;
        let content='';
        for(const child of el.childNodes){
            if(el.matches('details:not([open])')&&child.localName!=='summary')continue;
            if(child.nodeType===Node.ELEMENT_NODE)content+=copy(child,inner,depth+1,layoutOnly,moving);
            else if(!layoutOnly&&child.nodeType===Node.TEXT_NODE){
                const r=document.createRange();
                r.selectNodeContents(child);
                if(!overlaps(r.getBoundingClientRect(),inner))continue;
                const t=escape(clean(child.nodeValue));
                if(t){size+=t.length;content+=t+' '}
            }
        }
        return open+content+'</'+tag+'>';
    }
    const body=copy(document.body,viewport,0);
    if(!body)abort();
    let css=defaults,missing=0,scanned=0;
    const keyframes=[];
    // :is()、:not() 等伪类内的逗号不能拆成独立选择器，否则不配对的括号会吞掉后续整张样式表。
    function selectors(input){
        if(input.length>8192)return '';
        let depth=0,start=0;
        const list=[];
        for(let i=0;i<=input.length&&list.length<32;i++){
            if(input[i]==='(')depth++;
            if(input[i]===')'&&--depth<0)return '';
            if(!depth&&(i===input.length||input[i]===',')){
                const item=selector(input.slice(start,i).trim());
                if(item)list.push(item);
                start=i+1;
            }
        }
        return list.join(',');
    }
    function selector(s){
        if(!s||s.length>240||!/^[-\w #.>:+~*(),]+$/.test(s))return '';
        let valid=true;
        const mapped=s.replace(/[.#][\w-]+/g,key=>{
            if(!known.has(key)&&!s.includes(':not('+key+')'))valid=false;
            return key[0]+(key[0]==='.'?cls(key.slice(1)):alias(key));
        });
        const remainder=s.replace(/[.#][\w-]+/g,'').replace(/::?(?:hover|focus-within|focus-visible|focus|before|after|first-child|last-child|root)\b|:nth-child\(\d+\)|:(?:where|not|is)\(|\)/g,'');
        if(!valid||remainder.split(/[ ,>+~*]+/).some(v=>v&&!tags.has(v)&&v!=='html'))return '';
        return mapped;
    }
    function scan(rules,depth=0){
        if(depth>4)return;
        for(const r of rules){
            if(++scanned>18000||css.length>2000000){missing++;return}
            if(r instanceof CSSKeyframesRule){keyframes.push(r);continue}
            if(r instanceof CSSMediaRule){
                const q=r.conditionText;
                if(q.length<160 && /^[\w(): .,\-]+$/.test(q) && !sensitive.test(q)){
                    css+='@media '+q+'{';scan(r.cssRules,depth+1);css+='}';
                }
            }else if(r instanceof CSSSupportsRule && CSS.supports(r.conditionText) || r instanceof CSSLayerBlockRule){
                scan(r.cssRules,depth+1);
            }else if(r instanceof CSSStyleRule){
                const selected=selectors(r.selectorText);
                if(!selected)continue;
                const props=declarations(r.style);
                if(props)css+=selected+'{'+props+'}';
            }
        }
    }
    for(const sheet of Array.from(document.styleSheets).slice(0,128)){
        if(sheet.disabled)continue;
        if(sheet.href&&new URL(sheet.href).origin!==location.origin){missing++;continue}
        try {scan(sheet.cssRules)} catch {missing++}
    }
    for(const el of heroPath){
        const rule=displayFallback.get(el);
        if(rule)css+=rule;
    }
    for(const rule of keyframes){
        if(!animNames.has(rule.name))continue;
        css+='@keyframes '+alias('@'+rule.name)+'{';
        for(const key of Array.from(rule.cssRules).slice(0,32)){
            if(/^[\d.%, ]+$/.test(key.keyText))css+=key.keyText+'{'+declarations(key.style)+'}';
        }
        css+='}';
    }
    const html='<!doctype html><html><head><meta charset="utf-8"><title>'+escape(clean(document.title,180))+'</title>'+
        (css?'<link rel="stylesheet" href="cid:layout">':'')+'</head>'+body+'</html>';
    const boundary='gowp-'+crypto.randomUUID();
    function encode(bytes){
        let binary='';
        for(let i=0;i<bytes.length;i+=16384)binary+=String.fromCharCode(...bytes.subarray(i,i+16384));
        return btoa(binary);
    }
    let archive='Snapshot-Content-Location: '+expectedURL+'\r\nMIME-Version: 1.0\r\nContent-Type: multipart/related; boundary="'+boundary+'"\r\n\r\n';
    function part(type,location,bytes){
        if(!bytes.length||bytes.length>maxPart)return false;
        const content=encode(bytes).replace(/.{76}/g,'$&\r\n');
        if(archive.length+content.length+location.length+300>maxTotal)return false;
        archive+='--'+boundary+'\r\nContent-Type: '+type+'\r\nContent-Location: '+location+'\r\nContent-Transfer-Encoding: base64\r\n\r\n'+content+'\r\n';
        return true;
    }
    if(!part('text/html; charset=utf-8',expectedURL,encoder.encode(html)))abort();
    if(css&&!part('text/css; charset=utf-8','cid:layout',encoder.encode(css)))abort();
    let resources=0,pixels=0;
    // 仅查询已经完成公开加载的同源背景图。若页面有 Service Worker 或者 HTTP 缓存未命中，
    // 不重取、不跟随跳转。所有得到的位图先重绘，去掉图片元数据。
    const controller=new AbortController();
    navigator.serviceWorker?.addEventListener('controllerchange',()=>controller.abort(),{signal:controller.signal});
    const timer=setTimeout(()=>controller.abort(),3500);
    async function cached(key){
        if(!loaded.has(key)||controller.signal.aborted||!navigator.serviceWorker||navigator.serviceWorker.controller)return null;
        if((await navigator.serviceWorker.getRegistrations()).length||navigator.serviceWorker.controller)return null;
        const res=await fetch(key,{method:'GET',mode:'same-origin',credentials:'omit',referrerPolicy:'no-referrer',
            cache:'only-if-cached',redirect:'error',signal:controller.signal});
        if(res.status!==200||res.type!=='basic'||res.url!==key||res.redirected||/private|no-store/i.test(res.headers.get('cache-control')||'')||
           !/^image\/(?:png|webp|jpeg)$/i.test(res.headers.get('content-type')||'')||!res.body)return null;
        const reader=res.body.getReader(),chunks=[];
        let size=0;
        while(true){
            const {done,value}=await reader.read();
            if(done)break;
            size+=value.length;
            if(size>maxPart){await reader.cancel();return null}
            chunks.push(value);
        }
        return createImageBitmap(new Blob(chunks,{type:res.headers.get('content-type')}));
    }
    try{
        for(const [key,img] of assets){
            check();
            let bitmap;
            try {
                if(img&&(!img.isConnected||img.currentSrc!==key||!img.complete))continue;
                bitmap=img||await cached(key);
                if(!bitmap)continue;
                const width=img?img.naturalWidth:bitmap.width,height=img?img.naturalHeight:bitmap.height;
                if(!width||!height||width>8192||height>8192||width*height>16000000||pixels+width*height>80000000)continue;
                const canvas=new OffscreenCanvas(width,height);
                canvas.getContext('2d').drawImage(bitmap,0,0,width,height);
                const blob=await canvas.convertToBlob({type:'image/webp',quality:.88});
                if(blob.size>maxPart||blob.type!=='image/webp')continue;
                if(part(blob.type,key,new Uint8Array(await blob.arrayBuffer()))){
                    resources++;pixels+=width*height;
                }
            }catch{/* 未命中、跨源污染或解码失败只计入缺失。 */}
            finally{if(bitmap&&!img)bitmap.close()}
        }
    }finally{controller.abort();clearTimeout(timer)}
    check();
    archive+='--'+boundary+'--\r\n';
    return {url:expectedURL,name:'public-page.mhtml',resources,missing:missing+assets.size-resources,data:encode(encoder.encode(archive))};
}
