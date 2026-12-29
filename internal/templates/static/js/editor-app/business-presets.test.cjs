const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

function stripModuleSyntax(src) {
    const exported = [];
    const body = src
        .replace(/\bimport\s*\{([\s\S]*?)\}\s*from\s*["'][^"']+["']\s*;?/g, function (_, bindings) {
            return bindings.split(',').map(function (part) {
                const m = part.trim().match(/^([A-Za-z_$][\w$]*)\s+as\s+([A-Za-z_$][\w$]*)$/);
                return m ? 'var ' + m[2] + ' = typeof ' + m[1] + ' !== "undefined" ? ' + m[1] + ' : undefined;' : '';
            }).join('');
        })
        .replace(/\bexport\s*\{([\s\S]*?)\}\s*;?/g, function (_, list) {
            list.split(',').forEach(function (part) {
                const m = part.trim().match(/^([A-Za-z_$][\w$]*)\s+as\s+([A-Za-z_$][\w$]*)$/);
                if (m) exported.push([m[2], m[1]]);
                else if (part.trim()) exported.push([part.trim(), part.trim()]);
            });
            return '';
        })
        .replace(/\bexport\s+(?=(?:async\s+)?(?:function|const|var|let|class)\b)/g, '');
    const assign = exported.map(function (pair) {
        return 'globalThis[' + JSON.stringify(pair[0]) + ']=' + pair[1] + ';';
    }).join('');
    return '(function(){\n' + body + '\n' + assign + '\n})();';
}


