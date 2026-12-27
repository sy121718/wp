// 函数在用户选中的文档隔离世界执行。调用方不可提供选择器、脚本、网址或调试命令。
export function inspectPublicPage(action, key, ref, delta, expected) {
    const privatePage='input[type="password"],input[autocomplete^="cc-"],input[autocomplete="one-time-code"],[data-private-page],a[href*="/logout"],a[href*="/signout"],body.logged-in,#wpadminbar';
    if (location.protocol!=='https:' || location.search || document.querySelector(privatePage)) return null;
    const url=location.origin+location.pathname;
    if(action==='check')return {url};
    const forbidden='script,style,template,svg,iframe,object,embed,canvas,video,audio,address,form,input,textarea,select,option,button,code,pre,[contenteditable],[aria-hidden="true"],[inert],[hidden],[data-private],[data-sensitive],[data-secret],[role=textbox],[role=dialog],[autocomplete],[class*="account" i],[id*="account" i],[class*="token" i],[class*="profile" i],[class*="private" i],[class*="secret" i],[id*="secret" i],[id*="private" i],[id*="token" i],[id*="profile" i],.sr-only,.visually-hidden,.screen-reader-text';
    function visible(el) {
        if (!el?.isConnected || el.closest(forbidden))return false;
        const box=el.getBoundingClientRect();
        if(!box.width||!box.height||box.top>=innerHeight||box.bottom<=0||box.left>=innerWidth||box.right<=0)return false;
        for(let current=el;current;current=current.parentElement){
            const css=getComputedStyle(current);
            if(css.display==='none'||css.visibility!=='visible'||Number(css.opacity)<0.05||css.contentVisibility==='hidden')return false;
        }
        return true;
    }
    function text(input,max) {
        const value=input.replace(/\s+/g,' ').trim();
        if (/(?:password|cookie|token|api[_ -]?key|session|secret|access[_ -]?key|bearer|authorization|验证码|密码|密钥|令牌|个人资料|退出登录|收货地址|银行卡|身份证|余额|@|[a-z0-9_-]{28,}|\d[\d +()-]{7,}\d|https?:\/\/)/i.test(value))return '';
        return Array.from(value).slice(0,max).join('');
    }
    if(action==='audit'){
        if(ref||delta || !document.body)return null;
        const body=getComputedStyle(document.body);
        function solid(value){
            const rgb=value?.match(/^rgb\((\d+), (\d+), (\d+)\)$/);
            return rgb?'#'+rgb.slice(1).map(v=>Number(v).toString(16).padStart(2,'0')).join(''):'';
        }
        const audit={
            description:text(document.querySelector('meta[name="description" i]')?.content||'',360),
            headings:[],images:0,missingAlt:0,links:0,unlabeledLinks:0,navLinks:0,actions:[],
            viewportWidth:innerWidth,contentWidth:document.documentElement.scrollWidth,
            bodyFontSize:Math.round(parseFloat(body.fontSize)),bodyColor:solid(body.color),
            background:solid(body.backgroundColor),fontFamily:text(body.fontFamily,80),truncated:false
        };
        if(body.backgroundColor==='rgba(0, 0, 0, 0)')audit.background=solid(getComputedStyle(document.documentElement).backgroundColor);
        // 只汇总公开布局和少量标题/操作名称，正文、地址与链接目标不进入审查结果。
        const mayRead=forbidden.replace(',button,',',');
        const actionWords=/^(?:(?:马上|立即|现在|免费|在线|开始|我要|去|点击|提前|申请){0,3}(?:预约|预订|试用|购买|订购|选购|联系|咨询|下载|订阅|获取|了解更多|查看详情|加入购物车|加入候补|体验|报名|领取|索取|申请|开始使用)|(?:(?:start|try|book|schedule|buy|shop|order|purchase|reserve|subscribe|download|contact|request|join|register|enroll|inquire|explore|get|learn more|watch|sign up|add to (?:cart|bag)|talk to)\b))/i;
        function callsForAction(el,label){
            if(!label||el.closest('nav,footer,[role=navigation],[role=contentinfo]'))return false;
            if(el.matches('a[href]')){
                const href=el.getAttribute('href').trim();
                if(!href||/^(?:javascript|data|file|mailto|tel):|[?@]|(?:login|password|token|checkout|account)/i.test(href))return false;
                if(actionWords.test(label))return true;
            }
            return el.matches('button,[role=button],a[class*="btn" i],a[class*="button" i],a[class*="cta" i]');
        }
        let budget=10000;
        const onPage=el=>{
            if(!el?.isConnected||el.closest(mayRead))return false;
            const r=el.getBoundingClientRect();
            let left=Math.max(0,r.left),right=Math.min(innerWidth,r.right),top=Math.max(-scrollY,r.top),bottom=r.bottom;
            if(r.width<=1 || r.height<=1)return false;
            for(let n=el;n;n=n.parentElement){
                const s=getComputedStyle(n);
                if(s.display==='none'||s.visibility!=='visible'||Number(s.opacity)<.05||s.contentVisibility==='hidden'||s.clip!=='auto'||s.clipPath!=='none')return false;
                if(s.position==='fixed')bottom=Math.min(bottom,innerHeight);
                if(n===el||n===document.body||n===document.documentElement)continue;
                const b=n.getBoundingClientRect();
                if(s.overflowX!=='visible'){left=Math.max(left,b.left);right=Math.min(right,b.right)}
                if(s.overflowY!=='visible'){top=Math.max(top,b.top);bottom=Math.min(bottom,b.bottom)}
            }
            return right-left>1 && bottom-top>1;
        };
        function label(el,max){
            const walker=document.createTreeWalker(el,NodeFilter.SHOW_TEXT);
            let value='';
            while(walker.nextNode() && value.length<400){
                if(--budget<=0){audit.truncated=true;break}
                const n=walker.currentNode;
                if(onPage(n.parentElement))value+=n.nodeValue.slice(0,400)+' ';
            }
            return text(value.trim()||el.getAttribute('aria-label')||'',max);
        }
        const walk=document.createTreeWalker(document.body,NodeFilter.SHOW_ELEMENT);
        while(walk.nextNode()){
            if(--budget<=0){audit.truncated=true;break}
            const el=walk.currentNode;
            if(!el.matches('h1,h2,h3,h4,h5,h6,img,a[href],button,[role=button]')||!onPage(el))continue;
            if(el.matches('img')){
                audit.images++;
                if(!el.hasAttribute('alt'))audit.missingAlt++;
            }else if(/^H[1-6]$/.test(el.tagName)){
                const content=label(el,120);
                if(!content)continue;
                if(audit.headings.length===32)audit.truncated=true;
                else audit.headings.push({level:Number(el.tagName[1]),text:content});
            }else{
                const content=label(el,80);
                if(el.matches('a[href]')){
                    audit.links++;
                    if(el.closest('nav,[role="navigation"]'))audit.navLinks++;
                    if(!content&&!Array.from(el.querySelectorAll('img[alt]')).slice(0,5).some(i=>onPage(i)&&i.alt.trim()))audit.unlabeledLinks++;
                }
                if(!callsForAction(el,content))continue;
                if(audit.actions.length===10)audit.truncated=true;
                else audit.actions.push(content);
            }
        }
        return {url,title:text(document.title,140),text:'',refs:[],confirmed:false,audit};
    }
    function directLabel(el){
        return text(Array.from(el.childNodes).filter(n=>n.nodeType===Node.TEXT_NODE).map(n=>n.nodeValue).join(' '),100);
    }
    function safeAction(el){
        if (!visible(el))return '';
        if(el.matches('summary')&&el.parentElement?.matches('details')&&!el.parentElement.querySelector('form,input,textarea,button,[contenteditable]'))return 'details';
        const href=el.getAttribute('href');
        if(el.matches('a[href]') && /^#[a-zA-Z][a-zA-Z0-9_.-]{0,80}$/.test(href)&&!el.hasAttribute('download')&&!el.hasAttribute('target')&&document.getElementById(href.slice(1)))return 'anchor';
        return '';
    }
    if(action==='scroll'){
        if(!Number.isSafeInteger(delta)||!delta||Math.abs(delta)>900)return null;
        window.scrollBy({top:delta,behavior:'instant'});
    } else if(['hover','checkClick','click'].includes(action)){
        const saved=globalThis.__goWpPublicRefs;
        if(saved?.key!==key || saved.url!==url)return null;
        const item=saved.refs.get(ref);
        if(!item||!visible(item.el)||!item.label||directLabel(item.el)!==item.label)return null;
        const el=item.el;
        if(action==='hover'){
            if(el.closest('button,[role=button],[onclick],[onmouseover],[onmouseenter],a[download]'))return null;
            for(const event of ['pointerover','mouseover','mouseenter']){
                el.dispatchEvent(new MouseEvent(event,{bubbles:event!=='mouseenter',view:window}));
            }
        }else{
            const type=safeAction(el);
            if(!type||type!==item.type||item.href!==el.getAttribute('href'))return null;
            if(action==='checkClick')return {type,label:item.label};
            if(expected?.label!==item.label||expected?.type!==type)return null;
            // 不派发 click 事件，不执行页面自定义操作，仅执行已确认的同页语义。
            if(type==='details')el.parentElement.open=!el.parentElement.open;
            else document.getElementById(item.href.slice(1)).scrollIntoView({block:'start',behavior:'instant'});
        }
    }else if(action!=='observe')return null;
    const refs=[],paragraphs=[],entries=new Map();
    let size=0,nodes=0;
    const walker=document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    while(walker.nextNode()&&nodes++<4000&&size<4600){
        const node=walker.currentNode;
        const el=node.parentElement;
        if(!node.nodeValue.trim()||!visible(el))continue;
        const r=new Range();
        r.selectNodeContents(node);
        const box=r.getBoundingClientRect();
        if(!box.width||!box.height||box.y>=innerHeight||box.bottom<=0||box.x>=innerWidth||box.right<=0)continue;
        const value=text(node.nodeValue,320);
        if(!value)continue;
        paragraphs.push(value);size+=value.length+1;
        if(refs.length>=32||!el.matches('a,summary,h1,h2,h3,li,p,span')||el.closest('[onclick]'))continue;
        const label=directLabel(el);
        if(!label)continue;
        const id='r'+crypto.randomUUID().replaceAll('-','').slice(0,20);
        const type=safeAction(el);
        entries.set(id,{el,label,type,href:el.getAttribute('href')});
        refs.push({ref:id,role:type==="details"?"summary":type==="anchor"?"link":"text",label});
    }
    globalThis.__goWpPublicRefs={key,url,refs:entries};
    return {url,title:text(document.title,140),text:paragraphs.join('\n'),refs,confirmed:action==='click'};
}
