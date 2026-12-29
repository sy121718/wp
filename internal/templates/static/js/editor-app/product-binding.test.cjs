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


class Element {
    constructor(tag) { this.tagName = tag.toUpperCase(); this.children = []; this.events = {}; this.attributes = {}; this.isConnected = true; this.value = ''; this.textContent = ''; this.classList = { toggle() {} }; }
    append(...items) { this.children.push(...items); }
    appendChild(item) { this.append(item); }
    prepend(item) { this.children.unshift(item); }
    replaceChildren(...items) { this.children = items; }
    setAttribute(key, value) { this.attributes[key] = value; }
    addEventListener(key, action) { this.events[key] = action; }
    get options() { return this.children; }
    async fire(key) { return this.events[key]({ key: '', preventDefault() {} }); }
}
function elements(root) { return [root, ...root.children.flatMap(elements)]; }
function setup(fetch, props = { productSource: 'specific' }, type = 'core.productSelector', context = {}) {
    const panel = new Element('div'), node = { id: 'a', type, props };
    const state = { snapshots: 0, syncs: 0 };
    const get = (ctx, path) => path.split('.').reduce((v, key) => v && v[key], ctx.node);
    const set = (ctx, path, value) => { const keys = path.split('.'); let target = ctx.node; for (const key of keys.slice(0, -1)) target = target[key] || (target[key] = {}); target[keys.at(-1)] = value; };
    const ctx = { panel, node, self: { findNode: () => node, syncInspector() { state.syncs++; } } };
    // 产物由 esbuild 生成：导出是文末的 `export { productBindingPanel };` 块；
    // 顶层 function 声明在 vm 里会挂到 context 上。只换加载方式，断言不动。
    const script = stripModuleSyntax(fs.readFileSync(__dirname + '/methods/controls/product.js', 'utf8'));
    function productRoot() {
        const root = new Element('div');
        const buttons = ['current','specific'].map((value,i)=>Object.assign(new Element('button'),{value,textContent:['当前商品','指定商品'][i]}));
        const specific = new Element('div');
        const fields = {input:new Element('input'), button:new Element('button'), select:new Element('select'), '[role="status"]':new Element('p')};
        fields['[role="status"]'].setAttribute('role','status');
        fields.button.textContent='搜索';
        fields.select.setAttribute('aria-label','已发布商品');
        fields.input.setAttribute('aria-label','搜索商品');
        specific.append(...Object.values(fields));
        specific.querySelector = key => fields[key];
        root.append(...buttons, specific);
        root.querySelectorAll = () => buttons;
        root.querySelector = key => key === '[data-specific-product]' ? specific : new Element('p');
        return root;
    }
    const sandbox = vm.createContext({ window: { addEventListener() {} }, document: { getElementById:()=>({content:{firstElementChild:{cloneNode:productRoot}}}), addEventListener() {}, createElement: tag => new Element(tag) }, URLSearchParams, setTimeout, clearTimeout, fetch,
        meta: { projectId: 'project', lang: 'zh-CN', ...context }, get, set, commit(c, path, value, after) { state.snapshots++; set(c, path, value); if (after) after(); } });
    vm.runInContext(fs.readFileSync(__dirname + '/../../../../../pkg/view/ui/assets/js/ui/request.js', 'utf8'), sandbox);
    Object.assign(sandbox, require('../../../../../pkg/builder/editor/assets/js/editor/i18n.js'));
    Object.assign(sandbox, require('../../../../../pkg/builder/editor/assets/js/editor/catalog.js'));
    vm.runInContext(script, sandbox); sandbox.productBindingPanel(ctx);
    const byLabel = label => elements(panel).find(el => el.attributes['aria-label'] === label);
    return { panel, node, state, sandbox, byLabel };
}
const response = data => Response.json({ code: 200, message: '成功', data });
const flush = () => new Promise(resolve => setImmediate(resolve));

test('规格展示器搜索使用公开事实，名称按纯文本且没有作者固定规格选择', async () => {
 const calls=[];const ui=setup(async url=>{calls.push(url);return response(url.includes('/catalog')?{items:[{id:'p',name:'<b>设计杯</b>'}]}:{id:'p',name:'<img src=x>',variants:[{id:'v'}]});});
 await flush();const products=ui.byLabel('已发布商品');assert.equal(products.options[1].textContent,'<b>设计杯</b>');
 products.value='p';await products.fire('change');await flush();assert.equal(ui.node.props.productId,'p');assert.equal(ui.byLabel('商品规格'),undefined);assert.ok(calls.every(url=>url.startsWith('/api/site/product/') && !url.includes('projectId=')));
});

