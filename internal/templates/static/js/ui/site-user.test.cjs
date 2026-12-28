const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs'), path = require('node:path'), vm = require('node:vm');
const ui = path.join(__dirname, '../../../../..', 'pkg/view/ui/assets/js/ui');
const source = (dir, name) => fs.readFileSync(path.join(dir, name + '.js'), 'utf8');
const tick = () => new Promise(setImmediate);
const modes = ['login','register','forgot','reset','account','profile','preference','password','sessions'];

// 组件单测只提供模板的节点、标准选择器子集和冒泡；会话 GET、写生命周期和成功事件用生产脚本。
function dom(document, tagName, attrs = {}, parent) {
    const attrsMap = {...attrs};
    const el = {tagName: tagName.toUpperCase(), children: [], textContent:'', value:'', checked:false, disabled:false, hidden:false,
        get name() { return attrsMap.name; }, get type() { return attrsMap.type; }, get attributes() { return Object.keys(attrsMap).map(name => ({name})); },
        get isConnected() { return !!this.parentNode?.isConnected; }, get firstElementChild() { return this.children[0]; },
        getAttribute(k) { return attrsMap[k] ?? null; }, hasAttribute(k) { return k in attrsMap; },
        setAttribute(k,v) { attrsMap[k] = String(v); }, removeAttribute(k) { delete attrsMap[k]; },
        appendChild(n) { n.parentNode = this; this.children.push(n); return n; },
        replaceWith(node) {
            const parent = this.parentNode;
            if (!parent) return;
            parent.children[parent.children.indexOf(this)] = node;
            node.parentNode = parent;
            this.parentNode = null;
        },
        replaceChildren(...nodes) { for (const n of this.children) n.parentNode = null; this.children = []; nodes.flatMap(n => n.tagName === 'FRAGMENT' ? n.children : [n]).forEach(n => this.appendChild(n)); },
        matches(selector) {
            if (selector.includes(':not(')) { const [base, not] = selector.slice(0,-1).split(':not('); return this.matches(base) && !this.matches(not); }
            const tag = selector.match(/^\w+/)?.[0];
            if (tag && tag.toUpperCase() !== this.tagName) return false;
            for (const [, k, v] of selector.matchAll(/\[([\w-]+)(?:="([^"]*)")?\]/g)) if (!this.hasAttribute(k) || (v !== undefined && v !== this.getAttribute(k))) return false;
            return true;
        },
        closest(s) { for (let n = this; n?.matches; n = n.parentNode) if (n.matches(s)) return n; return null; },
        querySelectorAll(s) {
            const result = [], selectors = s.split(/,\s*/).map(p => p.split(/\s+/));
            function visit(node) {
                if (selectors.some(parts => {
                    let n = node, i = parts.length - 1;
                    if (!n.matches(parts[i--])) return false;
                    while (i >= 0) {
                        n = n.parentNode;
                        if (parts[i] === '>') { i--; if (!n?.matches?.(parts[i])) return false; }
                        else { n = n?.closest?.(parts[i]); if (!n) return false; }
                        i--;
                    }
                    return true;
                })) result.push(node);
                node.children.forEach(visit);
            }
            this.children.forEach(visit); return result;
        },
        querySelector(s) { return this.querySelectorAll(s)[0] || null; },
        focus() { document.activeElement = this; },
        reset() { this.querySelectorAll('input,select,textarea').forEach(f => {if (f.type!=='hidden') f.value=''; f.checked=false;}); },
        cloneNode(deep) { const copy = dom(document, tagName, attrsMap); if (deep) this.children.forEach(n => copy.appendChild(n.cloneNode(true))); return copy; },
        dispatchEvent(e) { if (e.bubbles && this.isConnected) document.fire(this, e); return !e.defaultPrevented; },
    };
    if (parent) parent.appendChild(el);
    return el;
}

function env({preview=false, state='default', base=true} = {}) {
    const events = new Map(), posts = [], gets = [], nav = [], queued = new Map();
    const document = {readyState:'loading', isConnected:true, baseURI:'https://shop.test/', documentElement:{lang:'en-US'},
        addEventListener(k,f) { if (!events.has(k)) events.set(k,[]); events.get(k).push(f); },
        fire(target,e) { Object.defineProperty(e, 'target', {value:target}); (events.get(e.type)||[]).forEach(f => f(e)); },
        createElement() { return {content:document.fragment}; },
    };
    const add = (tag, attrs, parent) => dom(document,tag,attrs,parent);
    const body = add('body'); body.parentNode = document;
    document.querySelectorAll = s => body.querySelectorAll(s);
    document.querySelector = s => body.querySelector(s);
    const window = {document, location:{...new URL(document.baseURI), href:document.baseURI, origin:new URL(document.baseURI).origin, search:'', assign:url=>nav.push(url)},
        WPSitePreview:{active:preview, state},
    };
    const data = {session:{authenticated:false,subject:""}, account:{username:'visitor',nickname:'初值', displayName:'账号姓名', profileLocale:'en', registeredAt:0}, sessions:[]};
    let token = 'fixture-initial', resolveWrite;
    const reply = (value, status=200, csrf=token) => ({ok:status===200, status, headers:new Headers(csrf ? {'X-CSRF-Token':csrf} : {}), json:async()=>({code:status,data:value,message:'未完成'})});
    window.fetch = (url, options) => {
        assert.equal(options.credentials,'same-origin'); assert.equal(options.method || 'GET','GET');
        assert.ok(url.startsWith('/api/site/user/')); const kind=url.slice('/api/site/user/'.length); gets.push(kind);
        if (preview) throw new Error('预览不得联网');
        return queued.get(kind)?.shift() || Promise.resolve(reply(data[kind]));
    };
    window.addEventListener = () => {};
    window.removeEventListener = () => {};
    document.dispatchEvent = e => document.fire(document, e);
    const fetch = (url, opts) => {
        assert.equal(opts.method, 'POST');
        assert.equal(opts.headers['X-CSRF-Token'], token);
        posts.push(url);
        return new Promise(resolve => { resolveWrite = resolve; });
    };
    const ctx = vm.createContext({window, document, location:window.location, fetch, AbortController,
        Event, CustomEvent, URL, URLSearchParams, Intl, setTimeout, clearTimeout, HTMLTemplateElement:class {} });
    vm.runInContext(source(ui,'site-data'),ctx);
    if (base) vm.runInContext(source(ui,'request'),ctx);
    if (base) window.WBUI.registerControl = () => {};
    const load = () => vm.runInContext(source(__dirname,'site-user'),ctx);
    load();
    function widget(id, initial='login') {
        const root = add('div',{'data-user-form':initial,'data-component-instance':id,'data-site-read':'/api/site/user/session','data-site-view':'userSession'},body);
        const title=add('h2',{'data-user-title':''},root), status=add('p',{'data-site-status':''},root), retry=add('button',{'data-user-retry':''},root);
        retry.hidden=true; add('div',{'data-user-guest':''},root);
        for (const label of ['activation-sent','activation-mail-failed','activated','reset-sent']) add('span',{'data-user-flow-label':label},root).textContent=label;
        for (const label of ['default','loading','empty','unauthenticated','validation-error','service-error','submitting','success','forbidden','action-unavailable']) add('span',{'data-user-preview-label':label},root).textContent=label;
        const sections={}, forms={};
        for (const mode of modes) {
            add('span',{'data-user-mode-title':mode},root).textContent=mode;
            const section=sections[mode]=add('section',{'data-user-section':mode},root); section.hidden = initial !== mode;
        }
        function form(section, flow, op, fields, extra={}) {
            const f = add('form',{'action':'/api/site/user/ui/'+op,method:'post','data-write':'','data-write-target':'result','data-write-swap':'innerHTML','data-write-session':'visitor','data-user-flow':flow,...extra},section);
            f.method='post'; f.fields=add('fieldset',{'data-user-fields':''},f); f.fields.disabled=true;
            for (const [name,type,key] of fields) add('input',{name,type, ...(key?{'data-user-field':key}:{})},f.fields);
            add('button',{type:'submit'},f.fields); f.result=add('div',{'data-user-result':'','data-write-result':''},f); f.status=add('div',{'data-write-status':''},f); forms[flow]=f; return f;
        }
        form(sections.login,'login','login',[['account','text'],['password','password']]);
        form(sections.register,'register','register',[['email','email'],['password','password']],{'data-user-register-entry':''});
        form(sections.register,'activate','activate',[['key','text']],{'data-user-register-verify':''}).hidden=true;
        form(sections.register,'resend','resend',[['email','email']],{'data-user-register-resend':''}).hidden=true;
        form(sections.forgot,'forgot','forgot',[['email','email']]); form(sections.reset,'reset','reset',[['email','email'],['key','text'],['password','password']]);
        form(sections.account,'logout','logout',[]);
        form(sections.profile,'profile','account/profile',[['nickname','text'],['locale','hidden','profileLocale']]);
        form(sections.preference,'preference','account/preference',[['pageSize','number']]);
        form(sections.password,'password','account/password',[['newPassword','password']]);
        const devices=add('div',{'data-user-devices':''},sections.sessions), list=add('ul',{'data-user-device-list':''},devices);
        add('p',{'data-user-empty':''},devices);
        const template=add('template',{'data-user-device':''},devices), row=add('li'); template.content={firstElementChild:row};
        for (const key of ['agent','meta','current']) add('span',{['data-device-'+key]:''},row);
        form(row,'revoke','sessions/revoke',[['id','hidden']]); form(devices,'revoke-others','sessions/revoke-others',[]);
        const fact=add('span',{'data-user-value':'displayName'},sections.account);
        add('div',{'data-user-account-read':''},root); add('div',{'data-user-devices-read':''},root);
        const click = (mode) => add('button',{'data-user-mode':mode},root).dispatchEvent(new CustomEvent('click',{bubbles:true}));
        return {root,title,status,retry,sections,forms,fact,list,click};
    }
    function hold(kind) {
        let complete; const response = new Promise(resolve => { complete=resolve; });
        if (!queued.has(kind)) queued.set(kind,[]);
        queued.get(kind).push(response); return complete;
    }
    function start(f) {
        f.dispatchEvent(new CustomEvent('submit',{bubbles:true,cancelable:true}));
        resolveWrite = null;
        const pending = window.WBUI.writeBase.request({method:'POST', form:f, action:f.getAttribute('action'), body:new URLSearchParams(),
            target:f.querySelector('[data-write-result]'), swap:'innerHTML'});
        assert.ok(resolveWrite, '当前状态不能发送访客写请求');
        return {pending, resolve:resolveWrite};
    }
    async function finish(c, {status=200,type='text/html',receipt=true,role='status',mail,text='已完成',rotate=false}={}) {
        const fragment=add('fragment');
        const node=add('p',status===200?{role,...(receipt?{'data-user-receipt':''}:{}), ...(mail!==undefined?{'data-user-mail-queued':mail}:{})}:{role:'alert','data-ui-error':''},fragment);
        node.textContent=text; document.fragment=fragment;
        const headers = new Headers({'Content-Type':type});
        if(rotate){token='fixture-'+(posts.length+1);headers.set('X-CSRF-Token',token);}
        c.resolve({ok:status===200, status, redirected:false, headers, text:async()=>'<p>'+text+'</p>'});
        await c.pending;
        return node;
    }
    const refresh = async a => { await window.WPSiteData.refresh(a.root); await tick(); };
    return {window,document,data,gets,posts,nav,events,widget,load,hold,reply,refresh,start,finish,add,currentToken:()=>window.WPSiteSession?.csrfToken===token};
}
const field = (f,name) => f.querySelector('[name="'+name+'"]');
function edit(f,key,value) { const input=field(f,key); input.value=value; input.dispatchEvent(new CustomEvent('input',{bubbles:true})); return input; }
const active = a => a.root.getAttribute('data-user-active');

test('访客先读会话；缺写基座、缺令牌、读取失败及匿名私有入口均不解禁私有字段',async()=>{
    const noBase=env({base:false}), missing=noBase.widget('missing'); await noBase.refresh(missing);
    assert.ok(missing.forms.login.fields.disabled); assert.deepEqual(noBase.gets,[]);
    const e=env(), a=e.widget('A','profile'); a.click('login'); assert.ok(a.forms.login.fields.disabled);
    e.hold('session')(e.reply({authenticated:true,subject:"visitor"},200,'')); await e.refresh(a);
    assert.ok(a.forms.login.fields.disabled); assert.ok(a.forms.profile.fields.disabled); assert.equal(a.retry.hidden,false);
    e.hold('session')(e.reply(null,503)); await e.refresh(a); assert.equal(a.status.textContent,'未完成');
    await e.refresh(a); a.click('sessions'); assert.equal(active(a),'login'); assert.equal(a.forms.login.fields.disabled,false);
    assert.ok(a.forms.profile.fields.disabled); assert.deepEqual(e.gets,['session','session','session']); assert.deepEqual(e.posts,[]);
});

test('资料读取前不可写，切换与轮询保留脏字段；写失败只更新本表单错误区',async()=>{
    const e=env(), a=e.widget('A','profile'); e.data.session.authenticated=true; e.data.session.subject='visitor';
    const release=e.hold('account'); const session=e.refresh(a); await tick(); assert.ok(a.forms.profile.fields.disabled);
    release(e.reply(e.data.account)); await session; await tick(); const f=a.forms.profile;
    assert.equal(f.fields.disabled,false); assert.equal(field(f,'locale').value,'en'); assert.equal(a.fact.textContent,'账号姓名');
    const input=edit(f,'nickname','待保存'); input.focus(); await e.refresh(a);
    await e.finish(e.start(f),{status:422,text:'校验失败'}); assert.equal(f.status.firstElementChild.textContent,'校验失败');
    assert.equal(field(f,'nickname').value,'待保存'); assert.equal(e.document.activeElement,input); assert.ok(f.hasAttribute('data-user-dirty'));
    a.click('preference'); a.click('profile'); await tick(); assert.equal(field(f,'nickname').value,'待保存'); assert.equal(e.posts.length,1);
    const c=e.start(f); edit(f,'nickname','发出后又编辑'); await e.finish(c); await tick();
    assert.equal(field(f,'nickname').value,'发出后又编辑'); assert.ok(f.hasAttribute('data-user-dirty')); assert.equal(f.status.children.length,0);
    const stale=e.hold('account'); a.click('profile'); await tick();
    e.data.account.nickname='已保存'; await e.finish(e.start(f)); stale(e.reply({username:'visitor',nickname:'写入前'})); await tick(); assert.equal(field(f,'nickname').value,'已保存');
});

test('登录只认本表单的成功回执；可信会话确认前不读取私有内容或执行作者导航',async()=>{
    const e=env(), a=e.widget('A'), b=e.widget('B'); await e.refresh(a); await e.refresh(b);
    a.root.setAttribute('data-user-next','/members?tab=profile'); b.root.setAttribute('data-user-next','/other');
    const draft='未提交的输入'; edit(a.forms.login,'password',draft); edit(b.forms.login,'password',draft);
    for(const bad of [{status:401},{type:'application/json'},{receipt:false},{role:'alert'}]) {
        await e.finish(e.start(a.forms.login),bad); assert.equal(e.nav.length,0); assert.ok(field(a.forms.login,'password').value===draft);
    }
    const prior=e.start(a.forms.login), latest=e.start(a.forms.login); await e.finish(prior); assert.ok(field(a.forms.login,'password').value===draft);
    const waiting=e.hold('session'); await e.finish(latest,{rotate:true}); await tick();
    assert.equal(a.forms.login.result.firstElementChild.getAttribute('role'),'status'); assert.equal(a.forms.login.status.children.length,0);
    assert.ok(field(a.forms.login,'password').value===''); assert.ok(field(b.forms.login,'password').value===draft);
    assert.equal(active(a),'login'); assert.equal(active(b),'login'); assert.ok(a.sections.account.hidden); assert.deepEqual(e.nav,[]); assert.ok(!e.gets.includes('account'));
    waiting(e.reply({authenticated:true,subject:"visitor"})); await tick(); assert.deepEqual(e.nav,[e.window.location.origin+'/members?tab=profile']); assert.ok(e.currentToken());
    await e.refresh(a); assert.equal(e.nav.length,1);
});

test('登录后的匿名/失败确认不能触发下一步，之后轮询也不能补跑；异站 next 不导航',async()=>{
    for (const status of [200,503]) {
        const e=env(), a=e.widget('A'); await e.refresh(a); a.root.setAttribute('data-user-next','/members');
        e.hold('session')(e.reply({authenticated:false,subject:""},status)); await e.finish(e.start(a.forms.login)); await tick();
        e.data.session.authenticated=true; e.data.session.subject='visitor'; await e.refresh(a); assert.deepEqual(e.nav,[]); assert.equal(active(a),'account'); assert.equal(e.gets.filter(k=>k==='account').length,1);
    }
    const e=env(), a=e.widget('A'); await e.refresh(a); a.root.setAttribute('data-user-next','//other.invalid');
    e.data.session.authenticated=true; e.data.session.subject='visitor'; await e.finish(e.start(a.forms.login)); await tick();
    assert.deepEqual(e.nav,[]); assert.equal(active(a),'account'); assert.equal(e.gets.filter(k=>k==='account').length,1);
});

test('作者认证动作只在发起实例执行一次；跨组件私有目标按自己的会话确认并聚焦',async()=>{
    const e=env(), a=e.widget('A'), b=e.widget('B'), c=e.widget('C'); for (const w of [a,b,c]) await e.refresh(w);
    e.add('template',{'data-component-action':'authenticated'},a.root); a.root.setAttribute('data-user-auto-title','false'); a.title.textContent='欢迎';
    let calls=0; e.window.WPSiteActions={run(root,key){assert.equal(root,a.root); assert.equal(key,'authenticated'); calls++;
        b.sections.profile.hidden=false; b.root.dispatchEvent(new CustomEvent('site:action',{bubbles:true,detail:{instanceId:'B',part:'profile'}})); return true;}};
    e.data.session.authenticated=true; e.data.session.subject='visitor'; await e.finish(e.start(a.forms.login)); await tick(); await tick();
    assert.equal(calls,1); assert.equal(active(b),'profile'); assert.equal(e.document.activeElement,b.sections.profile); assert.equal(active(c),'account');
    assert.equal(a.title.textContent,'欢迎'); assert.deepEqual(e.nav,[]);
});

test('退出即清除所有组件的旧主体；在途会话轮询和资料不能将其带回，后续会话令牌一致',async()=>{
    const e=env(), a=e.widget('A','account'), b=e.widget('B','profile'); e.data.session.authenticated=true; e.data.session.subject='visitor';
    await e.refresh(a); await e.refresh(b); assert.notEqual(a.fact.textContent,''); edit(b.forms.profile,'nickname','旧草稿');
    const old=e.reply({authenticated:true,subject:"visitor"}), session=e.hold('session'), account=e.hold('account');
    const poll=e.window.WPSiteData.refresh(a.root); b.click('profile'); await tick();
    e.data.session.authenticated=false; e.data.session.subject=''; await e.finish(e.start(a.forms.logout),{rotate:true});
    for(const w of [a,b]){assert.equal(active(w),'login'); assert.equal(w.fact.textContent,''); assert.ok(w.forms.profile.fields.disabled);}
    assert.equal(field(b.forms.profile,'nickname').value,''); assert.equal(field(b.forms.profile,'locale').value,'');
    session(old); await poll; await tick();
    assert.ok(e.currentToken()); assert.equal(e.gets.at(-1),'session'); assert.equal(a.forms.login.fields.disabled,false);
    // 旧资料尚未返回，新主体也能先完成会话确认；旧资料不能出现在新主体的视图。
    e.data.session.authenticated=true; e.data.session.subject='visitor-b'; await e.finish(e.start(a.forms.login),{rotate:true}); await tick();
    assert.equal(active(a),'account'); assert.equal(a.fact.textContent,''); assert.equal(active(b),'account');
    const fresh=e.hold('account'); account(e.reply({username:'visitor',nickname:'旧资料',displayName:'旧主体'})); await tick();
    assert.equal(a.fact.textContent,''); assert.equal(b.fact.textContent,''); assert.ok(a.forms.profile.fields.disabled);
    fresh(e.reply({username:'visitor',nickname:'新资料',displayName:'新主体'})); await tick(); assert.equal(a.fact.textContent,'新主体'); assert.equal(b.fact.textContent,'新主体');
});

test('注册用 Jet 入队事实分流、校验码和重发局限本实例，不覆盖其他表单密码',async()=>{
    for(const mail of ['true','false']) {
        const e=env(), a=e.widget('A','register'), b=e.widget('B','register'); await e.refresh(a); await e.refresh(b);
        edit(a.forms.register,'email','sample@example.invalid'); edit(a.forms.register,'password','合成草稿'); edit(a.forms.login,'password','另一表单草稿');
        for (const invalid of [undefined,'unknown']) {
            await e.finish(e.start(a.forms.register),{mail:invalid}); assert.equal(a.forms.register.hidden,false); assert.ok(field(a.forms.register,'password').value!=='');
        }
        await e.finish(e.start(a.forms.register),{mail}); assert.equal(a.forms.register.hidden,true); assert.equal(a.forms.activate.hidden,false);
        assert.equal(field(a.forms.resend,'email').value,'sample@example.invalid'); assert.equal(a.status.textContent,mail==='true'?'activation-sent':'activation-mail-failed');
        assert.equal(a.forms.register.result.firstElementChild.getAttribute('data-user-mail-queued'),mail); assert.equal(a.forms.register.status.children.length,0); assert.ok(b.forms.activate.hidden);
        await e.finish(e.start(a.forms.resend)); assert.equal(a.status.textContent,'activation-sent');
        edit(a.forms.activate,'key','样例验证码'); await e.finish(e.start(a.forms.activate)); assert.equal(active(a),'login'); assert.equal(a.status.textContent,'activated');
        assert.ok(field(a.forms.activate,'key').value===''); assert.ok(field(a.forms.login,'password').value!==''); assert.equal(e.gets.length,2);
    }
});

test('找回与重置延用同一组件；轮询保留代码与焦点，只有本表单的成功才清理输入',async()=>{
    const e=env(), a=e.widget('A','forgot'); await e.refresh(a); edit(a.forms.forgot,'email','sample@example.invalid'); await e.finish(e.start(a.forms.forgot));
    const f=a.forms.reset; assert.equal(active(a),'reset'); assert.equal(field(f,'email').value,'sample@example.invalid'); assert.equal(a.status.textContent,'reset-sent');
    edit(f,'key','样例验证码'); edit(f,'password','重置草稿'); field(f,'key').focus(); await e.finish(e.start(f),{status:422}); await e.refresh(a);
    assert.ok(field(f,'key').value!=='' && field(f,'password').value!==''); assert.equal(e.document.activeElement,field(f,'key'));
    await e.finish(e.start(f),{text:'请重新登录'}); await tick(); assert.equal(active(a),'login'); assert.equal(a.status.textContent,'请重新登录');
    assert.ok(field(f,'key').value==='' && field(f,'password').value==='');
});

test('提交后切换表单不抢焦点或误导航，已经成功的登录仍要核实会话',async()=>{
    const e=env(), a=e.widget('A','forgot'); await e.refresh(a);
    const forgot=e.start(a.forms.forgot); a.click('login'); const input=edit(a.forms.login,'account','其他草稿'); input.focus();
    await e.finish(forgot); assert.equal(active(a),'login'); assert.equal(e.document.activeElement,input);
    a.root.setAttribute('data-user-next','/members'); const login=e.start(a.forms.login); a.click('register');
    edit(a.forms.register,'email','draft@example.invalid'); e.data.session.authenticated=true; e.data.session.subject='visitor'; await e.finish(login); await tick();
    assert.equal(active(a),'account'); assert.equal(field(a.forms.register,'email').value,'draft@example.invalid');
    assert.deepEqual(e.nav,[]); assert.deepEqual(e.gets,['session','session','account']); assert.equal(e.posts.length,2);
});

test('设备撤销仅刷新所在账号设备列表，当前设备不可撤销；改密回到匿名会话',async()=>{
    const e=env(), a=e.widget('A','sessions'); e.data.session.authenticated=true; e.data.session.subject='visitor';
    e.data.sessions=[{id:'here',current:true},{id:'other',current:false}]; await e.refresh(a);
    assert.equal(a.list.children.length,2); assert.ok(a.list.children[0].querySelector('form').hidden);
    const revoke=a.list.children[1].querySelector('form'); assert.equal(field(revoke,'id').value,'other');
    e.data.sessions=e.data.sessions.slice(0,1); await e.finish(e.start(revoke)); await tick(); assert.equal(a.list.children.length,1);
    await e.finish(e.start(a.forms['revoke-others'])); await tick(); assert.equal(e.gets.at(-1),'sessions');
    a.click('password'); e.data.session.authenticated=false; e.data.session.subject=''; await e.finish(e.start(a.forms.password)); await tick();
    assert.equal(active(a),'login'); assert.equal(a.list.children.length,0); assert.ok(a.forms.password.fields.disabled);
});

test('不消费其他表单、放在错误区或嵌错位置的回执，不读取成功事件的详情',async()=>{
    const e=env(), a=e.widget('A'); await e.refresh(a); const f=a.forms.login;
    const emit=target=>{const ev=new CustomEvent('write:success',{bubbles:true}); Object.defineProperty(ev,'detail',{get(){throw new Error('账号消费不应读取请求正文');}});target.dispatchEvent(ev);};
    const mark=parent=>e.add('p',{'data-user-receipt':'',role:'status'},parent);
    mark(f.status); mark(e.add('div',{},f.result)); mark(a.forms.register.result); emit(f); await tick(); assert.deepEqual(e.gets,['session']);
    mark(f.result); const path=f.getAttribute('action'); f.setAttribute('action','/api/site/user/login'); emit(f); await tick(); assert.deepEqual(e.gets,['session']);
    f.setAttribute('action',path); const foreign=e.add('form',{'action':path},a.root); emit(foreign); await tick(); assert.deepEqual(e.gets,['session']);
    emit(f); await tick(); assert.deepEqual(e.gets,['session','session']); e.load(); assert.equal(e.events.get('write:success').length,1);
});

test('预览九态使用真实读写基座：账号和设备只用样例，写不会发出；成功和错误区域独立',async()=>{
    for (const state of ['default','loading','empty','unauthenticated','validation-error','service-error','submitting','success','forbidden']) {
        const e=env({preview:true,state}), a=e.widget('A','profile'); e.window.location.search='?key=sample&email=sample%40example.invalid'; await e.refresh(a);
        assert.equal(a.root.getAttribute('data-user-state'),state); assert.equal(a.forms.login.fields.disabled,['loading','submitting'].includes(state));
        if (['unauthenticated','forbidden'].includes(state)) assert.equal(active(a),'login');
        if (state==='default') assert.equal(field(a.forms.profile,'nickname').value,'Alex');
        if (state==='success'){assert.equal(a.forms.logout.result.textContent,'success'); assert.equal(a.forms.logout.status.textContent,'');}
        if (state==='validation-error') assert.equal(a.forms.profile.status.textContent,state);
        assert.ok(field(a.forms.reset,'key').value==='' && field(a.forms.reset,'email').value==='');
        assert.throws(()=>e.start(a.forms.login)); a.click('sessions'); await tick(); assert.deepEqual(e.gets,[]); assert.deepEqual(e.posts,[]);
    }
});

test('真实重置链接只在第一次会话就绪时回填，后续轮询不覆盖编辑值',async()=>{
    const e=env(), a=e.widget('A','account'); e.window.location.search='?key=samplecode&email=sample%40example.invalid'; await e.refresh(a);
    assert.equal(active(a),'reset'); assert.ok(field(a.forms.reset,'key').value==='samplecode'); edit(a.forms.reset,'key','已编辑'); await e.refresh(a);
    assert.ok(field(a.forms.reset,'key').value==='已编辑');
});