function setup(blocks = []) {
    let document;
    class Element {
        constructor(tag) { this.tagName = tag.toUpperCase(); this.children = []; this.events = {}; this.attributes = {}; this.isConnected = true; this.value = ''; this.textContent = ''; this.dataset = {}; this.style = {}; this.classList = {toggle(){}}; }
        cloneNode() { return Object.assign(new Element(this.tagName), {attributes:{...this.attributes}}); }
        append(...nodes) { nodes.forEach(node => { node.parent = this; this.children.push(node); }); }
        appendChild(node) { this.append(node); }
        setAttribute(key, value) { this.attributes[key] = value; }
        getAttribute(key) { return this.attributes[key] ?? (['name','type'].includes(key) ? this[key] ?? null : null); }
        hasAttribute(key) { return key in this.attributes; }
        removeAttribute(key) { delete this.attributes[key]; }
        addEventListener(key, fn) { (this.events[key] ||= []).push(fn); }
        querySelector(selector) { if (selector === '.wb-palette-icon') return {innerHTML:''}; return this.querySelectorAll(selector)[0] || null; }
        querySelectorAll(selector) { return all(this).slice(1).filter(node => selector.split(',').some(part=>matches(node,part.trim()))); }
        closest(selector) { for(let node=this;node;node=node.parent)if(matches(node,selector))return node;return null; }
        dispatchEvent() {}
        focus() { document.activeElement = this; }
        select() { this.selected = true; }
        showModal() { this.open = true; }
        close() { this.open = false; this.fire('close'); }
        remove() { this.parent.children = this.parent.children.filter(node => node !== this); this.isConnected = false; }
        fire(key) { const event = { prevented:false, preventDefault() { this.prevented = true; } }; (this.events[key] || []).forEach(fn => fn(event)); return event; }
    }
    function matches(node, selector) {
        if (selector === node.tagName.toLowerCase()) return true;
        if(selector==='[name]')return !!node.name;
        const attr=selector.match(/^(\w+)?\[([\w-]+)(?:="([^"]*)")?\]$/);
        return !!attr && (!attr[1] || node.tagName===attr[1].toUpperCase()) && (attr[3]!==undefined ? node.getAttribute(attr[2])===attr[3] : node.hasAttribute(attr[2]));
    }
    function all(root) { return [root, ...root.children.flatMap(all)]; }
    const listeners={};
    document = {baseURI:'https://example.test/', readyState:'loading',addEventListener:(name,fn)=>listeners[name]=fn,querySelector:()=>null,body:new Element('body'), activeElement:null, createElement:tag=>new Element(tag), createTextNode:text=>Object.assign(new Element('text'),{textContent:text}), getElementById:id=>all(document.body).find(node=>node.id===id), dispatchEvent(event) { state.rescans++; } };
    // 宿主单测仅提供脚本操作的节点，实际 Jet 权限、文案和属性由浏览器夹具覆盖。
    const template = new Element('template');
    template.id='wb-business-preset';
    template.content={querySelector:()=>({cloneNode(){
        function add(parent,tag,attr) {const el=new Element(tag);if(attr)el.setAttribute(attr,'');parent.append(el);return el;}
        const dlg=new Element('dialog');dlg.id='wb-business-preset-dialog';
        add(dlg,'h3');add(dlg,'p','data-preset-description');
        add(add(dlg,'div','data-preset-choices'),'button','data-preset-choice');
        const form=add(dlg,'form','data-write');
        form.method='post';form.setAttribute('action','/api/block/create');
        form.setAttribute('data-write-target','result');form.setAttribute('data-write-swap','innerHTML');
        add(form,'label');add(form,'div','data-write-result');add(form,'p','data-write-status').id='wb-business-preset-status';
        for(const name of ['name','projectId','presetKey','presetVersion','kind','category','reuseMode']){
            Object.assign(add(form,'input'),{name,type:name==='name'?'text':'hidden'});
        }
        add(dlg,'button','data-preset-cancel').textContent='取消';
        return dlg;
    }})};
    document.body.append(template);
    const opener = new Element('button'); document.activeElement = opener;
    const state = { inserts:[], notices:[], renders:0, edits:0, rescans:0 };
    const base = { owns() { return true; } };
    const self = {
        pendingInsertTarget:{id:'target',placement:'inside'},
        findNode:id=>id==='target' ? {id} : null,
        insertComponent(...args) { state.inserts.push(args); },
        globalRefItem:block=>({type:'core.globalref',props:{blockId:block.id}}),
        renderPaletteBlocks() { state.renders++; }, showEdit() { state.edits++; }, feedback:{fail:(action,text)=>{ assert.equal(action,'insert'); state.notices.push(text); }}
    };
    const meta = {projectId:'project-A',blocks};
    const preset = {presetKey:'user.account',presetVersion:2,label:'账号中心',category:'general'};
    const window = {location:{origin:'https://example.test'}, WBUI:{writeBase:base}};
    const requests=[];
    const sandbox = vm.createContext({document,window,URL,FormData,CustomEvent:class{constructor(type,detail){this.type=type;this.detail=detail;}},wbText:(_key, fallback)=>fallback,wbFormat:(tpl,args)=>String(tpl).replace(/\{(\w+)\}/g,(m,k)=>Object.prototype.hasOwnProperty.call(args,k)?String(args[k]):m),fetch:async(url,opts)=>{requests.push({url,opts});throw new Error('业务预设不得自行发请求');}});
    document.addEventListener('wb:rescan', () => state.rescans++);
    // 产物由 esbuild 生成：导出是文末的 `export { … };` 块（顶层 function 声明
    // 在 vm 里会挂到 context 上）；只剥导出语句，断言一律不动。
    vm.runInContext(stripModuleSyntax(fs.readFileSync(__dirname+'/business-presets.js','utf8')),sandbox);
    function open() { sandbox.openBusinessPreset(self,preset,meta); return document.getElementById('wb-business-preset-dialog'); }
    return {document,opener,state,self,meta,preset,window,open,all,sandbox,requests};
}

function successFragment(e, dialog, id) {
    const result = e.all(dialog).find(node => node.hasAttribute('data-write-result'));
    const link = e.document.createElement('a');
    link.setAttribute('data-block-created-link', '');
    link.setAttribute('href', '/workbench?block=' + id);
    result.append(link);
    return result;
}

test('首次命名只声明来源，省略文档并沿原生表单提交', () => {
    const e = setup(), dialog = e.open(), nodes = e.all(dialog), form = nodes.find(node=>node.tagName==='FORM');
    assert.equal(form.method,'post');
    assert.equal(form.getAttribute('action'),'/api/block/create');
    assert.equal(form.getAttribute('data-write-target'),'result');
    assert.equal(form.getAttribute('data-write-swap'),'innerHTML');
    assert.equal(form.getAttribute('data-write'),'');
    assert.equal(form.getAttribute('data-write-url'),null);
    assert.equal(form.getAttribute('data-write-handler'),null);
    assert.ok(nodes.some(node => node.hasAttribute('data-write-result')), '必须有 Jet 声明的结果区');
    assert.equal(nodes.some(node=>node.name==='document'),false);
    const inputs=nodes.filter(node=>node.tagName==='INPUT');
    assert.deepEqual(inputs.map(node=>node.name).sort(),['name','projectId','presetKey','presetVersion','kind','category','reuseMode'].sort());
    assert.equal(inputs.filter(node=>node.type!=='hidden').length,1);
    assert.equal(e.document.activeElement.name,'name'); assert.equal(e.document.activeElement.selected,true);
    assert.equal(e.state.inserts.length,0);
    e.document.activeElement.value='用户刚命名'; e.open();
    assert.equal(e.all(e.document.body).filter(node=>node.tagName==='DIALOG').length,1);
    assert.equal(e.document.activeElement.value,'用户刚命名');
    assert.equal(e.state.rescans,0, '原生表单由委托监听提交');
});

test('成功回执只插全局引用，回执AST不留作前端预设源', () => {
    const e=setup(),dialog=e.open(),form=e.all(dialog).find(node=>node.tagName==='FORM');
    e.self.pendingInsertTarget={id:'changed',placement:'after'};
    successFragment(e, dialog, 'block-A');
    form.fire('write:success');
    assert.equal(e.state.inserts.length,1); assert.equal(e.state.inserts[0][0].type,'core.globalref'); assert.equal(e.state.inserts[0][0].props.blockId,'block-A');
    assert.deepEqual(e.state.inserts[0].slice(1),['target','inside']);
    assert.equal(e.meta.blocks.length,1); assert.equal('document' in e.meta.blocks[0],false); assert.equal(e.state.renders,1);
    assert.equal(e.document.getElementById(dialog.id),undefined); assert.equal(e.document.activeElement,e.opener);
    assert.equal(e.requests.length,0);
});

test('回执缺少实体链接时保留命名与弹窗，不插空壳或跨工程引用', () => {
    const e=setup(),dialog=e.open(),nodes=e.all(dialog),form=nodes.find(node=>node.tagName==='FORM'),name=nodes.find(node=>node.name==='name');
    name.value='我的账号区块';
    form.fire('write:success');
    assert.equal(e.state.inserts.length,0);assert.equal(name.value,'我的账号区块');assert.equal(dialog.open,true);
    const status=nodes.find(node=>node.id==='wb-business-preset-status');
    assert.match(status.textContent,/回执缺少实体链接/);assert.equal(status.hidden,false);assert.equal(status.getAttribute('data-tone'),'error');
});

test('已有实例显式引用，不自动选第一项，不创建第二份', () => {
    const blocks=[{id:'one',projectId:'project-A',name:'站点账号',reuseMode:'global',presetKey:'user.account',presetVersion:2},{id:'two',projectId:'project-A',name:'页脚账号',reuseMode:'global',presetKey:'user.account',presetVersion:2},{id:'old',name:'旧版本',reuseMode:'global',presetKey:'user.account',presetVersion:1}];
    const e=setup(blocks),dialog=e.open();
    assert.equal(e.state.inserts.length,0);
    const choices=e.all(dialog).filter(node=>(node.getAttribute('aria-label')||'').startsWith('引用已有区块：'));
    assert.equal(choices.length,2);choices[1].fire('click');
    assert.equal(e.state.inserts.length,1);assert.equal(e.state.inserts[0][0].props.blockId,'two');assert.equal(e.meta.blocks.length,3);
});

test('写入期间不能关闭或改引用，取消后回焦点且迟到成功无副作用', () => {
    const e=setup([{id:'one',projectId:'project-A',name:'站点账号',reuseMode:'global',presetKey:'user.account',presetVersion:2}]),dialog=e.open(),nodes=e.all(dialog),form=nodes.find(node=>node.tagName==='FORM');
    form.setAttribute('aria-busy','true');
    assert.equal(dialog.fire('cancel').prevented,true);
    nodes.find(node=>node.textContent==='取消').fire('click');
    nodes.find(node=>node.getAttribute('aria-label')==='引用已有区块：站点账号').fire('click');
    assert.equal(dialog.open,true);assert.equal(e.state.inserts.length,0);
    form.setAttribute('aria-busy','false');nodes.find(node=>node.textContent==='取消').fire('click');
    assert.equal(e.document.activeElement,e.opener);
    successFragment(e, dialog, 'late');
    form.fire('write:success');
    assert.equal(e.state.inserts.length,0);
});

test('缺项目或写基座明确反馈，不打开无法提交的对话框', () => {
    const e=setup();e.meta.projectId='';assert.equal(e.open(),undefined);assert.match(e.state.notices[0],/站点工程/);
    e.meta.projectId='project-A';delete e.window.WBUI;assert.equal(e.open(),undefined);assert.match(e.state.notices[1],/写入基座未就绪/);
});

test('组件库读取真实宿主的业务预设，起始模板仍可拖放', async () => {
    const e=setup(),root=e.document.createElement('div');root.id='wb-palette';e.document.body.append(root);
    vm.runInContext(stripModuleSyntax(fs.readFileSync(__dirname+'/host.js','utf8')), e.sandbox);
    const {createEditorHost} = e.sandbox;
    const host = createEditorHost({meta:e.meta, openBusinessPreset:(wb,preset)=>e.sandbox.openBusinessPreset(wb,preset,e.meta)});
    const starter = {id:'starter',label:'起始模板',document:[]};
    Object.assign(e.sandbox,{meta:e.meta,getHost:()=>host,paletteUnavailableReason:()=>'',libraryCategories:[{key:'other',title:'其他'},{key:'presets',title:'预设'}],paletteItems:[{type:'core.text',label:'文本',hint:'p'}],categoryOf:()=> 'other',elementAppearance:()=>['text','p']});
    const source=stripModuleSyntax(fs.readFileSync(__dirname + '/../../../../../pkg/builder/editor/assets/js/editor/methods/canvas.js','utf8'));
    const requests = [];
    e.window.WBUI.assetURL = url => url;
    e.sandbox.loadModule = async url => { requests.push(url); return {starterPresets:[starter]}; };
    vm.runInContext(source.replace(/\bimport\(/g, 'loadModule('),e.sandbox);
    const self={...e.self,...e.sandbox.canvasMethods,libraryCategory:'all',libraryFilter:'',paletteOpen:{}};
    self.renderPaletteComponents();
    await new Promise(resolve => setImmediate(resolve));
    assert.deepEqual(requests,['/static/js/editor/starter-presets.js']);
    const basic=e.all(root).find(node=>node.dataset.type==='core.text');assert.equal(basic.draggable,true);assert.equal(typeof basic.events.dragstart[0],'function');
    const local=e.all(root).find(node=>node.children.some(child=>child.textContent===starter.label));
    const transfer={setData(key,value){this[key]=value;}};
    local.events.dragstart[0]({dataTransfer:transfer});
    assert.equal(transfer['application/x-wb-preset'],starter.id);
    e.meta.businessPresets=[e.preset];self.renderPaletteComponents();
    const business=e.all(root).find(node=>node.children.some(child=>child.textContent===e.preset.label));
    assert.equal(business.draggable,false);assert.equal(business.events.dragstart,undefined);business.fire('click');
    assert.ok(e.document.getElementById('wb-business-preset-dialog'));assert.equal(e.state.inserts.length,0);
});

test('业务预设不再恢复旧写执行器接口或普通 fetch', () => {
    const source=fs.readFileSync(__dirname+'/business-presets.js','utf8');
    for (const retired of ['registerResultHandler','data-write-url','data-write-handler','ctx.data']) {
        assert.ok(!source.includes(retired), '业务预设仍残留退役契约：' + retired);
    }
    assert.ok(source.includes('write:success'), '成功动作必须由写基座的 HTML 成功事件驱动');
    assert.ok(source.includes('data-block-created-link'), '创建结果只消费 Jet 生成的实体链接');
    const e=setup(),dialog=e.open(),nodes=e.all(dialog);
    assert.ok(!nodes.some(node=>node.tagName==='INPUT' && node.name==='document'));
    assert.equal(e.requests.length,0);
    assert.equal(e.window.WBUI.writeBase.registerResultHandler,undefined);
});