test('切换规格展示器来源一次历史清理旧引用',async()=>{
 const ui=setup(async()=>response({items:[]}),{productSource:'specific',productId:'one'}, 'core.productSelector', {target:{type:'template'},entityType:'product',entityId:'one'});
 await elements(ui.panel).find(el=>el.tagName==='BUTTON'&&el.textContent==='当前商品').fire('click');
 assert.equal(ui.state.snapshots,1);assert.equal(ui.state.syncs,1);assert.equal(ui.node.props.productId,'');await flush();
});

test('加购旧接线明确转换，保留文案数量和样式，不保留其它商品或动作',()=>{
 const code=stripModuleSyntax(fs.readFileSync(__dirname+'/methods/controls/addtocart.js','utf8'));
 const sandbox=vm.createContext({Object});vm.runInContext(code,sandbox);
 const a={props:{label:'放入购物袋',showQuantity:true,color:'#111',advanced:{customClass:'x'},productSource:'specific',productId:'another',variantId:'fixed',currency:'¥',variantMode:'perVariant'},actions:{success:{kind:'external',url:'https://invalid.test'}}};
 assert.equal(sandbox.hasRetiredCartWiring(a),true);sandbox.clearRetiredCartWiring(a);
 assert.deepEqual(a,{props:{label:'放入购物袋',showQuantity:true,color:'#111',advanced:{customClass:'x'}}});assert.equal(sandbox.hasRetiredCartWiring(a),false);
 const b={props:{label:'新按钮'}};assert.equal(sandbox.hasRetiredCartWiring(b),false);
});

test('选品拒绝错误类型的目录和规格，不清空已选商品或改写文档', async () => {
    for (const invalid of [{id:'p',variants:[]}, {id:'other',name:'其他',variants:[]}, {id:'p',name:'新名',variants:{}}]) {
        let items = [{id:'p',name:'原名'}];
        const ui = setup(async url => response(url.includes('/catalog') ? {items} : invalid),
            {productSource:'specific',productId:'p'});
        await flush();
        const product = ui.byLabel('已发布商品');
        const status = elements(ui.panel).find(el => el.attributes.role === 'status');
        assert.match(status.textContent, /原选择已保留/);
        assert.equal(product.options[1].textContent, '原名');
        for (const bad of [{id:1,name:'伪商品'}, {id:'p',name:{}}, {name:'缺 id'}]) {
            items = [bad];
            await elements(ui.panel).find(el => el.tagName === 'BUTTON' && el.textContent === '搜索').fire('click');
            await flush();
            assert.match(status.textContent, /商品列表格式错误/);
            assert.equal(product.options[1].textContent, '原名');
            assert.equal(product.value, 'p');
            assert.equal(ui.state.snapshots, 0);
        }
    }
});

test('普通页只可指定商品，详情模板与实例跟随当前商品，切换上下文不污染原始目录',async()=>{
    const type='core.productSelector';
    const catalog={[type]:{defaultProps:{currency:'¥'}}};
    const ui=setup(async()=>response({items:[]}));
    assert.equal(ui.sandbox.productPalette(catalog)[type].defaultProps.productSource,'specific');
    assert.deepEqual(catalog[type].defaultProps,{currency:'¥'});
    const button=elements(ui.panel).find(el=>el.tagName==='BUTTON'&&el.textContent==='当前商品');
    assert.equal(button.disabled,true);
    await button.fire('click');
    assert.equal(ui.state.snapshots,0);
    assert.ok(ui.byLabel('已发布商品'));
    for(const target of ['template','instance']){
        Object.assign(ui.sandbox.meta,{target:{type:target},entityType:'product',entityId:'1',noEntity:false});
        assert.equal(ui.sandbox.productPalette(catalog),catalog);
        ui.sandbox.meta.noEntity=true;
        assert.equal(ui.sandbox.productPalette(catalog)[type].defaultProps.productSource,'specific');
    }
    await flush();
});
